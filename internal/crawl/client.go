// Package crawl is the polite HTTP side of the crawler: the fetch client,
// robots.txt, the banned-site list and the per-domain rate limit.
package crawl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Limiter spaces out requests to one domain across every worker.
type Limiter interface {
	// Wait blocks until this caller may send one request to domain. Requests
	// to one domain are spaced by the limiter's interval, or by minGap when
	// that is longer (the domain's robots.txt Crawl-delay).
	Wait(ctx context.Context, domain string, minGap time.Duration) error
	// Penalize pushes the domain's next free slot at least d into the future.
	Penalize(ctx context.Context, domain string, d time.Duration) error
	// Rest records a bot challenge on the lane and returns how long it now
	// rests; it grows with each challenge in a row.
	Rest(ctx context.Context, lane string) (time.Duration, error)
	// Recovered clears the lane's challenge record once a request got through.
	Recovered(ctx context.Context, lane string) error
}

var (
	// ErrBanned: the site is on the never-crawl list.
	ErrBanned = errors.New("site is on the never-crawl list")
	// ErrRobots: robots.txt disallows this URL for us.
	ErrRobots = errors.New("disallowed by robots.txt")
	// ErrTooLarge: the body exceeds the size cap. Retrying cannot help.
	ErrTooLarge = errors.New("body larger than the size cap")
)

// BusyError means the domain's rate-limit lane is booked further ahead than
// this worker should wait: hand the task back and do other work meanwhile.
// It is not a failure.
type BusyError struct {
	Domain string
	For    time.Duration
}

func (e *BusyError) Error() string {
	return fmt.Sprintf("%s rate limit busy for %s", e.Domain, e.For.Round(time.Second))
}

// asBusy recognises a limiter's "slot too far ahead" error (store.SlotBusyError).
func asBusy(err error, domain string) error {
	var b interface{ BusyFor() time.Duration }
	if errors.As(err, &b) {
		return &BusyError{Domain: domain, For: b.BusyFor()}
	}
	return err
}

// RetryableError means "try again later": 429, 5xx or a network failure.
type RetryableError struct {
	Status int
	After  time.Duration
	Err    error
}

func (e *RetryableError) Error() string {
	if e.Err != nil {
		return "retryable: " + e.Err.Error()
	}
	return fmt.Sprintf("retryable: http %d", e.Status)
}
func (e *RetryableError) Unwrap() error { return e.Err }

// banned are sites whose terms forbid crawling. Matching is by domain suffix.
var banned = []string{"linkedin.com", "naukri.com", "indeed.com", "glassdoor.com", "glassdoor.co.in", "wellfound.com", "angel.co"}

// sharedHosts are platforms that serve many companies, each on its own
// subdomain, from the same servers and with one rate limit for all of them.
// Requests to every company on one of these share a single limiter lane:
// the platform part of the host. Workday answered 429 in bulk on 2 Dec 2026
// when its ~95 tenants were each given their own one-request-a-second lane
// (270 pages lost, robots.txt refused on dozens of tenants).
var sharedHosts = []string{".myworkdayjobs.com", ".myworkdaysite.com"}

// LimitKey is the rate-limit lane for a host: the host itself, or for a
// shared platform the platform cluster ("barclays.wd3.myworkdayjobs.com"
// -> "wd3.myworkdayjobs.com").
func LimitKey(host string) string {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, suffix := range sharedHosts {
		if strings.HasSuffix(host, suffix) {
			if _, cluster, ok := strings.Cut(host, "."); ok && strings.Count(cluster, ".") >= 2 {
				return cluster
			}
		}
	}
	return host
}

// Banned reports whether host is one of the never-crawl sites.
func Banned(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, b := range banned {
		if host == b || strings.HasSuffix(host, "."+b) {
			return true
		}
	}
	return false
}

type Result struct {
	Status      int
	Body        []byte
	FinalURL    string // after redirects
	ContentType string
}

type Client struct {
	HTTP      *http.Client
	UserAgent string
	Limiter   Limiter
	MaxBody   int64
	robots    *robotsCache
}

func NewClient(userAgent string, limiter Limiter, timeout time.Duration, maxBody int64) *Client {
	c := &Client{UserAgent: userAgent, Limiter: limiter, MaxBody: maxBody}
	c.HTTP = &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if Banned(req.URL.Hostname()) {
				return ErrBanned
			}
			return nil
		},
	}
	c.robots = newRobotsCache(c)
	return c
}

// Fetch downloads one URL, obeying the ban list, robots.txt and the rate limit.
// A 4xx is returned as a normal Result; 429, 5xx and network errors come back
// as *RetryableError after the domain has been slowed down.
func (c *Client) Fetch(ctx context.Context, rawURL string) (*Result, error) {
	return c.fetch(ctx, rawURL, acceptAny)
}

// FetchHTML is Fetch asking for the HTML page only. Some sites (Workday job
// pages) answer a JSON stub to a client that prefers JSON.
func (c *Client) FetchHTML(ctx context.Context, rawURL string) (*Result, error) {
	return c.fetch(ctx, rawURL, acceptHTML)
}

const (
	acceptAny  = "application/json, text/html;q=0.9, */*;q=0.5"
	acceptHTML = "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5"
)

func (c *Client) fetch(ctx context.Context, rawURL, accept string) (*Result, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, fmt.Errorf("bad url %q", rawURL)
	}
	if Banned(u.Hostname()) {
		return nil, ErrBanned
	}
	allowed, err := c.robots.Allowed(ctx, u)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrRobots
	}
	return c.do(ctx, http.MethodGet, u, nil, accept)
}

// PostJSON sends one JSON POST under the same rules as Fetch. Some job boards
// (Workday) serve their public listing only this way.
func (c *Client) PostJSON(ctx context.Context, rawURL string, body []byte) (*Result, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, fmt.Errorf("bad url %q", rawURL)
	}
	if Banned(u.Hostname()) {
		return nil, ErrBanned
	}
	allowed, err := c.robots.Allowed(ctx, u)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrRobots
	}
	return c.do(ctx, http.MethodPost, u, body, acceptAny)
}

// Allow runs every politeness check for a URL without downloading it: the
// never-crawl list, robots.txt, and the domain's rate-limit slot. The headless
// renderer calls it before opening a page.
func (c *Client) Allow(ctx context.Context, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("bad url %q", rawURL)
	}
	if Banned(u.Hostname()) {
		return ErrBanned
	}
	allowed, err := c.robots.Allowed(ctx, u)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrRobots
	}
	return asBusy(c.Limiter.Wait(ctx, LimitKey(u.Hostname()), c.robots.crawlDelay(u)), LimitKey(u.Hostname()))
}

// get is one rate-limited GET with no robots check (used for robots.txt itself).
func (c *Client) get(ctx context.Context, u *url.URL) (*Result, error) {
	return c.do(ctx, http.MethodGet, u, nil, acceptAny)
}

// do is one rate-limited request with no robots check.
func (c *Client) do(ctx context.Context, method string, u *url.URL, payload []byte, accept string) (*Result, error) {
	domain := LimitKey(u.Hostname())
	// The slot is reserved with the domain's robots.txt Crawl-delay as its
	// gap. Reserving one-second slots and pushing the next one back after
	// each request did not work: queued workers had already reserved slots
	// a second apart, and Equinix (Crawl-delay: 5) still got 60 a minute.
	if err := c.Limiter.Wait(ctx, domain, c.robots.crawlDelay(u)); err != nil {
		return nil, asBusy(err, domain)
	}
	var reqBody io.Reader
	if payload != nil {
		reqBody = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), reqBody)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", accept)

	res, err := c.HTTP.Do(req)
	if err != nil {
		if errors.Is(err, ErrBanned) {
			return nil, ErrBanned
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if busy := localOutage(ctx, err); busy != err {
			return nil, busy
		}
		return nil, &RetryableError{Err: err, After: 30 * time.Second}
	}
	defer res.Body.Close()

	if challenged(res) {
		// A bot challenge (Cloudflare's cf-mitigated: challenge, sent with
		// 429 or 403). We never try to pass one. Stay away from the whole
		// lane for a long while instead of knocking every 30 seconds: Workday
		// challenged the crawler on 2 Dec 2026 and the short back-off kept
		// sending it about 30 requests a minute. Tasks for the lane meanwhile
		// go back to the queue without counting as failures (BusyError).
		// Each challenge in a row doubles the rest (Limiter.Rest).
		rest, err := c.Limiter.Rest(context.WithoutCancel(ctx), domain)
		if err != nil || rest <= 0 {
			rest = challengeBackoff
			c.Limiter.Penalize(context.WithoutCancel(ctx), domain, rest)
		}
		io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		return nil, &RetryableError{Status: res.StatusCode, After: rest, Err: fmt.Errorf("bot challenge (http %d)", res.StatusCode)}
	}
	// Any answer that is not a challenge means the lane lets us through again.
	c.Limiter.Recovered(context.WithoutCancel(ctx), domain)
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		after := retryAfter(res.Header.Get("Retry-After"))
		// Slow the whole domain down for every worker, not just this one.
		c.Limiter.Penalize(context.WithoutCancel(ctx), domain, after)
		io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		return nil, &RetryableError{Status: res.StatusCode, After: after}
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, c.MaxBody+1))
	if err != nil {
		return nil, &RetryableError{Err: err, After: 30 * time.Second}
	}
	if int64(len(body)) > c.MaxBody {
		return nil, fmt.Errorf("%w (%d MB)", ErrTooLarge, c.MaxBody>>20)
	}
	return &Result{
		Status:      res.StatusCode,
		Body:        body,
		FinalURL:    cleanURL(res.Request.URL),
		ContentType: res.Header.Get("Content-Type"),
	}, nil
}

// challengeBackoff is how long a lane rests after a bot challenge when the
// limiter cannot record it (Limiter.Rest failed).
const challengeBackoff = 30 * time.Minute

// challenged reports a CDN bot challenge (Cloudflare marks it with the
// cf-mitigated header).
func challenged(res *http.Response) bool {
	return strings.EqualFold(res.Header.Get("cf-mitigated"), "challenge")
}

func retryAfter(h string) time.Duration {
	if secs, err := strconv.Atoi(strings.TrimSpace(h)); err == nil && secs > 0 {
		return min(time.Duration(secs)*time.Second, 10*time.Minute)
	}
	return 30 * time.Second
}

// cleanURL drops a default port ("example.com:443"), which some sites put in
// their redirects, so the same page is not stored under two addresses.
func cleanURL(u *url.URL) string {
	c := *u
	if (c.Scheme == "https" && c.Port() == "443") || (c.Scheme == "http" && c.Port() == "80") {
		c.Host = c.Hostname()
	}
	return c.String()
}

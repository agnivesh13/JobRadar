// Package pipeline holds the three crawl stages as plain functions: fetch,
// extract, score. They know nothing about how messages travel, so the same
// code runs in one process (`jobradar crawl`) and across NATS workers.
//
// Every handler is idempotent: running it twice for the same input leaves
// the database exactly as running it once.
package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"jobradar/internal/boards"
	"jobradar/internal/crawl"
	"jobradar/internal/extract"
	"jobradar/internal/model"
	"jobradar/internal/store"
)

// ---- stage 1: fetch -----------------------------------------------------

type Fetcher struct {
	Store  *store.Store
	Client *crawl.Client
	Log    *slog.Logger
}

// Handle downloads the task's URL and stores the raw body. A returned error
// means "retry later"; permanent outcomes (blocked, 404) come back in Fetched.
func (f *Fetcher) Handle(ctx context.Context, t model.FetchTask) (model.Fetched, error) {
	out := model.Fetched{Task: t}
	var res *crawl.Result
	var err error
	if endpoint, payload, ok := boards.WorkdayRequest(t.URL); ok && t.Kind == model.KindWorkday {
		res, err = f.Client.PostJSON(ctx, endpoint, payload) // a Workday list page is a POST
	} else if payload, ok := boards.ZappyhireRequest(t.URL); ok && t.Kind == model.KindBoardFeed {
		res, err = f.Client.PostJSON(ctx, t.URL, payload) // Zappyhire's job list is a POST
	} else if t.Kind == model.KindWorkday && boards.IsWorkdayJobPage(t.URL) {
		res, err = f.Client.FetchHTML(ctx, t.URL) // its public page (sitemap fallback); JSON gets a stub
	} else {
		res, err = f.Client.Fetch(ctx, t.URL)
	}
	switch {
	case errors.Is(err, crawl.ErrBanned), errors.Is(err, crawl.ErrRobots):
		out.Blocked = err.Error()
		return out, nil
	case errors.Is(err, crawl.ErrTooLarge):
		out.Failed = err.Error()
		return out, nil
	case err != nil:
		return out, err
	}
	out.Status, out.FinalURL = res.Status, res.FinalURL
	if t.Kind == model.KindSitePage && res.Status == 200 && !strings.Contains(strings.ToLower(res.ContentType), "html") && !strings.Contains(strings.ToLower(res.ContentType), "xml") {
		out.Failed = "not an HTML page (" + res.ContentType + ")"
		return out, nil
	}
	if res.Status == 401 || res.Status == 403 {
		out.Blocked = fmt.Sprintf("site refused the crawler (http %d)", res.Status)
		return out, nil
	}
	if res.Status == 200 && IsBlockPage(res.Body) {
		out.Blocked = "site refused the crawler (" + botCheckFirewall + ")"
		return out, nil
	}
	if res.Status == 202 && len(res.Body) == 0 {
		// An empty 202 is a bot check (AWS WAF's "challenge", which a browser
		// answers with JavaScript). We do not solve those: it counts as a
		// refusal. Equinix's careers site, behind CloudFront, did this.
		out.Blocked = "site refused the crawler (" + botCheck202 + ")"
		return out, nil
	}
	sum := sha256.Sum256(res.Body)
	out.Hash = hex.EncodeToString(sum[:])
	out.PageID, out.Unchanged, err = f.Store.SavePage(ctx, t.CompanyID, t.URL, t.Kind, out.Hash, res.Status, false, res.Body)
	if t.Force || t.Kind == model.KindSitePage || t.Kind == model.KindWorkday {
		out.Unchanged = false // frontier pages are always re-read: their links matter too
	}
	return out, err
}

// ---- stage 2: extract ---------------------------------------------------

type Extractor struct {
	Store *store.Store
	Log   *slog.Logger
	// CanRender reports whether a headless renderer is running (optional).
	CanRender func() bool
	// LLM is the last-resort extractor for pages nothing else understood (optional).
	LLM func(ctx context.Context, p extract.Page, pageURL string) (model.RawJob, bool)
	// WorkdayCountry narrows Workday and SmartRecruiters crawls to one country ("" = everything).
	WorkdayCountry string
}

// Extracted is everything one page yields.
type Extracted struct {
	Jobs   []model.RawJob
	Tasks  []model.FetchTask // follow-up pages to fetch
	Done   *model.CrawlDone  // set when this page completes the company's crawl
	Render *model.FetchTask  // set when the page must go through the headless renderer
	Note   string            // one line for the live view
}

func (e *Extractor) Handle(ctx context.Context, f model.Fetched) (Extracted, error) {
	if f.Task.Kind == model.KindSitePage {
		return e.sitePage(ctx, f)
	}
	if f.Task.Kind == model.KindWorkday {
		return e.workdayPage(ctx, f)
	}
	t := f.Task
	done := &model.CrawlDone{CrawlID: t.CrawlID, CompanyID: t.CompanyID, Company: t.Company, SearchID: t.SearchID}
	switch {
	case f.Blocked != "":
		// Rule: if a site blocks the crawler, mark it "manual" and move on.
		if err := e.Store.MarkManual(ctx, t.CompanyID, f.Blocked); err != nil {
			return Extracted{}, err
		}
		done.Failed = f.Blocked
		return Extracted{Done: done}, nil
	case f.Failed != "":
		done.Failed = f.Failed
		return Extracted{Done: done}, nil
	case f.Status != 200:
		done.Failed = fmt.Sprintf("http %d", f.Status)
		done.BoardGone = f.Status == 404 && t.Kind == model.KindBoardFeed
		return Extracted{Done: done}, nil
	case f.Unchanged:
		done.Unchanged = true
		return Extracted{Done: done}, nil
	}

	body, _, err := e.Store.PageBody(ctx, f.PageID)
	if err != nil {
		return Extracted{}, err
	}
	switch t.Kind {
	case model.KindBoardFeed:
		jobs, err := boards.ParseFeed(t.BoardType, t.URL, body)
		if err != nil {
			done.Failed = "feed did not parse: " + err.Error()
			return Extracted{Done: done}, nil
		}
		done.JobCount, done.PageID, done.Hash = len(jobs), f.PageID, f.Hash
		return Extracted{Jobs: jobs, Done: done}, nil
	}
	return Extracted{}, fmt.Errorf("no extractor for page kind %q", t.Kind)
}

// ---- stage 3: score -----------------------------------------------------

// Verdict is what scoring decides about one posting.
type Verdict struct {
	Experience  string
	SalaryMin   *int64
	SalaryMax   *int64
	SalaryState string
	SalaryText  string
	Matched     bool
	Flags       []string
	FitScore    int
	FitReason   string
}

// Judge scores a posting. Phase 1 uses NoJudge; Phase 2 plugs in the real one.
type Judge interface {
	Judge(ctx context.Context, companyID int64, j model.RawJob) (Verdict, error)
}

type NoJudge struct{}

func (NoJudge) Judge(context.Context, int64, model.RawJob) (Verdict, error) {
	return Verdict{SalaryState: "unknown"}, nil
}

type Scorer struct {
	Store *store.Store
	Judge Judge
	Log   *slog.Logger
}

// HandleJob saves one posting. It returns the job id and whether it is new.
func (s *Scorer) HandleJob(ctx context.Context, m model.JobFound) (id int64, inserted bool, v Verdict, err error) {
	v, err = s.Judge.Judge(ctx, m.CompanyID, m.Job)
	if err != nil {
		return 0, false, v, err
	}
	sum := sha256.Sum256([]byte(m.Job.Description))
	id, inserted, err = s.Store.UpsertJob(ctx, store.Job{
		CompanyID:   m.CompanyID,
		URL:         m.Job.URL,
		Title:       m.Job.Title,
		Location:    m.Job.Location,
		Remote:      m.Job.Remote,
		Department:  m.Job.Department,
		Experience:  v.Experience,
		SalaryMin:   v.SalaryMin,
		SalaryMax:   v.SalaryMax,
		SalaryState: v.SalaryState,
		SalaryText:  v.SalaryText,
		Description: m.Job.Description,
		DescHash:    hex.EncodeToString(sum[:8]),
		PostedAt:    m.Job.PostedAt,
		CrawlID:     m.CrawlID,
		Matched:     v.Matched,
		Flags:       v.Flags,
		FitScore:    v.FitScore,
		FitReason:   v.FitReason,
		Fingerprint: Fingerprint(m.CompanyID, m.Job.Title, m.Job.Location),
	})
	return id, inserted, v, err
}

// HandleDone closes a company crawl: bumps misses, closes vanished postings.
func (s *Scorer) HandleDone(ctx context.Context, d model.CrawlDone) error {
	closed, dropped, err := s.Store.FinishCrawl(ctx, d)
	if err != nil {
		return err
	}
	if dropped {
		s.Log.Warn("company dropped to zero jobs; nothing closed, check the parser", "company_id", d.CompanyID)
	}
	if closed > 0 {
		s.Log.Info("postings closed", "company_id", d.CompanyID, "closed", closed, "board_gone", d.BoardGone)
	}
	return nil
}

var nonAlnum = regexp.MustCompile(`[^\p{L}\p{N}]+`)

func normalise(s string) string {
	return strings.TrimSpace(nonAlnum.ReplaceAllString(strings.ToLower(s), " "))
}

// Fingerprint identifies a posting regardless of which URL it was found at:
// the same company, title and location is the same job.
func Fingerprint(companyID int64, title, location string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s", companyID, normalise(title), normalise(location))))
	return hex.EncodeToString(sum[:16])
}

// NewCrawlID names one crawl of one company.
func NewCrawlID(companyID int64) string {
	return fmt.Sprintf("c%d-%d", companyID, time.Now().UnixNano())
}

// TaskFor builds the first fetch task of a company crawl.
func TaskFor(c model.Company, crawlID, priority, searchID string) (model.FetchTask, error) {
	t := model.FetchTask{CrawlID: crawlID, CompanyID: c.ID, Company: c.Name, BoardType: c.BoardType, Priority: priority, SearchID: searchID}
	switch {
	case boards.Known(c.BoardType):
		u, err := boards.FeedURL(c.BoardType, c.BoardToken)
		if err != nil {
			return t, err
		}
		t.URL, t.Kind = u, model.KindBoardFeed
		if boards.Paged(c.BoardType) {
			t.Kind = model.KindWorkday
		}
		return t, nil
	case c.BoardType == model.BoardCustom && c.CareersURL != "":
		t.URL, t.Kind = c.CareersURL, model.KindSitePage
		return t, nil
	}
	return t, fmt.Errorf("company %q has no crawlable source yet (board type %q)", c.Name, c.BoardType)
}

// blockPageRe matches the wording of web-application-firewall refusal pages
// (F5 BIG-IP ASM and similar) that some sites serve with status 200. ICICI
// Bank's careers site answers every crawler request this way.
var blockPageRe = regexp.MustCompile(`(?i)(this page can.?t be displayed\. contact support|the requested url was rejected\. please consult with your administrator|your support id is:|the incident id is:)`)

// IsBlockPage reports whether a 200 response is really a firewall refusal.
// Only small pages qualify: a real page that happens to contain the words
// is far larger than a block page.
func IsBlockPage(body []byte) bool {
	return len(body) < 4096 && blockPageRe.Match(body)
}

const (
	botCheck202      = "bot check: http 202 with an empty page"
	botCheckFirewall = "firewall block page"
)

// IsBotCheck reports whether a Blocked reason is a bot check or firewall page,
// which a site applies to the crawler as a whole, rather than one refused page.
func IsBotCheck(blocked string) bool {
	return strings.Contains(blocked, botCheck202) || strings.Contains(blocked, botCheckFirewall)
}

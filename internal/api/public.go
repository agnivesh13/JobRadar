package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"jobradar/internal/store"
)

// Public is the read-only site shared with other students. It is a separate
// service (`jobradar public`) with its own read-only database pool, and it
// registers only the routes below: there is no settings, resume, tracker,
// company or crawl-control endpoint to reach, whatever a client sends.
//
// What it lists is the admin's matched set (fresher and intern tech roles in
// India, as the admin's filters define them). Personal fields (fit score and
// reason, which are computed from the admin's resume, and the admin's
// application status) are never sent: handlers return PublicJob, not
// store.JobRow.
type Public struct {
	Store  *store.Store
	WebDir string
	Log    *slog.Logger
}

// PublicJob is everything the public site shows about a posting.
type PublicJob struct {
	ID          int64      `json:"id"`
	Company     string     `json:"company"`
	Title       string     `json:"title"`
	Location    string     `json:"location"`
	Remote      bool       `json:"remote"`
	Experience  string     `json:"experience"`
	SalaryMin   *int64     `json:"salary_min"`
	SalaryMax   *int64     `json:"salary_max"`
	SalaryState string     `json:"salary_state"`
	SalaryText  *string    `json:"salary_text"`
	OtherBatch  bool       `json:"other_batch"`
	URL         string     `json:"url"`
	AltURLs     []string   `json:"alt_urls"`
	PostedAt    *time.Time `json:"posted_at"`
	FirstSeenAt time.Time  `json:"first_seen_at"`
	Closed      bool       `json:"closed"`
	Description string     `json:"description,omitempty"`
}

func toPublic(j store.JobRow) PublicJob {
	other := false
	for _, f := range j.Flags {
		other = other || f == "batch_mismatch"
	}
	return PublicJob{
		ID: j.ID, Company: j.Company, Title: j.Title, Location: j.Location, Remote: j.Remote, Experience: j.Experience,
		SalaryMin: j.SalaryMin, SalaryMax: j.SalaryMax, SalaryState: j.SalaryState, SalaryText: j.SalaryText,
		OtherBatch: other, URL: j.URL, AltURLs: j.AltURLs, PostedAt: j.PostedAt, FirstSeenAt: j.FirstSeenAt,
		Closed: j.Closed, Description: j.Description,
	}
}

const publicPageMax = 100

func (p *Public) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", p.health)
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"public": true})
	})
	mux.HandleFunc("GET /api/stats", p.stats)
	mux.HandleFunc("GET /api/jobs", p.listJobs)
	mux.HandleFunc("GET /api/jobs/{id}", p.getJob)
	mux.HandleFunc("GET /api/activity", p.activity)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "no such endpoint")
	})
	mux.Handle("/", spa(p.WebDir))
	return readOnly(mux)
}

// readOnly refuses every method that could change something, before any
// route sees it, and sets the headers a public page should carry.
func readOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			writeErr(w, http.StatusMethodNotAllowed, "this site is read-only")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (p *Public) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := p.Store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"service": "public", "postgres": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"service": "public", "postgres": "ok"})
}

func (p *Public) fail(w http.ResponseWriter, err error) {
	p.Log.Error("request failed", "err", err)
	writeErr(w, http.StatusInternalServerError, "something went wrong")
}

func (p *Public) stats(w http.ResponseWriter, r *http.Request) {
	st, err := p.Store.Stats(r.Context())
	if err != nil {
		p.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"stats": map[string]int{
		"companies": st.Companies, "listed": st.Matched, "listed_stated": st.MatchedStated, "listed_unknown": st.MatchedUnknow,
	}})
}

// publicFilter reads the query, keeping only what the public site offers:
// always the listed (matched) set, never filtered by the admin's tracker.
func publicFilter(q map[string][]string) store.JobFilter {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return strings.TrimSpace(v[0])
		}
		return ""
	}
	atoi := func(k string) int { n, _ := strconv.Atoi(get(k)); return max(n, 0) }
	f := store.JobFilter{
		Tab: get("tab"), Query: get("q"), Location: get("location"), Experience: get("experience"), Role: get("role"),
		Days: atoi("days"), Status: "any", CompanyID: int64(atoi("company_id")),
		Sort: "newest", Limit: min(atoi("limit"), publicPageMax), Offset: atoi("offset"),
	}
	if get("sort") == "salary" {
		f.Sort = "salary"
	}
	if f.Limit == 0 {
		f.Limit = 50
	}
	f.Query = truncate(f.Query, 100)
	f.Location = truncate(f.Location, 100)
	return f
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

func (p *Public) listJobs(w http.ResponseWriter, r *http.Request) {
	rows, total, err := p.Store.ListJobs(r.Context(), publicFilter(r.URL.Query()))
	if err != nil {
		p.fail(w, err)
		return
	}
	jobs := make([]PublicJob, len(rows))
	for i, j := range rows {
		jobs[i] = toPublic(j)
	}
	writeJSON(w, 200, map[string]any{"jobs": jobs, "total": total})
}

// ActivityMax is how many finished crawls the activity panel shows.
const ActivityMax = 20

type activityView struct {
	Now    []string            `json:"now"`
	Recent []store.RecentCrawl `json:"recent"`
}

func (p *Public) activity(w http.ResponseWriter, r *http.Request) {
	now, recent, err := p.Store.Activity(r.Context(), ActivityMax)
	if err != nil {
		p.fail(w, err)
		return
	}
	writeJSON(w, 200, activityView{Now: now, Recent: recent})
}

func (p *Public) getJob(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, 400, "bad id")
		return
	}
	j, err := p.Store.GetListedJob(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	writeJSON(w, 200, toPublic(j))
}

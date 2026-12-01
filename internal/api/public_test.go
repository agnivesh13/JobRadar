package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"jobradar/internal/store"
)

// These requests never reach the store: they are refused or unrouted.
func TestPublicRefusesPrivateRoutes(t *testing.T) {
	h := (&Public{WebDir: t.TempDir(), Log: slog.Default()}).Handler()
	cases := []struct {
		method, path string
		want         int
	}{
		{"PUT", "/api/settings", http.StatusMethodNotAllowed},
		{"POST", "/api/companies", http.StatusMethodNotAllowed},
		{"DELETE", "/api/companies/1", http.StatusMethodNotAllowed},
		{"POST", "/api/companies/1/crawl", http.StatusMethodNotAllowed},
		{"PUT", "/api/jobs/1/application", http.StatusMethodNotAllowed},
		{"PUT", "/api/control", http.StatusMethodNotAllowed},
		{"POST", "/api/search", http.StatusMethodNotAllowed},
		{"PATCH", "/api/jobs", http.StatusMethodNotAllowed},
		{"GET", "/api/settings", http.StatusNotFound},
		{"GET", "/api/tracker", http.StatusNotFound},
		{"GET", "/api/companies", http.StatusNotFound},
		{"GET", "/api/control", http.StatusNotFound},
		{"GET", "/api/events", http.StatusNotFound},
		{"GET", "/api/live", http.StatusNotFound},
		{"GET", "/api/config", http.StatusOK},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, strings.NewReader("{}")))
		if rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, rec.Code, c.want)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/config", nil))
	if !strings.Contains(rec.Body.String(), `"public":true`) {
		t.Errorf("config = %s", rec.Body.String())
	}
}

func TestPublicJobHasNoPersonalFields(t *testing.T) {
	reason := "skills 3/3: c++, java, python"
	j := store.JobRow{ID: 7, Company: "Honeywell", Title: "Intern", FitScore: 88, FitReason: reason,
		Status: "applied", Flags: []string{"batch_mismatch"}, FirstSeenAt: time.Now()}
	b, err := json.Marshal(toPublic(j))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	json.Unmarshal(b, &m)
	for _, k := range []string{"fit_score", "fit_reason", "status", "pay_tier", "company_id", "flags"} {
		if _, ok := m[k]; ok {
			t.Errorf("public job carries %q", k)
		}
	}
	if strings.Contains(string(b), reason) || m["other_batch"] != true {
		t.Errorf("public job = %s", b)
	}
}

func TestPublicFilter(t *testing.T) {
	q, _ := url.ParseQuery("status=applied&unmatched=1&sort=fit&limit=5000&q=" + strings.Repeat("x", 500))
	f := publicFilter(q)
	if f.Status != "any" || f.Unmatched || f.Sort != "newest" || f.Limit != publicPageMax || len(f.Query) != 100 {
		t.Errorf("filter = %+v", f)
	}
	q, _ = url.ParseQuery("sort=salary&role=data&offset=-4")
	if f = publicFilter(q); f.Sort != "salary" || f.Role != "data" || f.Offset != 0 || f.Limit != 50 {
		t.Errorf("filter = %+v", f)
	}
}

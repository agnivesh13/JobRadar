package boards

import (
	"strings"
	"testing"

	"jobradar/internal/model"
)

// Live responses of 28 Nov 2026, trimmed.

func TestPyjamaHR(t *testing.T) {
	b, tok, ok := Detect(`<iframe src="https://app.pyjamahr.com/careers?company=Kodo&amp;company_uuid=FC3BF22FD8"`)
	if !ok || b != model.BoardPyjamaHR || tok != "Kodo/FC3BF22FD8" {
		t.Fatalf("Detect = %q %q %v", b, tok, ok)
	}
	if DisplayName(b, tok) != "Kodo" || !Paged(b) {
		t.Errorf("name %q, paged %v", DisplayName(b, tok), Paged(b))
	}
	first, err := FeedURL(b, tok)
	if err != nil || first != "https://api.pyjamahr.com/api/career/jobs/?company_uuid=FC3BF22FD8&page=1&is_careers_page=true#Kodo" {
		t.Fatalf("FeedURL = %q %v", first, err)
	}
	if !IsListPage(b, first) {
		t.Error("the first page is a list page")
	}

	list, err := ParseListPage(b, load(t, "pyjamahr_list.json"), first, "India")
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Postings) != 3 || list.Next != "https://api.pyjamahr.com/api/career/jobs/?company_uuid=FC3BF22FD8&page=2&is_careers_page=true#Kodo" {
		t.Fatalf("got %d postings, next %q", len(list.Postings), list.Next)
	}
	p := list.Postings[0]
	if p.URL != "https://app.pyjamahr.com/careers?company=Kodo&company_uuid=FC3BF22FD8&job_id=432818" ||
		p.DetailURL != "https://api.pyjamahr.com/api/career/jobs/432818/?company_uuid=FC3BF22FD8&is_careers_page=false#Kodo" {
		t.Errorf("posting = %+v", p)
	}
	if IsListPage(b, p.DetailURL) {
		t.Error("a posting is not a list page")
	}

	j, err := ParseJobPage(b, load(t, "pyjamahr_job.json"), p.DetailURL)
	if err != nil {
		t.Fatal(err)
	}
	if j.Title != "Chartered Accountant" || j.URL != p.URL || j.Location != "Mumbai Metropolitan Region" || j.EmploymentType != "FULLTIME" || j.Department != "Accounts" {
		t.Errorf("unexpected job: %+v", j)
	}
	if !strings.HasPrefix(j.Description, "Experience: 1-3 years of experience\n") || strings.ContainsAny(j.Description, "<>") || len(j.Description) < 300 {
		t.Errorf("description: %.200q", j.Description)
	}
	if j.PostedAt == nil || j.PostedAt.Format("2006-01-02") != "2026-11-25" || j.Pay != nil {
		t.Errorf("posted %v, pay %+v (salary is hidden)", j.PostedAt, j.Pay)
	}
}

func TestZappyhire(t *testing.T) {
	b, tok, ok := Detect("https://federalbankcareers.zappyhire.com/")
	if !ok || b != model.BoardZappyhire || tok != "federalbankcareers.zappyhire.com" {
		t.Fatalf("Detect = %q %q %v", b, tok, ok)
	}
	if DisplayName(b, tok) != "Federal Bank" || !Feed(b) {
		t.Errorf("name %q, feed %v", DisplayName(b, tok), Feed(b))
	}
	feed, err := FeedURL(b, tok)
	if err != nil || feed != "https://fed.portal.zappyhire.com/api/job_portal/dashboard/?sortOrder=descend" {
		t.Fatalf("FeedURL = %q %v", feed, err)
	}
	if body, ok := ZappyhireRequest(feed); !ok || string(body) != "{}" {
		t.Errorf("request body %q %v", body, ok)
	}
	if _, ok := ZappyhireRequest("https://federalbankcareers.zappyhire.com/"); ok {
		t.Error("the careers page is not the job list")
	}

	jobs, err := ParseFeed(b, feed, load(t, "zappyhire_list.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 3 {
		t.Fatalf("got %d jobs", len(jobs))
	}
	j := jobs[0]
	if j.Title != "FedNext Program (For Fresher Category)" || j.URL != "https://federalbankcareers.zappyhire.com/job-description?id=3412" || j.Location != "India" || j.EmploymentType == "" {
		t.Errorf("unexpected job: %q %q %q %q", j.Title, j.URL, j.Location, j.EmploymentType)
	}
	if j.PostedAt == nil || j.PostedAt.Format("2006-01-02") != "2026-09-30" {
		t.Errorf("posted = %v", j.PostedAt)
	}
	if !strings.Contains(jobs[1].Description, "Experience: 5 years") || strings.ContainsAny(jobs[1].Description, "<>") {
		t.Errorf("description: %.200q", jobs[1].Description)
	}
	if zappyhireLocation("Kochi") != "Kochi, India" || zappyhireLocation("Kochi, India") != "Kochi, India" {
		t.Error("zappyhireLocation")
	}
}

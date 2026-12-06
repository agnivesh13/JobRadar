package boards

import (
	"strings"
	"testing"

	"jobradar/internal/model"
)

// Live page of 6 Dec 2026 (Freyr Energy), trimmed to three jobs, one of them
// unpublished.
func TestZohoRecruit(t *testing.T) {
	b, tok, ok := Detect("https://FreyrEnergy.zohorecruit.com/jobs/Careers/507231000024885309/Sr-Solar?source=CareerSite")
	if !ok || b != model.BoardZohoRecruit || tok != "freyrenergy.zohorecruit.com" {
		t.Fatalf("Detect = %q %q %v", b, tok, ok)
	}
	if _, _, ok := Detect("https://www.zohorecruit.com/careers"); ok {
		t.Error("the product's own site is not a career site")
	}
	if !Feed(b) || DisplayName(b, tok) != "freyrenergy" {
		t.Errorf("feed %v, name %q", Feed(b), DisplayName(b, tok))
	}
	feed, err := FeedURL(b, tok)
	if err != nil || feed != "https://freyrenergy.zohorecruit.com/jobs/Careers" {
		t.Fatalf("FeedURL = %q %v", feed, err)
	}
	jobs, err := ParseFeed(b, feed, load(t, "zohorecruit.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 {
		t.Fatalf("got %d jobs, want 2 (the unpublished one skipped)", len(jobs))
	}
	j := jobs[0]
	if j.Title != "Jr.Documentation Executive - Hyderabad" || j.Location != "Hyderabad, Telangana, India" ||
		j.EmploymentType != "Full time" || j.Department != "Operations" || j.PostedAt == nil || j.PostedAt.Format("2006-01-02") != "2026-11-17" {
		t.Errorf("job = %+v", j)
	}
	if !strings.HasPrefix(j.Description, "Experience: 0-1 year\nResponsibilities") {
		t.Errorf("description = %q", j.Description[:60])
	}
	// The same link the site's own pages use (and the one already stored).
	if jobs[1].URL != "https://freyrenergy.zohorecruit.com/jobs/Careers/507231000024885309/Sr-Solar-Sales-Specialist-Kakinada?source=CareerSite" {
		t.Errorf("url = %q", jobs[1].URL)
	}
}

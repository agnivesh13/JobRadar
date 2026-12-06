package boards

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"

	"jobradar/internal/model"
)

// Zoho Recruit career sites (https://{company}.zohorecruit.com/jobs/Careers).
// Checked against a live response on 6 Dec 2026 (Freyr Energy, 182 jobs):
//
//	Feed: GET https://{host}/jobs/Careers
//	      -> the careers page (HTML) with every job in one hidden input:
//	         <input type="hidden" value="[{...},...]" id="jobs">
//	         the value is HTML-escaped JSON: [{id,Posting_Title,Job_Opening_Name,
//	         City,State,Country,Remote_Job,Work_Experience,Job_Type,
//	         Job_Description (HTML),Date_Opened ("2026-11-17"),Publish,...}]
//
// Notes from the live check:
//   - robots.txt allows /jobs/* and disallows the rest.
//   - Without a reader the site crawler rendered each of the 183 job pages in
//     headless Chrome every day (about 11 s each) and extracted 2 jobs; this
//     one plain request reads all of them.
//   - "Publish": false marks postings taken off the site (8 of 182): skipped.
//   - No salary fields.
//   - A job's page is /jobs/Careers/{id}/{slug}?source=CareerSite, the slug
//     being the title without punctuation, spaces as dashes (the site's own
//     links: "Sr. Solar Sales Specialist-Kakinada" -> "Sr-Solar-Sales-Specialist-Kakinada").
//
// The company token is the host.

var zohoRecruitRe = regexp.MustCompile(`(?i)\b(([a-z0-9-]+)\.zohorecruit\.(?:com|in|eu|com\.au|jp))/(?:jobs|careers)\b`)

var zohoJobsInput = regexp.MustCompile(`<input[^>]*\bvalue="([^"]*)"[^>]*\bid="jobs"`)

func zohoRecruitToken(m []string) string { return strings.ToLower(m[1]) }

func zohoRecruitFeedURL(host string) (string, error) {
	if !strings.Contains(host, ".zohorecruit.") || strings.ContainsAny(host, "/?#") {
		return "", fmt.Errorf("bad zohorecruit token %q (want the career site's host)", host)
	}
	return "https://" + host + "/jobs/Careers", nil
}

var zohoSlugDrop = regexp.MustCompile(`[^A-Za-z0-9 -]+`)

func zohoSlug(title string) string {
	return strings.ReplaceAll(zohoSlugDrop.ReplaceAllString(strings.TrimSpace(title), ""), " ", "-")
}

func parseZohoRecruit(body []byte, feedURL string) ([]model.RawJob, error) {
	m := zohoJobsInput.FindSubmatch(body)
	if m == nil {
		return nil, fmt.Errorf("no job list on the page (hidden input id=jobs)")
	}
	var feed []struct {
		ID         string `json:"id"`
		Title      string `json:"Posting_Title"`
		Opening    string `json:"Job_Opening_Name"`
		City       string `json:"City"`
		State      string `json:"State"`
		Country    string `json:"Country"`
		Remote     bool   `json:"Remote_Job"`
		Experience string `json:"Work_Experience"`
		JobType    string `json:"Job_Type"`
		Desc       string `json:"Job_Description"`
		Opened     string `json:"Date_Opened"`
		Publish    *bool  `json:"Publish"`
		Department struct {
			Name string `json:"name"`
		} `json:"Department_Name"`
	}
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &feed); err != nil {
		return nil, err
	}
	u, err := url.Parse(feedURL)
	if err != nil {
		return nil, err
	}
	base := u.Scheme + "://" + u.Host + "/jobs/Careers/"
	jobs := make([]model.RawJob, 0, len(feed))
	for _, j := range feed {
		title := strings.TrimSpace(firstNonEmpty(j.Title, j.Opening))
		if j.ID == "" || title == "" || (j.Publish != nil && !*j.Publish) {
			continue
		}
		loc := joinNonEmpty(", ", j.City, j.State, j.Country)
		desc := HTMLToText(j.Desc)
		if exp := strings.TrimSpace(j.Experience); exp != "" {
			desc = "Experience: " + exp + "\n" + desc
		}
		job := model.RawJob{
			URL:            base + url.PathEscape(j.ID) + "/" + url.PathEscape(zohoSlug(title)) + "?source=CareerSite",
			Title:          title,
			Location:       loc,
			Remote:         j.Remote || looksRemote(loc),
			Department:     j.Department.Name,
			EmploymentType: j.JobType,
			Description:    clip(strings.TrimSpace(desc)),
		}
		if t, err := time.Parse("2006-01-02", j.Opened); err == nil {
			job.PostedAt = &t
		}
		jobs = append(jobs, job)
	}
	return jobs, nil
}

package boards

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"jobradar/internal/model"
)

// PyjamaHR (https://app.pyjamahr.com/careers?company={name}&company_uuid={uuid}).
// Checked against live responses on 28 Nov 2026 (Kodo, 17 jobs; Smallcase, 0):
//
//	List:   GET https://api.pyjamahr.com/api/career/jobs/?company_uuid={uuid}&page=N&is_careers_page=true
//	        -> {"count":17,"next":"...&page=2","previous":null,"results":[{id,title,location,...}]}
//	Detail: GET https://api.pyjamahr.com/api/career/jobs/{id}/?company_uuid={uuid}&is_careers_page=false
//	        -> {id,title,job_type,description (HTML),min_experience,max_experience,location,
//	            other_locations,remote,workplace_type,department_name,created_at,
//	            min_salary,max_salary,salary_type,currency,is_salary_visible,...}
//
// Notes from the live check:
//   - These are the requests the public careers page makes (read from its
//     script); no login, no key. api.pyjamahr.com has no robots.txt (404).
//   - Pages hold 10 jobs; "next" names the following page, null on the last.
//   - The list has no description, so each posting costs one more request.
//   - A job's public page is the careers page plus "&job_id={id}", and it
//     needs the company name as well as the uuid (without it the page shows
//     no job). The API calls do not carry the name, so the list and detail
//     URLs keep it in their fragment ("#Kodo"), which is never sent.
//
// The company token is "{name}/{uuid}".

var pyjamahrRe = regexp.MustCompile(`(?i)pyjamahr\.com/careers\?company=([^&"'\s<>#]+)&(?:amp;)?company_uuid=([A-Za-z0-9]+)`)

func pyjamahrToken(m []string) string {
	name, err := url.QueryUnescape(m[1])
	if err != nil {
		name = m[1]
	}
	return name + "/" + m[2]
}

func pyjamahrParts(token string) (name, uuid string, err error) {
	name, uuid, ok := strings.Cut(token, "/")
	if !ok || name == "" || uuid == "" {
		return "", "", fmt.Errorf("bad pyjamahr token %q (want name/uuid)", token)
	}
	return name, uuid, nil
}

func pyjamahrListURL(name, uuid string, page int) string {
	return "https://api.pyjamahr.com/api/career/jobs/?company_uuid=" + url.QueryEscape(uuid) +
		"&page=" + strconv.Itoa(page) + "&is_careers_page=true#" + url.PathEscape(name)
}

func pyjamahrDetailURL(name, uuid string, id int64) string {
	return "https://api.pyjamahr.com/api/career/jobs/" + strconv.FormatInt(id, 10) + "/?company_uuid=" +
		url.QueryEscape(uuid) + "&is_careers_page=false#" + url.PathEscape(name)
}

func pyjamahrPublicURL(name, uuid string, id int64) string {
	return "https://app.pyjamahr.com/careers?company=" + url.QueryEscape(name) + "&company_uuid=" +
		url.QueryEscape(uuid) + "&job_id=" + strconv.FormatInt(id, 10)
}

func isPyjamahrList(u *url.URL) bool { return u.Path == "/api/career/jobs/" }

// pyjamahrName returns the company name and uuid a task URL carries.
func pyjamahrName(u *url.URL) (name, uuid string) {
	name, err := url.PathUnescape(u.Fragment)
	if err != nil {
		name = u.Fragment
	}
	return name, u.Query().Get("company_uuid")
}

func parsePyjamahrList(body []byte, u *url.URL) (ListPage, error) {
	var out ListPage
	var doc struct {
		Count   int     `json:"count"`
		Next    *string `json:"next"`
		Results []struct {
			ID    int64  `json:"id"`
			Title string `json:"title"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return out, err
	}
	name, uuid := pyjamahrName(u)
	if uuid == "" {
		return out, fmt.Errorf("no company_uuid in %s", u)
	}
	for _, j := range doc.Results {
		if j.ID == 0 || strings.TrimSpace(j.Title) == "" {
			continue
		}
		out.Postings = append(out.Postings, Posting{
			Title:     strings.TrimSpace(j.Title),
			URL:       pyjamahrPublicURL(name, uuid, j.ID),
			DetailURL: pyjamahrDetailURL(name, uuid, j.ID),
		})
	}
	// The next page is built here rather than taken from "next", so the
	// fragment with the name stays on it.
	if doc.Next != nil && *doc.Next != "" && len(out.Postings) > 0 {
		page, _ := strconv.Atoi(u.Query().Get("page"))
		out.Next = pyjamahrListURL(name, uuid, max(page, 1)+1)
	}
	return out, nil
}

func parsePyjamahrJob(body []byte, u *url.URL) (model.RawJob, error) {
	var j struct {
		ID             int64    `json:"id"`
		Title          string   `json:"title"`
		JobType        string   `json:"job_type"`
		Description    string   `json:"description"`
		MinExperience  *float64 `json:"min_experience"`
		MaxExperience  *float64 `json:"max_experience"`
		Location       string   `json:"location"`
		OtherLocations []string `json:"other_locations"`
		Remote         bool     `json:"remote"`
		WorkplaceType  string   `json:"workplace_type"`
		Department     string   `json:"department_name"`
		CreatedAt      string   `json:"created_at"`
		MinSalary      *float64 `json:"min_salary"`
		MaxSalary      *float64 `json:"max_salary"`
		SalaryType     string   `json:"salary_type"`
		Currency       string   `json:"currency"`
		SalaryVisible  bool     `json:"is_salary_visible"`
	}
	if err := json.Unmarshal(body, &j); err != nil {
		return model.RawJob{}, err
	}
	if strings.TrimSpace(j.Title) == "" || j.ID == 0 {
		return model.RawJob{}, fmt.Errorf("posting has no title")
	}
	name, uuid := pyjamahrName(u)
	locations := []string{}
	for _, l := range append([]string{j.Location}, j.OtherLocations...) {
		if l = strings.TrimSpace(l); l != "" && !containsString(locations, l) {
			locations = append(locations, l)
		}
	}
	desc := HTMLToText(j.Description)
	if j.MinExperience != nil && j.MaxExperience != nil {
		desc = fmt.Sprintf("Experience: %g-%g years of experience\n%s", *j.MinExperience, *j.MaxExperience, desc)
	}
	job := model.RawJob{
		URL:            pyjamahrPublicURL(name, uuid, j.ID),
		Title:          strings.TrimSpace(j.Title),
		Location:       strings.Join(locations, " / "),
		Remote:         j.Remote || strings.EqualFold(j.WorkplaceType, "REMOTE"),
		Department:     j.Department,
		EmploymentType: j.JobType,
		Description:    clip(strings.TrimSpace(desc)),
	}
	if t, err := time.Parse(time.RFC3339Nano, j.CreatedAt); err == nil {
		t = t.UTC()
		job.PostedAt = &t
	}
	if j.SalaryVisible && j.MaxSalary != nil && *j.MaxSalary > 0 {
		period := "year"
		if strings.EqualFold(j.SalaryType, "MONTHLY") {
			period = "month"
		}
		job.Pay = &model.Pay{Max: *j.MaxSalary, Currency: strings.ToUpper(firstNonEmpty(j.Currency, "INR")), Period: period}
		if j.MinSalary != nil {
			job.Pay.Min = *j.MinSalary
		}
	}
	return job, nil
}

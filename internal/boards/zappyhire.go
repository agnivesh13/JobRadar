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

// Zappyhire (https://{company}careers.zappyhire.com). Checked against live
// responses on 28 Nov 2026 (Federal Bank, 13 open jobs):
//
//	List: POST https://{portal}.portal.zappyhire.com/api/job_portal/dashboard/?sortOrder=descend
//	      body {} -> {"status":1,"results":{"open_jobs":[{id,title,description (HTML),
//	      experience_field,qualification,deployment_location,engagement_type,
//	      job_portal_published_datetime ("16.11.2026"),is_registration_closed,
//	      job_portal_free_text:[{label,value}],...}]}}
//
// Notes from the live check:
//   - It is the request the public careers page makes (its "apply" page lists
//     open jobs before any login); no key. GET answers 405, so it is a POST.
//   - The API host is set in each company's build of the careers app
//     (BASE_URL "https://fed.portal.zappyhire.com/"), so it cannot be derived
//     from the careers host; only hosts checked live are known.
//   - fed.portal.zappyhire.com has no robots.txt (404); the careers host
//     answers every path with the app page.
//   - One request carries every job with its description.
//   - A job's public page is https://{careers host}/job-description?id={id}.
//
// The company token is the careers host.

var zappyhireHosts = map[string]struct{ portal, name string }{
	"federalbankcareers.zappyhire.com": {portal: "fed", name: "Federal Bank"},
}

var zappyhireRe = regexp.MustCompile(`(?i)\b(federalbankcareers\.zappyhire\.com)(?:/|$|["'\s])`)

func zappyhireFeedURL(host string) (string, error) {
	h, ok := zappyhireHosts[host]
	if !ok {
		return "", fmt.Errorf("no zappyhire portal known for %q", host)
	}
	return "https://" + h.portal + ".portal.zappyhire.com/api/job_portal/dashboard/?sortOrder=descend", nil
}

// ZappyhireRequest returns the POST body of a Zappyhire list URL; ok is false
// for any other URL.
func ZappyhireRequest(feedURL string) (body []byte, ok bool) {
	u, err := url.Parse(feedURL)
	if err != nil || !strings.HasSuffix(strings.ToLower(u.Host), ".portal.zappyhire.com") || u.Path != "/api/job_portal/dashboard/" {
		return nil, false
	}
	return []byte("{}"), true
}

func parseZappyhire(body []byte, feedURL string) ([]model.RawJob, error) {
	u, err := url.Parse(feedURL)
	if err != nil {
		return nil, err
	}
	portal := strings.TrimSuffix(strings.ToLower(u.Host), ".portal.zappyhire.com")
	careers := ""
	for host, h := range zappyhireHosts {
		if h.portal == portal {
			careers = host
		}
	}
	if careers == "" {
		return nil, fmt.Errorf("no zappyhire careers host known for %q", u.Host)
	}
	var doc struct {
		Status  int    `json:"status"`
		Errors  string `json:"errors"`
		Results struct {
			OpenJobs []struct {
				ID          int64  `json:"id"`
				Title       string `json:"title"`
				Designation string `json:"designation"`
				Description string `json:"description"`
				Experience  string `json:"experience_field"`
				Education   string `json:"qualification"`
				Location    string `json:"deployment_location"`
				Engagement  string `json:"engagement_type"`
				Published   string `json:"job_portal_published_datetime"`
				Closed      bool   `json:"is_registration_closed"`
				FreeText    []struct {
					Label string `json:"label"`
					Value string `json:"value"`
				} `json:"job_portal_free_text"`
			} `json:"open_jobs"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	if doc.Status != 1 {
		return nil, fmt.Errorf("zappyhire answered status %d: %s", doc.Status, doc.Errors)
	}
	var jobs []model.RawJob
	for _, j := range doc.Results.OpenJobs {
		title := firstNonEmpty(strings.TrimSpace(j.Title), strings.TrimSpace(j.Designation))
		if j.ID == 0 || title == "" || j.Closed {
			continue
		}
		var desc []string
		if e := strings.TrimSpace(j.Experience); e != "" {
			desc = append(desc, "Experience: "+e)
		}
		if q := strings.TrimSpace(j.Education); q != "" {
			desc = append(desc, "Qualification: "+q)
		}
		for _, f := range j.FreeText {
			if l, v := strings.TrimSpace(f.Label), strings.TrimSpace(f.Value); l != "" && v != "" {
				desc = append(desc, l+": "+v)
			}
		}
		desc = append(desc, HTMLToText(j.Description))
		job := model.RawJob{
			URL:            "https://" + careers + "/job-description?id=" + strconv.FormatInt(j.ID, 10),
			Title:          title,
			Location:       zappyhireLocation(j.Location),
			EmploymentType: j.Engagement,
			Description:    clip(strings.TrimSpace(strings.Join(desc, "\n"))),
		}
		if t, err := time.Parse("02.01.2006", strings.TrimSpace(j.Published)); err == nil {
			job.PostedAt = &t
		}
		jobs = append(jobs, job)
	}
	return jobs, nil
}

// zappyhireLocation keeps a stated place. Indian banks often write "As per
// recruitment notification", which names none: then the country is all
// that is known.
func zappyhireLocation(s string) string {
	s = strings.TrimSpace(s)
	switch {
	case s == "" || strings.Contains(strings.ToLower(s), "as per"):
		return "India"
	case hasWord(strings.ToLower(s), "india"):
		return s
	}
	return s + ", India"
}

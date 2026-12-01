package crawl

import (
	"net/url"
	"testing"
	"time"

	"github.com/temoto/robotstxt"
)

// A URL whose robots.txt failed must be retried after the cached failure
// expires, or every retry hits the same cached failure.
func TestRobotsRetryAfterOutlastsCachedFailure(t *testing.T) {
	got := robotsRetryAfter(time.Now().Add(robotsErrorTTL))
	if got <= robotsErrorTTL-time.Second || got > robotsErrorTTL+10*time.Second {
		t.Errorf("retry after %v for a failure cached %v", got, robotsErrorTTL)
	}
	if got := robotsRetryAfter(time.Now().Add(-time.Minute)); got != 5*time.Second {
		t.Errorf("expired entry: retry after %v, want 5s", got)
	}
}

func TestCrawlDelay(t *testing.T) {
	rc := newRobotsCache(nil)
	put := func(host, body string) {
		data, err := robotstxt.FromString(body)
		if err != nil {
			t.Fatal(err)
		}
		rc.hosts["https://"+host] = robotsEntry{data: data, expires: time.Now().Add(time.Hour)}
	}
	// Equinix's file, trimmed: a delay for everyone, a block for one bot.
	put("careers.equinix.com", "User-agent: bedrockbot\nDisallow: /\n\nUser-agent: *\nDisallow: /api/\nCrawl-delay: 5\n")
	put("slow.example", "User-agent: *\nCrawl-delay: 3600\n")
	put("plain.example", "User-agent: *\nDisallow: /private\n")
	cases := map[string]time.Duration{
		"https://careers.equinix.com/jobs/x": 5 * time.Second,
		"https://slow.example/":              maxCrawlDelay,
		"https://plain.example/":             0,
		"https://unknown.example/":           0,
	}
	for raw, want := range cases {
		u, _ := url.Parse(raw)
		if got := rc.crawlDelay(u); got != want {
			t.Errorf("%s: crawl delay %v, want %v", raw, got, want)
		}
	}
}

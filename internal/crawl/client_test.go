package crawl

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestLimitKey(t *testing.T) {
	cases := map[string]string{
		"barclays.wd3.myworkdayjobs.com":    "wd3.myworkdayjobs.com",
		"DBS.WD3.myworkdayjobs.com.":        "wd3.myworkdayjobs.com",
		"capitalone.wd12.myworkdayjobs.com": "wd12.myworkdayjobs.com",
		"wd1.myworkdayjobs.com":             "wd1.myworkdayjobs.com",
		"careers.equinix.com":               "careers.equinix.com",
		"boards-api.greenhouse.io":          "boards-api.greenhouse.io",
	}
	for host, want := range cases {
		if got := LimitKey(host); got != want {
			t.Errorf("LimitKey(%q) = %q, want %q", host, got, want)
		}
	}
}

type slotBusy struct{ d time.Duration }

func (e slotBusy) Error() string          { return "busy" }
func (e slotBusy) BusyFor() time.Duration { return e.d }

func TestAsBusy(t *testing.T) {
	var b *BusyError
	if err := asBusy(slotBusy{7 * time.Second}, "careers.equinix.com"); !errors.As(err, &b) || b.For != 7*time.Second || b.Domain != "careers.equinix.com" {
		t.Errorf("limiter busy error not mapped: %v", err)
	}
	if err := asBusy(nil, "x"); err != nil {
		t.Errorf("nil mapped to %v", err)
	}
	other := errors.New("db down")
	if err := asBusy(other, "x"); err != other {
		t.Errorf("other errors pass through, got %v", err)
	}
}

func TestChallenged(t *testing.T) {
	res := &http.Response{Header: http.Header{}}
	if challenged(res) {
		t.Error("plain response flagged")
	}
	res.Header.Set("Cf-Mitigated", "challenge")
	if !challenged(res) {
		t.Error("Cloudflare challenge not recognised")
	}
}

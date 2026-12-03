package services

import "testing"

func TestFailOutcome(t *testing.T) {
	cases := map[string]string{
		"not fetched: wd3.myworkdayjobs.com rate limit busy for 9m19s":          "waiting",
		"workday: not fetched: wd3.myworkdayjobs.com rate limit busy for 9m19s": "waiting",
		"http 404":                          "error",
		"fetch failed: retryable: http 503": "error",
	}
	for failed, want := range cases {
		if got := failOutcome(failed); got != want {
			t.Errorf("failOutcome(%q) = %q, want %q", failed, got, want)
		}
	}
}

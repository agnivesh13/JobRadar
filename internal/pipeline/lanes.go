package pipeline

import (
	"fmt"
	"net/url"
	"time"

	"jobradar/internal/crawl"
	"jobradar/internal/store"
)

// LaneGate decides whether the scheduler may start a company's crawl, given
// the bot-challenge record of the company's rate-limit lane (one domain, or
// one Workday cluster such as wd1.myworkdayjobs.com).
//
//   - Lane resting after a challenge: hold the company until the rest ends.
//     Crawling it anyway only collects another challenge, and every
//     challenge lengthens the next rest.
//   - Rest over, but nothing has got through since: probation. One company
//     is let through to test the lane; the others wait ProbeWait. If the
//     probe is challenged the lane rests again (twice as long); if it gets
//     through, the record is cleared and everything runs, slowly at first
//     (store.SlowStartGap).
//
// The gate lives in the scheduler's leader for its lifetime, so it remembers
// which lanes it is probing across ticks.
type LaneGate struct {
	probes map[string]time.Time // lane -> when its probe was let through
}

// ProbeWait is how long the other companies of a lane on probation wait.
// A probe's first request normally goes out within seconds.
const ProbeWait = 10 * time.Minute

func NewLaneGate() *LaneGate { return &LaneGate{probes: map[string]time.Time{}} }

// Hold returns the zero time when a crawl starting at taskURL may begin now.
// Otherwise it returns when to look again and a note for the Companies screen.
func (g *LaneGate) Hold(rests map[string]store.LaneRest, taskURL string, now time.Time) (time.Time, string) {
	u, err := url.Parse(taskURL)
	if err != nil {
		return time.Time{}, ""
	}
	lane := crawl.LimitKey(u.Hostname())
	r, ok := rests[lane]
	if !ok {
		delete(g.probes, lane)
		return time.Time{}, ""
	}
	if r.RestUntil.After(now) {
		return r.RestUntil, fmt.Sprintf("waiting: %s answers this crawler with a bot check (%d in a row)", lane, r.Strikes)
	}
	if at, probing := g.probes[lane]; probing && now.Sub(at) < ProbeWait {
		return at.Add(ProbeWait), fmt.Sprintf("waiting: another company is testing whether %s lets the crawler in again", lane)
	}
	g.probes[lane] = now
	return time.Time{}, ""
}

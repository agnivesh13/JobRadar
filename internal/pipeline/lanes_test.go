package pipeline

import (
	"testing"
	"time"

	"jobradar/internal/store"
)

const (
	wd1A = "https://blackrock.wd1.myworkdayjobs.com/wday/cxs/blackrock/BlackRock_Professional/jobs"
	wd1B = "https://broadcom.wd1.myworkdayjobs.com/wday/cxs/broadcom/External_Career/jobs"
	wd12 = "https://other.wd12.myworkdayjobs.com/wday/cxs/other/Site/jobs"
)

func TestLaneGateHoldsResting(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	until := now.Add(2 * time.Hour)
	rests := map[string]store.LaneRest{"wd1.myworkdayjobs.com": {Strikes: 3, RestUntil: until}}
	g := NewLaneGate()
	if at, why := g.Hold(rests, wd1A, now); !at.Equal(until) || why == "" {
		t.Fatalf("resting lane: got %v %q, want hold until %v", at, why, until)
	}
	if at, _ := g.Hold(rests, wd12, now); !at.IsZero() {
		t.Fatalf("another cluster must not be held, got %v", at)
	}
}

func TestLaneGateProbesOneCompany(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	rests := map[string]store.LaneRest{"wd1.myworkdayjobs.com": {Strikes: 3}} // rest over, not recovered
	g := NewLaneGate()
	if at, _ := g.Hold(rests, wd1A, now); !at.IsZero() {
		t.Fatalf("the first company on probation is the probe, got hold until %v", at)
	}
	if at, _ := g.Hold(rests, wd1B, now.Add(time.Minute)); !at.Equal(now.Add(ProbeWait)) {
		t.Fatalf("the second company must wait for the probe, got %v", at)
	}
	// The probe never told us anything (lost): after ProbeWait another goes.
	if at, _ := g.Hold(rests, wd1B, now.Add(ProbeWait+time.Second)); !at.IsZero() {
		t.Fatalf("after ProbeWait a new probe may start, got %v", at)
	}
	// Recovered: the record is gone and every company runs.
	if at, _ := g.Hold(map[string]store.LaneRest{}, wd1A, now.Add(time.Hour)); !at.IsZero() {
		t.Fatalf("recovered lane: got hold until %v", at)
	}
}

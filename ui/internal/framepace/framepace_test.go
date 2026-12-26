package framepace

import (
	"testing"
	"time"
)

const refresh = time.Second / 60

var origin = time.Unix(1000, 0)

func vblank(k int) time.Time { return origin.Add(time.Duration(k) * refresh) }

func presented(p *Pacer, k int) {
	for p.sampled < warmSamples {
		f := p.Begin(origin)
		p.Committed(&f, origin)
	}
	p.Presented(Frame{}, vblank(k), refresh)
}

func waits(p *Pacer, now time.Time) (time.Time, bool) {
	if !p.Waits(now) {
		return time.Time{}, false
	}
	return p.Armed()
}

func frameAt(p *Pacer, now time.Time, cost time.Duration) Frame {
	f := p.Begin(now)
	p.Committed(&f, f.start.Add(cost))
	return f
}

func TestAPacerWithoutFeedbackNeverWaits(t *testing.T) {
	var p Pacer
	if at, wait := waits(&p, origin); wait {
		t.Fatalf("waits until %v with no presentation heard", at)
	}
	if f := p.Begin(origin); !f.target.IsZero() {
		t.Errorf("aims at %v with no presentation heard", f.target)
	}
	p.Presented(Frame{}, origin, 0)
	if at, wait := waits(&p, origin.Add(time.Millisecond)); wait {
		t.Errorf("waits until %v on an output of unknown refresh", at)
	}
}

func TestAFrameOwedAfterAVblankStartsBeforeTheNextByMarginAndCost(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	now := vblank(0).Add(time.Millisecond)
	at, wait := waits(&p, now)
	want := vblank(1).Add(-p.margin - p.cost())
	if !wait || !at.Equal(want) {
		t.Fatalf("Waits = %v, %v, want to wait until %v", at, wait, want)
	}
	if armed, ok := p.Armed(); !ok || !armed.Equal(want) {
		t.Errorf("Armed = %v, %v, want %v", armed, ok, want)
	}
	if p.Waits(want) {
		t.Fatal("still waits once its start came")
	}
	late := want.Add(2 * time.Millisecond)
	f := p.Begin(late)
	if !f.target.Equal(vblank(1)) || !f.start.Equal(want) {
		t.Errorf("a frame woken late aims at %v from %v, want the next vblank %v from its start %v", f.target, f.start, vblank(1), want)
	}
	if _, ok := p.Armed(); ok {
		t.Error("still armed once the frame began")
	}
	p.Committed(&f, late.Add(time.Millisecond))
	if got, want := p.cost(), 3*time.Millisecond+p.guard(); got != want {
		t.Errorf("cost %v, want the late wake counted in: %v", got, want)
	}
}

func TestAFrameOwedPastItsStartDrawsAtOnceForTheVblankItStillReaches(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	now := vblank(1).Add(-time.Millisecond)
	if p.Waits(now) {
		t.Fatal("waits though its start before the next vblank has passed")
	}
	if f := p.Begin(now); !f.target.Equal(vblank(2)) {
		t.Errorf("aims at %v, want the vblank after next %v", f.target, vblank(2))
	}
}

func TestAPresentationOlderThanThreeRefreshesStopsPacing(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	if p.Waits(vblank(3).Add(time.Millisecond)) {
		t.Error("waits on a vblank predicted from a stale presentation")
	}
	if !p.Waits(vblank(2).Add(time.Millisecond)) {
		t.Error("does not wait on a presentation two refreshes old")
	}
}

func TestATightMissRaisesTheMarginPastIt(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	at, _ := waits(&p, vblank(0))
	margin := p.margin
	f := frameAt(&p, at, 0)
	p.Presented(f, vblank(2), refresh)
	s := p.Stats()
	if s.Missed != 1 || s.Overran != 0 || s.Lagged != 0 {
		t.Fatalf("%+v, want one miss of the latch", s)
	}
	slack := vblank(1).Sub(f.committed)
	if p.margin <= margin || p.margin < slack+p.guard() || p.edge != slack {
		t.Errorf("margin %v edge %v after a miss with slack %v at margin %v, want above both", p.margin, p.edge, slack, margin)
	}
	if p.patience != 2*patienceStart {
		t.Errorf("patience %d, want it doubled to %d", p.patience, 2*patienceStart)
	}
}

func TestAnOverrunHoldsPacingOffAndALaggedFrameChangesNothing(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	at, _ := waits(&p, vblank(0))
	margin := p.margin
	f := frameAt(&p, at, p.cost()+time.Millisecond)
	p.Presented(f, vblank(2), refresh)
	if s := p.Stats(); s.Overran != 1 || s.Missed != 0 {
		t.Fatalf("%+v, want one overrun", s)
	}
	if p.margin != margin || p.edge != 0 || p.holdOff != patienceStart {
		t.Errorf("margin %v edge %v hold-off %d, want the margin kept at %v and %d frames drawn at once", p.margin, p.edge, p.holdOff, margin, patienceStart)
	}
	for i := range patienceStart {
		if p.Waits(vblank(2)) {
			t.Fatalf("frame %d of the hold-off waits", i)
		}
		f := p.Begin(vblank(2))
		p.Committed(&f, vblank(2))
	}
	if !p.Waits(vblank(2)) {
		t.Error("the hold-off never ended")
	}
	early := p.Begin(vblank(2))
	p.Committed(&early, vblank(2))
	p.Presented(early, early.target.Add(refresh), refresh)
	if s := p.Stats(); s.Lagged != 1 || p.margin != margin {
		t.Errorf("%+v margin %v, want a lag that leaves the margin at %v", s, p.margin, margin)
	}
}

// A hold-off lasts its patience in frames committed: wake-ups that drew
// nothing (no damage, a busy pool) begin frames and spend none of it.
func TestFramesNeverCommittedSpendNoHoldOff(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	at, _ := waits(&p, vblank(0))
	p.Presented(frameAt(&p, at, p.cost()+time.Millisecond), vblank(2), refresh)
	if p.holdOff != patienceStart {
		t.Fatalf("hold-off %d after an overrun, want %d", p.holdOff, patienceStart)
	}
	for range 3 * patienceStart {
		p.Waits(vblank(2))
		p.Begin(vblank(2))
	}
	if p.holdOff != patienceStart {
		t.Errorf("hold-off %d after frames begun and skipped, want %d", p.holdOff, patienceStart)
	}
	f := p.Begin(vblank(2))
	p.Committed(&f, vblank(2))
	if p.holdOff != patienceStart-1 {
		t.Errorf("hold-off %d after a committed frame, want %d", p.holdOff, patienceStart-1)
	}
}

func TestHitsShrinkTheMarginToTheEdgeThenWaitForThePatience(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	k := 0
	hit := func() {
		at, wait := waits(&p, vblank(k))
		if !wait {
			t.Fatalf("frame %d starts at once with margin %v", k, p.margin)
		}
		f := frameAt(&p, at, 0)
		k++
		p.Presented(f, vblank(k), refresh)
	}
	start := p.margin
	for range probeAfter {
		hit()
	}
	if p.margin != start-p.step() {
		t.Fatalf("margin %v after %d tight hits, want one step below %v", p.margin, probeAfter, start)
	}
	held := p.margin
	p.edge = held - p.guard()
	for range p.patience - 1 {
		hit()
	}
	if p.margin != held {
		t.Fatalf("margin %v, want it held a guard above the edge %v until the patience", p.margin, p.edge)
	}
	hit()
	if p.margin != held-p.step() || p.edge != 0 {
		t.Errorf("margin %v edge %v after the patience, want %v and the edge forgotten", p.margin, p.edge, held-p.step())
	}
}

func TestFramesShownBeforeTheirAimProbeTheMarginDown(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	p.margin = refresh
	k := 0
	for range probeAfter {
		f := p.Begin(vblank(k))
		p.Committed(&f, vblank(k))
		k++
		p.Presented(f, vblank(k), refresh)
	}
	if p.margin != refresh-p.step() {
		t.Errorf("margin %v, want a whole-refresh margin stepped down by frames shown early", p.margin)
	}
}

func TestANewRefreshStartsOver(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	p.margin, p.edge, p.patience = time.Millisecond, time.Millisecond, patienceCap
	p.Presented(Frame{}, vblank(1), refresh/2)
	if p.margin != refresh/4+refresh/64 || p.edge != 0 || p.patience != patienceStart {
		t.Errorf("margin %v edge %v patience %d at a doubled refresh rate, want the defaults", p.margin, p.edge, p.patience)
	}
}

func TestALeadReplacesTheLearnedMargin(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	const lead = 3 * time.Millisecond
	p.SetLead(lead)
	if got, want := p.effective(), lead+p.step(); got != want {
		t.Fatalf("margin %v with a %v lead, want %v", got, lead, want)
	}
	at, wait := waits(&p, vblank(0))
	if want := vblank(1).Add(-lead - p.step() - p.cost()); !wait || !at.Equal(want) {
		t.Fatalf("Waits = %v, %v, want to wait until %v", at, wait, want)
	}
	p.margin += refresh / 8
	p.edge = time.Millisecond
	p.SetLead(lead + time.Millisecond)
	if p.margin != p.step()+refresh/8 || p.edge != 0 {
		t.Errorf("margin %v edge %v after the lead moved, want the extra kept and the edge forgotten", p.margin, p.edge)
	}
	if s := p.Stats(); s.Lead != lead+time.Millisecond || s.Margin != s.Lead+p.margin {
		t.Errorf("stats %+v", s)
	}
}

func TestLosingTheLeadStartsTheLearningOver(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	p.SetLead(3 * time.Millisecond)
	p.SetLead(0)
	if got, want := p.effective(), refresh/2+p.step(); got != want {
		t.Errorf("margin %v without a lead, want the learning's start %v", got, want)
	}
}

func TestAMissPastTheLeadRaisesTheMarginAboveIt(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	const lead = 3 * time.Millisecond
	p.SetLead(lead)
	at, _ := waits(&p, vblank(0))
	f := frameAt(&p, at, 0)
	p.Presented(f, vblank(2), refresh)
	if s := p.Stats(); s.Missed != 1 || p.effective() != lead+2*p.step() || p.lead != lead {
		t.Errorf("%+v margin %v, want one miss raising the margin a step over the kept lead, to %v", s, p.effective(), lead+2*p.step())
	}
	for range 64 {
		p.Presented(f, vblank(2), refresh)
	}
	if p.effective() > lead+refresh/4 {
		t.Errorf("misses on a told lead raised the margin to %v, past a quarter of a refresh over the lead", p.effective())
	}
}

func TestTheLoopsLatenessCountsIntoTheCost(t *testing.T) {
	var p Pacer
	presented(&p, 0)
	cost := p.cost()
	p.Heard(vblank(0), vblank(0).Add(5*time.Millisecond))
	if got := p.cost(); got != cost+5*time.Millisecond {
		t.Fatalf("cost %v after the loop heard a presentation 5ms late, want %v", got, cost+5*time.Millisecond)
	}
	at, wait := waits(&p, vblank(0).Add(time.Millisecond))
	if !wait || !at.Equal(vblank(1).Add(-p.effective()-p.cost())) {
		t.Errorf("Waits = %v, %v, want the start moved earlier by the lateness", at, wait)
	}
}

func TestAPacerDrawsAtOnceUntilItHasSeenAFewFrames(t *testing.T) {
	var p Pacer
	p.Presented(Frame{}, vblank(0), refresh)
	if p.Waits(vblank(0).Add(time.Millisecond)) {
		t.Error("a pacer that timed no frame yet waits")
	}
}

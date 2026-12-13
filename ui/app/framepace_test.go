package app

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wlr"

	"github.com/stubbedev/lys/ui/internal/framepace"
	"github.com/stubbedev/lys/ui/internal/presentpace"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	simRefresh = time.Second / 60
	simCost    = time.Millisecond
	simEvery   = 4 * time.Millisecond
	simWarm    = 240
	simMoves   = simWarm + 960
)

// vblankSim is a compositor on a simulated clock: it latches the
// window's commit lead before each vblank, presents it at the vblank with
// its presentation feedback and frame callback, and feeds the window an
// input every simEvery whose frame paints for simCost.
type vblankSim struct {
	t       *testing.T
	r       *pacingRig
	lead    time.Duration
	hint    bool
	vblank  time.Time
	ms      uint32
	inputs  []time.Time
	painted int
	pending *simCommit
	commits int
	shown   int
	lat     []time.Duration
	idle    int
	load    *simLoad
}

// simLoad is a loaded host on the simulated clock: the loop wakes late
// and draws run long at instants a fixed seed picks, so a paced run and
// an unpaced one meet the same load at the same times.
type simLoad struct{ seed uint64 }

func (l *simLoad) roll(at time.Time, salt uint64) uint64 {
	x := uint64(at.UnixNano()/int64(time.Millisecond)) ^ l.seed ^ salt*0x9e3779b97f4a7c15
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	return x
}

func (l *simLoad) late(at time.Time) time.Duration {
	if r := l.roll(at, 1); r%4 == 0 {
		return time.Duration(r>>8%6000) * time.Microsecond
	}
	return 0
}

func (l *simLoad) cost(at time.Time) time.Duration {
	if r := l.roll(at, 2); r%8 == 0 {
		return 4*time.Millisecond + time.Duration(r>>8%6000)*time.Microsecond
	}
	return simCost
}

type simCommit struct {
	at      time.Time
	painted int
	wait    *presentpace.Commit
}

func newVblankSim(t *testing.T, feedback bool, lead time.Duration) *vblankSim {
	t.Helper()
	r := newPacingRig(t)
	r.h.surf.presentation = feedback
	s := &vblankSim{t: t, r: r, lead: lead, vblank: r.now.Add(simRefresh), painted: -1}
	r.area().OnDraw = func(*render.Canvas, render.Rect) {
		cost := simCost
		if s.load != nil {
			cost = s.load.cost(r.now)
		}
		r.now = r.now.Add(cost)
		s.painted = len(s.inputs) - 1
	}
	return s
}

func (s *vblankSim) run() {
	s.t.Helper()
	nextInput := s.r.now.Add(simEvery)
	for s.shown < simMoves {
		at, flip := s.vblank, true
		if len(s.inputs) < simMoves && nextInput.Before(at) {
			at, flip = nextInput, false
		}
		if s.r.armed.After(s.r.now) && s.r.armed.Before(at) {
			at, flip = s.r.armed, false
		}
		if at.After(s.r.now) {
			s.r.now = at
		}
		if s.load != nil {
			s.r.now = s.r.now.Add(s.load.late(s.r.now))
		}
		switch {
		case flip:
			s.flip()
		case at.Equal(nextInput):
			s.inputs = append(s.inputs, at)
			s.r.area().QueueDraw()
			s.r.h.wnd.dirty = true
			nextInput = nextInput.Add(simEvery)
		}
		if err := s.r.a.tick(s.r.a.step, s.r.now); err != nil {
			s.t.Fatalf("tick: %v", err)
		}
		s.noteCommit()
	}
}

func (s *vblankSim) noteCommit() {
	s.t.Helper()
	if s.r.h.surf.commits == s.commits {
		return
	}
	if s.pending != nil || s.r.h.surf.commits != s.commits+1 {
		s.t.Fatalf("%d commits with a frame still waiting for its vblank", s.r.h.surf.commits-s.commits)
	}
	s.commits = s.r.h.surf.commits
	c := &simCommit{at: s.r.now, painted: s.painted}
	if n := len(s.r.h.surf.feedback); s.r.h.surf.presentation && n > 0 {
		c.wait = s.r.h.surf.feedback[n-1]
	}
	s.pending = c
}

func (s *vblankSim) flip() {
	at := s.vblank
	s.vblank = s.vblank.Add(simRefresh)
	s.ms += uint32(simRefresh / time.Millisecond)
	c := s.pending
	if c == nil || c.at.After(at.Add(-s.lead)) {
		if len(s.inputs) > simWarm && s.shown < len(s.inputs) {
			s.idle++
		}
		return
	}
	s.pending = nil
	for _, b := range s.r.h.bufs {
		if b.Busy() {
			b.Release()
		}
	}
	if c.wait != nil {
		c.wait.Presented(at, simRefresh, true)
	}
	if s.hint {
		s.r.h.wnd.pacing.HandleLysCommitDeadlineV1Lead(wlr.LysCommitDeadlineV1LeadEvent{LeadNsec: uint32(s.lead)})
	}
	s.r.h.wnd.frame = wlsession.FrameDone{Ready: true, MS: s.ms}
	for ; s.shown <= c.painted; s.shown++ {
		if s.shown >= simWarm {
			s.lat = append(s.lat, at.Sub(s.inputs[s.shown]))
		}
	}
}

func (s *vblankSim) meanLatency() time.Duration {
	var sum time.Duration
	for _, l := range s.lat {
		sum += l
	}
	return sum / time.Duration(len(s.lat))
}

// A window fed input four times a refresh, against a compositor that
// latches 3 ms before each vblank, shows each input sooner when it paces
// its frames by presentation feedback than when it draws as each frame
// callback returns, and still shows a new frame at every vblank but the
// ones the pacer missed learning the latch.
func TestPacedFramesShowInputSoonerAndKeepEveryVblank(t *testing.T) {
	const lead = 3 * time.Millisecond
	callbacks := newVblankSim(t, false, lead)
	callbacks.run()
	paced := newVblankSim(t, true, lead)
	paced.run()
	stats := paced.r.h.wnd.pacing.Pacer.Stats()
	t.Logf("frame callbacks: mean input to present %v, %d vblanks without a frame", callbacks.meanLatency(), callbacks.idle)
	t.Logf("paced: mean input to present %v, %d vblanks without a frame, %+v", paced.meanLatency(), paced.idle, stats)
	if callbacks.idle != 0 {
		t.Errorf("drawing at each frame callback left %d vblanks without a frame, want none", callbacks.idle)
	}
	if paced.idle > stats.Missed+stats.Overran || stats.Missed > 2 || stats.Overran != 0 || stats.Lagged != 0 {
		t.Errorf("paced frames left %d vblanks without a frame, %+v; want at most the 2 misses that learn the latch", paced.idle, stats)
	}
	if gain := callbacks.meanLatency() - paced.meanLatency(); gain < simRefresh/2 {
		t.Errorf("pacing brought input to present from %v to %v, want at least half a refresh sooner", callbacks.meanLatency(), paced.meanLatency())
	}
	if stats.Margin < lead {
		t.Errorf("the margin settled at %v, inside the compositor's %v latch", stats.Margin, lead)
	}
}

// A compositor latching earlier than half a refresh makes the first paced
// frames miss: the pacer raises its margin past the latch and keeps every
// later vblank.
func TestPacedFramesLearnAnEarlyLatch(t *testing.T) {
	lead := simRefresh/2 + 3*time.Millisecond
	s := newVblankSim(t, true, lead)
	s.run()
	stats := s.r.h.wnd.pacing.Pacer.Stats()
	t.Logf("mean input to present %v, %d vblanks without a frame, %+v", s.meanLatency(), s.idle, stats)
	if stats.Missed == 0 || stats.Missed > 3 {
		t.Errorf("%+v, want the first frames to miss the early latch, at most 3 of them", stats)
	}
	if stats.Margin < lead || stats.Margin >= simRefresh {
		t.Errorf("the margin settled at %v, want it past the compositor's %v latch and inside a refresh", stats.Margin, lead)
	}
}

// Without presentation feedback a window draws as its frame callback
// returns, as it always did: no frame waits.
func TestFramesWithoutFeedbackNeverWait(t *testing.T) {
	s := newVblankSim(t, false, 3*time.Millisecond)
	s.run()
	if stats := s.r.h.wnd.pacing.Pacer.Stats(); stats.Paced != 0 {
		t.Errorf("%+v, want no frame paced without feedback", stats)
	}
	if want := simRefresh; s.meanLatency() < want {
		t.Errorf("mean input to present %v, want the frame callback's at least %v", s.meanLatency(), want)
	}
}

// warmPacer times the few frames a pacer needs before it holds one.
func warmPacer(p *framepace.Pacer, now time.Time) {
	for range 8 {
		f := p.Begin(now)
		p.Committed(&f, now)
	}
}

// A window owed a frame right after its last one was presented holds it
// until the pacer's start before the next vblank, the loop armed for that
// start, and commits it then.
func TestAPacedFrameWaitsForItsStartAndTheLoopWakesForIt(t *testing.T) {
	r := newPacingRig(t)
	r.h.surf.presentation = true
	r.pass(time.Second)
	commits := len(r.h.surf.feedback)
	if commits != 1 {
		t.Fatalf("%d frames with feedback on the first pass, want 1", commits)
	}
	warmPacer(&r.h.wnd.pacing.Pacer, r.now)
	r.h.surf.feedback[0].Presented(r.now, simRefresh, true)
	r.callback(time.Millisecond, 1000)
	r.area().QueueDraw()
	r.h.wnd.dirty = true
	r.pass(time.Millisecond)
	if got := r.h.surf.commits; got != commits {
		t.Fatalf("%d commits right after the vblank, want the frame held", got)
	}
	start, ok := r.h.wnd.pacing.Pacer.Armed()
	if !ok || !r.armed.Equal(start) || !start.After(r.now) {
		t.Fatalf("pacer armed %v (%v), loop armed %v at %v, want the loop woken at the pacer's start ahead", start, ok, r.armed, r.now)
	}
	r.pass(start.Sub(r.now))
	if got := r.h.surf.commits; got != commits+1 {
		t.Errorf("%d commits at the pacer's start, want the held frame", got-commits)
	}
}

// A compositor that tells its commit deadline spares the pacer every miss
// it would take to learn it, early latch or late, and shows input no later
// than a pacer that learned the latch.
func TestPacedFramesOnACommitDeadlineMissNoVblank(t *testing.T) {
	for _, lead := range []time.Duration{3 * time.Millisecond, simRefresh/2 + 3*time.Millisecond} {
		learned := newVblankSim(t, true, lead)
		learned.run()
		told := newVblankSim(t, true, lead)
		told.hint = true
		told.run()
		stats := told.r.h.wnd.pacing.Pacer.Stats()
		t.Logf("latch %v ahead: learned %v, told %v, %d vblanks without a frame, %+v", lead, learned.meanLatency(), told.meanLatency(), told.idle, stats)
		if told.idle != 0 || stats.Missed+stats.Overran+stats.Lagged != 0 {
			t.Errorf("latch %v ahead, told: %d vblanks without a frame, %+v, want none missed", lead, told.idle, stats)
		}
		if stats.Lead != lead || stats.Margin <= lead {
			t.Errorf("latch %v ahead, told: %+v, want the margin resting just past the lead", lead, stats)
		}
		if told.meanLatency() > learned.meanLatency() {
			t.Errorf("latch %v ahead: told the deadline, input shows after %v, later than the learned %v", lead, told.meanLatency(), learned.meanLatency())
		}
	}
}

// A GPUArea whose frame callback came right after a presentation is
// handed its frame at the pacer's start before the next vblank, the loop
// armed for it; without presentation feedback it is handed at once.
func TestAGPUAreaFrameWaitsForItsStart(t *testing.T) {
	r := newPacingRig(t)
	frames := 0
	area := widget.NewGPUArea()
	area.OnFrame = func(widget.GPUFrame) { frames++ }
	s := &gpuSurface{hw: r.h.wnd, area: area, bounds: render.Rect{W: 32, H: 32}, pacing: presentpace.NewSurface(r.h.wnd.anim.Now)}
	r.h.wnd.gpu = append(r.h.wnd.gpu, s)
	s.offer(r.now)
	if frames != 1 {
		t.Fatalf("%d frames handed without feedback, want the one at once", frames)
	}
	warmPacer(&s.pacing.Pacer, r.now)
	s.pacing.Commit(nil).Presented(r.now, simRefresh, true)
	r.pass(time.Millisecond)
	s.offer(r.now)
	start, held := paceDeadline(r.h.wnd)
	if frames != 1 || !held || !start.After(r.now) {
		t.Fatalf("%d frames, held %v until %v at %v; want the frame held for the pacer", frames, held, start, r.now)
	}
	r.pass(0)
	if !r.armed.Equal(start) {
		t.Errorf("loop armed for %v, want the area's start %v", r.armed, start)
	}
	r.pass(start.Sub(r.now))
	if frames != 2 || s.held {
		t.Errorf("%d frames, held %v at the start, want the frame handed", frames, s.held)
	}
}

// On a heavily loaded host, where the loop often wakes milliseconds late
// and draws often run four to ten times their usual cost, a paced window
// shows input no later and misses no more vblanks than one that draws as
// each frame callback returns, on the same load at the same instants,
// with the compositor's lead told or learned.
func TestPacingOnALoadedHostIsNeverWorseThanDrawingAtOnce(t *testing.T) {
	const lead = 3 * time.Millisecond
	for _, seed := range []uint64{1, 2, 3, 4} {
		for _, hint := range []bool{false, true} {
			load := &simLoad{seed: seed}
			unpaced := newVblankSim(t, false, lead)
			unpaced.load = load
			unpaced.run()
			paced := newVblankSim(t, true, lead)
			paced.hint, paced.load = hint, load
			paced.run()
			stats := paced.r.h.wnd.pacing.Pacer.Stats()
			t.Logf("seed %d, lead told %v: at once %v, %d vblanks without a frame; paced %v, %d, %+v", seed, hint, unpaced.meanLatency(), unpaced.idle, paced.meanLatency(), paced.idle, stats)
			if paced.meanLatency() > unpaced.meanLatency() || paced.idle > unpaced.idle {
				t.Errorf("seed %d, lead told %v: paced %v with %d vblanks without a frame, worse than at once %v with %d", seed, hint, paced.meanLatency(), paced.idle, unpaced.meanLatency(), unpaced.idle)
			}
		}
	}
}

// A window, and a GPUArea of it, that owe no frame ask the compositor
// for nothing and arm no wake-up for the pacer, however many presentations
// and passes go by.
func TestAnIdleWindowRequestsNoFeedbackAndArmsNoPacer(t *testing.T) {
	r := newPacingRig(t)
	r.h.surf.presentation = true
	area := widget.NewGPUArea()
	s := &gpuSurface{hw: r.h.wnd, area: area, bounds: render.Rect{W: 32, H: 32}, pacing: presentpace.NewSurface(r.h.wnd.anim.Now)}
	r.h.wnd.gpu = append(r.h.wnd.gpu, s)
	r.pass(time.Second)
	warmPacer(&r.h.wnd.pacing.Pacer, r.now)
	r.h.surf.feedback[0].Presented(r.now, simRefresh, true)
	r.callback(time.Millisecond, 1000)
	feedback, commits, arms := len(r.h.surf.feedback), r.h.surf.commits, r.arms
	for range 32 {
		r.pass(simRefresh / 4)
	}
	if got := len(r.h.surf.feedback) - feedback; got != 0 {
		t.Errorf("an idle window asked for %d presentation feedbacks", got)
	}
	if got := r.h.surf.commits - commits; got != 0 {
		t.Errorf("an idle window committed %d times", got)
	}
	if got := r.arms - arms; got != 0 {
		t.Errorf("an idle window armed %d wake-ups", got)
	}
	if at, held := paceDeadline(r.h.wnd); held {
		t.Errorf("an idle window holds a frame until %v", at)
	}
}

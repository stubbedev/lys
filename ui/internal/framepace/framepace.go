// Package framepace places a window's frames against its output's
// refresh. It learns the vblank cadence from presentation feedback, the
// frame's cost from the window's own draws, and how long before a vblank
// the compositor latches from the frames that missed one, and starts each
// frame as late before the next vblank as those allow: input that arrives
// in the meantime is in the frame instead of waiting a refresh for the
// next one. Without fresh feedback a frame starts at once. A compositor
// that tells when it latches (SetLead) spares the learning: the margin
// is then that lead and what misses add to it.
package framepace

import "time"

const (
	costSamples    = 64
	warmSamples    = 8
	staleRefreshes = 3
	probeAfter     = 8
	patienceStart  = 16
	patienceCap    = 1024
)

// Pacer is one surface's frame placement. Its zero value starts every
// frame at once until a presentation arrives.
type Pacer struct {
	refresh  time.Duration
	vblank   time.Time
	lead     time.Duration
	margin   time.Duration
	edge     time.Duration
	hits     int
	patience int
	costs    [costSamples]time.Duration
	nextCost int
	sampled  int
	holdOff  int
	lates    [costSamples]time.Duration
	nextLate int
	armed    time.Time
	aim      time.Time
	stats    Stats
}

// Stats counts the frames a Pacer aimed at a vblank. A frame presented
// after the vblank it aimed at counts in one of Missed, Overran and
// Lagged.
type Stats struct {
	// Paced is the frames presented that aimed at a vblank.
	Paced int
	// Missed is those committed close to their deadline: the compositor
	// latched earlier than the margin allowed.
	Missed int
	// Overran is those committed after their deadline: their cost was
	// underestimated.
	Overran int
	// Lagged is those committed with time to spare: the compositor
	// itself was late.
	Lagged int
	// Margin is how long before the vblank frames are committed now.
	Margin time.Duration
	// Lead is the compositor's commit deadline the margin rests on, zero
	// while the pacer learns it.
	Lead time.Duration
}

// Frame is one frame's plan, from Begin to its presentation.
type Frame struct {
	target    time.Time
	margin    time.Duration
	start     time.Time
	committed time.Time
	// held is a frame begun while a wake was armed: it does not spend
	// the hold-off's patience.
	held bool
}

// Wake reports when a frame owed at now should start: the deadline and
// true to wait for it, false to start now. A frame waits only while the
// next vblank is predictable from a recent presentation and its start
// before that vblank is still ahead.
func (p *Pacer) Wake(now time.Time) (time.Time, bool) {
	if !p.live(now) || p.sampled < warmSamples || p.holdOff > 0 {
		p.armed = time.Time{}
		return time.Time{}, false
	}
	aim := p.vblankAfter(now)
	start := aim.Add(-p.effective() - p.cost())
	if start.After(now) {
		p.armed, p.aim = start, aim
		return start, true
	}
	if !p.armed.Equal(start) {
		p.armed = time.Time{}
	}
	return time.Time{}, false
}

// Armed is the start Wake asked the frame to wait for, until the frame
// begins.
func (p *Pacer) Armed() (time.Time, bool) { return p.armed, !p.armed.IsZero() }

// Begin plans the frame starting at now. A frame that waited for Wake's
// start aims at the vblank Wake chose and counts its cost from that
// start, so a late wake-up is part of the cost the next frames budget
// for; any other frame aims at the first vblank its cost and the margin
// still reach. A frame begun and never committed (nothing to paint, a
// busy pool) spends nothing.
func (p *Pacer) Begin(now time.Time) Frame {
	f := Frame{start: now, margin: p.effective(), held: !p.armed.IsZero()}
	switch {
	case !p.armed.IsZero() && !p.armed.After(now):
		f.start, f.target = p.armed, p.aim
	case p.live(now):
		f.target = p.vblankFrom(now.Add(p.cost() + f.margin))
	}
	p.armed = time.Time{}
	return f
}

// Committed records that f went to the compositor at at: its cost. The
// next frames budget for the dearest of the last costSamples, the
// latest the loop handled a presentation (Heard) and a sixteenth of a
// refresh. Until warmSamples frames were timed, every frame starts at
// once. A frame that started at once spends one of a hold-off's frames.
func (p *Pacer) Committed(f *Frame, at time.Time) {
	f.committed = at
	if !f.held && p.holdOff > 0 {
		p.holdOff--
	}
	p.costs[p.nextCost] = max(at.Sub(f.start), 0)
	p.nextCost = (p.nextCost + 1) % costSamples
	p.sampled = min(p.sampled+1, warmSamples)
}

// Presented takes f's presentation feedback: shown at at on an output
// refreshing every refresh, zero when the compositor does not know.
//
// A frame shown after the vblank it aimed at, though committed close to
// its deadline, says the compositor latches earlier than the margin
// allowed. With a lead told, that raises the margin a thirty-second of a
// refresh, to a quarter of a refresh above the lead at most; while the
// pacer learns, that slack becomes the edge and the margin rises three
// sixteenths of a refresh past it. One that overran its deadline started
// too late for its cost, as a loaded loop's wake-up does, and holds
// pacing off: the next patience frames start at once. Either doubles the
// patience. One committed with time to spare says the compositor itself
// was late, and changes nothing. The margin never reaches past a
// refresh, where a paced frame would start no later than an unpaced one.
//
// Frames shown in time though committed close to their deadline, and
// frames shown a vblank before the one they aimed at, shrink the margin
// a thirty-second of a refresh every probeAfter of them, down to a
// sixteenth of a refresh above the edge; the step below that waits for
// the patience, and forgets the edge.
func (p *Pacer) Presented(f Frame, at time.Time, refresh time.Duration) {
	if refresh != p.refresh {
		p.retune(refresh)
	}
	if at.After(p.vblank) {
		p.vblank = at
	}
	if f.target.IsZero() || refresh <= 0 {
		return
	}
	p.stats.Paced++
	switch off := at.Sub(f.target); {
	case off < -refresh/2:
		p.hit()
		return
	case off <= refresh/2:
		if p.tight(f) {
			p.hit()
		}
		return
	}
	switch slack := f.target.Sub(f.committed); {
	case slack < f.margin:
		p.stats.Overran++
		p.holdOff = p.patience
	case p.tight(f) && p.lead > 0:
		p.stats.Missed++
		p.margin = min(p.margin+p.step(), refresh/4)
	case p.tight(f):
		p.stats.Missed++
		p.edge = slack
		p.margin = max(p.margin, slack+p.guard()+refresh/8)
	default:
		p.stats.Lagged++
		return
	}
	p.margin = min(p.margin, max(refresh-p.lead-p.step(), p.step()))
	p.hits = 0
	p.patience = min(2*p.patience, patienceCap)
}

// Stats reports the frames presented so far.
func (p *Pacer) Stats() Stats {
	s := p.stats
	s.Margin, s.Lead = p.effective(), p.lead
	return s
}

func (p *Pacer) hit() {
	p.hits++
	next := p.margin - p.step()
	need := probeAfter
	below := p.edge > 0 && p.lead+next < p.edge+p.guard()
	if below {
		need = p.patience
	}
	if p.hits < need || next < p.step() {
		return
	}
	p.hits = 0
	p.margin = next
	if below {
		p.edge = 0
	}
}

func (p *Pacer) tight(f Frame) bool {
	return f.target.Sub(f.committed) <= f.margin+p.refresh/4
}

// SetLead takes the compositor's word for how long before each vblank a
// commit must arrive to make it; zero says it cannot tell. The first
// lead replaces the learned margin with a thirty-second of a refresh
// above it for the commit's way there, which misses still raise; a new
// lead keeps that and forgets the edge; losing the lead starts the
// learning over.
func (p *Pacer) SetLead(lead time.Duration) {
	lead = max(lead, 0)
	if lead == p.lead {
		return
	}
	was := p.lead
	p.lead, p.edge = lead, 0
	if was == 0 || lead == 0 {
		p.restart()
	}
}

func (p *Pacer) effective() time.Duration { return p.lead + p.margin }

func (p *Pacer) retune(refresh time.Duration) {
	p.refresh = refresh
	p.restart()
}

func (p *Pacer) restart() {
	p.hits, p.edge, p.patience = 0, 0, patienceStart
	p.margin = p.step()
	if p.lead == 0 {
		p.margin += p.refresh / 2
	}
}

func (p *Pacer) step() time.Duration { return p.refresh / 32 }

func (p *Pacer) guard() time.Duration { return p.refresh / 16 }

func (p *Pacer) live(now time.Time) bool {
	return p.refresh > 0 && !p.vblank.IsZero() && now.Sub(p.vblank) <= staleRefreshes*p.refresh
}

func (p *Pacer) cost() time.Duration {
	var c, late time.Duration
	for _, s := range p.costs {
		c = max(c, s)
	}
	for _, s := range p.lates {
		late = max(late, s)
	}
	return c + late + p.guard()
}

// Heard records that the loop handled a presentation at at only at now:
// how late the loop runs, which the next frames budget for on top of
// their cost, the dearest of the last costSamples.
func (p *Pacer) Heard(at, now time.Time) {
	p.lates[p.nextLate] = max(now.Sub(at), 0)
	p.nextLate = (p.nextLate + 1) % costSamples
}

func (p *Pacer) vblankAfter(t time.Time) time.Time {
	d := t.Sub(p.vblank)
	if d < 0 {
		return p.vblank
	}
	return p.vblank.Add((d/p.refresh + 1) * p.refresh)
}

func (p *Pacer) vblankFrom(t time.Time) time.Time {
	d := max(t.Sub(p.vblank), 1)
	return p.vblank.Add((d + p.refresh - 1) / p.refresh * p.refresh)
}

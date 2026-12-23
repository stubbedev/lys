package energy

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

// Window sums the intervals of the last span. The sums are integers, so
// that an interval that leaves takes back exactly what it brought, and
// intervals leave in the order they came, so that what a total keeps of
// its newest interval goes only with the total.
type Window struct {
	span      time.Duration
	intervals []Interval
	totals    totals
}

func NewWindow(span time.Duration) *Window {
	return &Window{span: span, totals: newTotals()}
}

func (w *Window) Add(iv Interval) {
	w.intervals = append(w.intervals, iv)
	w.totals.add(iv)
}

func (w *Window) Trim(now time.Time) {
	from := now.Add(-w.span)
	left := 0
	for left < len(w.intervals) && !w.intervals[left].End.After(from) {
		w.totals.remove(w.intervals[left])
		left++
	}
	w.intervals = slices.Delete(w.intervals, 0, left)
}

func (w *Window) Empty() bool { return len(w.intervals) == 0 }

func (w *Window) Report() Report { return w.totals.report() }

func Attribute(intervals []Interval) Report {
	t := newTotals()
	for _, iv := range intervals {
		t.add(iv)
	}
	return t.report()
}

type totals struct {
	covered time.Duration
	energy  Microjoules
	sources map[Source]int
	apps    map[string]*appTotal
	panels  panelTotals
}

func newTotals() totals {
	return totals{sources: map[Source]int{}, apps: map[string]*appTotal{}, panels: panelTotals{}}
}

func (t *totals) add(iv Interval) {
	t.covered += iv.Span
	t.energy += iv.Energy
	t.sources[iv.Source]++
	t.panels.add(iv.Panels)
	for _, a := range iv.Apps {
		app, ok := t.apps[a.Cgroup]
		if !ok {
			app = &appTotal{processes: map[ProcessID]*processTotal{}}
			t.apps[a.Cgroup] = app
		}
		app.add(a)
	}
}

func (t *totals) remove(iv Interval) {
	t.covered -= iv.Span
	t.energy -= iv.Energy
	t.sources[iv.Source]--
	if t.sources[iv.Source] == 0 {
		delete(t.sources, iv.Source)
	}
	t.panels.remove(iv.Panels)
	for _, a := range iv.Apps {
		app := t.apps[a.Cgroup]
		app.remove(a)
		if app.intervals == 0 {
			delete(t.apps, a.Cgroup)
		}
	}
}

func (t *totals) source() Source {
	if len(t.sources) == 1 {
		for only := range t.sources {
			return only
		}
	}
	return SourceNone
}

func (t *totals) report() Report {
	r := Report{Covered: t.covered, Source: t.source(), Panels: t.panels.report()}
	seconds := r.Covered.Seconds()
	if r.Source != SourceNone {
		r.Watts = t.energy.joules() / seconds
	}
	for _, unit := range slices.Sorted(maps.Keys(t.apps)) {
		total := t.apps[unit]
		busy := total.usage.busy()
		if busy == 0 {
			continue
		}
		app := App{
			Cgroup:  unit,
			PIDs:    total.pids(),
			CPU:     total.usage.CPU.Seconds() / seconds,
			Wakeups: float64(total.usage.Switches) / seconds,
			GPU:     total.usage.GPU.Seconds() / seconds,
			Impact:  busy.Seconds() / seconds,
			Threads: threadRates(total.processes, seconds),
		}
		if busiest, ok := total.busiest(); ok {
			app.Command = total.processes[busiest].command
			app.Job = total.job(busiest)
		}
		if r.Source != SourceNone {
			app.Watts = total.energy.joules() / seconds
		}
		r.Apps = append(r.Apps, app)
	}
	slices.SortStableFunc(r.Apps, func(a, b App) int { return cmp.Compare(b.Impact, a.Impact) })
	return r
}

type appTotal struct {
	intervals int
	usage     Usage
	energy    Microjoules
	latest    []ProcessInterval
	processes map[ProcessID]*processTotal
}

func (t *appTotal) add(a AppInterval) {
	t.intervals++
	t.usage = t.usage.plus(a.Usage)
	t.energy += a.Energy
	t.latest = a.Processes
	for _, pi := range a.Processes {
		p, ok := t.processes[pi.ID]
		if !ok {
			p = &processTotal{}
			t.processes[pi.ID] = p
		}
		p.add(pi)
	}
}

func (t *appTotal) remove(a AppInterval) {
	t.intervals--
	t.usage = t.usage.minus(a.Usage)
	t.energy -= a.Energy
	for _, pi := range a.Processes {
		p := t.processes[pi.ID]
		p.remove(pi)
		if p.intervals == 0 {
			delete(t.processes, pi.ID)
		}
	}
}

func (t *appTotal) busiest() (ProcessID, bool) {
	if len(t.processes) == 0 {
		return ProcessID{}, false
	}
	return slices.MinFunc(slices.Collect(maps.Keys(t.processes)), func(a, b ProcessID) int {
		return cmp.Or(
			cmp.Compare(t.processes[b].usage.busy(), t.processes[a].usage.busy()),
			cmp.Compare(a.PID, b.PID),
			cmp.Compare(a.Start, b.Start),
		)
	}), true
}

func (t *appTotal) pids() []uint32 {
	out := make([]uint32, len(t.latest))
	for i, p := range t.latest {
		out[i] = p.ID.PID
	}
	return out
}

func (t *appTotal) job(busiest ProcessID) *ProcessID {
	if len(t.latest) == 0 {
		return nil
	}
	byPID := make(map[uint32]ProcessInfo, len(t.latest))
	for _, p := range t.latest {
		byPID[p.ID.PID] = p.ProcessInfo
	}
	leader := slices.MinFunc(t.latest, func(a, b ProcessInterval) int {
		return cmp.Or(cmp.Compare(a.ID.Start, b.ID.Start), cmp.Compare(a.ID.PID, b.ID.PID))
	}).ProcessInfo
	cur, ok := byPID[busiest.PID]
	if !ok || cur.ID != busiest || cur.Exe == "" {
		return nil
	}
	for range len(t.latest) {
		parent, ok := byPID[cur.Parent]
		if cur.ID == leader.ID || !ok || parent.Exe != cur.Exe {
			break
		}
		cur = parent
	}
	if cur.ID == leader.ID {
		return nil
	}
	return &cur.ID
}

type processTotal struct {
	intervals int
	command   string
	usage     Usage
	threads   map[uint32]Thread
}

func (t *processTotal) add(pi ProcessInterval) {
	t.intervals++
	t.command = pi.Command
	t.usage = t.usage.plus(pi.Usage)
	if t.threads == nil && len(pi.Threads) > 0 {
		t.threads = make(map[uint32]Thread, len(pi.Threads))
	}
	for _, th := range pi.Threads {
		th.Switches += t.threads[th.TID].Switches
		t.threads[th.TID] = th
	}
}

func (t *processTotal) remove(pi ProcessInterval) {
	t.intervals--
	t.usage = t.usage.minus(pi.Usage)
	for _, th := range pi.Threads {
		left := t.threads[th.TID]
		left.Switches -= th.Switches
		if left.Switches == 0 {
			delete(t.threads, th.TID)
			continue
		}
		t.threads[th.TID] = left
	}
}

func threadRates(processes map[ProcessID]*processTotal, seconds float64) []ThreadRate {
	out := []ThreadRate{}
	for id, p := range processes {
		for _, t := range p.threads {
			out = append(out, ThreadRate{PID: id.PID, TID: t.TID, Process: p.command, Name: t.Name, Wakeups: float64(t.Switches) / seconds})
		}
	}
	slices.SortFunc(out, func(a, b ThreadRate) int {
		return cmp.Or(cmp.Compare(b.Wakeups, a.Wakeups), cmp.Compare(a.TID, b.TID), cmp.Compare(a.PID, b.PID), cmp.Compare(a.Process, b.Process), cmp.Compare(a.Name, b.Name))
	})
	return out
}

package energy_test

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"
	"weak"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/power/energy"
)

const step = 2 * time.Second

type machine struct {
	rng    *rand.Rand
	now    time.Duration
	pid    uint32
	cpu    time.Duration
	groups []energy.Group
	rapl   energy.Microjoules
}

func (m *machine) program() energy.Process {
	m.pid += 10
	return energy.Process{
		ID: energy.ProcessID{PID: m.pid, Start: uint64(m.pid)}, Parent: m.pid - 10, Command: fmt.Sprint("p", m.pid), Exe: "/bin/p",
		Threads: []energy.Thread{thread(m.pid, 0), thread(m.pid+1, 0)},
	}
}

func (m *machine) next() energy.Sample {
	m.now += step
	if m.rng.IntN(3) == 0 {
		m.groups = append(m.groups, processes(fmt.Sprintf("app.slice/%d.scope", m.pid), 0, m.program()))
	}
	if len(m.groups) > 3 {
		m.groups = m.groups[1:]
	}
	groups := make([]energy.Group, len(m.groups))
	for i, g := range m.groups {
		procs := slices.Clone(g.Processes)
		if m.rng.IntN(4) == 0 {
			procs = append(procs, m.program())
		}
		if len(procs) > 3 {
			procs = procs[1:]
		}
		for j := range procs {
			procs[j].Threads = slices.Clone(procs[j].Threads)
			if m.rng.IntN(2) == 0 {
				continue
			}
			ran := time.Duration(m.rng.Int64N(int64(step)))
			procs[j].CPU += ran
			procs[j].Threads[m.rng.IntN(2)].Switches += m.rng.Uint64N(1000)
			procs[j].Command = fmt.Sprint("p", procs[j].ID.PID, "-", m.rng.IntN(2))
			g.CPU += ran
			m.cpu += ran + time.Duration(m.rng.Int64N(1000))
		}
		g.Processes = procs
		groups[i] = g
	}
	m.groups = groups
	s := energy.Sample{At: origin.Add(m.now), TotalCPU: m.cpu, Groups: groups}
	watts := m.rng.Uint64N(40e6)
	if m.rng.IntN(20) > 0 {
		s.Battery = &watts
	}
	if m.rng.IntN(4) == 0 {
		m.rapl += energy.Microjoules(m.rng.Uint64N(1e8))
		s.Energy = []energy.Counter{{Reading: m.rapl, Range: 1e15}}
	}
	for _, device := range []string{"0", "1"} {
		if m.rng.IntN(3) == 0 {
			s.Panels = append(s.Panels, energy.PanelState{Device: device, Mode: energy.SelfRefreshOff + energy.SelfRefresh(m.rng.IntN(3)), Refreshing: m.rng.IntN(2) == 0})
		}
	}
	return s
}

func TestAWindowReportsWhatAFreshWalkOfItsIntervalsDoes(t *testing.T) {
	m := &machine{rng: rand.New(rand.NewPCG(1071, 1))}
	const span = 40 * step
	w := energy.NewWindow(span)
	var held []energy.Interval
	sources := map[energy.Source]int{}
	prev := m.next()
	for i := range 3000 {
		cur := m.next()
		iv := measure(t, prev, cur)
		prev = cur
		w.Add(iv)
		held = append(held, iv)
		if m.rng.IntN(3) > 0 {
			continue
		}
		now := cur.At.Add(time.Duration(m.rng.Int64N(int64(span))))
		w.Trim(now)
		for len(held) > 0 && !held[0].End.After(now.Add(-span)) {
			held = held[1:]
		}
		got, want := w.Report(), energy.Attribute(held)
		sources[got.Source]++
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("after %d intervals the window reports\n%+v\nand a fresh walk of the %d it holds\n%+v", i+1, got, len(held), want)
		}
	}
	for _, s := range []energy.Source{energy.SourceNone, energy.SourceBattery} {
		if sources[s] == 0 {
			t.Errorf("no report was from %s: the walk is too tame", s)
		}
	}
}

func TestAnAppWhoseBusyIntervalsLeftIsHidden(t *testing.T) {
	level := uint64(7_333_333)
	at := func(i int, cpu time.Duration, switches uint64) energy.Sample {
		s := sample(time.Duration(i)*step, group(firefox, cpu, thread(1, switches)), group(tmux, time.Duration(i)*time.Second/3))
		s.Battery = &level
		return s
	}
	w := energy.NewWindow(energy.Span)
	for i := range 100 {
		w.Add(measure(t, at(i, time.Duration(i)*time.Second/7, uint64(i)*3), at(i+1, time.Duration(i+1)*time.Second/7, uint64(i+1)*3)))
	}
	w.Add(measure(t, at(100, 0, 0), at(101, 0, 0)))
	if r := w.Report(); len(r.Apps) != 2 {
		t.Fatalf("apps = %+v, want both busy", r.Apps)
	}
	w.Trim(origin.Add(100*step + energy.Span))
	r := w.Report()
	if r.Covered != step || len(r.Apps) != 1 || r.Apps[0].Cgroup != tmux {
		t.Errorf("report = %+v, want %s of tmux alone", r, step)
	}
}

func TestAWindowThatLosesTheIntervalsOfAnotherSourceHasWattsAgain(t *testing.T) {
	level := uint64(5_000_000)
	a, b, c := sample(0, group(firefox, 0)), sample(step, group(firefox, step)), sample(2*step, group(firefox, 2*step))
	b.Battery, c.Battery = &level, &level
	w := energy.NewWindow(step)
	w.Add(measure(t, a, b))
	w.Add(measure(t, b, c))
	if r := w.Report(); r.Source != energy.SourceNone || r.Watts != 0 {
		t.Errorf("%v W from %s, want none from a mix", r.Watts, r.Source)
	}
	w.Trim(c.At)
	if r := w.Report(); r.Source != energy.SourceBattery || !near(r.Watts, 5) || !near(app(t, r, firefox).Watts, 5) {
		t.Errorf("report = %+v, want 5 W from the battery", r)
	}
}

func TestTrimKeepsTheLastSpanAndLeavesNothingElseReachable(t *testing.T) {
	w := energy.NewWindow(energy.Span)
	var panels []weak.Pointer[energy.PanelState]
	for _, end := range []time.Duration{time.Minute, 5 * time.Minute, 7 * time.Minute} {
		cur := withPanels(sample(end, group(firefox, time.Second)), energy.PanelState{Device: "0", Mode: energy.SelfRefreshOff})
		panels = append(panels, weak.Make(&cur.Panels[0]))
		w.Add(measure(t, sample(end-time.Second), cur))
	}
	reachable := func() []bool {
		runtime.GC()
		out := make([]bool, len(panels))
		for i, p := range panels {
			out[i] = p.Value() != nil
		}
		return out
	}
	for _, tc := range []struct {
		now     time.Duration
		covered time.Duration
		held    []bool
	}{
		{5 * time.Minute, 3 * time.Second, []bool{true, true, true}},
		{7 * time.Minute, 2 * time.Second, []bool{false, true, true}},
		{time.Hour, 0, []bool{false, false, false}},
	} {
		w.Trim(origin.Add(tc.now))
		if got := w.Report().Covered; got != tc.covered {
			t.Errorf("at %s the window covers %s, want %s", tc.now, got, tc.covered)
		}
		if got := reachable(); !reflect.DeepEqual(got, tc.held) {
			t.Errorf("at %s the intervals reachable are %v, want %v", tc.now, got, tc.held)
		}
		if w.Empty() != (tc.covered == 0) {
			t.Errorf("at %s empty = %v", tc.now, w.Empty())
		}
	}
	if r := w.Report(); r.Measured() || r.Source != energy.SourceNone || r.Apps != nil || r.Panels != nil {
		t.Errorf("an emptied window reports %+v, want nothing measured", r)
	}
	runtime.KeepAlive(w)
}

func TestAnIntervalHoldsOnlyTheThreadsThatRan(t *testing.T) {
	prev := sample(0, group(firefox, 0, thread(1, 5), thread(2, 5), thread(3, 5)))
	cur := sample(step, group(firefox, 0, thread(1, 5), thread(2, 6), thread(3, 5), thread(4, 0)))
	if got := measure(t, prev, cur).Apps[0].Processes[0].Threads; len(got) != 1 || got[0].TID != 2 || got[0].Switches != 1 {
		t.Errorf("threads = %+v, want thread 2 with one switch", got)
	}
}

func TestAReportCostsTheSameWhateverTheIntervals(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	allocs := func(intervals int) float64 {
		w := energy.NewWindow(energy.Span)
		at := func(i int) energy.Sample {
			var groups []energy.Group
			for g := range 10 {
				groups = append(groups, processes(fmt.Sprint("app.slice/", g), time.Duration(i)*time.Second,
					process(uint32(g*10+1), "a", time.Duration(i)*time.Second, thread(uint32(g*10+1), uint64(i))), process(uint32(g*10+2), "b", 0)))
			}
			return sample(time.Duration(i)*step, groups...)
		}
		for i := range intervals {
			w.Add(measure(t, at(i), at(i+1)))
		}
		return testbuild.AllocsPerRun(20, func() { w.Report() })
	}
	few, many := allocs(2), allocs(150)
	if few != many {
		t.Errorf("a report of 2 intervals allocates %v times and one of 150 %v times, want the same", few, many)
	}
}

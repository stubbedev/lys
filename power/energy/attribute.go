package energy

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
)

type Thread struct {
	TID      uint32
	Name     string
	Switches uint64
}

type EngineClock uint8

const (
	EngineNanoseconds EngineClock = iota + 1
	EngineCycles
)

type Engine struct {
	Clock EngineClock
	Busy  uint64
	Total uint64
}

type DRMClient struct {
	Device string
	ID     uint64
}

type ProcessID struct {
	PID   uint32
	Start uint64
}

type ProcessInfo struct {
	ID      ProcessID
	Parent  uint32
	Command string
	Exe     string
}

type Process struct {
	ProcessInfo
	CPU     time.Duration
	Threads []Thread
	GPU     map[DRMClient]map[string]Engine
}

type Group struct {
	Cgroup    string
	CPU       time.Duration
	Processes []Process
}

type Microjoules uint64

func (m Microjoules) joules() float64 { return float64(m) / 1e6 }

func (m Microjoules) share(part, whole time.Duration) Microjoules {
	if whole == 0 {
		return 0
	}
	return Microjoules(float64(m) * float64(part) / float64(whole))
}

type Counter struct {
	Reading Microjoules
	Range   Microjoules
}

type Sample struct {
	At       time.Time
	TotalCPU time.Duration
	Groups   []Group
	Energy   []Counter
	Battery  *uint64
	Panels   []PanelState
}

type Interval struct {
	End    time.Time
	Span   time.Duration
	Source Source
	Energy Microjoules
	Apps   []AppInterval
	Panels []PanelState
}

type Usage struct {
	CPU      time.Duration
	Switches uint64
	GPU      time.Duration
}

func (u Usage) busy() time.Duration {
	return u.CPU + intconv.Duration(u.Switches, WakeupCost) + u.GPU
}

func (u Usage) plus(o Usage) Usage {
	return Usage{CPU: u.CPU + o.CPU, Switches: u.Switches + o.Switches, GPU: u.GPU + o.GPU}
}

func (u Usage) minus(o Usage) Usage {
	return Usage{CPU: u.CPU - o.CPU, Switches: u.Switches - o.Switches, GPU: u.GPU - o.GPU}
}

type ProcessInterval struct {
	ProcessInfo
	Usage   Usage
	Threads []Thread
}

type AppInterval struct {
	Cgroup    string
	Usage     Usage
	Energy    Microjoules
	Processes []ProcessInterval
}

var ErrNotLater = errors.New("the sample is not later than the one before")

func Measure(prev, cur Sample) (Interval, error) {
	span := cur.At.Sub(prev.At)
	if span <= 0 {
		return Interval{}, fmt.Errorf("measure from %s to %s: %w", prev.At, cur.At, ErrNotLater)
	}
	source, energy, err := measuredEnergy(prev, cur, span)
	if err != nil {
		return Interval{}, err
	}
	before := index(prev)
	apps := make([]AppInterval, 0, len(cur.Groups))
	var appCPU, appBusy time.Duration
	for _, g := range cur.Groups {
		a := before.since(g, span)
		appCPU += a.Usage.CPU
		appBusy += a.Usage.busy()
		apps = append(apps, a)
	}
	busy := appBusy + max(counterDelta(prev.TotalCPU, cur.TotalCPU)-appCPU, 0)
	for i := range apps {
		apps[i].Energy = energy.share(apps[i].Usage.busy(), busy)
	}
	slices.SortFunc(apps, func(a, b AppInterval) int { return cmp.Compare(a.Cgroup, b.Cgroup) })
	return Interval{End: cur.At, Span: span, Source: source, Energy: energy, Apps: apps, Panels: cur.Panels}, nil
}

type previous struct {
	cpu       map[string]time.Duration
	processes map[ProcessID]time.Duration
	threads   map[uint32]uint64
	engines   map[DRMClient]map[string]Engine
}

func index(s Sample) previous {
	p := previous{
		cpu:       make(map[string]time.Duration, len(s.Groups)),
		processes: make(map[ProcessID]time.Duration),
		threads:   make(map[uint32]uint64),
		engines:   make(map[DRMClient]map[string]Engine),
	}
	for _, g := range s.Groups {
		p.cpu[g.Cgroup] = g.CPU
		for _, proc := range g.Processes {
			p.processes[proc.ID] = proc.CPU
			for _, t := range proc.Threads {
				p.threads[t.TID] = t.Switches
			}
			maps.Copy(p.engines, proc.GPU)
		}
	}
	return p
}

func (p previous) since(g Group, span time.Duration) AppInterval {
	a := AppInterval{Cgroup: g.Cgroup, Usage: Usage{CPU: counterDelta(p.cpu[g.Cgroup], g.CPU)}, Processes: make([]ProcessInterval, 0, len(g.Processes))}
	for _, proc := range g.Processes {
		pi := p.process(proc, span)
		a.Usage.Switches += pi.Usage.Switches
		a.Usage.GPU += pi.Usage.GPU
		a.Processes = append(a.Processes, pi)
	}
	return a
}

func (p previous) process(proc Process, span time.Duration) ProcessInterval {
	pi := ProcessInterval{ProcessInfo: proc.ProcessInfo, Usage: Usage{CPU: counterDelta(p.processes[proc.ID], proc.CPU)}}
	for _, t := range proc.Threads {
		t.Switches = counterDelta(p.threads[t.TID], t.Switches)
		if t.Switches == 0 {
			continue
		}
		pi.Usage.Switches += t.Switches
		pi.Threads = append(pi.Threads, t)
	}
	for client, engines := range proc.GPU {
		before := p.engines[client]
		for name, e := range engines {
			pi.Usage.GPU += engineBusy(before[name], e, span)
		}
	}
	return pi
}

func counterDelta[T time.Duration | uint64](prev, cur T) T {
	if cur < prev {
		return cur
	}
	return cur - prev
}

func engineBusy(prev, cur Engine, span time.Duration) time.Duration {
	if prev.Clock != cur.Clock {
		prev = Engine{Clock: cur.Clock}
	}
	busy := counterDelta(prev.Busy, cur.Busy)
	switch cur.Clock {
	case EngineNanoseconds:
		return time.Duration(min(float64(busy), float64(span)))
	case EngineCycles:
		total := counterDelta(prev.Total, cur.Total)
		if total == 0 {
			return 0
		}
		return time.Duration(float64(span) * min(float64(busy)/float64(total), 1))
	}
	return 0
}

func measuredEnergy(prev, cur Sample, span time.Duration) (Source, Microjoules, error) {
	if len(prev.Energy) > 0 && len(prev.Energy) == len(cur.Energy) {
		var total Microjoules
		for i, c := range cur.Energy {
			d, err := wrapped(prev.Energy[i], c)
			if err != nil {
				return 0, 0, err
			}
			total += d
		}
		return SourcePackage, total, nil
	}
	if prev.Battery != nil && cur.Battery != nil {
		microwatts := (float64(*prev.Battery) + float64(*cur.Battery)) / 2
		return SourceBattery, Microjoules(math.Round(microwatts * span.Seconds())), nil
	}
	return SourceNone, 0, nil
}

func wrapped(prev, cur Counter) (Microjoules, error) {
	if cur.Range == 0 || prev.Range != cur.Range || prev.Reading > cur.Range || cur.Reading > cur.Range {
		return 0, fmt.Errorf("energy counter %d then %d µJ in a range of %d then %d µJ: inconsistent", prev.Reading, cur.Reading, prev.Range, cur.Range)
	}
	if cur.Reading >= prev.Reading {
		return cur.Reading - prev.Reading, nil
	}
	return cur.Range - prev.Reading + cur.Reading, nil
}

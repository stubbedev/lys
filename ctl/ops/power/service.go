package power

import (
	"context"
	"errors"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/device"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/power/pause"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/power/profile"
	"github.com/stubbedev/lys/power/sleep"
)

type power interface {
	Profile(context.Context) (Profile, error)
	SetProfile(context.Context, Profile) error
	Charge(context.Context) (Charge, error)
	SetLimit(ctx context.Context, percent uint64) error
	ChargeFull(context.Context) error
	// Health is zero for a battery that reports nothing of its health.
	Health(context.Context) (Health, error)
	// Energy is what is measured already.
	Energy(context.Context) (Energy, error)
	// Measure has the energy measured until it covers at least over.
	Measure(ctx context.Context, over time.Duration) (Energy, error)
	Units(context.Context) ([]Unit, error)
	Resume(context.Context) error
	// Sleeps is the newest first.
	Sleeps(context.Context) ([]Sleep, error)
	Devices(context.Context) (Devices, error)
	Wakers(context.Context) (Wakers, error)
}

func onPower1(c *dial.Connections) op.Service[power] {
	return dial.System(c, dial.Identity{Name: locale.Key("power-service"), Provider: powerbus.Program}, func(conn *dbus.Conn) power {
		return service{
			profile: profile.NewClient(conn),
			charge:  charge.NewClient(conn),
			energy:  energy.NewClient(conn),
			pause:   pause.NewClient(conn),
			sleep:   sleep.NewClient(conn),
			device:  device.NewClient(conn),
		}
	})
}

type service struct {
	profile *profile.Client
	charge  *charge.Client
	energy  *energy.Client
	pause   *pause.Client
	sleep   *sleep.Client
	device  *device.Client
}

func without(part string, err error) error {
	if errors.Is(err, dbusx.ErrUnavailable) {
		return locale.Wrap(err, "power-error-without", locale.Str("part", part))
	}
	return err
}

func withoutProfiles(err error) error { return without("power profiles", err) }

func withoutCharge(err error) error { return without("a charge limit", err) }

func withoutEnergy(err error) error { return without("the energy meter", err) }

func withoutDevices(err error) error { return without("device power", err) }

func withoutPauses(err error) error { return without("pausing units", err) }

func (s service) Profile(ctx context.Context) (Profile, error) {
	active, err := s.profile.Active(ctx)
	return Profile(active), withoutProfiles(err)
}

func (s service) SetProfile(ctx context.Context, name Profile) error {
	p, err := profile.Parse(string(name))
	if err != nil {
		return err
	}
	return withoutProfiles(s.profile.SetActive(ctx, p))
}

func (s service) Charge(ctx context.Context) (Charge, error) {
	st, err := s.charge.State(ctx)
	if err != nil {
		return Charge{}, withoutCharge(err)
	}
	unplug, err := s.charge.NextUnplug(ctx)
	if err != nil {
		return Charge{}, withoutCharge(err)
	}
	return Charge{
		LimitPercent: st.Limit.Percent(), ResumePercent: st.Limit.Resume(),
		Reason: st.Reason.String(), FullBy: st.FullBy, Dock: st.Dock.String(), NextUnplug: unplug,
	}, nil
}

func (s service) Health(ctx context.Context) (Health, error) {
	h, err := s.charge.Health(ctx)
	if err != nil {
		return Health{}, withoutCharge(err)
	}
	b := Health{Cycles: h.Cycles}
	if !h.Capacity.Reported() {
		return b, nil
	}
	const micro = 1e6
	b.Percent, b.Full, b.Design = h.Capacity.Percent(), float64(h.Capacity.Full)/micro, float64(h.Capacity.Design)/micro
	b.Unit = "Wh"
	if h.Capacity.Unit == charge.UnitCharge {
		b.Unit = "Ah"
	}
	return b, nil
}

func (s service) SetLimit(ctx context.Context, percent uint64) error {
	l, err := charge.ParseLimit(percent)
	if err != nil {
		return err
	}
	return withoutCharge(s.charge.SetLimit(ctx, l))
}

func (s service) ChargeFull(ctx context.Context) error {
	return withoutCharge(s.charge.ChargeFull(ctx))
}

func (s service) Energy(ctx context.Context) (Energy, error) {
	r, err := s.energy.Report(ctx)
	if err != nil {
		return Energy{}, withoutEnergy(err)
	}
	return energyOf(r), nil
}

func (s service) Measure(ctx context.Context, over time.Duration) (Energy, error) {
	if err := s.energy.Watch(ctx); err != nil {
		return Energy{}, withoutEnergy(err)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type outcome struct {
		report energy.Report
		err    error
	}
	outcomes := make(chan outcome, 1)
	settle := func(o outcome) {
		select {
		case outcomes <- o:
		default:
		}
	}
	watch, err := s.energy.Follow(ctx, func(r energy.Report) {
		if r.Covered >= over {
			settle(outcome{report: r})
		}
	}, func(err error) { settle(outcome{err: err}) })
	if err != nil {
		return Energy{}, err
	}
	defer func() { _ = watch.Stop() }()
	select {
	case o := <-outcomes:
		return energyOf(o.report), o.err
	case <-ctx.Done():
		return Energy{}, locale.Wrap(ctx.Err(), "power-error-measure", locale.Str("time", over.String()))
	}
}

func energyOf(r energy.Report) Energy {
	measured := func(watts float64) *float64 {
		if r.Source == energy.SourceNone {
			return nil
		}
		return &watts
	}
	e := Energy{
		CoveredSeconds: r.Covered.Seconds(), MeasuredBy: r.Source.String(), Watts: measured(r.Watts),
		Apps: make([]App, len(r.Apps)), Panels: make([]Panel, len(r.Panels)),
	}
	for i, a := range r.Apps {
		e.Apps[i] = App{
			Command: a.Command, Unit: a.Unit(), PIDs: a.PIDs, Watts: measured(a.Watts),
			CPUPercent: a.CPU * 100, GPUPercent: a.GPU * 100, WakeupsPerSecond: a.Wakeups, ImpactPercent: a.Impact * 100,
		}
	}
	for i, p := range r.Panels {
		e.Panels[i] = Panel{Device: p.Device, Mode: p.Mode.String(), RefreshedPercent: p.Residency * 100}
	}
	return e
}

func (s service) Units(ctx context.Context) ([]Unit, error) {
	st, err := s.pause.State(ctx)
	if err != nil {
		return nil, withoutPauses(err)
	}
	st = st.VisibleTo(intconv.Must[uint32](os.Getuid()))
	units := make([]Unit, 0, len(st.Picks)+len(st.Entries))
	for _, e := range st.Entries {
		units = append(units, Unit{Name: e.Unit.Name(), Scope: e.Unit.Scope().String(), Status: e.Status.String(), Error: e.Err})
	}
	for _, u := range st.Picks {
		if !slices.ContainsFunc(st.Entries, func(e pause.Entry) bool { return e.Unit == u }) {
			units = append(units, Unit{Name: u.Name(), Scope: u.Scope().String(), Status: picked})
		}
	}
	return units, nil
}

func (s service) Resume(ctx context.Context) error { return withoutPauses(s.pause.Resume(ctx)) }

func (s service) Sleeps(ctx context.Context) ([]Sleep, error) {
	reports, err := s.sleep.Sleeps(ctx)
	if err != nil {
		return nil, without("sleep reports", err)
	}
	slept := make([]Sleep, 0, len(reports))
	for _, r := range slices.Backward(reports) {
		slept = append(slept, sleepOf(r))
	}
	return slept, nil
}

func sleepOf(r sleep.Report) Sleep {
	s := Sleep{
		Slept: r.Slept, Woke: r.Woke, Depth: r.Depth.Kind().String(), Substates: r.Depth.Substates(),
		Blockers: r.Blockers, Wake: r.Wake.Kind().String(), WokenBy: r.Wake.Sources(), HibernatedSeconds: r.Hibernated.Seconds(),
	}
	if share, ok := r.Depth.Share(); ok {
		percent := share * 100
		s.DeepPercent = &percent
	}
	if mw, ok := r.Drain.Milliwatts(); ok {
		s.DrainMilliwatts = &mw
	}
	return s
}

func (s service) Devices(ctx context.Context) (Devices, error) {
	k, err := s.device.Knobs(ctx)
	if err != nil {
		return Devices{}, withoutDevices(err)
	}
	d := Devices{Policy: k.Mode.String(), Rivals: make([]string, len(k.Rivals)), Knobs: make([]Knob, len(k.Knobs))}
	for i, r := range k.Rivals {
		d.Rivals[i] = r.String()
	}
	for i, knob := range k.Knobs {
		d.Knobs[i] = Knob{
			Kind: knob.Kind.String(), Device: knob.Subject, Current: knob.Current, Want: knob.Want,
			Reason: knob.Reason.String(), Explanation: knob.Reason.Explanation(),
		}
	}
	return d, nil
}

func (s service) Wakers(ctx context.Context) (Wakers, error) {
	sources, err := s.device.WakeSources(ctx)
	if err != nil {
		return Wakers{}, withoutDevices(err)
	}
	w := Wakers{USBPolicy: sources.USB.String(), Devices: make([]Waker, len(sources.Sources))}
	for i, src := range sources.Sources {
		w.Devices[i] = Waker{Kind: src.Kind.String(), Name: src.Name, Product: src.Product, WakesFrom: src.Deepest, StandsFor: src.Nodes}
	}
	return w, nil
}

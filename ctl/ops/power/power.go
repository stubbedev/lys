// Package power is the operations on lys-power: the profile, how far the
// battery charges and how worn it is, what uses the energy, what is paused
// on battery, how the machine slept, which devices power down and which may
// wake it.
package power

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/pause"
	"github.com/stubbedev/lys/power/profile"
	"github.com/stubbedev/lys/power/sleep"
)

func Noun(c *dial.Connections) op.Noun { return noun(onPower1(c)) }

func noun(on op.Service[power]) op.Noun {
	return op.Noun{
		Name:    "power",
		Area:    op.System,
		Summary: locale.Key("power-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{status(on), switchProfile(on), limit(on), full(on), use(on), paused(on), resume(on), sleeps(on), devices(on), wakers(on)}
		},
	}
}

// Status is what each part of lys-power says. Off names the parts it runs
// without, whose fields are then empty.
type Status struct {
	Profile   Profile  `json:"profile,omitempty"`
	Charge    *Charge  `json:"charge,omitempty"`
	Health    *Health  `json:"health,omitempty"`
	Energy    *Energy  `json:"energy,omitempty"`
	Paused    []Unit   `json:"paused"`
	LastSleep *Sleep   `json:"last_sleep,omitempty"`
	Off       []string `json:"off"`
}

const (
	partProfile = "profile"
	partCharge  = "charge"
	partHealth  = "health"
	partEnergy  = "energy"
	partPaused  = "paused"
	partSleep   = "sleep"
)

var parts = [...]struct {
	name string
	read func(context.Context, power, *Status) error
}{
	{partProfile, func(ctx context.Context, p power, s *Status) (err error) {
		s.Profile, err = p.Profile(ctx)
		return err
	}},
	{partCharge, func(ctx context.Context, p power, s *Status) error {
		c, err := p.Charge(ctx)
		if err == nil {
			s.Charge = &c
		}
		return err
	}},
	{partHealth, func(ctx context.Context, p power, s *Status) error {
		h, err := p.Health(ctx)
		if err == nil && h != (Health{}) {
			s.Health = &h
		}
		return err
	}},
	{partEnergy, func(ctx context.Context, p power, s *Status) error {
		e, err := p.Energy(ctx)
		if err == nil && e.measured() {
			s.Energy = &e
		}
		return err
	}},
	{partPaused, func(ctx context.Context, p power, s *Status) error {
		units, err := p.Units(ctx)
		s.Paused = slices.DeleteFunc(units, func(u Unit) bool { return u.Status == picked })
		return err
	}},
	{partSleep, func(ctx context.Context, p power, s *Status) error {
		slept, err := p.Sleeps(ctx)
		if len(slept) > 0 {
			s.LastSleep = &slept[0]
		}
		return err
	}},
}

func glance(ctx context.Context, p power, _ op.None) (Status, error) {
	var s Status
	for _, part := range parts {
		err := part.read(ctx, p, &s)
		switch {
		case errors.Is(err, dbusx.ErrUnavailable):
			s.Off = append(s.Off, part.name)
		case err != nil:
			return Status{}, err
		}
	}
	return s, nil
}

func (s Status) of(part string, value op.Value) op.Value {
	if slices.Contains(s.Off, part) {
		return op.Message(locale.Key("power-off")).In(op.Muted)
	}
	return value
}

func (s Status) pausedNames() string {
	names := make([]string, len(s.Paused))
	for i, u := range s.Paused {
		names[i] = u.Name
	}
	return strings.Join(names, ", ")
}

var statusFields = op.Fields[Status]{
	{Label: "ctl-label-profile", Value: func(s Status) op.Value { return s.of(partProfile, op.Text(s.Profile)) }},
	{Label: "power-label-charge", Value: func(s Status) op.Value { return s.of(partCharge, s.Charge.summary()) }},
	{Label: "power-label-next-unplug", Value: func(s Status) op.Value { return s.of(partCharge, s.Charge.nextUnplug()) }},
	{Label: "power-label-health", Value: func(s Status) op.Value { return s.of(partHealth, s.Health.summary()) }},
	{Label: "power-label-energy", Value: func(s Status) op.Value { return s.of(partEnergy, s.Energy.total()) }},
	{Label: "power-label-paused", Value: func(s Status) op.Value { return s.of(partPaused, op.Text(s.pausedNames())) }},
	{Label: "power-label-last-sleep", Value: func(s Status) op.Value { return s.of(partSleep, s.LastSleep.summary()) }},
}

func status(on op.Service[power]) op.Operation {
	return op.New(on, op.Spec[power, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: locale.Key("power-status"),
		Help:    locale.Key("power-status-help"),
		Run:     glance,
		View:    statusFields.Record,
	})
}

// Profile is the name of a power profile.
type Profile string

const next = "next"

type profileChoice string

func (profileChoice) Values() []string {
	all := profile.All()
	names := make([]string, 0, len(all)+1)
	for _, p := range all {
		names = append(names, string(p))
	}
	return append(names, next)
}

type profileParams struct{ Profile profileChoice }

type Active struct {
	Profile Profile `json:"profile"`
}

func switchProfile(on op.Service[power]) op.Operation {
	return op.New(on, op.Spec[power, profileParams, Active]{
		Verb: "profile", Effect: op.Write, Public: true, WaitsForUser: true,
		Summary:  locale.Key("power-profile"),
		Help:     locale.Key("power-profile-help"),
		Examples: []op.Example{{Args: next, Does: locale.Key("power-profile-example-1")}},
		Params: func(p *profileParams) []op.Param {
			return []op.Param{op.OptionalArg("profile", &p.Profile, locale.Key("power-profile-profile"))}
		},
		Run: func(ctx context.Context, p power, params profileParams) (Active, error) {
			to := Profile(params.Profile)
			if to != "" && to != next {
				return Active{to}, p.SetProfile(ctx, to)
			}
			active, err := p.Profile(ctx)
			if err != nil || to == "" {
				return Active{active}, err
			}
			to = Profile(profile.Profile(active).Next())
			return Active{to}, p.SetProfile(ctx, to)
		},
		View: func(a Active) op.Document { return op.Answer(op.Text(a.Profile)) },
	})
}

// Charge is how far the battery charges, and why.
type Charge struct {
	LimitPercent  int       `json:"limit_percent"`
	ResumePercent int       `json:"resume_percent"`
	Reason        string    `json:"reason"`
	FullBy        time.Time `json:"full_by,omitzero"`
	Dock          string    `json:"dock"`
	// NextUnplug is zero when the unplugs recorded predict none today.
	NextUnplug time.Time `json:"next_unplug,omitzero"`
}

func (c *Charge) nextUnplug() op.Value {
	if c == nil || c.NextUnplug.IsZero() {
		return op.Value{}
	}
	return op.Time(c.NextUnplug.Local())
}

func (c *Charge) summary() op.Value {
	if c == nil {
		return op.Value{}
	}
	limit, reason := locale.Str("limit", op.Percent(c.LimitPercent).Text), locale.Str("why", c.Reason)
	if c.FullBy.IsZero() {
		return op.Message(locale.Say("power-charge-summary", limit, reason))
	}
	return op.Message(locale.Say("power-charge-summary-full-by", limit, reason, locale.Str("time", op.Time(c.FullBy.Local()).Text)))
}

var chargeFields = op.Fields[Charge]{
	{Label: "power-label-limit", Value: func(c Charge) op.Value { return op.Percent(c.LimitPercent) }},
	{Label: "power-label-resumes-under", Value: func(c Charge) op.Value { return op.Percent(c.ResumePercent) }},
	{Label: "power-label-charge", Value: func(c Charge) op.Value { return op.Text(c.Reason) }},
	{Label: "power-label-full-by", Value: func(c Charge) op.Value { return op.If(!c.FullBy.IsZero(), op.Time(c.FullBy.Local())) }},
	{Label: "power-label-dock", Value: func(c Charge) op.Value { return op.Text(c.Dock) }},
	{Label: "power-label-next-unplug", Value: func(c Charge) op.Value { return c.nextUnplug() }},
}

// Health is how worn the battery is. A figure it does not report is
// absent.
type Health struct {
	Percent float64 `json:"percent,omitzero"`
	Full    float64 `json:"full,omitzero"`
	Design  float64 `json:"design,omitzero"`
	Unit    string  `json:"unit,omitzero"`
	Cycles  uint64  `json:"cycles,omitzero"`
}

func (h *Health) summary() op.Value {
	if h == nil {
		return op.Value{}
	}
	capacity := locale.Say("power-health-capacity",
		locale.Str("percent", op.Percent(h.Percent).Text), locale.Str("full", strconv.FormatFloat(h.Full, 'f', 2, 64)),
		locale.Str("design", strconv.FormatFloat(h.Design, 'f', 2, 64)), locale.Str("unit", h.Unit))
	cycles := locale.Say("power-health-cycles", locale.Int("count", h.Cycles))
	switch {
	case h.Unit != "" && h.Cycles != 0:
		return op.Message(locale.Say("power-health-both", locale.Said("capacity", capacity), locale.Said("cycles", cycles)))
	case h.Unit != "":
		return op.Message(capacity)
	case h.Cycles != 0:
		return op.Message(cycles)
	default:
		return op.Value{}
	}
}

type limitChoice string

func (limitChoice) Values() []string {
	limits := charge.Limits()
	texts := make([]string, len(limits))
	for i, l := range limits {
		texts[i] = strconv.Itoa(l.Percent())
	}
	return texts
}

type limitParams struct{ Percent limitChoice }

func limit(on op.Service[power]) op.Operation {
	return op.New(on, op.Spec[power, limitParams, Charge]{
		Verb: "limit", Effect: op.Write, Public: true, WaitsForUser: true,
		Summary: locale.Key("power-limit"),
		Help:    locale.Key("power-limit-help"),
		Params: func(p *limitParams) []op.Param {
			return []op.Param{op.OptionalArg("percent", &p.Percent, locale.Key("power-limit-percent"))}
		},
		Run: func(ctx context.Context, p power, params limitParams) (Charge, error) {
			if params.Percent != "" {
				percent, err := strconv.ParseUint(string(params.Percent), 10, 8)
				if err != nil {
					return Charge{}, err
				}
				if err := p.SetLimit(ctx, percent); err != nil {
					return Charge{}, err
				}
			}
			return p.Charge(ctx)
		},
		View: chargeFields.Record,
	})
}

func full(on op.Service[power]) op.Operation {
	return op.New(on, op.Spec[power, op.None, Charge]{
		Verb: "full", Effect: op.Write, Public: true, WaitsForUser: true,
		Summary: locale.Key("power-full"),
		Run: func(ctx context.Context, p power, _ op.None) (Charge, error) {
			if err := p.ChargeFull(ctx); err != nil {
				return Charge{}, err
			}
			return p.Charge(ctx)
		},
		View: chargeFields.Record,
	})
}

// Energy is what the machine and each app used over the time covered. The
// watts are absent where nothing measures the power.
type Energy struct {
	CoveredSeconds float64  `json:"covered_seconds"`
	MeasuredBy     string   `json:"measured_by"`
	Watts          *float64 `json:"watts,omitempty"`
	Apps           []App    `json:"apps"`
	Panels         []Panel  `json:"panels"`
}

func (e *Energy) measured() bool { return e.CoveredSeconds > 0 }

func (e *Energy) total() op.Value {
	if e == nil {
		return op.Value{}
	}
	return watts(e.Watts)
}

// App is one app's share. A percentage is of one core, or of the GPU, so
// that of an app on several cores passes 100.
type App struct {
	Command          string   `json:"command"`
	Unit             string   `json:"unit"`
	PIDs             []uint32 `json:"pids"`
	Watts            *float64 `json:"watts,omitempty"`
	CPUPercent       float64  `json:"cpu_percent"`
	GPUPercent       float64  `json:"gpu_percent"`
	WakeupsPerSecond float64  `json:"wakeups_per_second"`
	ImpactPercent    float64  `json:"impact_percent"`
}

// Panel is how much of the time a laptop's screen refreshed itself.
type Panel struct {
	Device           string  `json:"device"`
	Mode             string  `json:"mode"`
	RefreshedPercent float64 `json:"refreshed_percent"`
}

func quantity(v float64, unit string) op.Value {
	return op.Value{Text: strconv.FormatFloat(v, 'f', 1, 64) + unit, Number: true}
}

func watts(w *float64) op.Value {
	if w == nil {
		return op.Value{Number: true}
	}
	return quantity(*w, " W")
}

var appFields = op.Fields[App]{
	{Label: "ctl-label-app", Value: func(a App) op.Value { return op.Text(a.Command) }},
	{Label: "power-label-power", Value: func(a App) op.Value { return watts(a.Watts) }},
	{Label: "power-label-cpu", Value: func(a App) op.Value { return quantity(a.CPUPercent, "%") }},
	{Label: "power-label-gpu", Value: func(a App) op.Value { return quantity(a.GPUPercent, "%") }},
	{Label: "power-label-wakeups", Value: func(a App) op.Value { return quantity(a.WakeupsPerSecond, "") }},
	{Label: "power-label-impact", Value: func(a App) op.Value { return quantity(a.ImpactPercent, "%") }},
	{Label: "power-label-unit", Value: func(a App) op.Value { return op.Text(a.Unit).In(op.Muted) }},
}

const (
	defaultMeasure = 10 * time.Second
	longestMeasure = 20 * time.Second
)

type energyParams struct{ For time.Duration }

func use(on op.Service[power]) op.Operation {
	return op.New(on, op.Spec[power, energyParams, Energy]{
		Verb: "energy", Effect: op.Read,
		Summary: locale.Key("power-energy"),
		Help:    locale.Key("power-energy-help"),
		Params: func(p *energyParams) []op.Param {
			p.For = defaultMeasure
			return []op.Param{op.Flag("for", &p.For, locale.Say("power-energy-for", locale.Str("longest", longestMeasure.String())))}
		},
		Run: func(ctx context.Context, p power, params energyParams) (Energy, error) {
			if params.For <= 0 || params.For > longestMeasure {
				return Energy{}, op.Fail(op.Misused, "power-error-measure-time", locale.Str("time", params.For.String()), locale.Str("longest", longestMeasure.String()))
			}
			return p.Measure(ctx, params.For)
		},
		View: func(e Energy) op.Document { return appFields.Table(locale.Key("power-energy-empty"), nil)(e.Apps) },
	})
}

// Unit is a background unit picked to pause on battery. Its status is
// picked while it is left alone.
type Unit struct {
	Name   string `json:"name"`
	Scope  string `json:"scope"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

const picked = "picked"

var unitFields = op.Fields[Unit]{
	{Label: "power-label-unit", Value: func(u Unit) op.Value { return op.Text(u.Name) }},
	{Label: "power-label-scope", Value: func(u Unit) op.Value { return op.Text(u.Scope) }},
	{Label: "ctl-label-status", Value: func(u Unit) op.Value {
		switch text := op.Text(u.Status); u.Status {
		case pause.StatusPaused.String():
			return text.In(op.Warn)
		case picked:
			return text
		default:
			return text.In(op.Bad)
		}
	}},
	{Label: "power-label-error", Value: func(u Unit) op.Value { return op.Text(u.Error) }},
}

func paused(on op.Service[power]) op.Operation {
	return op.New(on, op.Spec[power, op.None, []Unit]{
		Verb: "paused", Effect: op.Read,
		Summary: locale.Key("power-paused"),
		Run:     func(ctx context.Context, p power, _ op.None) ([]Unit, error) { return p.Units(ctx) },
		View:    unitFields.Table(locale.Key("power-paused-empty"), nil),
	})
}

func resume(on op.Service[power]) op.Operation {
	return op.New(on, op.Spec[power, op.None, []Unit]{
		Verb: "resume", Effect: op.Write,
		Summary: locale.Key("power-resume"),
		Run: func(ctx context.Context, p power, _ op.None) ([]Unit, error) {
			if err := p.Resume(ctx); err != nil {
				return nil, err
			}
			return p.Units(ctx)
		},
		View: unitFields.Table(locale.Key("power-paused-empty"), nil),
	})
}

// Sleep is one sleep. The percentage in the deepest state is absent where
// nothing measured it, and the drain where the sleep was not on battery.
type Sleep struct {
	Slept             time.Time `json:"slept"`
	Woke              time.Time `json:"woke"`
	Depth             string    `json:"depth"`
	DeepPercent       *float64  `json:"deep_percent,omitempty"`
	Substates         []string  `json:"substates"`
	DrainMilliwatts   *uint64   `json:"drain_milliwatts,omitempty"`
	Blockers          []string  `json:"blockers"`
	Wake              string    `json:"wake"`
	WokenBy           []string  `json:"woken_by"`
	HibernatedSeconds float64   `json:"hibernated_seconds"`
}

func (s *Sleep) asleep() time.Duration { return s.Woke.Sub(s.Slept) }

func (s *Sleep) summary() op.Value {
	if s == nil {
		return op.Value{}
	}
	return op.Message(locale.Say("power-sleep-summary", locale.Str("asleep", op.Duration(s.asleep()).Text), locale.Str("depth", s.Depth))).In(s.tone())
}

func (s *Sleep) tone() op.Tone {
	switch s.Depth {
	case sleep.DepthDeep.String():
		return op.Good
	case sleep.DepthShallow.String(), sleep.DepthNeverDeep.String(), sleep.DepthNoIdleDriver.String():
		return op.Warn
	default:
		return op.Plain
	}
}

var sleepFields = op.Fields[Sleep]{
	{Label: "power-label-slept", Value: func(s Sleep) op.Value { return op.Time(s.Slept.Local()) }},
	{Label: "power-label-for", Value: func(s Sleep) op.Value { return op.Duration(s.asleep()) }},
	{Label: "power-label-depth", Value: func(s Sleep) op.Value { return op.Text(s.Depth).In(s.tone()) }},
	{Label: "power-label-deepest", Value: func(s Sleep) op.Value {
		if s.DeepPercent == nil {
			return op.Value{Number: true}
		}
		return op.Percent(*s.DeepPercent)
	}},
	{Label: "power-label-drain", Value: func(s Sleep) op.Value {
		if s.DrainMilliwatts == nil {
			return op.Value{Number: true}
		}
		return op.Value{Text: strconv.FormatUint(*s.DrainMilliwatts, 10) + " mW", Number: true}
	}},
	{Label: "power-label-woken-by", Value: func(s Sleep) op.Value {
		if len(s.WokenBy) == 0 {
			return op.Text(s.Wake).In(op.Muted)
		}
		return op.Text(strings.Join(s.WokenBy, ", "))
	}},
	{Label: "power-label-kept-shallow-by", Value: func(s Sleep) op.Value { return op.Text(strings.Join(s.Blockers, ", ")) }},
	{Label: "power-label-hibernated", Value: func(s Sleep) op.Value {
		return op.If(s.HibernatedSeconds > 0, op.Duration(time.Duration(s.HibernatedSeconds*float64(time.Second))))
	}},
}

func sleeps(on op.Service[power]) op.Operation {
	return op.New(on, op.Spec[power, op.None, []Sleep]{
		Verb: "sleeps", Effect: op.Read, Public: true,
		Summary: locale.Key("power-sleeps"),
		Help:    locale.Key("power-sleeps-help"),
		Run:     func(ctx context.Context, p power, _ op.None) ([]Sleep, error) { return p.Sleeps(ctx) },
		View:    sleepFields.Table(locale.Key("power-sleeps-empty"), nil),
	})
}

// Devices is what powers each idle device down: under which policy, and the
// other power managers that run, to which lys-power then leaves them all.
type Devices struct {
	Policy string   `json:"policy"`
	Rivals []string `json:"rivals"`
	Knobs  []Knob   `json:"knobs"`
}

// Knob is one setting that powers a device down. Current is empty where
// there is nothing to set, and Want where lys-power leaves it alone, for the
// reason that Explanation words for a person.
type Knob struct {
	Kind        string `json:"kind"`
	Device      string `json:"device"`
	Current     string `json:"current,omitempty"`
	Want        string `json:"want,omitempty"`
	Reason      string `json:"reason"`
	Explanation string `json:"explanation"`
}

func (k Knob) value() op.Value {
	if k.Want == "" || k.Want == k.Current {
		return op.Text(k.Current)
	}
	return op.Text(k.Current + " -> " + k.Want).In(op.Warn)
}

var (
	devicesFields = op.Fields[Devices]{
		{Label: "power-label-policy", Value: func(d Devices) op.Value { return op.Text(d.Policy) }},
		{Label: "power-label-left-to", Value: func(d Devices) op.Value { return op.Text(strings.Join(d.Rivals, ", ")).In(op.Warn) }},
	}
	knobFields = op.Fields[Knob]{
		{Label: "power-label-setting", Value: func(k Knob) op.Value { return op.Text(k.Kind) }},
		{Label: "ctl-label-device", Value: func(k Knob) op.Value { return op.Text(k.Device) }},
		{Label: "power-label-value", Value: Knob.value},
		{Label: "power-label-why", Value: func(k Knob) op.Value { return op.Text(k.Explanation).In(op.Muted) }},
	}
)

func devices(on op.Service[power]) op.Operation {
	return op.New(on, op.Spec[power, op.None, Devices]{
		Verb: "devices", Effect: op.Read, Public: true,
		Summary: locale.Key("power-devices"),
		Help:    locale.Key("power-devices-help"),
		Run:     func(ctx context.Context, p power, _ op.None) (Devices, error) { return p.Devices(ctx) },
		View: func(d Devices) op.Document {
			return append(devicesFields.Record(d), knobFields.Table(locale.Key("power-devices-empty"), nil)(d.Knobs)...)
		},
	})
}

// Wakers is the devices that may wake the machine, and whether removable
// USB devices keep that on battery.
type Wakers struct {
	USBPolicy string  `json:"usb_policy"`
	Devices   []Waker `json:"devices"`
}

// Waker is one device that may wake the machine. An ACPI device has the
// deepest sleep state it wakes from and the devices it stands for, a USB
// device the product it calls itself.
type Waker struct {
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`
	Product   string   `json:"product,omitempty"`
	WakesFrom string   `json:"wakes_from,omitempty"`
	StandsFor []string `json:"stands_for"`
}

var (
	wakersFields = op.Fields[Wakers]{
		{Label: "power-label-usb-policy", Value: func(w Wakers) op.Value { return op.Text(w.USBPolicy) }},
	}
	wakerFields = op.Fields[Waker]{
		{Label: "ctl-label-kind", Value: func(w Waker) op.Value { return op.Text(w.Kind) }},
		{Label: "ctl-label-name", Value: func(w Waker) op.Value { return op.Text(w.Name) }},
		{Label: "power-label-product", Value: func(w Waker) op.Value { return op.Text(w.Product) }},
		{Label: "power-label-wakes-from", Value: func(w Waker) op.Value { return op.Text(w.WakesFrom) }},
		{Label: "power-label-stands-for", Value: func(w Waker) op.Value { return op.Text(strings.Join(w.StandsFor, ", ")).In(op.Muted) }},
	}
)

func wakers(on op.Service[power]) op.Operation {
	return op.New(on, op.Spec[power, op.None, Wakers]{
		Verb: "wakers", Effect: op.Read,
		Summary: locale.Key("power-wakers"),
		Help:    locale.Key("power-wakers-help"),
		Run:     func(ctx context.Context, p power, _ op.None) (Wakers, error) { return p.Wakers(ctx) },
		View: func(w Wakers) op.Document {
			return append(wakersFields.Record(w), wakerFields.Table(locale.Key("power-wakers-empty"), nil)(w.Devices)...)
		},
	})
}

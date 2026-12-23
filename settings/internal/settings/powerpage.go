package settings

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/upower"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/batterysource"
	"github.com/stubbedev/lys/shell/service/chargestate"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	powerPageID   = "power-battery"
	powerCallWait = 10 * time.Second
)

var powerModePictures = map[string]picture{
	powerprofiles.ProfilePowerSaver:  {icon: symbolic.Leaf},
	powerprofiles.ProfileBalanced:    {icon: symbolic.Scale},
	powerprofiles.ProfilePerformance: {icon: symbolic.Rocket},
}

var powerModeOrder = []string{powerprofiles.ProfilePowerSaver, powerprofiles.ProfileBalanced, powerprofiles.ProfilePerformance}

var batteryStateKeys = map[powersupply.DeviceState]string{
	powersupply.StateUnknown:       "settings-power-state-unknown",
	powersupply.StateCharging:      "settings-power-state-charging",
	powersupply.StateDischarging:   "settings-power-state-discharging",
	powersupply.StateFullyCharged:  "settings-power-state-full",
	powersupply.StatePendingCharge: "settings-power-state-not-charging",
}

var powerLinks = []pageLink{
	{"idle", "settings-power-link-idle-detail"},
	{"lock", "settings-power-link-lock-detail"},
}

type powerState struct {
	battery powersupply.Device
	// upower is whether UPower answered: without it the battery is
	// unknown rather than absent.
	upower   bool
	profiles powerprofiles.Snapshot
	// charge is lys-power's charge policy; lysPower is false while
	// lys-power is not on the bus or runs without one.
	charge   charge.State
	lysPower bool
}

func (s powerState) hasBattery() bool { return s.battery.IsPresent }

// chargeManaged reports whether lys-power holds the battery's charge, so
// its limit can be chosen.
func (s powerState) chargeManaged() bool {
	return s.lysPower && s.charge.Reason != charge.ReasonUnmanaged
}

type powerControl interface {
	read(ctx context.Context) (powerState, error)
	changes(ctx context.Context) (<-chan struct{}, error)
	setProfile(ctx context.Context, profile string) error
	setLimit(ctx context.Context, limit charge.Limit) error
	close() error
}

type systemPower struct {
	conn     *dbus.Conn
	battery  powersupply.Source
	upower   *upower.Client
	profiles *powerprofiles.System
	charge   *charge.Client
}

func openPower(dial func() (*dbus.Conn, error)) (powerControl, error) {
	conn, err := dial()
	if err != nil {
		return nil, fmt.Errorf("connect to the system bus: %w", err)
	}
	return &systemPower{conn: conn, battery: batterysource.New(conn), upower: upower.New(conn), profiles: powerprofiles.NewOn(conn), charge: charge.NewClient(conn)}, nil
}

func (c *systemPower) read(ctx context.Context) (powerState, error) {
	var st powerState
	var err error
	if st.battery, err = c.battery.Read(ctx); err != nil {
		return powerState{}, fmt.Errorf("read the battery: %w", err)
	}
	if st.upower, err = c.upowerAnswered(ctx); err != nil {
		return powerState{}, err
	}
	if st.profiles, err = c.profiles.Read(ctx); err != nil {
		return powerState{}, fmt.Errorf("read the power mode from lys-power: %w", err)
	}
	st.charge, err = c.charge.State(ctx)
	switch {
	case powerbus.Absent(err):
	case err != nil:
		return powerState{}, err
	default:
		st.lysPower = true
	}
	return st, nil
}

func (c *systemPower) changes(ctx context.Context) (<-chan struct{}, error) {
	battery, stopBattery, err := c.battery.Subscribe(ctx)
	if err != nil {
		return nil, fmt.Errorf("follow the battery: %w", err)
	}
	profiles, stopProfiles, err := c.profiles.Subscribe(ctx)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("follow lys-power's power mode: %w", err), stopBattery())
	}
	policy := chargestate.Follow(c.conn, logutil.Logged("settings: follow the charge policy"))
	policyTicks, unsubscribe := policy.Subscribe()
	go func() {
		<-ctx.Done()
		unsubscribe()
	}()
	stop := func() error { return errors.Join(stopBattery(), stopProfiles(), policy.Close()) }
	return mergeTicks("the battery, power mode and charge policy", stop, battery, profiles, policyTicks), nil
}

func (c *systemPower) setProfile(ctx context.Context, profile string) error {
	if err := c.profiles.SetActive(ctx, profile); err != nil {
		return fmt.Errorf("switch the power mode to %s: %w", profile, err)
	}
	return nil
}

func (c *systemPower) setLimit(ctx context.Context, limit charge.Limit) error {
	return c.charge.SetLimit(ctx, limit)
}

func (c *systemPower) close() error { return c.conn.Close() }

// upowerAnswered is whether UPower is on the bus: a machine without it
// has a battery nobody can read, not none.
func (c *systemPower) upowerAnswered(ctx context.Context) (bool, error) {
	_, err := c.upower.Manager(ctx)
	switch {
	case errors.Is(err, upower.ErrUnavailable):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("read UPower: %w", err)
	}
	return true, nil
}

func powerBatteryPage(*config.Config) pageSpec {
	return pageSpec{
		id: powerPageID, navKey: "settings-nav-power-battery", icon: symbolic.BatteryFull,
		header: "settings-page-power-battery",
		lead:   func(k *kit) widget.Widget { return newPowerPanel(k) },
		sections: []sectionSpec{
			{title: "settings-section-power-alerts", rows: fields(
				"modules.battery.notify-low", "modules.battery.notify-charged-at", "modules.power-profiles.auto-saver-at")},
			{title: "settings-section-power-app-nap", rows: []rowSpec{appNapRow()}},
		},
		related: []linkGroup{{title: "settings-power-section-sleep", links: powerLinks}},
	}
}

type powerAction int

const (
	powerActionNone powerAction = iota
	powerActionProfile
	powerActionChargeLimit
)

var powerRefusalKeys = map[powerAction]string{
	powerActionProfile:     "settings-power-mode-refused",
	powerActionChargeLimit: "settings-power-charge-limit-refused",
}

type powerPanel struct {
	*widget.Box
	k       *kit
	ctl     powerControl
	stop    context.CancelFunc
	state   powerState
	problem *inlineState
	battery *stateBox
	modes   *stateBox
	closed  bool
}

func newPowerPanel(k *kit) *powerPanel {
	p := &powerPanel{Box: sectionStack(), k: k, battery: k.stateBox(), modes: k.stateBox()}
	p.AddClass("power-panel")
	p.problem = k.inlineState()
	p.Append(p.problem, false)
	p.Append(newSection(k, "settings-power-section-battery", p.battery), false)
	p.Append(newSection(k, "settings-power-section-mode", p.modes), false)
	p.Append(newPausing(k), false)
	p.battery.state.Loading(locale.T().Get("settings-power-loading"))
	type opened struct {
		ctl   powerControl
		state powerState
		err   error
	}
	asyncAlways(k, func() opened {
		ctl, err := k.power()
		if err != nil {
			return opened{err: err}
		}
		st, err := callWithin(powerCallWait, ctl.read)
		if err != nil {
			return opened{err: errors.Join(err, ctl.close())}
		}
		return opened{ctl: ctl, state: st}
	}, func(o opened) {
		if p.closed {
			if o.ctl != nil {
				_ = o.ctl.close()
			}
			return
		}
		if o.err != nil {
			p.unavailable(o.err)
			return
		}
		p.ctl, p.state = o.ctl, o.state
		p.follow()
		p.show()
	})
	return p
}

func (p *powerPanel) unavailable(err error) {
	t := locale.T()
	for _, b := range []*stateBox{p.battery, p.modes} {
		b.content.Clear()
		b.state.Unavailable(symbolic.Battery, t.Get("settings-power-unavailable"), err)
	}
}

func (p *powerPanel) follow() {
	ctx, cancel := context.WithCancel(context.Background())
	p.stop = cancel
	ticks, err := p.ctl.changes(ctx)
	if err != nil {
		p.fail(powerActionNone, err)
		return
	}
	followTicks(p.k, ticks, p.reload)
}

func (p *powerPanel) reload() {
	if p.closed || p.ctl == nil {
		return
	}
	ctl := p.ctl
	type result struct {
		state powerState
		err   error
	}
	async(p.k, func() result {
		st, err := callWithin(powerCallWait, ctl.read)
		return result{st, err}
	}, func(r result) {
		if p.closed {
			return
		}
		if r.err != nil {
			p.fail(powerActionNone, r.err)
			return
		}
		p.state = r.state
		p.show()
	})
}

func (p *powerPanel) run(action powerAction, work func(ctx context.Context, ctl powerControl) error) {
	ctl := p.ctl
	if ctl == nil {
		return
	}
	async(p.k, func() error {
		return doWithin(powerCallWait, func(ctx context.Context) error { return work(ctx, ctl) })
	}, func(err error) {
		p.fail(action, err)
		p.reload()
	})
}

func (p *powerPanel) fail(action powerAction, err error) {
	if err == nil {
		p.problem.Clear()
		return
	}
	key, ok := powerRefusalKeys[action]
	if !ok {
		key = "settings-power-failed"
	}
	p.problem.Error(locale.T().Get(key), err, nil)
}

func (p *powerPanel) close() {
	p.closed = true
	if p.stop != nil {
		p.stop()
	}
	if p.ctl != nil {
		_ = p.ctl.close()
		p.ctl = nil
	}
}

func (p *powerPanel) show() {
	p.battery.state.Clear()
	p.modes.state.Clear()
	p.battery.content.Clear()
	p.modes.content.Clear()
	p.battery.content.Append(p.batteryRows(), false)
	p.modes.content.Append(p.modeRows(), false)
}

func (p *powerPanel) batteryRows() widget.Widget {
	t := locale.T()
	st := p.state
	rows := widget.NewItemGroup()
	switch {
	case !st.upower:
		rows.Append(p.k.row(t.Get("settings-power-battery"), t.Get("settings-power-battery-unknown")))
		return rows
	case !st.hasBattery():
		rows.Append(p.k.row(t.Get("settings-power-battery"), t.Get("settings-power-no-battery")))
		return rows
	}
	dev := st.battery
	level := p.k.label(percentText(dev.Percentage), css.Title3)
	rows.Append(p.k.row(t.Get("settings-power-battery"), batteryDetail(dev)).withControl(level))
	if dev.Capacity > 0 {
		rows.Append(p.k.row(t.Get("settings-power-health"), t.Get("settings-power-health-detail", i18n.Int("percent", roundPercent(dev.Capacity)))))
	}
	if st.chargeManaged() {
		rows.Append(p.limitRow())
	}
	return rows
}

// limitRow picks lys-power's charge limit from the ones it takes.
func (p *powerPanel) limitRow() widget.Widget {
	t := locale.T()
	limits := charge.Limits()
	labels := make([]string, len(limits))
	for i, l := range limits {
		labels[i] = t.Get("settings-power-percent", i18n.Int("percent", int64(l.Percent())))
	}
	pick := widget.NewDropdown(widget.TextFace{Font: p.k.face, Px: p.k.textPx()}, labels, slices.Index(limits, p.state.charge.Limit))
	pick.SetAccessibleName(t.Get("settings-power-charge-limit"))
	pick.OnSelect = func(i int) {
		limit := limits[i]
		p.run(powerActionChargeLimit, func(ctx context.Context, ctl powerControl) error { return ctl.setLimit(ctx, limit) })
	}
	return p.k.row(t.Get("settings-power-charge-limit"), t.Get("settings-power-charge-limit-choice-detail")).withControl(pick)
}

func roundPercent(v float64) int64 { return int64(math.Round(v)) }

func percentText(v float64) string {
	return locale.T().Get("settings-power-percent", i18n.Int("percent", roundPercent(v)))
}

func batteryDetail(dev powersupply.Device) string {
	t := locale.T()
	state := t.Get(batteryStateKeys[dev.State])
	var timeKey string
	var left time.Duration
	switch dev.State {
	case powersupply.StateCharging:
		timeKey, left = "settings-power-time-to-full", dev.TimeToFull
	case powersupply.StateDischarging:
		timeKey, left = "settings-power-time-to-empty", dev.TimeToEmpty
	default:
		return state
	}
	if left < time.Minute {
		return state
	}
	return t.Get("settings-power-state-with-time", i18n.Str("state", state), i18n.Str("time", t.Get(timeKey, i18n.Str("time", batteryTime(left)))))
}

func batteryTime(d time.Duration) string {
	t := locale.T()
	minutes := int64(d / time.Minute)
	switch {
	case minutes < 60:
		return t.Get("settings-duration-minutes", i18n.Int("n", minutes))
	case minutes%60 == 0:
		return t.Get("settings-duration-hours", i18n.Int("n", minutes/60))
	}
	return t.Get("settings-power-hours-minutes", i18n.Int("hours", minutes/60), i18n.Int("minutes", minutes%60))
}

func (p *powerPanel) modeRows() widget.Widget {
	t := locale.T()
	snap := p.state.profiles
	if !snap.Available {
		rows := widget.NewItemGroup()
		rows.Append(p.k.row(t.Get("settings-power-mode"), t.Get("settings-power-no-daemon")))
		return rows
	}
	var values, labels []string
	for _, profile := range powerModeOrder {
		if slices.Contains(snap.Profiles, profile) {
			values = append(values, profile)
			labels = append(labels, t.Get("settings-power-mode-"+profile))
		}
	}
	return widget.NewItemGroup(newInsetAction(newCards(p.k, slot{
		get: func() any { return p.state.profiles.Active },
		set: func(v any) error {
			profile, ok := v.(string)
			if !ok {
				return fmt.Errorf("a power mode is a profile name, not %T", v)
			}
			p.run(powerActionProfile, func(ctx context.Context, ctl powerControl) error { return ctl.setProfile(ctx, profile) })
			return nil
		},
	}, cardChoices{values: values, labels: labels, pictures: powerModePictures})))
}

type batteryPresence struct {
	settled bool
	present bool
	waiting []func(present bool)
}

func (k *kit) whenBatteryKnown(show func(present bool)) {
	if k.battery == nil {
		k.battery = &batteryPresence{}
	}
	b := k.battery
	if b.settled {
		show(b.present)
		return
	}
	b.waiting = append(b.waiting, show)
	if len(b.waiting) > 1 {
		return
	}
	type reading struct {
		present bool
		err     error
	}
	async(k, func() reading {
		ctl, err := k.power()
		if err != nil {
			return reading{err: err}
		}
		st, err := callWithin(powerCallWait, ctl.read)
		return reading{present: st.hasBattery(), err: errors.Join(err, ctl.close())}
	}, func(r reading) {
		b.settled, b.present = true, r.present
		if r.err != nil {
			log.Printf("settings: read whether there is a battery, keeping the battery times: %v", r.err)
			b.present = true
		}
		for _, show := range b.waiting {
			show(b.present)
		}
		b.waiting = nil
	})
}

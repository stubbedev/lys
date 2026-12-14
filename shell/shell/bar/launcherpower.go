package bar

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/energy"
	"github.com/stubbedev/lys/power/profile"
	"github.com/stubbedev/lys/power/sleep"

	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/sleepreport"
)

// launcherProfiles is lys-power's power profile as the launcher's power
// source reads it: the profiles in the battery dropdown's order and
// names, with the power-profiles module's icons.
type launcherProfiles struct {
	src   powerprofiles.Source
	icons map[profile.Profile]config.IconConfig
}

func (p launcherProfiles) Profiles(ctx context.Context) ([]search.PowerProfile, string, error) {
	snap, err := p.src.Read(ctx)
	if err != nil || !snap.Available {
		return nil, "", err
	}
	out := make([]search.PowerProfile, 0, len(batteryProfiles))
	for _, bp := range batteryProfiles {
		if slices.Contains(snap.Profiles, bp.name) {
			out = append(out, search.PowerProfile{Name: bp.name, Title: i18n.T(bp.label), Icon: p.icons[profileOf(bp.name)].Name})
		}
	}
	return out, snap.Active, nil
}

func (p launcherProfiles) SetProfile(ctx context.Context, name string) error {
	return p.src.SetActive(ctx, name)
}

// launcherCharge is lys-power's charge policy as the launcher's power
// source reads it.
type launcherCharge struct{ chargeSource }

func (c launcherCharge) Policy() (charge.State, bool) { return managedCharge(c.chargeSource) }

// launcherBattery is the battery as the launcher's battery source shows
// it: the battery dropdown's words for its state, time and health, and
// the apps using significant energy as its energy section names them.
type launcherBattery struct {
	src    powersupply.Source
	energy appEnergySource
	tasks  *taskHub
}

func (b launcherBattery) Battery(ctx context.Context) (search.BatteryDetails, bool, error) {
	dev, err := b.src.Read(ctx)
	if err != nil || !dev.IsPresent {
		return search.BatteryDetails{}, false, err
	}
	percent := strconv.FormatFloat(dev.Percentage, 'f', 0, 64) + "%"
	facts := []engine.PreviewFact{{Label: i18n.T("launcher-battery-charge"), Value: percent}}
	if t := batteryTimeDisplay(dev); t != "" {
		facts = append(facts, engine.PreviewFact{Label: i18n.T("launcher-battery-time"), Value: t})
	}
	if dev.Capacity > 0 {
		facts = append(facts, engine.PreviewFact{Label: healthCaption(dev.ChargeCycles), Value: healthValue(dev.Capacity)})
	}
	facts = append(facts, b.energyFacts()...)
	summary := i18n.T("launcher-battery-summary", i18n.Str("percent", percent), i18n.Str("state", batteryStateLabel(dev)))
	return search.BatteryDetails{Summary: summary, Facts: facts}, true, nil
}

// energyFacts are the apps using significant energy, each with its
// share, or why none is named; none while lys-power reports no energy.
func (b launcherBattery) energyFacts() []engine.PreviewFact {
	if b.energy == nil {
		return nil
	}
	r, running := b.energy.Report()
	if !running {
		return nil
	}
	heading := i18n.T("dropdown-battery-energy")
	if !r.Measured() {
		return []engine.PreviewFact{{Label: heading, Value: i18n.T("dropdown-battery-energy-measuring")}}
	}
	apps := r.Significant(energy.SignificantApps)
	if len(apps) == 0 {
		return []engine.PreviewFact{{Label: heading, Value: i18n.T("dropdown-battery-energy-none")}}
	}
	windows := energyWindows(b.tasks)
	facts := make([]engine.PreviewFact, len(apps))
	for i, a := range apps {
		name, _, _ := appEnergyName(b.tasks, windows, a)
		facts[i] = engine.PreviewFact{Label: name, Value: appEnergyUsage(r, a)}
	}
	return facts
}

// lastReport is the source of lys-power's sleep reports.
type lastReport interface {
	Last() (sleep.Report, bool)
}

// launcherSleeps are lys-power's sleep reports as the launcher's battery
// source shows them, the time a sleep ended in the shell's clock.
type launcherSleeps struct {
	src  lastReport
	when func(time.Time) string
}

func (s launcherSleeps) LastSleep() (search.SleepReport, bool) {
	r, ok := s.src.Last()
	if !ok {
		return search.SleepReport{}, false
	}
	return search.SleepReport{
		Woke:    i18n.T("launcher-sleep-woke", i18n.Str("time", s.when(r.Woke))),
		Summary: sleepreport.Title(r), Text: sleepreport.Describe(r),
	}, true
}

// powerDeps are the launcher's power and battery sources' services out
// of ctx, each nil where the shell runs without it.
func powerDeps(ctx ModuleContext) search.PowerDeps {
	var d search.PowerDeps
	if ctx.PowerProfiles != nil {
		d.Profiles = launcherProfiles{src: ctx.PowerProfiles, icons: ctx.Config.PowerProfiles.Icons()}
	}
	if ctx.Charge != nil {
		d.Charge = launcherCharge{ctx.Charge}
	}
	if ctx.Battery != nil {
		d.Batteries = launcherBattery{src: ctx.Battery, energy: ctx.AppEnergy, tasks: ctx.Tasks}
	}
	if ctx.SleepReports != nil && ctx.Clock != nil {
		cfg, now := ctx.Config, ctx.Clock.Now
		d.SleepReports = launcherSleeps{src: ctx.SleepReports, when: func(t time.Time) string {
			return clockText(t.In(now().Location()), shellClock(cfg), shellClockNames())
		}}
	}
	return d
}

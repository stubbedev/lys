package search

import (
	"context"
	"errors"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// BatteryDetails is the machine's battery as the launcher shows it: a
// line saying its state, and the pane's facts (its charge, the time to
// full or empty, its health and the apps using the most energy).
type BatteryDetails struct {
	Summary string
	Facts   []launcher.PreviewFact
}

// Batteries reads the machine's battery.
type Batteries interface {
	// Battery is the battery's details, false when the machine has none.
	Battery(ctx context.Context) (BatteryDetails, bool, error)
}

// SleepReport is lys-power's report on a sleep as the launcher shows it:
// when the sleep ended, its title and what is known of it.
type SleepReport struct {
	Woke, Summary, Text string
}

// SleepReports are lys-power's reports on the sleeps it saw.
type SleepReports interface {
	// LastSleep is the newest sleep's report, false while there is none.
	LastSleep() (SleepReport, bool)
}

// Battery offers the battery, found by its words, with its details in
// the pane, and the last sleep's report, from two typed letters. The
// battery is read once as the panel opens.
type Battery struct {
	batteries Batteries
	sleeps    SleepReports
}

// NewBattery uses batteries and sleeps; a nil one offers no row of its
// own.
func NewBattery(batteries Batteries, sleeps SleepReports) *Battery {
	return &Battery{batteries: batteries, sleeps: sleeps}
}

// Spec implements Provider.
func (*Battery) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2, Weight: 4} }

// The rows' data.
type (
	batteryRow     struct{ details BatteryDetails }
	sleepReportRow struct{ report SleepReport }
)

// Load implements Loader.
func (b *Battery) Load(ctx context.Context, publish func([]Entry)) {
	var entries []Entry
	if b.batteries != nil {
		read, cancel := context.WithTimeout(ctx, controlTimeout)
		details, ok, err := b.batteries.Battery(read)
		cancel()
		switch {
		case err != nil:
			logRead(ctx, "the battery", err)
		case ok:
			entries = append(entries, Entry{
				ID: "battery", Learn: "battery", Title: shelllocale.T("launcher-battery"), Subtitle: details.Summary,
				Keywords: "battery bat charge energy health power apps", Icon: iconBattery,
				Preview: launcher.Preview{Facts: details.Facts}, Data: batteryRow{details: details},
			})
		}
	}
	if b.sleeps != nil {
		if r, ok := b.sleeps.LastSleep(); ok {
			entries = append(entries, Entry{
				ID: "sleep-report", Learn: "sleep-report", Title: shelllocale.T("launcher-sleep-report"), Subtitle: r.Woke,
				Keywords: "sleep suspend report battery drain wake", Icon: launcher.IconName(symbolic.Moon),
				Preview: launcher.Preview{Text: reportText(r)}, Data: sleepReportRow{report: r},
			})
		}
	}
	publish(entries)
}

// reportText is r as the pane shows it and Copy Report copies it.
func reportText(r SleepReport) string { return r.Summary + "\n\n" + r.Text }

// Actions implements Provider: copying the battery's details while it
// is still there, or the sleep's report.
func (b *Battery) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case batteryRow:
		title := shelllocale.T("launcher-action-copy-battery")
		return []Action{{Title: title, Icon: symbolic.Copy, Run: func(ctx context.Context) Outcome {
			return b.copyBattery(ctx, title)
		}}}
	case sleepReportRow:
		return []Action{copyAction(shelllocale.T("launcher-action-copy-report"), reportText(d.report))}
	}
	return nil
}

// copyBattery copies the battery's details as they are now; a battery
// gone since it was listed says so and leaves the panel open.
func (b *Battery) copyBattery(ctx context.Context, title string) Outcome {
	ctx, cancel := context.WithTimeout(ctx, controlTimeout)
	defer cancel()
	details, ok, err := b.batteries.Battery(ctx)
	if err != nil {
		return failed(title, err)
	}
	if !ok {
		return Failed{Summary: shelllocale.T("launcher-battery-gone"), Err: errBatteryGone}
	}
	lines := make([]string, 0, len(details.Facts)+1)
	lines = append(lines, shelllocale.T("launcher-battery")+": "+details.Summary)
	for _, f := range details.Facts {
		lines = append(lines, f.Label+": "+f.Value)
	}
	return Copy{Text: strings.Join(lines, "\n")}
}

// errBatteryGone is a battery taken out since it was listed.
var errBatteryGone = errors.New("the battery is no longer there")

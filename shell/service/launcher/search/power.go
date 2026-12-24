package search

import (
	"context"
	"errors"
	"log"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// PowerProfile is one of lys-power's power profiles as its row shows it:
// its name, the title the shell gives it and its icon.
type PowerProfile struct {
	Name, Title, Icon string
}

// PowerProfiles is lys-power's power profile as the launcher reads it.
type PowerProfiles interface {
	// Profiles are the profiles lys-power offers, in their order, and the
	// active one's name; none while lys-power publishes no profile.
	Profiles(ctx context.Context) (profiles []PowerProfile, active string, err error)
	SetProfile(ctx context.Context, name string) error
}

// ChargePolicy is lys-power's charge policy as the launcher reads it.
type ChargePolicy interface {
	// Policy is the policy as last published, false while lys-power runs
	// no policy or manages no battery.
	Policy() (charge.State, bool)
	ChargeFull(ctx context.Context) error
	SetLimit(ctx context.Context, limit charge.Limit) error
}

// PowerDeps are the services the power and battery sources read:
// lys-power's power profile and charge policy, the battery and
// lys-power's sleep reports. A nil one offers none of its rows.
type PowerDeps struct {
	Profiles     PowerProfiles
	Charge       ChargePolicy
	Batteries    Batteries
	SleepReports SleepReports
}

// Power offers lys-power's power profiles, Charge to Full Once and the
// charge limits, from two typed letters, the active profile and limit
// marked. Each reads lys-power once as the panel opens and again only
// when a row is chosen.
type Power struct {
	profiles PowerProfiles
	charge   ChargePolicy
}

// NewPower uses profiles and policy; a nil one offers none of its rows.
func NewPower(profiles PowerProfiles, policy ChargePolicy) *Power {
	return &Power{profiles: profiles, charge: policy}
}

// Spec implements Provider.
func (*Power) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

// The rows' data.
type (
	powerProfileRow struct{ profile PowerProfile }
	chargeFullRow   struct{}
	chargeLimitRow  struct{ limit charge.Limit }
)

// powerKeywords find every row of the source.
const powerKeywords = "power battery energy "

// Load implements Loader.
func (p *Power) Load(ctx context.Context, publish func([]Entry)) {
	var entries []Entry
	if p.profiles != nil {
		entries = append(entries, p.profileEntries(ctx)...)
	}
	if p.charge != nil {
		entries = append(entries, p.chargeEntries()...)
	}
	publish(entries)
}

func (p *Power) profileEntries(ctx context.Context) []Entry {
	read, cancel := context.WithTimeout(ctx, controlTimeout)
	defer cancel()
	list, active, err := p.profiles.Profiles(read)
	if err != nil {
		logRead(ctx, "the power profile", err)
		return nil
	}
	entries := make([]Entry, len(list))
	for i, pr := range list {
		key := "power-profile:" + pr.Name
		entries[i] = Entry{
			ID: key, Learn: key, Title: shelllocale.T("launcher-power-profile", i18n.Str("profile", pr.Title)),
			Subtitle: marked(pr.Name == active, "launcher-power-profile-subtitle"),
			Keywords: powerKeywords + "profile mode " + pr.Name, Icon: launcher.IconName(pr.Icon), Data: powerProfileRow{profile: pr},
		}
	}
	return entries
}

func (p *Power) chargeEntries() []Entry {
	st, ok := p.charge.Policy()
	if !ok {
		return nil
	}
	limits := charge.Limits()
	entries := make([]Entry, 0, len(limits)+1)
	if !st.Reason.Full() {
		entries = append(entries, Entry{
			ID: "charge-full", Learn: "charge-full", Title: shelllocale.T("launcher-power-charge-full"), Subtitle: shelllocale.T("launcher-power-charge-full-subtitle"),
			Keywords: powerKeywords + "charge full 100 trip travel", Icon: iconCharging, Data: chargeFullRow{},
		})
	}
	for _, l := range limits {
		key := "charge-limit:" + strconv.Itoa(l.Percent())
		entries = append(entries, Entry{
			ID: key, Learn: key, Title: shelllocale.T("launcher-power-charge-limit", i18n.Int("limit", int64(l.Percent()))),
			Subtitle: marked(l == st.Limit, "launcher-power-charge-limit-subtitle"),
			Keywords: powerKeywords + "charge limit policy hold", Icon: iconBattery, Data: chargeLimitRow{limit: l},
		})
	}
	return entries
}

// The icons of the charge rows.
var (
	iconCharging launcher.Icon = launcher.IconName(symbolic.BatteryCharging)
	iconBattery  launcher.Icon = launcher.IconName(symbolic.Battery)
)

// marked is the subtitle of a choice: that it is the current one, or
// key's message.
func marked(current bool, key string) string {
	if current {
		return shelllocale.T("launcher-power-current")
	}
	return shelllocale.T(key)
}

// Actions implements Provider: switching to the profile or limit, or
// asking for the full charge, each only while lys-power still offers it.
func (p *Power) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case powerProfileRow:
		return []Action{{Title: shelllocale.T("launcher-power-switch"), Icon: d.profile.Icon, Run: func(ctx context.Context) Outcome {
			return p.switchProfile(ctx, e.Title, d.profile.Name)
		}}}
	case chargeFullRow:
		return []Action{{Title: e.Title, Icon: symbolic.BatteryCharging, Run: func(ctx context.Context) Outcome {
			return p.whileManaged(ctx, e.Title, p.charge.ChargeFull)
		}}}
	case chargeLimitRow:
		return []Action{{Title: shelllocale.T("launcher-power-switch"), Icon: symbolic.Battery, Run: func(ctx context.Context) Outcome {
			return p.whileManaged(ctx, e.Title, func(ctx context.Context) error { return p.charge.SetLimit(ctx, d.limit) })
		}}}
	}
	return nil
}

// switchProfile switches to the profile named name while lys-power still
// offers it; one it no longer offers says so and leaves the panel open.
func (p *Power) switchProfile(ctx context.Context, title, name string) Outcome {
	ctx, cancel := context.WithTimeout(ctx, controlTimeout)
	defer cancel()
	list, _, err := p.profiles.Profiles(ctx)
	if err != nil {
		return failed(title, err)
	}
	if !slices.ContainsFunc(list, func(pr PowerProfile) bool { return pr.Name == name }) {
		return Failed{Summary: shelllocale.T("launcher-power-profile-gone"), Err: errProfileGone}
	}
	if err := p.profiles.SetProfile(ctx, name); err != nil {
		return failed(title, err)
	}
	return Close{}
}

// whileManaged runs do while lys-power still manages the battery's
// charge; once it no longer does, it says so and leaves the panel open.
func (p *Power) whileManaged(ctx context.Context, title string, do func(context.Context) error) Outcome {
	if _, ok := p.charge.Policy(); !ok {
		return Failed{Summary: shelllocale.T("launcher-power-charge-gone"), Err: errChargeGone}
	}
	ctx, cancel := context.WithTimeout(ctx, controlTimeout)
	defer cancel()
	if err := do(ctx); err != nil {
		return failed(title, err)
	}
	return Close{}
}

// logRead logs a source's failed read of what, unless the panel closed
// under it.
func logRead(ctx context.Context, what string, err error) {
	if ctx.Err() == nil {
		log.Printf("launcher: read %s: %v", what, err)
	}
}

// The targets gone since they were listed.
var (
	errProfileGone = errors.New("lys-power no longer offers the power profile")
	errChargeGone  = errors.New("lys-power no longer manages the battery's charge")
)

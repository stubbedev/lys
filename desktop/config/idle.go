package config

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/service/idle/idlepolicy"
	"github.com/stubbedev/lys/lib/jsontype"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/wallclock"
)

// IdleConfig is the idle section: the shell's built-in idle policy.
//
// Built-in idle policy: keyboard backlight off, dim, lock, screens off,
// suspend, lock before sleep.
//
// Each stage runs after the session has been idle for its timeout, with
// separate timeouts on AC and on battery.
//
// A video, a game, an app that asks for it and the `idle-inhibit` module
// hold every stage. Set `enable: false` to leave idle to swayidle or
// hypridle.
type IdleConfig struct {
	// Run the built-in idle policy. Turn it off when swayidle or hypridle
	// handles idle, so the two do not both act.
	Enable bool `cfg:"enable"`
	// Idle time before the keyboard backlight turns off. The next input
	// turns it back on. It stays off while lys-power's automatic brightness
	// finds the room bright.
	KeyboardBacklight IdleTimeouts `cfg:"keyboard-backlight"`
	// Idle time before the backlights dim.
	Dim IdleTimeouts `cfg:"dim"`
	// Look through the camera for a face before dimming. A face postpones
	// the dim, three times at most. The picture is never kept or sent, and
	// the camera is left alone while the session is locked or an app uses it.
	Attention IdleAttention `cfg:"attention"`
	// Share of its level, in percent, a dimmed backlight keeps. Input
	// restores the exact level it had.
	DimPercent IdleDimPercent `cfg:"dim-percent"`
	// Idle time before the session locks (through logind, which starts the
	// lock screen).
	Lock IdleTimeouts `cfg:"lock"`
	// Idle time before the outputs power off. Input powers them back on.
	ScreenOff IdleTimeouts `cfg:"screen-off"`
	// Idle time before the system sleeps.
	Suspend IdleTimeouts `cfg:"suspend"`
	// How the session sleeps, through logind: the suspend stage, the power
	// menu's Suspend and lys-wm's lid close, which follows a change at
	// once unless lys-wm's `lid_action` names another sleep.
	SuspendAction SleepAction `cfg:"suspend-action"`
	// Lock the session before the system sleeps, and hold the sleep until
	// the lock screen is up. With another locker, set
	// `login.lock.external-confirms` if it tells logind that it locked.
	LockBeforeSleep bool `cfg:"lock-before-sleep"`
}

// IdleTimeouts is a stage's timeout on each power source.
//
// Idle timeouts on AC and on battery.
type IdleTimeouts struct {
	// Timeout on AC power.
	AC IdleTimeout `cfg:"ac"`
	// Timeout on battery.
	Battery IdleTimeout `cfg:"battery"`
}

// DefaultsIdle returns the schema defaults.
func DefaultsIdle() IdleConfig {
	return IdleConfig{
		Enable:            true,
		KeyboardBacklight: IdleTimeouts{AC: mustIdleTimeout("never"), Battery: mustIdleTimeout("1m")},
		Dim:               IdleTimeouts{AC: mustIdleTimeout("4m"), Battery: mustIdleTimeout("2m")},
		DimPercent:        mustIdleDimPercent(30),
		Lock:              IdleTimeouts{AC: mustIdleTimeout("5m"), Battery: mustIdleTimeout("3m")},
		ScreenOff:         IdleTimeouts{AC: mustIdleTimeout("10m"), Battery: mustIdleTimeout("5m")},
		Suspend:           IdleTimeouts{AC: mustIdleTimeout("never"), Battery: mustIdleTimeout("15m")},
		Attention:         IdleAttentionOff,
		SuspendAction:     SleepActionAuto,
		LockBeforeSleep:   true,
	}
}

// Policy is the section as the idle service runs it beside the locking that
// lock configures.
func (c IdleConfig) Policy(lock LoginLockConfig) idlepolicy.Policy {
	var p idlepolicy.Policy
	p.Timeouts[idlepolicy.KeyboardBacklight] = c.KeyboardBacklight.timeouts()
	p.Timeouts[idlepolicy.Dim] = c.Dim.timeouts()
	p.Timeouts[idlepolicy.Lock] = c.Lock.timeouts()
	p.Timeouts[idlepolicy.ScreenOff] = c.ScreenOff.timeouts()
	p.Timeouts[idlepolicy.Suspend] = c.Suspend.timeouts()
	p.Sleep = c.SuspendAction.PowerAction()
	p.DimPercent = c.DimPercent.share
	p.SleepLock = c.sleepLock(lock)
	p.Attention = c.Attention.attention()
	return p
}

func (c IdleConfig) sleepLock(lock LoginLockConfig) idlepolicy.SleepLock {
	switch {
	case !c.LockBeforeSleep:
		return idlepolicy.SleepAsIs
	case lock.Enabled, lock.ExternalConfirms:
		return idlepolicy.SleepAwaitsLock
	default:
		return idlepolicy.SleepAsksForLock
	}
}

func (t IdleTimeouts) timeouts() idlepolicy.Timeouts {
	return idlepolicy.Timeouts{AC: t.AC.timeout, Battery: t.Battery.timeout}
}

// SleepAction is how the system sleeps.
//
// A sleep logind offers, named as its HandleLidSwitch and IdleAction name it.
type SleepAction string

// SleepAction values.
const (
	// Suspend, then hibernate where logind allows it without asking, else suspend.
	SleepActionAuto SleepAction = "auto"
	// Suspend to RAM.
	SleepActionSuspend SleepAction = "suspend"
	// Hibernate to disk.
	SleepActionHibernate SleepAction = "hibernate"
	// Suspend to RAM and disk at once; a power loss resumes from disk.
	SleepActionHybridSleep SleepAction = "hybrid-sleep"
	// Suspend, then hibernate after logind's HibernateDelaySec.
	SleepActionSuspendThenHibernate SleepAction = "suspend-then-hibernate"
)

func (SleepAction) variants() []string {
	return names(SleepActionAuto, SleepActionSuspend, SleepActionHibernate, SleepActionHybridSleep, SleepActionSuspendThenHibernate)
}

// PowerAction is the logind sleep the action names.
func (a SleepAction) PowerAction() logind.PowerAction {
	switch a {
	case SleepActionAuto:
		return logind.AutoSleep
	case SleepActionSuspend:
		return logind.Suspend
	case SleepActionHibernate:
		return logind.Hibernate
	case SleepActionHybridSleep:
		return logind.HybridSleep
	case SleepActionSuspendThenHibernate:
		return logind.SuspendThenHibernate
	}
	panic(fmt.Sprintf("config: sleep action %q has no logind sleep", a))
}

// IdleAttention is whether a camera check runs before the dim.
//
// What a look through the camera before the dim may change.
type IdleAttention string

// IdleAttention values.
const (
	// No check: the dim runs at its idle time.
	IdleAttentionOff IdleAttention = "off"
	// A face turned to the screen postpones the dim.
	IdleAttentionPostponeDim IdleAttention = "postpone-dim"
	// A face postpones the dim; nobody there brings the lock and screen-off within 30s.
	IdleAttentionSoonerWhenAbsent IdleAttention = "sooner-when-absent"
)

func (IdleAttention) variants() []string {
	return names(IdleAttentionOff, IdleAttentionPostponeDim, IdleAttentionSoonerWhenAbsent)
}

func (a IdleAttention) attention() idlepolicy.Attention {
	switch a {
	case IdleAttentionOff:
		return idlepolicy.AttentionOff
	case IdleAttentionPostponeDim:
		return idlepolicy.AttentionPostpone
	case IdleAttentionSoonerWhenAbsent:
		return idlepolicy.AttentionSooner
	}
	panic(fmt.Sprintf("config: idle attention %q has no policy", a))
}

// IdleNever is the spelling of a stage that does not run.
const IdleNever = "never"

// IdleTimeout is a stage's idle time, refused at load outside the range
// the compositor's idle notification counts rather than clamped.
//
// Idle time as a duration (`90s`, `5m`, `1h30m`) from 1s up, or `never`.
type IdleTimeout struct{ timeout idlepolicy.Timeout }

func parseIdleTimeout(raw string) (IdleTimeout, error) {
	if raw == IdleNever {
		return IdleTimeout{timeout: idlepolicy.Never}, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return IdleTimeout{}, fmt.Errorf("idle timeout %q: want a duration such as 5m, or %s: %w", raw, IdleNever, err)
	}
	t, err := idlepolicy.NewTimeout(d)
	if err != nil {
		return IdleTimeout{}, err
	}
	return IdleTimeout{timeout: t}, nil
}

func mustIdleTimeout(raw string) IdleTimeout {
	t, err := parseIdleTimeout(raw)
	if err != nil {
		panic(err)
	}
	return t
}

// Timeout is the validated timeout.
func (t IdleTimeout) Timeout() idlepolicy.Timeout { return t.timeout }

// UnmarshalConfig implements Unmarshaler.
func (t *IdleTimeout) UnmarshalConfig(v any) error {
	raw, ok := v.(string)
	if !ok {
		return fmt.Errorf("idle timeout: want a string such as 5m or %s, got %T", IdleNever, v)
	}
	parsed, err := parseIdleTimeout(raw)
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

// MarshalConfig implements Marshaler.
func (t IdleTimeout) MarshalConfig() any {
	d, ok := t.timeout.After()
	if !ok {
		return IdleNever
	}
	return wallclock.FormatDuration(d)
}

func (IdleTimeout) configSchema(*schemaGen) Schema {
	return Schema{
		Description: typeDoc(typeOf[IdleTimeout]()),
		Type:        jsontype.String,
		Pattern:     `^(never|([0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h))+)$`,
	}
}

// IdleDimPercent is the share of its level a dimmed backlight keeps.
//
// Percentage from 1 to 100.
type IdleDimPercent struct{ share idlepolicy.DimPercent }

func mustIdleDimPercent(percent int64) IdleDimPercent {
	d, err := idlepolicy.NewDimPercent(percent)
	if err != nil {
		panic(err)
	}
	return IdleDimPercent{share: d}
}

// UnmarshalConfig implements Unmarshaler.
func (d *IdleDimPercent) UnmarshalConfig(v any) error {
	percent, err := decodeInteger[int64](v)
	if err != nil {
		return err
	}
	share, err := idlepolicy.NewDimPercent(percent)
	if err != nil {
		return err
	}
	d.share = share
	return nil
}

// MarshalConfig implements Marshaler.
func (d IdleDimPercent) MarshalConfig() any { return int64(d.share.Percent()) }

func (IdleDimPercent) configSchema(*schemaGen) Schema {
	return rangedSchema(typeOf[IdleDimPercent](), int64(1), int64(100))
}

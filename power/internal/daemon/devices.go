package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/devicepower"
	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/internal/wakesource"
)

var ErrNoBus = errors.New("without the system bus, TLP, auto-cpufreq and tuned cannot be ruled out")

type DeviceState struct {
	Source    supply.Source
	Rivals    []devicepower.Rival
	Decisions []devicepower.Decision
}

// PlanDevices is what the device power policy of cfg wants for source.
func PlanDevices(ctx context.Context, cfg config.Config, conn *dbus.Conn, source supply.Source) (DeviceState, error) {
	rivals, err := rivalsOn(ctx, conn)
	if err != nil {
		return DeviceState{Source: source}, err
	}
	state := DeviceState{Source: source, Rivals: rivals}
	err = withRadio(func(radio devicepower.Radio) error {
		inv, err := devicepower.Survey(devicepower.Sysfs{Root: cfg.SysDir}, radio)
		if err != nil {
			return err
		}
		state.Decisions = devicepower.Plan(inv, source, rivals, cfg.Devices)
		return nil
	})
	return state, err
}

// DevicePower applies a device power policy.
type DevicePower struct {
	cfg   config.Config
	conn  *dbus.Conn
	log   *slog.Logger
	radio func(func(devicepower.Radio) error) error
}

// NewDevicePower follows cfg's device power policy, after asking conn
// whether another power manager runs, and logs what it set to log.
func NewDevicePower(cfg config.Config, conn *dbus.Conn, log *slog.Logger) DevicePower {
	return DevicePower{cfg: cfg, conn: conn, log: log, radio: withRadio}
}

// Apply applies the policy for source.
func (d DevicePower) Apply(ctx context.Context, source supply.Source) error {
	_, err := d.apply(ctx, source, everything[deviceKnob]())
	return err
}

type deviceKnob struct {
	kind    devicepower.Kind
	subject string
}

func knobOf(d devicepower.Decision) deviceKnob { return deviceKnob{kind: d.Kind, subject: d.Subject} }

// apply sets the knobs of todo and returns those to try again. Nothing is
// tried again without the bus, which is dialled once.
func (d DevicePower) apply(ctx context.Context, source supply.Source, todo remaining[deviceKnob]) (remaining[deviceKnob], error) {
	var none remaining[deviceKnob]
	if d.cfg.Devices.Mode == devicepower.ModeOff || source == supply.NoBattery {
		return none, nil
	}
	rivals, err := rivalsOn(ctx, d.conn)
	if errors.Is(err, ErrNoBus) {
		return none, err
	}
	if err != nil {
		return todo, err
	}
	if len(rivals) > 0 {
		d.log.Info("device power left alone: another power manager is active", "rivals", rivals)
		return none, nil
	}
	left := todo
	err = d.radio(func(radio devicepower.Radio) error {
		inv, err := devicepower.Survey(devicepower.Sysfs{Root: d.cfg.SysDir}, radio)
		if err != nil {
			return err
		}
		plan := slices.DeleteFunc(devicepower.Plan(inv, source, rivals, d.cfg.Devices), func(d devicepower.Decision) bool { return !todo.has(knobOf(d)) })
		applied, err := devicepower.Apply(plan, radio)
		left = only(applied.Failed, knobOf)
		if len(applied.Written) > 0 {
			d.log.Info("device power", "source", source, "set", describe(applied.Written))
		}
		for _, refused := range applied.Refused {
			d.log.Info("device power: the kernel keeps its value", "err", refused)
		}
		if err != nil {
			return fmt.Errorf("applying device power for %s: %w", source, err)
		}
		return nil
	})
	return left, err
}

// remaining is what a change of power source still has to set: everything,
// or the parts that failed; its zero is nothing.
type remaining[K comparable] struct {
	all   bool
	parts map[K]bool
}

func everything[K comparable]() remaining[K] { return remaining[K]{all: true} }

func only[T any, K comparable](failed []T, key func(T) K) remaining[K] {
	parts := make(map[K]bool, len(failed))
	for _, f := range failed {
		parts[key(f)] = true
	}
	return remaining[K]{parts: parts}
}

func (r remaining[K]) has(k K) bool { return r.all || r.parts[k] }

func (r remaining[K]) any() bool { return r.all || len(r.parts) > 0 }

// deviceFollower applies the device power and USB wake policies when the
// source changes, and what of them failed again each time it follows. at is
// the source they were last applied for, none before the first.
type deviceFollower struct {
	power     DevicePower
	wake      USBWake
	at        supply.Source
	powerLeft remaining[deviceKnob]
	wakeLeft  remaining[string]
}

func (f *deviceFollower) follow(ctx context.Context, source supply.Source) (retry bool) {
	if source != f.at {
		f.at, f.powerLeft, f.wakeLeft = source, everything[deviceKnob](), everything[string]()
	}
	log := f.power.log
	var err error
	if f.powerLeft.any() {
		if f.powerLeft, err = f.power.apply(ctx, source, f.powerLeft); err != nil {
			log.Error("device power", "err", err)
		}
	}
	if f.wakeLeft.any() {
		var written []wakesource.Change
		written, f.wakeLeft, err = f.wake.apply(source, f.wakeLeft)
		for _, c := range written {
			log.Info("USB wake", "device", c.Device.Name, "product", c.Device.Product, "wakeup", c.Want)
		}
		if err != nil {
			log.Error("USB wake", "err", err)
		}
	}
	return f.powerLeft.any() || f.wakeLeft.any()
}

// USBWake keeps removable USB devices from waking the machine on battery,
// when the user opted in, and gives wakeup back on AC to the devices it
// took it from.
type USBWake struct {
	mode  wakesource.Mode
	sys   wakesource.Sysfs
	taken map[string]bool
}

// newUSBWake follows cfg's USB wake policy.
func newUSBWake(cfg config.Config) USBWake {
	return USBWake{mode: cfg.USBWake, sys: wakesource.Sysfs{Root: cfg.SysDir, Proc: cfg.ProcDir}, taken: map[string]bool{}}
}

// apply sets the devices of todo, by sysfs path, and returns what it wrote
// and those to try again.
func (w USBWake) apply(source supply.Source, todo remaining[string]) ([]wakesource.Change, remaining[string], error) {
	if w.mode == wakesource.ModeKeep {
		return nil, remaining[string]{}, nil
	}
	usb, err := w.sys.USB()
	if err != nil {
		return nil, todo, fmt.Errorf("listing the USB wake sources: %w", err)
	}
	changes := wakesource.Restore(usb, w.taken)
	if source == supply.OnBattery {
		changes = wakesource.Plan(usb, w.mode, source)
	}
	written, failed, err := wakesource.Apply(slices.DeleteFunc(changes, func(c wakesource.Change) bool { return !todo.has(c.Device.Path) }))
	for _, c := range written {
		if source == supply.OnBattery {
			w.taken[c.Device.Path] = true
		} else {
			delete(w.taken, c.Device.Path)
		}
	}
	return written, only(failed, func(c wakesource.Change) string { return c.Device.Path }), err
}

func describe(ds []devicepower.Decision) string {
	parts := make([]string, len(ds))
	for i, d := range ds {
		parts[i] = fmt.Sprintf("%s %s=%s", d.Kind, d.Subject, d.Want)
	}
	return strings.Join(parts, "; ")
}

func rivalsOn(ctx context.Context, conn *dbus.Conn) ([]devicepower.Rival, error) {
	if conn == nil {
		return nil, ErrNoBus
	}
	ctx, cancel := context.WithTimeout(ctx, config.BusTimeout)
	defer cancel()
	return devicepower.ActiveRivals(ctx, conn)
}

func withRadio(fn func(devicepower.Radio) error) error {
	nl, err := devicepower.DialNL80211()
	if errors.Is(err, devicepower.ErrNoWiFi) {
		return fn(nil)
	}
	if err != nil {
		return err
	}
	return errors.Join(fn(nl), nl.Close())
}

package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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

func PlanDevices(ctx context.Context, cfg config.Config, conn *dbus.Conn) (DeviceState, error) {
	source, err := supply.Supply{Dir: cfg.SupplyDir}.Source()
	if err != nil {
		return DeviceState{}, err
	}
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

// DevicePower applies the device power policy of Cfg, after asking Conn
// whether another power manager runs, and logs what it set to Log.
type DevicePower struct {
	Cfg  config.Config
	Conn *dbus.Conn
	Log  *slog.Logger
}

// Apply applies the policy for source.
func (d DevicePower) Apply(ctx context.Context, source supply.Source) error {
	if d.Cfg.Devices.Mode == devicepower.ModeOff || source == supply.NoBattery {
		return nil
	}
	rivals, err := rivalsOn(ctx, d.Conn)
	if err != nil {
		return err
	}
	if len(rivals) > 0 {
		d.Log.Info("device power left alone: another power manager is active", "rivals", rivals)
		return nil
	}
	return withRadio(func(radio devicepower.Radio) error {
		inv, err := devicepower.Survey(devicepower.Sysfs{Root: d.Cfg.SysDir}, radio)
		if err != nil {
			return err
		}
		applied, err := devicepower.Apply(devicepower.Plan(inv, source, rivals, d.Cfg.Devices), radio)
		if len(applied.Written) > 0 {
			d.Log.Info("device power", "source", source, "set", describe(applied.Written))
		}
		for _, refused := range applied.Refused {
			d.Log.Info("device power: the kernel keeps its value", "err", refused)
		}
		if err != nil {
			return fmt.Errorf("applying device power for %s: %w", source, err)
		}
		return nil
	})
}

type deviceFollower struct {
	power   DevicePower
	wake    USBWake
	at      supply.Source
	applied bool
}

// USBWake keeps removable USB devices from waking the machine on battery,
// when the user opted in, and gives wakeup back on AC to the devices it
// took it from.
type USBWake struct {
	mode  wakesource.Mode
	sys   wakesource.Sysfs
	taken map[string]bool
}

// NewUSBWake follows cfg's USB wake policy.
func NewUSBWake(cfg config.Config) USBWake {
	return USBWake{mode: cfg.USBWake, sys: wakesource.Sysfs{Root: cfg.SysDir, Proc: cfg.ProcDir}, taken: map[string]bool{}}
}

// Follow applies the policy for source and returns what it changed.
func (w USBWake) Follow(source supply.Source) ([]wakesource.Change, error) {
	if w.mode == wakesource.ModeKeep {
		return nil, nil
	}
	usb, err := w.sys.USB()
	if err != nil {
		return nil, fmt.Errorf("listing the USB wake sources: %w", err)
	}
	changes := wakesource.Restore(usb, w.taken)
	if source == supply.OnBattery {
		changes = wakesource.Plan(usb, w.mode, source)
	}
	err = wakesource.Apply(changes)
	for _, c := range changes {
		if source == supply.OnBattery {
			w.taken[c.Device.Path] = true
		} else {
			delete(w.taken, c.Device.Path)
		}
	}
	return changes, err
}

func (f *deviceFollower) follow(ctx context.Context) {
	source, err := supply.Supply{Dir: f.power.Cfg.SupplyDir}.Source()
	if err != nil {
		f.power.Log.Error("reading the power source for device power", "err", err)
		return
	}
	if f.applied && source == f.at {
		return
	}
	f.at, f.applied = source, true
	if err := f.power.Apply(ctx, source); err != nil {
		f.power.Log.Error("device power", "err", err)
	}
	changes, err := f.wake.Follow(source)
	for _, c := range changes {
		f.power.Log.Info("USB wake", "device", c.Device.Name, "product", c.Device.Product, "wakeup", c.Want)
	}
	if err != nil {
		f.power.Log.Error("USB wake", "err", err)
	}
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

package daemon

import (
	"context"
	"sync"

	"github.com/stubbedev/lys/power/device"
	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/internal/wakesource"
)

// survey answers dev.stubbe.lys.Device1 from sysfs, one caller at a time:
// any user may ask, and each answer reads every device.
type survey struct {
	cfg   config.Config
	power DevicePower
	mu    sync.Mutex
}

func (s *survey) Knobs(ctx context.Context) (device.Knobs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	supplies, err := supply.Supply{Dir: s.cfg.SupplyDir}.Read()
	if err != nil {
		return device.Knobs{}, err
	}
	state, err := s.power.Plan(ctx, supplies.Source())
	if err != nil {
		return device.Knobs{}, err
	}
	knobs := device.Knobs{Mode: s.cfg.Devices.Mode, Rivals: state.Rivals, Knobs: make([]device.Knob, len(state.Decisions))}
	for i, d := range state.Decisions {
		knobs.Knobs[i] = device.Knob{Kind: d.Kind, Subject: d.Subject, Current: string(d.Current), Want: string(d.Want), Reason: d.Reason}
	}
	return knobs, nil
}

func (s *survey) WakeSources(context.Context) (device.WakeSources, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sys := wakesource.Sysfs{Root: s.cfg.SysDir, Proc: s.cfg.ProcDir}
	acpi, err := sys.ACPI()
	if err != nil {
		return device.WakeSources{}, err
	}
	usb, err := sys.USB()
	if err != nil {
		return device.WakeSources{}, err
	}
	return device.WakeSources{USB: s.cfg.USBWake, Sources: wakesource.Enabled(acpi, usb)}, nil
}

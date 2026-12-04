// Package batterysource is the bar's batteries, line power and
// peripherals over the system bus: the sample UPower took, rather than a
// read of the kernel's power-supply class per consumer. UPower's poller is
// the one reader of the ACPI embedded controller's attributes there, and a
// change reaches the bar as a PropertiesChanged instead of another poll.
package batterysource

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/service/powersupply"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/upower"
)

// Source reads the machine's power supply from UPower on the connection
// it was given.
type Source struct {
	client *upower.Client
}

var _ powersupply.Source = (*Source)(nil)

// New reads UPower over conn, which stays the caller's; a nil conn is a
// source that reports no battery at all.
func New(conn *dbus.Conn) *Source { return &Source{client: upower.New(conn)} }

// Read returns the machine's batteries as one. A bus with no UPower, or
// none at all, has no battery to report: the device is absent and its
// state unknown rather than a level of its own.
func (s *Source) Read(ctx context.Context) (powersupply.Device, error) {
	devices, err := s.devices(ctx)
	if err != nil {
		return powersupply.Device{}, err
	}
	return system(devices), nil
}

// Peripherals lists the devices with a battery of their own, by name.
func (s *Source) Peripherals(ctx context.Context) ([]powersupply.Peripheral, error) {
	devices, err := s.devices(ctx)
	if err != nil {
		return nil, err
	}
	return peripherals(devices), nil
}

// Subscribe ticks per change of any power source UPower reports.
func (s *Source) Subscribe(ctx context.Context) (<-chan struct{}, func() error, error) {
	return s.client.Subscribe(ctx)
}

// SubscribePeripherals ticks per change of any power source UPower
// reports, the peripherals among them.
func (s *Source) SubscribePeripherals(ctx context.Context) (<-chan struct{}, func() error, error) {
	return s.client.Subscribe(ctx)
}

// devices is what UPower reports, or none when it is not on the bus.
func (s *Source) devices(ctx context.Context) ([]upower.Device, error) {
	devices, err := s.client.Devices(ctx)
	if errors.Is(err, upower.ErrUnavailable) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return devices, nil
}

// batteries are the sources powering the machine.
func batteries(devices []upower.Device) []upower.Device {
	return slices.DeleteFunc(slices.Clone(devices), func(d upower.Device) bool {
		return d.Type != upower.KindBattery || !d.PowerSupply || !d.IsPresent
	})
}

// system is the machine's batteries as one, as the bar shows a laptop
// with two: their levels and rates added up.
func system(devices []upower.Device) powersupply.Device {
	cells := batteries(devices)
	if len(cells) == 0 {
		return powersupply.Device{}
	}
	out := powersupply.Device{IsPresent: true}
	var percent, design float64
	for _, c := range cells {
		out.Energy += c.Energy
		out.EnergyFull += c.EnergyFull
		out.EnergyRate += abs(c.EnergyRate)
		design += c.EnergyFullDesign
		percent += c.Percentage
		out.ChargeCycles = max(out.ChargeCycles, c.ChargeCycles)
	}
	out.Percentage = percent / float64(len(cells))
	if len(cells) > 1 && out.EnergyFull > 0 {
		out.Percentage = min(100, out.Energy*100/out.EnergyFull)
	}
	if design > 0 && out.EnergyFull > 0 {
		out.Capacity = min(100, out.EnergyFull*100/design)
	}
	out.State = statesOf(cells)
	out.TimeToEmpty, out.TimeToFull = times(cells, out)
	out.WarningLevel = systemWarning(out.State, out.Percentage)
	return out
}

// times are how long the batteries last and how long they take to fill:
// from their energy and rate, or else from what UPower reported for them.
func times(cells []upower.Device, out powersupply.Device) (empty, full time.Duration) {
	if out.EnergyRate > 0 {
		switch out.State {
		case powersupply.StateDischarging:
			return hours(out.Energy / out.EnergyRate), 0
		case powersupply.StateCharging:
			return 0, hours(max(0, out.EnergyFull-out.Energy) / out.EnergyRate)
		}
	}
	return cells[0].TimeToEmpty, cells[0].TimeToFull
}

func hours(h float64) time.Duration {
	return time.Duration(h * float64(time.Hour)).Round(time.Second)
}

// statesOf is the batteries' state as one: charging if any charges,
// discharging if any discharges, full only when every one is.
func statesOf(cells []upower.Device) powersupply.DeviceState {
	has := func(state powersupply.DeviceState) bool {
		return slices.ContainsFunc(cells, func(c upower.Device) bool { return states[c.State] == state })
	}
	switch {
	case has(powersupply.StateCharging):
		return powersupply.StateCharging
	case has(powersupply.StateDischarging):
		return powersupply.StateDischarging
	case !slices.ContainsFunc(cells, func(c upower.Device) bool { return states[c.State] != powersupply.StateFullyCharged }):
		return powersupply.StateFullyCharged
	case has(powersupply.StatePendingCharge):
		return powersupply.StatePendingCharge
	}
	return powersupply.StateUnknown
}

// states is what UPower's states are to the bar. An empty battery is one
// running down; a battery told it will discharge has not started.
var states = map[upower.State]powersupply.DeviceState{
	upower.StateUnknown:          powersupply.StateUnknown,
	upower.StateCharging:         powersupply.StateCharging,
	upower.StateDischarging:      powersupply.StateDischarging,
	upower.StateEmpty:            powersupply.StateDischarging,
	upower.StateFullyCharged:     powersupply.StateFullyCharged,
	upower.StatePendingCharge:    powersupply.StatePendingCharge,
	upower.StatePendingDischarge: powersupply.StateUnknown,
}

// peripherals are the devices with a battery of their own, by name.
func peripherals(devices []upower.Device) []powersupply.Peripheral {
	out := make([]powersupply.Peripheral, 0, len(devices))
	for _, d := range devices {
		kind, known := kinds[d.Type]
		if !known || d.PowerSupply || !d.IsPresent {
			continue
		}
		percentage, ok := level(d)
		if !ok {
			continue
		}
		state := states[d.State]
		out = append(out, powersupply.Peripheral{
			Name: d.NativePath, Kind: kind, Model: d.Model, Percentage: percentage, State: state,
			WarningLevel: peripheralWarning(state, percentage),
		})
	}
	slices.SortFunc(out, func(a, b powersupply.Peripheral) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// kinds are UPower's peripheral kinds as the bar names them.
var kinds = map[upower.Kind]powersupply.DeviceKind{
	upower.KindMouse:       powersupply.KindMouse,
	upower.KindKeyboard:    powersupply.KindKeyboard,
	upower.KindTouchpad:    powersupply.KindTouchpad,
	upower.KindGamingInput: powersupply.KindGamingInput,
	upower.KindPen:         powersupply.KindPen,
}

// levels are UPower's coarse levels as percentages, the same ones the
// kernel's capacity_level names.
var levels = map[upower.Level]float64{
	upower.LevelFull:     100,
	upower.LevelHigh:     70,
	upower.LevelNormal:   55,
	upower.LevelLow:      10,
	upower.LevelCritical: 5,
}

// level is how full a peripheral's battery is: its coarse level where it
// reports one, else its percentage.
func level(d upower.Device) (float64, bool) {
	if percentage, ok := levels[d.Level]; ok {
		return percentage, true
	}
	return d.Percentage, d.Percentage > 0
}

// systemWarning is how close the machine's battery is to empty, by the
// bar's own thresholds.
func systemWarning(state powersupply.DeviceState, percentage float64) powersupply.WarningLevel {
	if state != powersupply.StateDischarging {
		return powersupply.WarningNone
	}
	if percentage <= powersupply.PercentageAction {
		return powersupply.WarningAction
	}
	return peripheralWarning(state, percentage)
}

// peripheralWarning is how close a battery is to empty: none while it
// charges, and under the bar's own thresholds.
func peripheralWarning(state powersupply.DeviceState, percentage float64) powersupply.WarningLevel {
	switch {
	case state == powersupply.StateCharging || state == powersupply.StateFullyCharged:
		return powersupply.WarningNone
	case percentage <= powersupply.PercentageCritical:
		return powersupply.WarningCritical
	case percentage <= powersupply.PercentageLow:
		return powersupply.WarningLow
	}
	return powersupply.WarningNone
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// Package powersupply is the battery sample the bar, its dropdown and the
// battery alerts read, and how close that sample is to empty: Warning is the
// level UPower publishes for it, which `upower.conf` sets. What the sample
// says is UPower's to read: this package reads nothing of the kernel's
// power_supply class.
package powersupply

import (
	"context"
	"time"

	"github.com/stubbedev/lys/lib/upower"
)

// DeviceState is what a battery is doing.
type DeviceState uint8

// Device states, as UPower's states are mapped to them.
const (
	StateUnknown DeviceState = iota
	StateCharging
	StateDischarging
	StateFullyCharged
	// StatePendingCharge is a battery on AC that does not charge: held
	// under a charge limit.
	StatePendingCharge
)

// WarningLevel is how close a battery is to empty.
type WarningLevel uint8

// Warning levels.
const (
	WarningNone WarningLevel = iota
	WarningLow
	WarningCritical
	// WarningAction is the machine's batteries about to run out.
	WarningAction
)

// Warning is how close a battery is to empty at the thresholds the system
// publishes: UPower's WarningLevel for it, which `upower.conf` sets. Batteries
// as one warn at the worst of their levels, a machine being as close to empty
// as its emptiest battery.
func Warning(levels ...upower.WarningLevel) WarningLevel {
	worst := WarningNone
	for _, level := range levels {
		worst = max(worst, barWarning[level])
	}
	return worst
}

// barWarning is UPower's levels as the bar's: a battery discharging above
// every threshold, and one UPower knows no level of, warn at none.
var barWarning = map[upower.WarningLevel]WarningLevel{
	upower.WarningLow:      WarningLow,
	upower.WarningCritical: WarningCritical,
	upower.WarningAction:   WarningAction,
}

// Low reports Low, Critical, or Action: the levels the dropdown flags.
func (w WarningLevel) Low() bool { return w != WarningNone }

// Rank orders the levels a battery alert follows: 0 for none, 1 for
// Low, 2 for Critical and Action.
func (w WarningLevel) Rank() uint8 {
	switch w {
	case WarningLow:
		return 1
	case WarningCritical, WarningAction:
		return 2
	}
	return 0
}

// Device is the machine's batteries as one.
type Device struct {
	Percentage  float64
	State       DeviceState
	TimeToEmpty time.Duration
	TimeToFull  time.Duration
	// IsPresent is a battery in its bay.
	IsPresent bool
	// EnergyRate is the charge or discharge rate in watts.
	EnergyRate float64
	// Energy and EnergyFull are watt-hours now and at full charge.
	Energy     float64
	EnergyFull float64
	// Capacity is the health percentage (full against design); 0 when
	// unknown.
	Capacity float64
	// ChargeCycles is the charge cycle count; 0 when unknown.
	ChargeCycles uint32
	// WarningLevel is how close the batteries are to empty, as Warning
	// reads the system's levels; none from a source that has no
	// thresholds of its own.
	WarningLevel WarningLevel
}

// DeviceKind is what a peripheral is.
type DeviceKind uint8

// Device kinds, in the order a device with several inputs is named by: a
// mouse with macro keys is a mouse.
const (
	KindUnknown DeviceKind = iota
	KindKeyboard
	KindMouse
	KindTouchpad
	KindGamingInput
	KindPen
)

// Peripheral is a device with a battery that does not power the
// machine.
type Peripheral struct {
	// Name is the device's name where it lives outside UPower: the
	// supply's name in the kernel's class.
	Name       string
	Kind       DeviceKind
	Model      string
	Percentage float64
	State      DeviceState
	// WarningLevel is how close the battery is to empty, as Warning reads
	// the system's level for it; none from a source that has no thresholds
	// of its own.
	WarningLevel WarningLevel
}

// Source is what the bar module, its dropdown and the battery alerts
// read; tests swap in a fake.
type Source interface {
	// Read returns the machine's batteries.
	Read(ctx context.Context) (Device, error)
	// Subscribe ticks per change to what Read returns. The returned
	// stop function unsubscribes and returns once it has; the channel
	// closes then, or on ctx completion.
	Subscribe(ctx context.Context) (<-chan struct{}, func() error, error)
	// Peripherals returns the peripherals, ordered by name.
	Peripherals(ctx context.Context) ([]Peripheral, error)
	// SubscribePeripherals ticks per change to what Peripherals
	// returns.
	SubscribePeripherals(ctx context.Context) (<-chan struct{}, func() error, error)
}

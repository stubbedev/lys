// Package powersupply is the battery sample the bar, its dropdown and the
// battery alerts read, and how close that sample is to empty: Warning is the
// level UPower publishes for it, which `upower.conf` sets. What the sample
// says is UPower's to read; what this package reads itself is the kernel's
// power_supply class, and only for lys-power: whether a mains source is
// online, and which of the batteries power the machine.
package powersupply

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/upower"
)

// Dir is where the kernel lists its power supplies.
const Dir = "/sys/class/power_supply"

var (
	// ErrMissing is an attribute a supply must have and does not.
	ErrMissing = errors.New("powersupply: attribute missing")
	// ErrMalformed is an attribute whose value the kernel never writes.
	ErrMalformed = errors.New("powersupply: attribute malformed")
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
	// supply's name under Dir.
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

type supplyType uint8

const (
	typeOther supplyType = iota
	typeBattery
	typeMains
)

var supplyTypes = map[string]supplyType{
	"Battery": typeBattery,
	"Mains":   typeMains,
	"USB":     typeMains,
}

type supply struct {
	name, dir string
}

func (s supply) path(attr string) string { return filepath.Join(s.dir, attr) }

func (s supply) text(attr string) (string, error) {
	raw, err := os.ReadFile(s.path(attr))
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: %s", ErrMissing, s.path(attr))
	}
	if err != nil {
		return "", fmt.Errorf("powersupply: read %s: %w", s.path(attr), err)
	}
	return strings.TrimSpace(string(raw)), nil
}

func (s supply) optionalText(attr string) (string, bool, error) {
	v, err := s.text(attr)
	if errors.Is(err, ErrMissing) {
		return "", false, nil
	}
	return v, err == nil, err
}

func (s supply) optionalInt(attr string) (int64, bool, error) {
	raw, ok, err := s.optionalText(attr)
	if !ok {
		return 0, false, err
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("%w: %s is %q", ErrMalformed, s.path(attr), raw)
	}
	return v, true, nil
}

func (s supply) kind() (supplyType, error) {
	raw, err := s.text("type")
	if err != nil {
		return typeOther, err
	}
	return supplyTypes[raw], nil
}

func (s supply) present() (bool, error) {
	v, ok, err := s.optionalInt("present")
	return !ok || v != 0, err
}

func (s supply) online() (bool, error) {
	v, _, err := s.optionalInt("online")
	return v == 1, err
}

// powersSystem says whether a battery powers the machine: the kernel's
// scope is Device for a peripheral's and absent or System otherwise.
func (s supply) powersSystem() (bool, error) {
	scope, _, err := s.optionalText("scope")
	return scope != "Device", err
}

// supplies lists what dir holds.
func supplies(dir string) ([]supply, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("powersupply: list %s: %w", dir, err)
	}
	out := make([]supply, 0, len(entries))
	for _, e := range entries {
		out = append(out, supply{name: e.Name(), dir: filepath.Join(dir, e.Name())})
	}
	return out, nil
}

// SystemBatteries names the batteries under dir that power the
// machine, in directory order: present, and not a peripheral's.
func SystemBatteries(dir string) ([]string, error) {
	list, err := supplies(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, s := range list {
		ok, err := s.systemBattery()
		if err != nil {
			return nil, err
		}
		if ok {
			names = append(names, s.name)
		}
	}
	return names, nil
}

func (s supply) systemBattery() (bool, error) {
	typ, err := s.kind()
	if err != nil || typ != typeBattery {
		return false, err
	}
	present, err := s.present()
	if err != nil || !present {
		return false, err
	}
	return s.powersSystem()
}

// OnAC reports whether any mains or USB source under dir is online,
// reading no battery.
func OnAC(dir string) (bool, error) {
	list, err := supplies(dir)
	if err != nil {
		return false, err
	}
	for _, s := range list {
		typ, err := s.kind()
		if err != nil {
			return false, err
		}
		if typ != typeMains {
			continue
		}
		online, err := s.online()
		if err != nil || online {
			return online, err
		}
	}
	return false, nil
}

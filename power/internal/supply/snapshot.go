package supply

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/power/internal/sysfs"
)

// ClassDir is where the kernel lists its power supplies.
const ClassDir = kernfs.Classes + "/" + kernfs.PowerSupply

// preferred is the battery to manage on a machine that has several.
const preferred = "BAT0"

// Supply addresses one sysfs power supply class directory.
type Supply struct {
	Dir string
}

// Mains is whether a mains or USB-C source is online, with or without a
// battery beside it. Its zero value is neither: nothing was read.
type Mains uint8

const (
	Unplugged Mains = iota + 1
	Plugged
)

// Source is what powers the machine. Its zero value is no source: nothing
// was read.
type Source uint8

const (
	NoBattery Source = iota + 1
	OnAC
	OnBattery
)

func (s Source) String() string {
	switch s {
	case NoBattery:
		return "no battery"
	case OnAC:
		return "AC"
	case OnBattery:
		return "battery"
	default:
		return "unknown"
	}
}

// Snapshot is the power supplies as one reading found them, for everything
// that is decided on them to share.
type Snapshot struct {
	Mains Mains
	// Battery is the battery to manage: BAT0 when it powers the machine,
	// else the first that does. It is nil on a machine without one, where
	// only profile handling applies.
	Battery *Battery
}

// Source is what powers the machine: no battery, or a battery with AC
// online or without.
func (s Snapshot) Source() Source {
	switch {
	case s.Mains == 0:
		return 0
	case s.Battery == nil:
		return NoBattery
	case s.Mains == Plugged:
		return OnAC
	default:
		return OnBattery
	}
}

// Read lists the class once and reads each attribute it needs once: the
// embedded controller answers some of them. A supply unplugged while it is
// read is left out, as the event of its removal is on its way.
func (s Supply) Read() (Snapshot, error) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return Snapshot{}, fmt.Errorf("listing the power supplies: %w", err)
	}
	snapshot := Snapshot{Mains: Unplugged}
	for _, e := range entries {
		supply := filepath.Join(s.Dir, e.Name())
		if err := snapshot.add(e.Name(), supply); err != nil && !vanished(supply, err) {
			return Snapshot{}, err
		}
	}
	return snapshot, nil
}

func (s *Snapshot) add(name, dir string) error {
	kind, err := sysfs.ReadTrim(filepath.Join(dir, "type"))
	if err != nil {
		return err
	}
	switch kind {
	case "Mains", "USB":
		if s.Mains == Plugged {
			return nil
		}
		online, err := isOnline(dir)
		if online {
			s.Mains = Plugged
		}
		return err
	case "Battery":
		if s.Battery != nil && name != preferred {
			return nil
		}
		powers, err := powersMachine(dir)
		if powers {
			s.Battery = &Battery{Name: name, Path: dir}
		}
		return err
	}
	return nil
}

// isOnline says whether a mains or USB-C source supplies power: 1 is a
// fixed voltage, 2 a programmable one.
func isOnline(dir string) (bool, error) {
	online, _, err := sysfs.Optional(sysfs.ReadUint(filepath.Join(dir, "online")))
	return online != 0, err
}

// powersMachine says whether a battery is the machine's own and in its bay.
// The kernel's scope is Device for a peripheral's, a mouse's or a
// keyboard's, and absent or System otherwise.
func powersMachine(dir string) (bool, error) {
	scope, _, err := sysfs.Optional(sysfs.ReadTrim(filepath.Join(dir, "scope")))
	if err != nil || scope == "Device" {
		return false, err
	}
	present, known, err := sysfs.Optional(sysfs.ReadUint(filepath.Join(dir, "present")))
	return err == nil && (!known || present != 0), err
}

// vanished tells the error of a supply that went away while it was read from
// that of one without an attribute it must have.
func vanished(dir string, err error) bool {
	if errors.Is(err, unix.ENODEV) {
		return true
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	_, err = os.Stat(dir)
	return errors.Is(err, fs.ErrNotExist)
}

// Package device is what lys-power does with the machine's devices as
// others see it: the knobs that power idle devices down with why each is
// set or left alone, and the devices that may wake the machine. Both are
// read from the hardware when somebody asks, over the system-bus contract
// dev.stubbe.lys.Device1: announcing them would take a wake of lys-power
// for every device that comes or goes.
package device

import (
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	ServicePath           = dbus.ObjectPath("/dev/stubbe/lys/Device")
	Interface             = "dev.stubbe.lys.Device1"
	ListKnobsMethod       = "ListKnobs"
	ListWakeSourcesMethod = "ListWakeSources"
)

func parse[T ~uint8](what string, words []string, wire string) (T, error) {
	i := slices.Index(words, wire)
	if i < 0 {
		return 0, fmt.Errorf("%s %q is none of %s", what, wire, strings.Join(words, ", "))
	}
	return intconv.Must[T](i), nil
}

// Mode is when lys-power powers idle devices down.
type Mode uint8

const (
	ModeBattery Mode = iota
	ModeAlways
	ModeOff
)

var modeWords = [...]string{ModeBattery: "battery", ModeAlways: "always", ModeOff: "off"}

func (m Mode) String() string { return modeWords[m] }

func ParseMode(wire string) (Mode, error) {
	return parse[Mode]("device power policy", modeWords[:], wire)
}

// Kind is what a knob controls.
type Kind uint8

const (
	RuntimePM Kind = iota
	USBAutosuspend
	WiFiPowerSave
	ASPMPolicy
	SATALinkPower
	AudioPowerSave
	NVMeAPST
)

var kindWords = [...]string{
	RuntimePM:      "runtime-pm",
	USBAutosuspend: "usb-autosuspend",
	WiFiPowerSave:  "wifi-power-save",
	ASPMPolicy:     "pcie-aspm",
	SATALinkPower:  "sata-link-power",
	AudioPowerSave: "audio-power-save",
	NVMeAPST:       "nvme-apst",
}

func (k Kind) String() string { return kindWords[k] }

func ParseKind(wire string) (Kind, error) { return parse[Kind]("device knob", kindWords[:], wire) }

// Rival is another power manager, to which lys-power leaves every knob
// while it runs.
type Rival uint8

const (
	TLP Rival = iota
	AutoCpufreq
	Tuned
)

var rivalWords = [...]string{TLP: "tlp", AutoCpufreq: "auto-cpufreq", Tuned: "tuned"}

func (r Rival) String() string { return rivalWords[r] }

func ParseRival(wire string) (Rival, error) {
	return parse[Rival]("power manager", rivalWords[:], wire)
}

// Reason is why lys-power sets a knob or leaves it alone.
type Reason uint8

const (
	Managed Reason = iota
	Disabled
	RivalActive
	WithoutBattery
	Unbound
	NotAllowlisted
	Denylisted
	InputDevice
	AudioDevice
	ExcludedClass
	Hub
	Unconfigured
	APSTOn
	APSTOff
	APSTAbsent
)

var reasons = [...]struct{ word, explanation string }{
	Managed:        {"managed", "managed"},
	Disabled:       {"policy-off", "device power policy is off"},
	RivalActive:    {"rival", "another power manager is active"},
	WithoutBattery: {"no-battery", "no battery"},
	Unbound:        {"no-driver", "no driver bound"},
	NotAllowlisted: {"driver-not-listed", "driver not on the runtime PM allowlist"},
	Denylisted:     {"denied", "denylisted"},
	InputDevice:    {"input", "input device, never autosuspended"},
	AudioDevice:    {"audio", "audio device, never autosuspended"},
	ExcludedClass:  {"excluded", "printer, Bluetooth, modem or serial device, never autosuspended"},
	Hub:            {"hub", "hub, autosuspended by the kernel"},
	Unconfigured:   {"unconfigured", "no active configuration"},
	APSTOn:         {"apst-on", "enabled"},
	APSTOff:        {"apst-off", "disabled (nvme_core.default_ps_max_latency_us=0)"},
	APSTAbsent:     {"apst-unsupported", "not supported by the controller"},
}

func (r Reason) String() string { return reasons[r].word }

// Explanation is the reason for a person to read.
func (r Reason) Explanation() string { return reasons[r].explanation }

func ParseReason(wire string) (Reason, error) {
	for r, reason := range reasons {
		if reason.word == wire {
			return intconv.Must[Reason](r), nil
		}
	}
	return 0, fmt.Errorf("unknown reason %q for a device knob", wire)
}

// Knob is one setting that powers a device down, or a whole class of
// them. Current is in the kernel's own word, and empty where the kernel
// has none to set; Want is empty for a knob lys-power leaves alone.
type Knob struct {
	Kind    Kind
	Subject string
	Current string
	Want    string
	Reason  Reason
}

// Knobs is every knob of the machine, under which policy, and the other
// power managers that run.
type Knobs struct {
	Mode   Mode
	Rivals []Rival
	Knobs  []Knob
}

// WakeMode is whether removable USB devices may wake the machine on
// battery. WakeKeep leaves every device's wakeup alone; WakeBattery
// disables that of removable USB devices on battery and gives it back on
// AC.
type WakeMode uint8

const (
	WakeKeep WakeMode = iota
	WakeBattery
)

var wakeModeWords = [...]string{WakeKeep: "keep", WakeBattery: "battery"}

func (m WakeMode) String() string { return wakeModeWords[m] }

func ParseWakeMode(wire string) (WakeMode, error) {
	return parse[WakeMode]("USB wake policy", wakeModeWords[:], wire)
}

// WakeKind is what sort of device a wake source is, and for a USB device
// how the firmware places its port.
type WakeKind uint8

const (
	WakeACPI WakeKind = iota
	// WakeUSBHub carries the wakeup of the devices behind it.
	WakeUSBHub
	WakeUSBRemovable
	WakeUSBFixed
	// WakeUSBUnplaced is on a port the firmware does not describe.
	WakeUSBUnplaced
)

var wakeKindWords = [...]string{
	WakeACPI:         "acpi",
	WakeUSBHub:       "usb-hub",
	WakeUSBRemovable: "usb-removable",
	WakeUSBFixed:     "usb-fixed",
	WakeUSBUnplaced:  "usb-unplaced",
}

func (k WakeKind) String() string { return wakeKindWords[k] }

func ParseWakeKind(wire string) (WakeKind, error) {
	return parse[WakeKind]("wake source", wakeKindWords[:], wire)
}

// WakeSource is one device that may wake the machine. An ACPI device has
// the deepest sleep state it wakes from, as S3, and the devices it stands
// for, as bus:name; a USB device has the product it calls itself.
type WakeSource struct {
	Kind    WakeKind
	Name    string
	Product string
	Deepest string
	Nodes   []string
}

// WakeSources is every device that may wake the machine, under which USB
// wake policy.
type WakeSources struct {
	USB     WakeMode
	Sources []WakeSource
}

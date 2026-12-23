// Package devicepower powers down idle devices on battery: PCI runtime
// power management, USB autosuspend, Wi-Fi power save, the PCIe ASPM
// policy, SATA link power management and HD audio power save, and confirms
// NVMe APST. The policy is a pure function of what the machine has; reading
// and writing sysfs and nl80211 happen at the edges.
package devicepower

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/power/device"
	"github.com/stubbedev/lys/power/internal/supply"
)

type Bus uint8

const (
	BusPCI Bus = iota
	BusUSB
)

var busNames = [...]string{BusPCI: "pci", BusUSB: "usb"}

func (b Bus) String() string { return busNames[b] }

type DeviceID struct {
	Vendor, Product uint16
}

func (id DeviceID) String() string { return fmt.Sprintf("%04x:%04x", id.Vendor, id.Product) }

type Denied struct {
	Bus Bus
	ID  DeviceID
}

func (d Denied) String() string { return d.Bus.String() + ":" + d.ID.String() }

func ParseDenied(s string) (Denied, error) {
	bus, id, ok := strings.Cut(s, ":")
	b := slices.Index(busNames[:], bus)
	if !ok || b < 0 {
		return Denied{}, fmt.Errorf("denied device %q does not name its bus, pci or usb", s)
	}
	vendor, product, ok := strings.Cut(id, ":")
	if !ok {
		return Denied{}, fmt.Errorf("denied device %q is not bus:vendor:product", s)
	}
	v, err := strconv.ParseUint(vendor, 16, 16)
	if err != nil {
		return Denied{}, fmt.Errorf("denied device %q has vendor %q, not four hex digits: %w", s, vendor, err)
	}
	p, err := strconv.ParseUint(product, 16, 16)
	if err != nil {
		return Denied{}, fmt.Errorf("denied device %q has product %q, not four hex digits: %w", s, product, err)
	}
	return Denied{Bus: intconv.Must[Bus](b), ID: DeviceID{Vendor: uint16(v), Product: uint16(p)}}, nil
}

type Overrides struct {
	Mode device.Mode
	Deny []Denied
}

func (o Overrides) denies(bus Bus, id DeviceID) bool {
	return slices.Contains(o.Deny, Denied{Bus: bus, ID: id})
}

type Value string

const (
	ControlOn          Value = "on"
	ControlAuto        Value = "auto"
	PowerSaveOn        Value = "on"
	PowerSaveOff       Value = "off"
	ASPMDefault        Value = "default"
	ASPMPowersave      Value = "powersave"
	LinkMaxPerformance Value = "max_performance"
	LinkMedPowerDIPM   Value = "med_power_with_dipm"
	AudioIdleAC        Value = "10"
	AudioIdleBattery   Value = "1"
)

type tunable struct {
	ac, battery Value
	sleepsOnAC  bool
}

var tunables = [...]tunable{
	device.RuntimePM:      {ac: ControlOn, battery: ControlAuto, sleepsOnAC: true},
	device.USBAutosuspend: {ac: ControlOn, battery: ControlAuto, sleepsOnAC: true},
	device.WiFiPowerSave:  {ac: PowerSaveOff, battery: PowerSaveOn},
	device.ASPMPolicy:     {ac: ASPMDefault, battery: ASPMPowersave},
	device.SATALinkPower:  {ac: LinkMaxPerformance, battery: LinkMedPowerDIPM},
	device.AudioPowerSave: {ac: AudioIdleAC, battery: AudioIdleBattery},
}

func want(kind device.Kind, source supply.Source, mode device.Mode) Value {
	t := tunables[kind]
	if source == supply.OnBattery || (mode == device.ModeAlways && t.sleepsOnAC) {
		return t.battery
	}
	return t.ac
}

type pciDriver struct {
	class  uint32
	driver string
}

var runtimePMDrivers = [...]pciDriver{
	{0x0280, "iwlwifi"},
	{0x0280, "ath11k_pci"},
	{0x0280, "ath12k_pci"},
	{0x0280, "mt7921e"},
	{0x0280, "mt7925e"},
	{0x0d11, "btintel_pcie"},
	{0x0108, "nvme"},
	{0x0c05, "i801_smbus"},
}

const (
	usbClassAudio    = 0x01
	usbClassComm     = 0x02
	usbClassHID      = 0x03
	usbClassPrinter  = 0x07
	usbClassHub      = 0x09
	usbClassCDCData  = 0x0a
	usbClassWireless = 0xe0
)

type Attr struct {
	Path  string
	Value Value
}

type PCIDevice struct {
	Address string
	ID      DeviceID
	Class   uint32
	Driver  string
	Control Attr
}

type USBDevice struct {
	Name       string
	ID         DeviceID
	Class      uint8
	Interfaces []uint8
	Control    Attr
}

type Station struct {
	Name      string
	Index     int
	PowerSave Value
}

type SATAHost struct {
	Name   string
	Policy Attr
}

type APST uint8

const (
	APSTEnabled APST = iota
	APSTDisabled
	APSTUnsupported
)

type NVMeController struct {
	Name string
	APST APST
}

type Inventory struct {
	PCI      []PCIDevice
	USB      []USBDevice
	Stations []Station
	ASPM     []Attr
	SATA     []SATAHost
	Audio    []Attr
	NVMe     []NVMeController
}

type Target interface {
	fmt.Stringer
	set(want Value, radio Radio) error
}

type File string

func (f File) String() string { return string(f) }

func (s Station) String() string { return s.Name }

type Decision struct {
	Kind    device.Kind
	Subject string
	Target  Target
	Current Value
	Want    Value
	Reason  device.Reason
}

func (d Decision) Pending() bool { return d.Reason == device.Managed && d.Current != d.Want }

func Plan(inv Inventory, source supply.Source, rivals []device.Rival, ov Overrides) []Decision {
	var out []Decision
	add := func(kind device.Kind, subject string, target Target, current Value, reason device.Reason) {
		d := Decision{Kind: kind, Subject: subject, Target: target, Current: current, Reason: reason}
		if reason == device.Managed {
			switch {
			case ov.Mode == device.ModeOff:
				d.Reason = device.Disabled
			case len(rivals) > 0:
				d.Reason = device.RivalActive
			case source == supply.NoBattery:
				d.Reason = device.WithoutBattery
			default:
				d.Want = want(kind, source, ov.Mode)
			}
		}
		out = append(out, d)
	}
	for _, d := range inv.PCI {
		add(device.RuntimePM, d.Address+" "+d.Driver, File(d.Control.Path), d.Control.Value, pciReason(d, ov))
	}
	for _, d := range inv.USB {
		add(device.USBAutosuspend, d.Name+" "+d.ID.String(), File(d.Control.Path), d.Control.Value, usbReason(d, ov))
	}
	for _, s := range inv.Stations {
		add(device.WiFiPowerSave, s.Name, s, s.PowerSave, device.Managed)
	}
	for _, a := range inv.ASPM {
		add(device.ASPMPolicy, "pcie_aspm", File(a.Path), a.Value, device.Managed)
	}
	for _, h := range inv.SATA {
		add(device.SATALinkPower, h.Name, File(h.Policy.Path), h.Policy.Value, device.Managed)
	}
	for _, a := range inv.Audio {
		add(device.AudioPowerSave, "snd_hda_intel", File(a.Path), a.Value, device.Managed)
	}
	for _, c := range inv.NVMe {
		out = append(out, Decision{Kind: device.NVMeAPST, Subject: c.Name, Reason: apstReasons[c.APST]})
	}
	return out
}

var apstReasons = [...]device.Reason{APSTEnabled: device.APSTOn, APSTDisabled: device.APSTOff, APSTUnsupported: device.APSTAbsent}

func pciReason(d PCIDevice, ov Overrides) device.Reason {
	switch {
	case ov.denies(BusPCI, d.ID):
		return device.Denylisted
	case d.Driver == "":
		return device.Unbound
	case !slices.Contains(runtimePMDrivers[:], pciDriver{class: d.Class >> 8, driver: d.Driver}):
		return device.NotAllowlisted
	default:
		return device.Managed
	}
}

func usbReason(d USBDevice, ov Overrides) device.Reason {
	classes := append([]uint8{d.Class}, d.Interfaces...)
	switch {
	case ov.denies(BusUSB, d.ID):
		return device.Denylisted
	case slices.Contains(classes, usbClassHID):
		return device.InputDevice
	case slices.Contains(classes, usbClassAudio):
		return device.AudioDevice
	case d.Class == usbClassHub:
		return device.Hub
	case slices.ContainsFunc(classes, excludedUSBClass):
		return device.ExcludedClass
	case len(d.Interfaces) == 0:
		return device.Unconfigured
	default:
		return device.Managed
	}
}

func excludedUSBClass(c uint8) bool {
	switch c {
	case usbClassPrinter, usbClassWireless, usbClassComm, usbClassCDCData:
		return true
	default:
		return false
	}
}

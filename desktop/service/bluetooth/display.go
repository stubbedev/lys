package bluetooth

import (
	"fmt"
	"strings"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

// The Bluetooth class-of-device major classes.
const (
	MajorComputer   = 0x01
	MajorPhone      = 0x02
	MajorNetwork    = 0x03
	MajorAV         = 0x04
	MajorPeripheral = 0x05
	MajorImaging    = 0x06
	MajorWearable   = 0x07
	MajorToy        = 0x08
	MajorHealth     = 0x09
)

// MajorClass is the major device class of a raw class of device.
func MajorClass(raw uint32) uint32 { return (raw >> 8) & 0x1F }

// MinorClass is the minor device class of a raw class of device.
func MinorClass(raw uint32) uint32 { return (raw >> 2) & 0x3F }

// DeviceIcon picks a device's icon from BlueZ's icon hint, else the
// class of device.
func DeviceIcon(hint *string, class *uint32) string {
	if hint != nil {
		switch *hint {
		case "audio-headphones", "audio-headset":
			return symbolic.Headphones
		case "audio-speakers":
			return symbolic.Speaker
		case "input-keyboard":
			return symbolic.Keyboard
		case "input-mouse", "input-tablet":
			return symbolic.Mouse
		case "input-gaming":
			return symbolic.Gamepad2
		case "video-display", "computer":
			return symbolic.Monitor
		case "phone":
			return symbolic.Smartphone
		}
	}
	if class == nil {
		return symbolic.Bluetooth
	}
	raw := *class
	minor := MinorClass(raw)
	switch MajorClass(raw) {
	case MajorComputer:
		switch minor {
		case 0x03:
			return symbolic.Laptop
		case 0x07:
			return symbolic.Tablet
		}
		return symbolic.Monitor
	case MajorPhone:
		return symbolic.Smartphone
	case MajorAV:
		return avIcon(minor)
	case MajorPeripheral:
		return peripheralIcon(minor)
	case MajorImaging:
		switch {
		case minor&0x08 != 0:
			return symbolic.Printer
		case minor&0x02 != 0:
			return symbolic.Camera
		case minor&0x01 != 0:
			return symbolic.Monitor
		}
		return symbolic.Printer
	case MajorWearable:
		return symbolic.Watch
	}
	return symbolic.Bluetooth
}

func avIcon(minor uint32) string {
	switch minor {
	case 0x04:
		return symbolic.Mic
	case 0x05, 0x07, 0x08, 0x0A:
		return symbolic.Speaker
	case 0x09, 0x0B:
		return symbolic.TV
	case 0x0C, 0x0D:
		return symbolic.Camera
	case 0x0E, 0x0F, 0x10:
		return symbolic.Monitor
	case 0x12:
		return symbolic.Gamepad2
	}
	return symbolic.Headphones
}

func peripheralIcon(minor uint32) string {
	switch minor >> 4 {
	case 0x01, 0x03:
		return symbolic.Keyboard
	case 0x02:
		return symbolic.Mouse
	}
	switch minor & 0x0F {
	case 0x01, 0x02:
		return symbolic.Gamepad2
	case 0x05:
		return symbolic.Mouse
	}
	return symbolic.Bluetooth
}

// IsAudio reports whether a device plays or records sound, by its icon
// hint or, without one, its class.
func IsAudio(hint *string, class *uint32) bool {
	if hint != nil {
		return strings.HasPrefix(*hint, "audio-")
	}
	return class != nil && MajorClass(*class) == MajorAV
}

// FormatPasskey zero-pads a passkey to six digits.
func FormatPasskey(passkey uint32) string { return fmt.Sprintf("%06d", passkey) }

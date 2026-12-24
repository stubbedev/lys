package batteryalert

import (
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/powersupply"
)

type kindDisplay struct {
	icon, label string
}

var genericDisplay = kindDisplay{symbolic.BatteryFull, "battery-device-generic"}

var kindDisplays = map[powersupply.DeviceKind]kindDisplay{
	powersupply.KindMouse:       {symbolic.Mouse, "battery-device-mouse"},
	powersupply.KindTouchpad:    {symbolic.Mouse, "battery-device-touchpad"},
	powersupply.KindKeyboard:    {symbolic.Keyboard, "battery-device-keyboard"},
	powersupply.KindGamingInput: {symbolic.Gamepad2, "battery-device-controller"},
	powersupply.KindPen:         {symbolic.Tablet, "battery-device-pen"},
}

func displayOf(k powersupply.DeviceKind) kindDisplay {
	if d, ok := kindDisplays[k]; ok {
		return d
	}
	return genericDisplay
}

// PeripheralIcon is the themed icon for the peripheral's kind.
func PeripheralIcon(p powersupply.Peripheral) string { return displayOf(p.Kind).icon }

// PeripheralName is the model the kernel reports, or the kind's name
// when it reports none.
func PeripheralName(p powersupply.Peripheral) string {
	if p.Model != "" {
		return p.Model
	}
	return shelllocale.T(displayOf(p.Kind).label)
}

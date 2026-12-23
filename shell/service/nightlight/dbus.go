package nightlight

import (
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is dev.stubbe.lys.Nightlight1, the shell's night light as
// other processes see and switch it, and Enabled its property.
const (
	Interface = "dev.stubbe.lys.Nightlight1"
	Enabled   = dbusx.Plain[bool]("Enabled")
)

// Address is where the shell serves the night light.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.NightlightPath, Interface: Interface}

// PreviewLength is how long Preview shows a temperature before the
// display goes back to what the night light shows.
const PreviewLength = 5 * time.Second

// Daemon is the dev.stubbe.lys.Nightlight1 object: Enabled says whether
// the filter is on, announced in a PropertiesChanged on every change,
// SetEnabled switches it as the bar's toggle does, and Preview shows a
// temperature for PreviewLength.
type Daemon struct {
	enabled  *dbusx.Published[bool, bool]
	switchTo func(on bool)
	preview  func(temp int)
}

// NewDaemon is the object over switchTo, which turns the filter on or
// off on the shell's loop, and preview, which shows a valid temperature
// for PreviewLength there.
func NewDaemon(switchTo func(on bool), preview func(temp int)) *Daemon {
	return &Daemon{enabled: dbusx.NewPublished(Enabled, false), switchTo: switchTo, preview: preview}
}

// SetEnabled turns the night light on or off.
func (d *Daemon) SetEnabled(on bool) *dbus.Error {
	d.switchTo(on)
	return nil
}

// Preview shows temp for PreviewLength, refusing one outside
// MinTemp..MaxTemp.
func (d *Daemon) Preview(temp uint32) *dbus.Error {
	if err := CheckTemp(int(temp)); err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	d.preview(int(temp))
	return nil
}

// Show records whether the filter is on and announces a change.
func (d *Daemon) Show(on bool) { d.enabled.Set(on) }

// Export serves the daemon on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, d.served())
}

func (d *Daemon) served() dbusx.Interface {
	return dbusx.Interface{
		Name:      Address.Interface,
		Methods:   d,
		Published: []dbusx.PublishedProperty{d.enabled},
	}
}

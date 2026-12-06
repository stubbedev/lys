package nightlight

import (
	"log"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// ServiceName, ServicePath and EnabledProperty are dev.stubbe.lys.Nightlight1,
// the shell's night light as other processes see and switch it.
const (
	ServiceName     = "dev.stubbe.lys.Nightlight1"
	ServicePath     = dbus.ObjectPath("/dev/stubbe/lys/Nightlight")
	EnabledProperty = "Enabled"
	SetEnabled      = ServiceName + ".SetEnabled"
	Preview         = ServiceName + ".Preview"
)

// PreviewLength is how long Preview shows a temperature before the
// display goes back to what the night light shows.
const PreviewLength = 5 * time.Second

// Daemon is the dev.stubbe.lys.Nightlight1 object: Enabled says whether
// the filter is on, announced in a PropertiesChanged on every change,
// SetEnabled switches it as the bar's toggle does, and Preview shows a
// temperature for PreviewLength.
type Daemon struct {
	mu       sync.Mutex
	on       bool
	changes  *dbusx.PropertyChanges
	switchTo func(on bool)
	preview  func(temp int)
}

// NewDaemon is the object over switchTo, which turns the filter on or
// off on the shell's loop, and preview, which shows a valid temperature
// for PreviewLength there.
func NewDaemon(switchTo func(on bool), preview func(temp int)) *Daemon {
	return &Daemon{switchTo: switchTo, preview: preview}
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
		return dbusx.Failed(err.Error())
	}
	d.preview(int(temp))
	return nil
}

// Show records whether the filter is on and announces a change.
func (d *Daemon) Show(on bool) {
	d.mu.Lock()
	changes := d.changes
	d.mu.Unlock()
	apply := func() map[string]any {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.on == on {
			return nil
		}
		d.on = on
		return map[string]any{EnabledProperty: on}
	}
	if changes == nil {
		apply()
		return
	}
	if err := changes.Announce(ServicePath, ServiceName, apply); err != nil {
		log.Printf("nightlight: announce the switch: %v", err)
	}
}

func (d *Daemon) enabled() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.on
}

// Export serves the daemon on conn under ServiceName.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return d.serve(conn, d.service())
}

func (d *Daemon) service() dbusx.Service {
	return dbusx.Service{
		Name:       ServiceName,
		Path:       ServicePath,
		Interface:  ServiceName,
		Methods:    d,
		Properties: dbusx.Getters{EnabledProperty: func() any { return d.enabled() }},
	}
}

func (d *Daemon) serve(conn *dbus.Conn, s dbusx.Service) (func(), error) {
	changes := dbusx.OrderPropertyChanges(conn)
	release, err := dbusx.Serve(conn, s)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.changes = changes
	d.mu.Unlock()
	return func() {
		d.mu.Lock()
		d.changes = nil
		d.mu.Unlock()
		release()
	}, nil
}

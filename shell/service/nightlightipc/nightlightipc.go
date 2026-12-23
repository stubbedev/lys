// Package nightlightipc is dev.stubbe.lys.Nightlight1: the running shell's
// night light, for other processes.
package nightlightipc

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the night light's interface.
const Interface = "dev.stubbe.lys.Nightlight1"

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.NightlightPath, Interface: Interface}

// PreviewLength is how long Preview shows a temperature before the
// display goes back to what the night light shows.
const PreviewLength = 5 * time.Second

// The colour temperatures the night light can show, in kelvin.
const (
	MinTemp = 1000
	MaxTemp = 20000
)

// CheckTemp validates temp against MinTemp..MaxTemp.
func CheckTemp(temp uint32) error {
	if temp < MinTemp || temp > MaxTemp {
		return fmt.Errorf("nightlight: temperature %dK is outside %d-%dK", temp, MinTemp, MaxTemp)
	}
	return nil
}

// Status is the night light as it is now.
type Status struct {
	Enabled bool
	// Temperature is the colour temperature shown now, in whole kelvin,
	// which moves as a schedule eases it in and out; 0 while off. A
	// preview does not change it.
	Temperature uint32
}

const (
	enabled     = dbusx.Plain[bool]("Enabled")
	temperature = dbusx.Plain[uint32]("Temperature")
)

var status = dbusx.Record[Status](func(s *Status) []dbusx.Followed {
	return []dbusx.Followed{
		dbusx.OnProperty(enabled, func(v bool) { s.Enabled = v }),
		dbusx.OnProperty(temperature, func(v uint32) { s.Temperature = v }),
	}
})

// Control is the night light the daemon drives. Each method returns once
// the display took the change, or with why it did not: ErrUnavailable
// without a colour protocol, ErrRefused when another program has the
// display's colours.
type Control interface {
	// SetEnabled turns the night light on or off, as the bar's toggle
	// does.
	SetEnabled(on bool) error
	// Preview shows kelvin, which is in MinTemp..MaxTemp, for
	// PreviewLength.
	Preview(kelvin uint32) error
}

// Daemon is the dev.stubbe.lys.Nightlight1 object.
type Daemon struct {
	control     Control
	enabled     *dbusx.Published[bool, bool]
	temperature *dbusx.Published[uint32, uint32]
}

// NewDaemon serves control, whose state Show tells.
func NewDaemon(control Control) *Daemon {
	return &Daemon{
		control:     control,
		enabled:     dbusx.NewPublished(enabled, false),
		temperature: dbusx.NewPublished(temperature, 0),
	}
}

// Show publishes the state the night light has now.
func (d *Daemon) Show(now Status) {
	dbusx.Publish(d.enabled.To(now.Enabled), d.temperature.To(now.Temperature))
}

// SetEnabled turns the night light on or off.
func (d *Daemon) SetEnabled(on bool) *dbus.Error { return dbusx.Refuse(d.control.SetEnabled(on)) }

// Preview shows kelvin for PreviewLength: InvalidArgs for one outside
// MinTemp..MaxTemp.
func (d *Daemon) Preview(kelvin uint32) *dbus.Error {
	if err := CheckTemp(kelvin); err != nil {
		return dbusx.InvalidArgs(err.Error())
	}
	return dbusx.Refuse(d.control.Preview(kelvin))
}

// Export serves the daemon on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, d.served())
}

func (d *Daemon) served() dbusx.Interface {
	return dbusx.Interface{
		Name:      Address.Interface,
		Methods:   d,
		Published: []dbusx.PublishedProperty{d.enabled, d.temperature},
	}
}

// Client drives the running shell's night light.
type Client struct{ remote dbusx.Remote }

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client { return &Client{remote: dbusx.NewRemote(conn, Address)} }

// Status reads the night light.
func (c *Client) Status(ctx context.Context) (Status, error) { return status.Read(ctx, c.remote) }

// Follow has handle take the status now and each new one, and failed told
// as dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handle func(Status), failed func(error)) (*dbusx.Watch, error) {
	return status.Follow(ctx, c.remote, handle, failed)
}

// SetEnabled turns the night light on or off; see Control.
func (c *Client) SetEnabled(ctx context.Context, on bool) error {
	if err := c.remote.Call(ctx, "SetEnabled", nil, on); err != nil {
		return fmt.Errorf("switch the night light: %w", err)
	}
	return nil
}

// Preview shows kelvin for PreviewLength; see Daemon.Preview.
func (c *Client) Preview(ctx context.Context, kelvin uint32) error {
	if err := c.remote.Call(ctx, "Preview", nil, kelvin); err != nil {
		return fmt.Errorf("preview %dK: %w", kelvin, err)
	}
	return nil
}

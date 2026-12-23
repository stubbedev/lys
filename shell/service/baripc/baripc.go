// Package baripc is dev.stubbe.lys.Bar1: the running shell's bars, one an
// output, for another process.
package baripc

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the bars' interface, and Outputs its property: every output
// that has a bar.
const (
	Interface = "dev.stubbe.lys.Bar1"
	Outputs   = dbusx.Plain[[]Output]("Outputs")
)

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.BarPath, Interface: Interface}

// Output is an output that has a bar.
type Output struct {
	Name string `json:"name"`
	// Hidden says that its bar was hidden.
	Hidden bool `json:"hidden"`
}

// Bars is the bars that are served. An output without a bar is
// dbusx.ErrNotFound. "" is every output, and the focused one to Focus and
// ToggleDashboard.
type Bars interface {
	Show(output string) error
	Hide(output string) error
	Toggle(output string) error
	// Reveal shows a bar that hides by itself for a few seconds.
	Reveal(output string) error
	// Focus gives a bar the keyboard.
	Focus(output string) error
	// ToggleDashboard opens or closes the dashboard of a bar.
	ToggleDashboard(output string) error
}

// Daemon is the dev.stubbe.lys.Bar1 object.
type Daemon struct {
	bars    Bars
	outputs *dbusx.Published[[]Output, []Output]
}

// NewDaemon serves bars.
func NewDaemon(bars Bars) *Daemon {
	return &Daemon{bars: bars, outputs: dbusx.NewPublished(Outputs, nil)}
}

// SetOutputs replaces the outputs that have a bar.
func (d *Daemon) SetOutputs(outputs []Output) { d.outputs.Set(outputs) }

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name: Address.Interface, Methods: d, Published: []dbusx.PublishedProperty{d.outputs},
	})
}

// Show shows the bar of an output, "" for every one.
func (d *Daemon) Show(output string) *dbus.Error { return dbusx.Refuse(d.bars.Show(output)) }

// Hide hides the bar of an output, "" for every one.
func (d *Daemon) Hide(output string) *dbus.Error { return dbusx.Refuse(d.bars.Hide(output)) }

// Toggle hides the bar of an output, or shows a hidden one. "" shows every
// bar when one is hidden and hides them all when none is.
func (d *Daemon) Toggle(output string) *dbus.Error { return dbusx.Refuse(d.bars.Toggle(output)) }

// Reveal shows the bar of an output, "" for every one, for a few seconds
// where it hides by itself.
func (d *Daemon) Reveal(output string) *dbus.Error { return dbusx.Refuse(d.bars.Reveal(output)) }

// Focus gives the bar of an output, "" for the focused one, the keyboard.
func (d *Daemon) Focus(output string) *dbus.Error { return dbusx.Refuse(d.bars.Focus(output)) }

// ToggleDashboard opens or closes the dashboard of an output, "" for the
// focused one.
func (d *Daemon) ToggleDashboard(output string) *dbus.Error {
	return dbusx.Refuse(d.bars.ToggleDashboard(output))
}

// Client asks the running shell. Its methods are those of Bars.
type Client struct{ remote dbusx.Remote }

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, Address)}
}

// Outputs is every output that has a bar.
func (c *Client) Outputs(ctx context.Context) ([]Output, error) {
	return dbusx.Read(ctx, c.remote, Outputs)
}

// Follow has handle take the outputs now and after each change, and failed
// told as dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handle func([]Output), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, Outputs, handle, failed)
}

// Show shows the bar of output.
func (c *Client) Show(ctx context.Context, output string) error {
	return c.remote.Call(ctx, "Show", nil, output)
}

// Hide hides the bar of output.
func (c *Client) Hide(ctx context.Context, output string) error {
	return c.remote.Call(ctx, "Hide", nil, output)
}

// Toggle shows or hides the bar of output.
func (c *Client) Toggle(ctx context.Context, output string) error {
	return c.remote.Call(ctx, "Toggle", nil, output)
}

// Reveal shows the bar of output for a few seconds.
func (c *Client) Reveal(ctx context.Context, output string) error {
	return c.remote.Call(ctx, "Reveal", nil, output)
}

// Focus gives the bar of output the keyboard.
func (c *Client) Focus(ctx context.Context, output string) error {
	return c.remote.Call(ctx, "Focus", nil, output)
}

// ToggleDashboard opens or closes the dashboard of output.
func (c *Client) ToggleDashboard(ctx context.Context, output string) error {
	return c.remote.Call(ctx, "ToggleDashboard", nil, output)
}

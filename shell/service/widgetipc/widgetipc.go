// Package widgetipc is dev.stubbe.lys.Widget1: what another process puts
// on the desktop through the running shell, the output of a custom widget
// and a toast.
package widgetipc

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the widgets' interface, with its properties: Widgets, the
// ids of the custom widgets, and Presets, the toasts to start from.
const (
	Interface = "dev.stubbe.lys.Widget1"
	Widgets   = dbusx.Plain[[]string]("Widgets")
	Presets   = dbusx.Plain[[]Preset]("Presets")
)

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.WidgetPath, Interface: Interface}

// Preset is a configured toast; Label and Icon are "" when it has none.
type Preset struct {
	ID    string `json:"id"`
	Label string `json:"label,omitempty"`
	Icon  string `json:"icon,omitempty"`
}

// Configured is what the settings give to update and to show.
type Configured struct {
	// Widgets is the ids of the custom widgets.
	Widgets []string
	Presets []Preset
}

// Toast is a message shown for a moment. An empty text takes the preset's.
type Toast struct {
	// Preset is the id of the Preset to start from, "" for none.
	Preset string
	Label  string
	Icon   string
	// Class is an extra CSS class.
	Class string
	// Percentage is the level of a bar, nil for no bar.
	Percentage *float64
	// DurationMS is how long it shows, 0 for the configured time.
	DurationMS uint32
}

// noBar is the percentage on the bus of a toast without a bar.
const noBar = -1

type sentToast struct {
	Preset, Label, Icon, Class string
	Percentage                 float64
	DurationMS                 uint32
}

func (t Toast) sent() sentToast {
	percentage := float64(noBar)
	if t.Percentage != nil {
		percentage = *t.Percentage
	}
	return sentToast{Preset: t.Preset, Label: t.Label, Icon: t.Icon, Class: t.Class, Percentage: percentage, DurationMS: t.DurationMS}
}

func (s sentToast) received() (Toast, error) {
	t := Toast{Preset: s.Preset, Label: s.Label, Icon: s.Icon, Class: s.Class, DurationMS: s.DurationMS}
	switch {
	case s.Percentage >= 0:
		t.Percentage = &s.Percentage
	case s.Percentage != noBar:
		return Toast{}, dbusx.ErrInvalidArgs.Errorf("%v is no percentage", s.Percentage)
	}
	return t, nil
}

// Desktop is what Widget1 asks of the shell. Each returns once the shell
// has taken the change.
type Desktop interface {
	// ShowToast shows a toast; an unknown preset is dbusx.ErrNotFound.
	ShowToast(Toast) error
	// Update gives the custom widget id the output of its command; an
	// unknown id is dbusx.ErrNotFound.
	Update(id, output string) error
}

// Daemon is the dev.stubbe.lys.Widget1 object.
type Daemon struct {
	desktop Desktop
	widgets *dbusx.Published[[]string, []string]
	presets *dbusx.Published[[]Preset, []Preset]
}

// NewDaemon serves desktop, which has what configured says.
func NewDaemon(desktop Desktop, configured Configured) *Daemon {
	return &Daemon{
		desktop: desktop,
		widgets: dbusx.NewPublished(Widgets, configured.Widgets),
		presets: dbusx.NewPublished(Presets, configured.Presets),
	}
}

// SetConfigured replaces what the desktop has.
func (d *Daemon) SetConfigured(configured Configured) {
	d.widgets.Set(configured.Widgets)
	d.presets.Set(configured.Presets)
}

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name: Address.Interface, Methods: d, Published: []dbusx.PublishedProperty{d.widgets, d.presets},
	})
}

// ShowToast shows a toast.
func (d *Daemon) ShowToast(sent sentToast) *dbus.Error {
	toast, err := sent.received()
	if err != nil {
		return dbusx.Refuse(err)
	}
	return dbusx.Refuse(d.desktop.ShowToast(toast))
}

// Update gives a custom widget an output.
func (d *Daemon) Update(id, output string) *dbus.Error {
	return dbusx.Refuse(d.desktop.Update(id, output))
}

// Client asks the running shell.
type Client struct{ remote dbusx.Remote }

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, Address)}
}

// Widgets is the ids of the custom widgets.
func (c *Client) Widgets(ctx context.Context) ([]string, error) {
	return dbusx.Read(ctx, c.remote, Widgets)
}

// Presets is the configured toasts.
func (c *Client) Presets(ctx context.Context) ([]Preset, error) {
	return dbusx.Read(ctx, c.remote, Presets)
}

// ShowToast shows a toast; an unknown preset is dbusx.ErrNotFound.
func (c *Client) ShowToast(ctx context.Context, t Toast) error {
	return c.remote.Call(ctx, "ShowToast", nil, t.sent())
}

// Update gives the custom widget id an output as if its command had
// printed it; an unknown id is dbusx.ErrNotFound.
func (c *Client) Update(ctx context.Context, id, output string) error {
	return c.remote.Call(ctx, "Update", nil, id, output)
}

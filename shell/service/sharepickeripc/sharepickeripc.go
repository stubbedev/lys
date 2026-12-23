// Package sharepickeripc is dev.stubbe.lys.SharePicker1: the shell's picker
// of what to share of the screen, behind the portal backend's ScreenCast,
// and the targets it answers with.
package sharepickeripc

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the share picker's interface.
const Interface = "dev.stubbe.lys.SharePicker1"

// Address is where the shell serves the share picker, which a call may start it
// for.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.SharePickerPath, Interface: Interface, Activatable: true}

// Sources are the kinds of source a request may pick, a bit set.
type Sources uint32

// The kinds of source; a region is part of an output, and the dynamic
// source is the compositor's cast target.
const (
	SourceOutputs Sources = 1 << iota
	SourceWindows
	SourceRegions
	SourceDynamic
	AllSources = SourceOutputs | SourceWindows | SourceRegions | SourceDynamic
)

// Request is one pick, (subb): the XDPH window list ("" without one),
// the kinds of source offered, whether a restore token may be granted,
// and whether several sources may be picked.
type Request struct {
	WindowList string
	Sources    Sources
	AllowToken bool
	Multiple   bool
}

// Window is a window a click can pick, (ssiiii): its identifier, the
// output that shows it, and its global logical rectangle.
type Window struct {
	ID                  string
	Output              string
	X, Y, Width, Height int32
}

// WindowRequest is one click-to-pick, (a(ssiiii)s): the windows a click
// can pick, front to back on each output, and the output Enter shares,
// "" for none.
type WindowRequest struct {
	Windows []Window
	Screen  string
}

// Host shows the picker and the click-to-pick overlay; each blocks until
// the user answers.
type Host interface {
	Pick(portaldialogs.Caller, Request) string
	PickWindow(portaldialogs.Caller, WindowRequest) (string, error)
	// Dismiss takes down what shows for the request at handle.
	Dismiss(handle string)
}

// Daemon serves a Host as dev.stubbe.lys.SharePicker1.
type Daemon struct{ host Host }

// NewDaemon wraps the host for export.
func NewDaemon(host Host) *Daemon { return &Daemon{host: host} }

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, dbusx.Interface{Name: Address.Interface, Methods: d})
}

// Pick shows the picker and blocks until the user selects or cancels,
// replying the XDPH selection suffix (printed after `[SELECTION]`), or
// an empty string on cancel.
// A request offering no kind of source is refused.
func (d *Daemon) Pick(c portaldialogs.Caller, r Request) (string, *dbus.Error) {
	if r.Sources&AllSources == 0 {
		return "", dbus.MakeFailedError(fmt.Errorf("share picker: no kind of source to offer in %#x", uint32(r.Sources)))
	}
	return d.host.Pick(c, r), nil
}

// PickWindow opens the click-to-pick overlay and blocks until a click
// picks a window, replying /window:<id>, or Enter shares the screen,
// replying /screen:<name>; Escape replies an empty string, which
// cancels, as Pick's does. A request offering nothing to pick is refused,
// and an overlay that cannot open fails, so the caller asks the picker.
func (d *Daemon) PickWindow(c portaldialogs.Caller, r WindowRequest) (string, *dbus.Error) {
	if len(r.Windows) == 0 {
		return "", dbus.MakeFailedError(errors.New("share picker: no window to pick from"))
	}
	selection, err := d.host.PickWindow(c, r)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return selection, nil
}

const previewHandle = "/dev/stubbe/lys/preview/share-picker"

// Preview shows the picker offering every source, with no restore token
// to grant, and returns at once: what is picked never leaves the shell.
func (d *Daemon) Preview() *dbus.Error {
	go d.host.Pick(portaldialogs.Caller{Handle: previewHandle}, Request{Sources: AllSources})
	return nil
}

// Dismiss cancels the picker showing for the request at handle.
func (d *Daemon) Dismiss(handle string) *dbus.Error {
	d.host.Dismiss(handle)
	return nil
}

// Client calls the daemon: the `lys-shell portal share-picker` stub XDPH
// execs, and the portal backend's ScreenCast source selection.
type Client struct {
	remote dbusx.Remote
}

// NewClient addresses the daemon over conn.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, Address)}
}

// Pick asks the shell to show the picker; see Daemon.Pick.
func (c *Client) Pick(ctx context.Context, caller portaldialogs.Caller, r Request) (string, error) {
	var selection string
	err := c.remote.Call(ctx, "Pick", []any{&selection}, caller, r)
	return selection, err
}

// PickWindow asks the shell for the click-to-pick overlay; see
// Daemon.PickWindow.
func (c *Client) PickWindow(ctx context.Context, caller portaldialogs.Caller, r WindowRequest) (string, error) {
	var selection string
	err := c.remote.Call(ctx, "PickWindow", []any{&selection}, caller, r)
	return selection, err
}

// Preview asks the shell to show the picker without a request; see
// Daemon.Preview.
func (c *Client) Preview(ctx context.Context) error {
	return c.remote.Call(ctx, "Preview", nil)
}

// Dismiss cancels the picker showing for the request at handle.
func (c *Client) Dismiss(ctx context.Context, handle string) error {
	return c.remote.Call(ctx, "Dismiss", nil, handle)
}

// Package screenshotipc is dev.stubbe.lys.Screenshot1: the running shell's
// screenshots, readings of the screen and color picks, for other processes.
package screenshotipc

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the screenshot service's interface.
const Interface = "dev.stubbe.lys.Screenshot1"

// Address is where the shell serves Interface. A call to it starts a
// stopped shell.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.ScreenshotPath, Interface: Interface, Activatable: true}

// Shot is what to capture. Target is an output's connector name for an
// output and a window's ext toplevel identifier for a window; "" is the
// focused output and the active window.
type Shot struct {
	Mode   config.ScreenshotMode
	Target string
}

// PrivateShot is a screenshot for an app, with or without the pointer.
type PrivateShot struct {
	Shot

	Pointer bool
}

// Pick is how a color is picked.
type Pick struct {
	// Format is what the readout starts in, "" for the one last used.
	Format config.ColorFormat
	// NoLoupe shows a crosshair instead of the magnifier.
	NoLoupe bool
	// Copy puts the color on the clipboard.
	Copy bool
}

// Color is an sRGB color, each channel in [0, 1].
type Color struct{ R, G, B float64 }

// Screenshots is the screenshot service served. Each call returns once the
// user is done, with an error that is the dbusx one the caller gets:
// ErrCancelled when the user cancelled or Dismiss did, and ErrBusy while
// another capture is in progress.
type Screenshots interface {
	// Capture returns the saved file.
	Capture(portaldialogs.Caller, Shot) (file string, err error)
	// CapturePrivate returns a file of its own, with none of the user's
	// save, clipboard or notification settings applied.
	CapturePrivate(portaldialogs.Caller, PrivateShot) (file string, err error)
	PickColor(portaldialogs.Caller) (Color, error)
	// PickColorText returns the color in the format the readout showed at
	// the click.
	PickColorText(portaldialogs.Caller, Pick) (string, error)
	// Read returns what is in the region the user drags.
	Read(portaldialogs.Caller, config.ScreenReading) (string, error)
	// Dismiss cancels what the caller with handle waits for.
	Dismiss(handle string)
}

// Daemon is the dev.stubbe.lys.Screenshot1 object.
type Daemon struct{ screenshots Screenshots }

// NewDaemon serves screenshots.
func NewDaemon(screenshots Screenshots) *Daemon { return &Daemon{screenshots: screenshots} }

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, dbusx.Interface{Name: Address.Interface, Methods: d})
}

// Capture takes a screenshot as the user's settings say and returns the
// saved PNG. mode is region, output, screen or window, any other is
// InvalidArgs. It is Cancelled when the user cancelled the selection of a
// region, and Busy while a capture overlay is open.
func (d *Daemon) Capture(c portaldialogs.Caller, mode, target string) (string, *dbus.Error) {
	m, err := config.ParseScreenshotMode(mode)
	if err != nil {
		return "", dbusx.InvalidArgs(err.Error())
	}
	file, err := d.screenshots.Capture(c, Shot{Mode: m, Target: target})
	return file, dbusx.Refuse(err)
}

// CapturePrivate takes a screenshot for an app as Capture does, to a
// private file and with none of the user's save, clipboard or notification
// settings; pointer composites the pointer in.
func (d *Daemon) CapturePrivate(c portaldialogs.Caller, mode, target string, pointer bool) (string, *dbus.Error) {
	m, err := config.ParseScreenshotMode(mode)
	if err != nil {
		return "", dbusx.InvalidArgs(err.Error())
	}
	file, err := d.screenshots.CapturePrivate(c, PrivateShot{Mode: m, Target: target, Pointer: pointer})
	return file, dbusx.Refuse(err)
}

// PickColor lets the user pick a color of the screen and returns its sRGB
// channels in [0, 1]: Cancelled when the user cancelled, Busy while a
// capture overlay is open.
func (d *Daemon) PickColor(c portaldialogs.Caller) (r, g, b float64, refused *dbus.Error) {
	color, err := d.screenshots.PickColor(c)
	return color.R, color.G, color.B, dbusx.Refuse(err)
}

// PickColorText lets the user pick a color as PickColor does and returns
// it written in the format the readout showed at the click. format is the
// one the readout starts in, "" for the one last used, and one there is
// not is InvalidArgs; noLoupe shows a crosshair instead of the magnifier;
// copyText puts the text on the clipboard.
func (d *Daemon) PickColorText(c portaldialogs.Caller, format string, noLoupe, copyText bool) (string, *dbus.Error) {
	pick := Pick{NoLoupe: noLoupe, Copy: copyText}
	if format != "" {
		f, err := config.ParseColorFormat(format)
		if err != nil {
			return "", dbusx.InvalidArgs(err.Error())
		}
		pick.Format = f
	}
	text, err := d.screenshots.PickColorText(c, pick)
	return text, dbusx.Refuse(err)
}

// Read lets the user drag a region and returns its text (kind text) or
// what its QR code says (kind qr), any other kind is InvalidArgs. Nothing
// is saved. It is Cancelled when the user cancelled, Busy while a capture
// overlay is open.
func (d *Daemon) Read(c portaldialogs.Caller, kind string) (string, *dbus.Error) {
	k, err := config.ParseScreenReading(kind)
	if err != nil {
		return "", dbusx.InvalidArgs(err.Error())
	}
	text, err := d.screenshots.Read(c, k)
	return text, dbusx.Refuse(err)
}

// Dismiss cancels the selection, pick or reading of the caller with
// handle.
func (d *Daemon) Dismiss(handle string) *dbus.Error {
	d.screenshots.Dismiss(handle)
	return nil
}

// Client asks the running shell, or the one its call starts. Every call
// but Dismiss waits for the user.
type Client struct{ remote dbusx.Remote }

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client { return &Client{remote: dbusx.NewRemote(conn, Address)} }

// Capture takes a screenshot and returns the saved file; see
// Daemon.Capture.
func (c *Client) Capture(ctx context.Context, caller portaldialogs.Caller, shot Shot) (string, error) {
	return c.text(ctx, "take a screenshot", "Capture", caller, string(shot.Mode), shot.Target)
}

// CapturePrivate takes a screenshot for an app; see Daemon.CapturePrivate.
func (c *Client) CapturePrivate(ctx context.Context, caller portaldialogs.Caller, shot PrivateShot) (string, error) {
	return c.text(ctx, "take a screenshot", "CapturePrivate", caller, string(shot.Mode), shot.Target, shot.Pointer)
}

// PickColor lets the user pick a color; see Daemon.PickColor.
func (c *Client) PickColor(ctx context.Context, caller portaldialogs.Caller) (Color, error) {
	var color Color
	if err := c.remote.Call(ctx, "PickColor", []any{&color.R, &color.G, &color.B}, caller); err != nil {
		return Color{}, fmt.Errorf("pick a color: %w", err)
	}
	return color, nil
}

// PickColorText lets the user pick a color and returns it as text; see
// Daemon.PickColorText.
func (c *Client) PickColorText(ctx context.Context, caller portaldialogs.Caller, pick Pick) (string, error) {
	return c.text(ctx, "pick a color", "PickColorText", caller, string(pick.Format), pick.NoLoupe, pick.Copy)
}

// Read reads a region the user drags; see Daemon.Read.
func (c *Client) Read(ctx context.Context, caller portaldialogs.Caller, kind config.ScreenReading) (string, error) {
	return c.text(ctx, "read the screen", "Read", caller, string(kind))
}

// Dismiss cancels what the caller with handle waits for.
func (c *Client) Dismiss(ctx context.Context, handle string) error {
	return c.remote.Call(ctx, "Dismiss", nil, handle)
}

func (c *Client) text(ctx context.Context, what, method string, args ...any) (string, error) {
	text, err := dbusx.Ask[string](ctx, c.remote, method, args...)
	if err != nil {
		return "", fmt.Errorf("%s: %w", what, err)
	}
	return text, nil
}

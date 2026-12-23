package screenshot

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
	"github.com/stubbedev/lys/shell/shell/colorpicker"
)

// NewDaemon serves host as dev.stubbe.lys.Screenshot1.
func NewDaemon(host *Host) *screenshotipc.Daemon { return screenshotipc.NewDaemon(served{host}) }

// served is the host as the bus drives it, for which a cancel is an error.
type served struct{ host *Host }

// orCancelled is err, or dbusx.ErrCancelled when the user ended it: with
// nothing done, or by dismissing what was still running.
func orCancelled(done bool, err error) error {
	if errors.Is(err, context.Canceled) || err == nil && !done {
		return dbusx.ErrCancelled
	}
	return err
}

func (s served) Capture(c portaldialogs.Caller, shot screenshotipc.Shot) (string, error) {
	path, err := s.host.Capture(c, shot.Mode, shot.Target)
	return path, orCancelled(path != "", err)
}

func (s served) CapturePrivate(c portaldialogs.Caller, shot screenshotipc.PrivateShot) (string, error) {
	cursor := capture.CursorHidden
	if shot.Pointer {
		cursor = capture.CursorPainted
	}
	path, err := s.host.CapturePrivate(c, shot.Mode, shot.Target, cursor)
	return path, orCancelled(path != "", err)
}

func (s served) PickColor(c portaldialogs.Caller) (screenshotipc.Color, error) {
	color, picked, err := s.host.PickColor(c)
	return screenshotipc.Color{R: color[0], G: color[1], B: color[2]}, orCancelled(picked, err)
}

func (s served) PickColorText(c portaldialogs.Caller, pick screenshotipc.Pick) (string, error) {
	text, picked, err := s.host.PickColorText(c, colorpicker.Options{Format: pick.Format, NoLoupe: pick.NoLoupe}, pick.Copy)
	return text, orCancelled(picked, err)
}

func (s served) Read(c portaldialogs.Caller, kind config.ScreenReading) (string, error) {
	text, err := s.host.Read(c, kind)
	return text, orCancelled(text != "", err)
}

func (s served) Dismiss(handle string) { s.host.Dismiss(handle) }

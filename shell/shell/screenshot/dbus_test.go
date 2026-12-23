package screenshot

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
	"github.com/stubbedev/lys/shell/shell/regionoverlay"
)

// requests is everything the bus asks the host that an overlay answers.
func requests(h *Host) map[string]func() error {
	s, caller := served{h}, portaldialogs.Caller{}
	region := screenshotipc.Shot{Mode: config.ScreenshotRegion}
	return map[string]func() error{
		"Capture":        func() error { _, err := s.Capture(caller, region); return err },
		"CapturePrivate": func() error { _, err := s.CapturePrivate(caller, screenshotipc.PrivateShot{Shot: region}); return err },
		"PickColor":      func() error { _, err := s.PickColor(caller); return err },
		"PickColorText":  func() error { _, err := s.PickColorText(caller, screenshotipc.Pick{}); return err },
		"Read":           func() error { _, err := s.Read(caller, config.ScreenReadQR); return err },
	}
}

func TestAClosedOverlayIsACancel(t *testing.T) {
	h, _, _ := testHost(t, &fakeRegion{})
	h.Picker = fakePicker{}
	for name, request := range requests(h) {
		if err := request(); !errors.Is(err, dbusx.ErrCancelled) {
			t.Errorf("%s: %v, want ErrCancelled", name, err)
		}
	}
}

func TestARefusedOverlayIsBusyAndNoCancel(t *testing.T) {
	h, _, _ := testHost(t, &fakeRegion{err: regionoverlay.ErrBusy})
	h.Picker = fakePicker{err: regionoverlay.ErrBusy}
	for name, request := range requests(h) {
		if err := request(); !errors.Is(err, dbusx.ErrBusy) || errors.Is(err, dbusx.ErrCancelled) {
			t.Errorf("%s: %v, want ErrBusy", name, err)
		}
	}
}

func TestAReadingTheUserStopsIsACancel(t *testing.T) {
	h, _, _, _ := readHost(t, textFrame(t, "Error 42"))
	h.Text = func(ctx context.Context, _ string) (string, error) { <-ctx.Done(); return "", context.Cause(ctx) }
	h.Working = func(cancel func()) func() {
		cancel()
		return func() {}
	}
	if _, err := (served{h}).Read(portaldialogs.Caller{}, config.ScreenReadText); !errors.Is(err, dbusx.ErrCancelled) {
		t.Errorf("Read = %v, want ErrCancelled", err)
	}
	h.Text = func(context.Context, string) (string, error) { return "", errors.New("no engine") }
	if _, err := (served{h}).Read(portaldialogs.Caller{}, config.ScreenReadText); err == nil || errors.Is(err, dbusx.ErrCancelled) {
		t.Errorf("a failed Read = %v, want no cancel", err)
	}
}

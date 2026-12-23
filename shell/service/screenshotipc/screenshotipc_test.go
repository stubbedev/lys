package screenshotipc_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
)

// fake answers every request with what it was asked, or with the failure
// the test set.
type fake struct {
	failure   dbustest.Var[error]
	dismissed dbustest.Var[string]
}

func (f *fake) answer(what string, args ...any) (string, error) {
	if err := f.failure.Load(); err != nil {
		return "", err
	}
	return fmt.Sprintf(what+" %+v", args), nil
}

func (f *fake) Capture(c portaldialogs.Caller, shot screenshotipc.Shot) (string, error) {
	return f.answer("capture", c, shot)
}

func (f *fake) CapturePrivate(c portaldialogs.Caller, shot screenshotipc.PrivateShot) (string, error) {
	return f.answer("private", c, shot)
}

func (f *fake) PickColor(portaldialogs.Caller) (screenshotipc.Color, error) {
	return screenshotipc.Color{R: 0.5, G: 0.25, B: 1}, f.failure.Load()
}

func (f *fake) PickColorText(c portaldialogs.Caller, pick screenshotipc.Pick) (string, error) {
	return f.answer("pick", c, pick)
}

func (f *fake) Read(c portaldialogs.Caller, kind config.ScreenReading) (string, error) {
	return f.answer("read", c, kind)
}

func (f *fake) Dismiss(handle string) { f.dismissed.Store(handle) }

func serve(t *testing.T) (*fake, *screenshotipc.Client) {
	t.Helper()
	bus := dbustest.Start(t)
	f := &fake{}
	shellbustest.Serve(t, bus.Conn(t), screenshotipc.NewDaemon(f).Export)
	return f, screenshotipc.NewClient(bus.Conn(t))
}

var caller = portaldialogs.Caller{Handle: "/r/1", AppID: "org.app", ParentWindow: "wayland:x", Modal: true}

// calls is every call that waits for the user.
func calls(t *testing.T, c *screenshotipc.Client) map[string]func() (any, error) {
	shot := screenshotipc.Shot{Mode: config.ScreenshotWindow, Target: "id-7"}
	private := screenshotipc.PrivateShot{Shot: shot, Pointer: true}
	pick := screenshotipc.Pick{Format: config.ColorFormatOKLCH, NoLoupe: true, Copy: true}
	return map[string]func() (any, error){
		fmt.Sprintf("capture %+v", []any{caller, shot}):                   func() (any, error) { return c.Capture(t.Context(), caller, shot) },
		fmt.Sprintf("private %+v", []any{caller, private}):                func() (any, error) { return c.CapturePrivate(t.Context(), caller, private) },
		fmt.Sprintf("pick %+v", []any{caller, pick}):                      func() (any, error) { return c.PickColorText(t.Context(), caller, pick) },
		fmt.Sprintf("pick %+v", []any{caller, screenshotipc.Pick{}}):      func() (any, error) { return c.PickColorText(t.Context(), caller, screenshotipc.Pick{}) },
		fmt.Sprintf("read %+v", []any{caller, config.ScreenReadQR}):       func() (any, error) { return c.Read(t.Context(), caller, config.ScreenReadQR) },
		fmt.Sprintf("%+v", screenshotipc.Color{R: 0.5, G: 0.25, B: 1.00}): func() (any, error) { return c.PickColor(t.Context(), caller) },
	}
}

func TestEveryRequestCrossesTheBus(t *testing.T) {
	f, c := serve(t)
	for want, call := range calls(t, c) {
		got, err := call()
		if err != nil || fmt.Sprintf("%+v", got) != want {
			t.Errorf("answered %+v, %v; want %s", got, err, want)
		}
	}
	if err := c.Dismiss(t.Context(), caller.Handle); err != nil || f.dismissed.Load() != caller.Handle {
		t.Errorf("dismissed %q, %v; want %s", f.dismissed.Load(), err, caller.Handle)
	}
}

func TestAFailureIsToldApart(t *testing.T) {
	f, c := serve(t)
	named := []error{dbusx.ErrCancelled, dbusx.ErrBusy}
	for _, failure := range append(named, errors.New("no outputs available")) {
		f.failure.Store(failure)
		for name, call := range calls(t, c) {
			_, err := call()
			if err == nil || !strings.Contains(err.Error(), failure.Error()) {
				t.Errorf("%s: %v, want %q", name, err, failure)
			}
			for _, is := range named {
				if errors.Is(err, is) != errors.Is(failure, is) {
					t.Errorf("%s failed with %q, and errors.Is(err, %q) is %v", name, failure, is, errors.Is(err, is))
				}
			}
		}
	}
}

func TestWhatThereIsNotReachesNoUser(t *testing.T) {
	f, c := serve(t)
	f.failure.Store(errors.New("it was asked"))
	for why, call := range map[string]func() (string, error){
		`unknown screenshot mode "regoin"`: func() (string, error) {
			return c.Capture(t.Context(), caller, screenshotipc.Shot{Mode: "regoin"})
		},
		`unknown screenshot mode ""`: func() (string, error) {
			return c.CapturePrivate(t.Context(), caller, screenshotipc.PrivateShot{})
		},
		`unknown color format "lab"`: func() (string, error) {
			return c.PickColorText(t.Context(), caller, screenshotipc.Pick{Format: "lab"})
		},
		`unknown screen reading "ocr"`: func() (string, error) { return c.Read(t.Context(), caller, "ocr") },
	} {
		if _, err := call(); !errors.Is(err, dbusx.ErrInvalidArgs) || !strings.Contains(err.Error(), why) {
			t.Errorf("%v, want invalid arguments saying %s", err, why)
		}
	}
}

func TestAStoppedShellIsNotRunning(t *testing.T) {
	for name, call := range calls(t, screenshotipc.NewClient(dbustest.Start(t).Conn(t))) {
		if _, err := call(); !errors.Is(err, dbusx.ErrNotRunning) {
			t.Errorf("%s: %v, want ErrNotRunning", name, err)
		}
	}
}

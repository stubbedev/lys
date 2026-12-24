package capture

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
)

// within is s without what shows a window of an app past the limits.
func (s services) within() services {
	s.screenshots = op.Within(s.screenshots, func(client screenshots, limits op.Limits) screenshots {
		return limitedScreenshots{screenshots: client, desk: s.desk, limits: limits}
	})
	s.recorder = op.Within(s.recorder, func(client recorder, limits op.Limits) recorder {
		return limitedRecorder{recorder: client, desk: s.desk, limits: limits}
	})
	return s
}

type limitedScreenshots struct {
	screenshots

	desk   op.Service[desk]
	limits op.Limits
}

func (l limitedScreenshots) Capture(ctx context.Context, caller portaldialogs.Caller, shot screenshotipc.Shot) (string, error) {
	d, err := l.desk.Dial(ctx)
	if err != nil {
		return "", err
	}
	shown := anywhere
	switch shot.Mode {
	case config.ScreenshotWindow:
		if shot.Target, err = l.window(ctx, d, shot.Target); err != nil {
			return "", err
		}
		return l.screenshots.Capture(ctx, caller, shot)
	case config.ScreenshotOutput:
		var name *string
		if shot.Target != "" {
			name = &shot.Target
		}
		output, err := action.FindOutput(ctx, d, name)
		if err != nil {
			return "", err
		}
		shot.Target, shown = output.Name, on(output)
	}
	return unseen(ctx, d, l.limits, shown, func() (string, error) { return l.screenshots.Capture(ctx, caller, shot) })
}

// window is the identifier of the window that target names, or of the focused
// one, so that the picture is not of another one that gets the focus.
func (l limitedScreenshots) window(ctx context.Context, d desk, target string) (string, error) {
	windows, err := action.WindowsWithin(ctx, d, l.limits)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(windows, func(w wmipc.Window) bool {
		return w.ID.ToplevelIdentifier() == target || target == "" && w.Focused
	})
	switch {
	case i >= 0:
		return windows[i].ID.ToplevelIdentifier(), nil
	case target == "":
		return "", locale.Fail("capture-error-no-focused-window")
	default:
		return "", locale.Fail("capture-error-no-window", locale.Str("window", target))
	}
}

func (l limitedScreenshots) Read(ctx context.Context, caller portaldialogs.Caller, kind config.ScreenReading) (string, error) {
	d, err := l.desk.Dial(ctx)
	if err != nil {
		return "", err
	}
	return unseen(ctx, d, l.limits, anywhere, func() (string, error) { return l.screenshots.Read(ctx, caller, kind) })
}

// limitedRecorder records nothing while a window past the limits is open,
// which can be shown at any time of the recording.
type limitedRecorder struct {
	recorder

	desk   op.Service[desk]
	limits op.Limits
}

func (l limitedRecorder) require(ctx context.Context) error {
	d, err := l.desk.Dial(ctx)
	if err != nil {
		return err
	}
	return requireNone(ctx, d, l.limits, func(wmipc.Window) bool { return true })
}

func (l limitedRecorder) Start(ctx context.Context) (string, error) {
	if err := l.require(ctx); err != nil {
		return "", err
	}
	return l.recorder.Start(ctx)
}

func (l limitedRecorder) Resume(ctx context.Context) error {
	if err := l.require(ctx); err != nil {
		return err
	}
	return l.recorder.Resume(ctx)
}

func (l limitedRecorder) StartReplay(ctx context.Context) error {
	if err := l.require(ctx); err != nil {
		return err
	}
	return l.recorder.StartReplay(ctx)
}

func (l limitedRecorder) SaveReplay(ctx context.Context) (string, error) {
	if err := l.require(ctx); err != nil {
		return "", err
	}
	return l.recorder.SaveReplay(ctx)
}

// unseen is what look answers, unless a window past the limits is where shown
// tells, before it looks or once it has.
func unseen(ctx context.Context, d desk, limits op.Limits, shown func(wmipc.Window) bool, look func() (string, error)) (string, error) {
	check := func() error {
		overview, err := d.Overview(ctx)
		if err != nil {
			return err
		}
		return requireNone(ctx, d, limits, func(w wmipc.Window) bool { return overview || shown(w) })
	}
	if err := check(); err != nil {
		return "", err
	}
	seen, err := look()
	if err != nil {
		return "", err
	}
	if err := check(); err != nil {
		return "", err
	}
	return seen, nil
}

func requireNone(ctx context.Context, d desk, limits op.Limits, shown func(wmipc.Window) bool) error {
	past, err := action.AnyPast(ctx, d, limits, shown)
	if err == nil && past {
		err = op.Fail(op.Refused, "capture-error-shows-unreached")
	}
	return err
}

func anywhere(w wmipc.Window) bool { return w.Stack != nil }

// on tells whether output shows a window, which another one can have it too.
func on(output wmipc.Output) func(wmipc.Window) bool {
	return func(w wmipc.Window) bool {
		return anywhere(w) && (w.Output == output.Name || w.Output == output.MirrorOf || w.Rect.Overlaps(output.Rect))
	}
}

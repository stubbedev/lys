package layouts

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/wmipc"
)

// DefaultWait is how long a restore waits for each launched app's
// windows.
const DefaultWait = 30 * time.Second

// ErrAppNeverOpened is an app launched for a restore that did not open
// every window it was waited for within the wait.
var ErrAppNeverOpened = errors.New("the app did not open its windows in time")

// ErrWMGone is a restore whose lys-wm event stream ended while it still
// waited for windows.
var ErrWMGone = errors.New("lys-wm's event stream ended during the restore")

// Recorder reads what a snapshot records from lys-wm.
type Recorder interface {
	Outputs(ctx context.Context) ([]wmipc.Output, error)
	Windows(ctx context.Context) ([]wmipc.Window, error)
	WorkspaceLayouts(ctx context.Context) ([]wmipc.WorkspaceLayout, error)
}

// Opened follows the windows that open, until Close.
type Opened interface {
	Opened() <-chan wmipc.Window
	Close()
}

// Placer is lys-wm as a restore uses it.
type Placer interface {
	Outputs(ctx context.Context) ([]wmipc.Output, error)
	Windows(ctx context.Context) ([]wmipc.Window, error)
	SetWorkspaceLayout(ctx context.Context, l wmipc.WorkspaceLayout) error
	WatchOpened(ctx context.Context) (Opened, error)
}

// WM is lys-wm as the service uses it.
type WM interface {
	Recorder
	Placer
}

// Launcher starts the app an app id names, as the launcher would.
type Launcher interface {
	Launch(appID string) error
}

// Timers arms one-shot timers; stop disarms one, reporting whether it
// was still armed.
type Timers interface {
	AfterFunc(d time.Duration, fn func()) (stop func() bool)
}

// Store keeps the one saved layout.
type Store interface {
	// Load is the saved layout, ErrNoLayout when none is.
	Load() (Layout, error)
	Save(l Layout) error
}

// AppError is an app whose windows a restore left out: Missing of them,
// for Err (the launch's error or ErrAppNeverOpened).
type AppError struct {
	AppID   string
	Missing int
	Err     error
}

func (e *AppError) Error() string {
	return fmt.Sprintf("restore %d window(s) of %s: %v", e.Missing, e.AppID, e.Err)
}

func (e *AppError) Unwrap() error { return e.Err }

// WorkspaceError is a workspace lys-wm refused to lay out as recorded.
type WorkspaceError struct {
	Workspace int
	Err       error
}

func (e *WorkspaceError) Error() string {
	return fmt.Sprintf("lay out workspace %d: %v", e.Workspace, e.Err)
}

func (e *WorkspaceError) Unwrap() error { return e.Err }

// Report is what a restore did: how many windows it placed, which apps
// it launched, which recorded outputs were gone and where their
// workspaces went, and what it left out.
type Report struct {
	Placed     int
	Launched   []string
	Moves      []OutputMove
	Apps       []*AppError
	Workspaces []*WorkspaceError
}

// Complete reports whether every recorded window was placed.
func (r Report) Complete() bool { return len(r.Apps) == 0 && len(r.Workspaces) == 0 }

// Service saves the layout of lys-wm's workspaces and restores it.
type Service struct {
	wm     WM
	store  Store
	launch Launcher
	timers Timers
	wait   time.Duration
}

// New is a service over wm and store, launching apps with launch and
// waiting wait for each on timers.
func New(wm WM, store Store, launch Launcher, timers Timers, wait time.Duration) *Service {
	return &Service{wm: wm, store: store, launch: launch, timers: timers, wait: wait}
}

// Save records the workspaces as lys-wm lays them out now and keeps
// them in the store, replacing the layout saved before.
func (s *Service) Save(ctx context.Context) (Saved, error) {
	layouts, err := s.wm.WorkspaceLayouts(ctx)
	if err != nil {
		return Saved{}, fmt.Errorf("save the layout: %w", err)
	}
	windows, err := s.wm.Windows(ctx)
	if err != nil {
		return Saved{}, fmt.Errorf("save the layout: %w", err)
	}
	outputs, err := s.wm.Outputs(ctx)
	if err != nil {
		return Saved{}, fmt.Errorf("save the layout: %w", err)
	}
	l, saved, err := Snapshot(layouts, windows, outputs)
	if err != nil {
		return Saved{}, fmt.Errorf("save the layout: %w", err)
	}
	if err := s.store.Save(l); err != nil {
		return Saved{}, err
	}
	return saved, nil
}

// Stored reports whether a layout is saved; a saved document this
// shell cannot read is an error, not none.
func (s *Service) Stored() (bool, error) {
	_, err := s.store.Load()
	if errors.Is(err, ErrNoLayout) {
		return false, nil
	}
	return err == nil, err
}

// Restore lays the saved layout out again: running windows of the
// recorded apps move into place at once, each app missing a window is
// launched once per window it misses, and each window it opens is
// placed as it appears. An app that does not open all of them within
// the wait, or whose launch fails, is left out with an AppError; a
// workspace lys-wm refuses is left out with a WorkspaceError. The
// error is for a restore that could not run at all.
func (s *Service) Restore(ctx context.Context) (Report, error) {
	l, err := s.store.Load()
	if err != nil {
		return Report{}, err
	}
	return s.restore(ctx, l)
}

type timeout struct{ app string }

func (s *Service) restore(ctx context.Context, l Layout) (Report, error) {
	watch, err := s.wm.WatchOpened(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("restore the layout: %w", err)
	}
	defer watch.Close()
	outputs, err := s.wm.Outputs(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("restore the layout: %w", err)
	}
	running, err := s.wm.Windows(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("restore the layout: %w", err)
	}
	r, err := newRestoration(l, outputs, running)
	if err != nil {
		return Report{}, fmt.Errorf("restore the layout: %w", err)
	}
	run := &restoreRun{service: s, r: r, report: Report{Moves: r.moves}, refused: map[int]*WorkspaceError{}}
	for i := range r.layouts {
		run.place(ctx, i)
	}
	timeouts := make(chan timeout)
	done := make(chan struct{})
	defer close(done)
	var stops []func() bool
	defer func() {
		for _, stop := range stops {
			stop()
		}
	}()
	for _, m := range r.missing() {
		if err := s.launchAll(m); err != nil {
			run.leaveOut(m.app, err)
			continue
		}
		run.report.Launched = append(run.report.Launched, m.app)
		stops = append(stops, s.timers.AfterFunc(s.wait, func() {
			select {
			case timeouts <- timeout{app: m.app}:
			case <-done:
			}
		}))
	}
	for r.waiting() {
		select {
		case w, ok := <-watch.Opened():
			if !ok {
				return run.abort(cmp.Or(ctx.Err(), ErrWMGone))
			}
			if i, ok := r.opened(w); ok {
				run.place(ctx, i)
			}
		case t := <-timeouts:
			run.leaveOut(t.app, ErrAppNeverOpened)
		case <-ctx.Done():
			return run.abort(ctx.Err())
		}
	}
	return run.finish(), nil
}

func (s *Service) launchAll(m appCount) error {
	for range m.n {
		if err := s.launch.Launch(m.app); err != nil {
			return fmt.Errorf("launch %s: %w", m.app, err)
		}
	}
	return nil
}

type restoreRun struct {
	service *Service
	r       *restoration
	report  Report
	refused map[int]*WorkspaceError
}

func (run *restoreRun) place(ctx context.Context, i int) {
	l, ok := run.r.layout(i)
	if !ok {
		return
	}
	if err := run.service.wm.SetWorkspaceLayout(ctx, l); err != nil {
		run.refused[i] = &WorkspaceError{Workspace: l.Workspace, Err: err}
		return
	}
	delete(run.refused, i)
}

func (run *restoreRun) leaveOut(app string, err error) {
	if n := run.r.abandon(app); n > 0 {
		run.report.Apps = append(run.report.Apps, &AppError{AppID: app, Missing: n, Err: err})
	}
}

func (run *restoreRun) abort(err error) (Report, error) {
	for _, m := range run.r.missing() {
		run.leaveOut(m.app, err)
	}
	return run.finish(), fmt.Errorf("restore the layout: %w", err)
}

func (run *restoreRun) finish() Report {
	for i := range run.r.layouts {
		if refusal, refused := run.refused[i]; refused {
			run.report.Workspaces = append(run.report.Workspaces, refusal)
			continue
		}
		if l, ok := run.r.layout(i); ok {
			run.report.Placed += len(l.Windows())
		}
	}
	return run.report
}

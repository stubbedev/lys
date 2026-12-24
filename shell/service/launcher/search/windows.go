package search

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// Windows offers the open windows to jump to, on whichever compositor
// the shell runs on, minimized ones among them. The focused window stays
// out: nothing to jump to.
type Windows struct {
	backend modes.WindowBackend
}

// NewWindows uses backend; nil (no compositor it knows) offers nothing.
func NewWindows(backend modes.WindowBackend) *Windows { return &Windows{backend: backend} }

// Spec implements Provider.
func (*Windows) Spec() Spec { return Spec{Section: SectionWindows, Weight: 8} }

// Load implements Provider.
func (w *Windows) Load(ctx context.Context, publish func([]Entry)) {
	if w.backend == nil {
		return
	}
	list, err := w.backend.List(ctx)
	if err != nil {
		log.Printf("launcher: list windows: %v", err)
		return
	}
	entries := make([]Entry, 0, len(list))
	for _, win := range list {
		if win.Focused {
			continue
		}
		entries = append(entries, Entry{
			ID: "window:" + win.ID, Learn: "window:" + strings.ToLower(win.Class), Title: windowTitle(win), Subtitle: windowSubtitle(win),
			Icon: launcher.IconName(strings.ToLower(win.Class)), Data: win, Preview: win.Preview(),
		})
	}
	publish(entries)
}

// windowTitle names win: its title, else its application.
func windowTitle(win modes.WindowInfo) string {
	if win.Title == "" {
		return win.Class
	}
	return win.Title
}

// windowSubtitle is win's application, where it is, and whether it is
// minimized.
func windowSubtitle(win modes.WindowInfo) string {
	where := win.Class
	if win.Workspace != "" {
		where = shelllocale.T("launcher-window-on-workspace", i18n.Str("class", win.Class), i18n.Str("workspace", win.Workspace))
	}
	if win.Minimized {
		return shelllocale.T("launcher-window-minimized", i18n.Str("where", where))
	}
	return where
}

// windowAction offers one action on a window row, false where the
// backend cannot do it or the window does not take it.
type windowAction func(w *Windows, win modes.WindowInfo) (Action, bool)

// windowManagement are what a window offers beyond switching to it, in
// the order the actions panel lists them.
var windowManagement = []windowAction{
	(*Windows).moveToWorkspace, (*Windows).moveToOutput,
	(*Windows).toggleFloating, (*Windows).toggleFullscreen, (*Windows).minimizeOrRestore,
	(*Windows).close, (*Windows).copyTitle,
}

// windowActions are what a window row offers, the first the default.
var windowActions = append([]windowAction{(*Windows).switchTo}, windowManagement...)

// Actions implements Provider.
func (w *Windows) Actions(e Entry) []Action {
	win, ok := e.Data.(modes.WindowInfo)
	if !ok || w.backend == nil {
		return nil
	}
	return w.offered(win, windowActions)
}

// offered are the actions of offers win takes.
func (w *Windows) offered(win modes.WindowInfo, offers []windowAction) []Action {
	out := make([]Action, 0, len(offers))
	for _, offer := range offers {
		if a, ok := offer(w, win); ok {
			out = append(out, a)
		}
	}
	return out
}

func (w *Windows) switchTo(win modes.WindowInfo) (Action, bool) {
	return w.act(win, shelllocale.T("launcher-action-switch-window"), symbolic.AppWindow, func(ctx context.Context) error {
		return w.backend.Focus(ctx, win.ID)
	}), true
}

func (w *Windows) close(win modes.WindowInfo) (Action, bool) {
	return w.act(win, shelllocale.T("launcher-action-close-window"), symbolic.Close, func(ctx context.Context) error {
		return w.backend.Close(ctx, win.ID)
	}), true
}

func (*Windows) copyTitle(win modes.WindowInfo) (Action, bool) {
	return copyAction(shelllocale.T("launcher-action-copy-title"), win.Title), true
}

func (w *Windows) toggleFloating(win modes.WindowInfo) (Action, bool) {
	f, ok := w.backend.(modes.WindowFloatToggler)
	if !ok {
		return Action{}, false
	}
	return w.act(win, shelllocale.T("launcher-action-toggle-floating"), symbolic.Layers, func(ctx context.Context) error {
		return f.ToggleFloating(ctx, win.ID)
	}), true
}

func (w *Windows) toggleFullscreen(win modes.WindowInfo) (Action, bool) {
	f, ok := w.backend.(modes.WindowFullscreenToggler)
	if !ok {
		return Action{}, false
	}
	return w.act(win, shelllocale.T("launcher-action-toggle-fullscreen"), symbolic.Scale, func(ctx context.Context) error {
		return f.ToggleFullscreen(ctx, win.ID)
	}), true
}

func (w *Windows) minimizeOrRestore(win modes.WindowInfo) (Action, bool) {
	m, ok := w.backend.(modes.WindowMinimizer)
	if !ok {
		return Action{}, false
	}
	if win.Minimized {
		return w.act(win, shelllocale.T("launcher-action-restore-window"), symbolic.AppWindow, func(ctx context.Context) error {
			return m.Restore(ctx, win.ID)
		}), true
	}
	return w.act(win, shelllocale.T("launcher-action-minimize-window"), symbolic.Minus, func(ctx context.Context) error {
		return m.Minimize(ctx, win.ID)
	}), true
}

func (w *Windows) moveToWorkspace(win modes.WindowInfo) (Action, bool) {
	m, ok := w.backend.(modes.WindowWorkspaceMover)
	if !ok {
		return Action{}, false
	}
	title := shelllocale.T("launcher-action-move-to-workspace")
	move := func(ctx context.Context, ws modes.WorkspaceInfo) Outcome {
		return w.held(ctx, win, title, func(ctx context.Context) error { return m.MoveToWorkspace(ctx, win.ID, ws) })
	}
	level := func() *Level {
		return &Level{
			Title:       shelllocale.T("launcher-move-window-to-workspace", i18n.Str("window", windowTitle(win))),
			Placeholder: shelllocale.T("launcher-placeholder-workspace"),
			Providers: []Provider{&targets[modes.WorkspaceInfo]{
				list: m.Workspaces,
				entry: func(ws modes.WorkspaceInfo) (Entry, bool) {
					return workspaceEntry(ws), ws.Label() != win.Workspace
				},
				act: func(ws modes.WorkspaceInfo) Action {
					return Action{Title: shelllocale.T("launcher-action-move-here"), Icon: symbolic.LayoutGrid, Run: func(ctx context.Context) Outcome { return move(ctx, ws) }}
				},
			}},
			Submit: func(ctx context.Context, text string) Outcome {
				n, ok := workspaceNumber(text)
				if !ok {
					return Stay{Message: shelllocale.T("launcher-workspace-number-expected")}
				}
				return move(ctx, modes.WorkspaceInfo{Number: n})
			},
			SubmitTitle: shelllocale.T("launcher-action-move-to-typed-workspace"),
		}
	}
	return pushAction(title, symbolic.LayoutGrid, level), true
}

func (w *Windows) moveToOutput(win modes.WindowInfo) (Action, bool) {
	m, ok := w.backend.(modes.WindowOutputMover)
	if !ok {
		return Action{}, false
	}
	title := shelllocale.T("launcher-action-move-to-output")
	level := func() *Level {
		return &Level{
			Title:       shelllocale.T("launcher-move-window-to-output", i18n.Str("window", windowTitle(win))),
			Placeholder: shelllocale.T("launcher-placeholder-filter"),
			Providers: []Provider{&targets[string]{
				list: m.Outputs,
				entry: func(output string) (Entry, bool) {
					return Entry{ID: "output:" + output, Title: output, Icon: iconOutput}, true
				},
				act: func(output string) Action {
					return Action{Title: shelllocale.T("launcher-action-move-here"), Icon: symbolic.Monitor, Run: func(ctx context.Context) Outcome {
						return w.held(ctx, win, title, func(ctx context.Context) error { return m.MoveToOutput(ctx, win.ID, output) })
					}}
				},
			}},
		}
	}
	return pushAction(title, symbolic.Monitor, level), true
}

// pushAction enters the level level builds.
func pushAction(title, icon string, level func() *Level) Action {
	return Action{Title: title, Icon: icon, Run: func(context.Context) Outcome { return Push{Level: level()} }}
}

// act is the action title on win: do, once win is still open, then
// close the panel.
func (w *Windows) act(win modes.WindowInfo, title, icon string, do func(ctx context.Context) error) Action {
	return Action{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome { return w.held(ctx, win, title, do) }}
}

// held runs do while win is still open and closes the panel; a window
// closed since it was listed says so and leaves the panel open.
func (w *Windows) held(ctx context.Context, win modes.WindowInfo, title string, do func(ctx context.Context) error) Outcome {
	list, err := w.backend.List(ctx)
	if err != nil {
		return failed(title, err)
	}
	if !slices.ContainsFunc(list, func(o modes.WindowInfo) bool { return o.ID == win.ID }) {
		return Failed{Summary: shelllocale.T("launcher-window-gone", i18n.Str("window", windowTitle(win))), Err: errWindowGone}
	}
	if err := do(ctx); err != nil {
		return failed(title, err)
	}
	return Close{}
}

// errWindowGone is a window closed since it was listed.
var errWindowGone = errors.New("the window is no longer open")

// targets are the rows of a level that picks where something goes: what
// list lists, as entry shows each (false leaves it out), each acted on by
// act.
type targets[T any] struct {
	list  func(ctx context.Context) ([]T, error)
	entry func(T) (Entry, bool)
	act   func(T) Action
}

// Spec implements Provider.
func (*targets[T]) Spec() Spec { return Spec{Section: SectionNone} }

// Load implements Loader. A list that cannot be read shows nothing, and
// is logged.
func (t *targets[T]) Load(ctx context.Context, publish func([]Entry)) {
	list, err := t.list(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("launcher: list targets: %v", err)
		}
		return
	}
	entries := make([]Entry, 0, len(list))
	for _, v := range list {
		if e, ok := t.entry(v); ok {
			e.Data = v
			entries = append(entries, e)
		}
	}
	publish(entries)
}

// Actions implements Provider.
func (t *targets[T]) Actions(e Entry) []Action {
	v, ok := e.Data.(T)
	if !ok {
		return nil
	}
	return []Action{t.act(v)}
}

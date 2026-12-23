package lyswm

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// WindowsWatcher follows every window: seeded from the windows request
// once the stream is open, then kept by the window events alone, ticking
// after each. Each event sets what it reports, so one that the seed
// already holds changes nothing.
type WindowsWatcher struct {
	*Watcher
	mu      sync.Mutex
	windows []wmipc.Window
}

// WatchWindows follows the windows. changes are the events beside open and
// close to follow, each keeping the fields it reports; the other fields
// stay as they were when the window was seeded or opened.
func WatchWindows(ctx context.Context, wm *wmclient.Client, changes ...wmipc.EventKind) (*WindowsWatcher, error) {
	ww := &WindowsWatcher{}
	seed := func(ctx context.Context) (func(), error) {
		windows, err := wm.Windows(ctx)
		if err != nil {
			return nil, fmt.Errorf("seed the windows: %w", err)
		}
		return func() { ww.replace(windows) }, nil
	}
	w, err := watch(ctx, wm, append([]wmipc.EventKind{wmipc.EventOpen, wmipc.EventClose}, changes...), follower{seed: seed, take: applied(ww.apply)})
	if err != nil {
		return nil, err
	}
	ww.Watcher = w
	return ww, nil
}

// Windows is every mapped window, oldest first, as the last event left
// them.
func (w *WindowsWatcher) Windows() []wmipc.Window {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]wmipc.Window, len(w.windows))
	for i, win := range w.windows {
		out[i] = win
		if win.Stack != nil {
			out[i].Stack = new(*win.Stack)
		}
	}
	return out
}

func (w *WindowsWatcher) replace(windows []wmipc.Window) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.windows = windows
}

func (w *WindowsWatcher) apply(e wmipc.Event) {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch e := e.(type) {
	case wmipc.OpenEvent:
		if i := w.index(e.Window.ID); i >= 0 {
			w.windows[i] = e.Window.Window
			return
		}
		w.windows = append(w.windows, e.Window.Window)
	case wmipc.CloseEvent:
		w.windows = slices.DeleteFunc(w.windows, func(win wmipc.Window) bool { return win.ID == e.Window })
	case wmipc.FocusEvent:
		for i := range w.windows {
			w.windows[i].Focused = e.Window != nil && w.windows[i].ID == *e.Window
		}
	case wmipc.MoveEvent:
		w.update(e.Window, func(win *wmipc.Window) { win.Workspace = e.Workspace })
	case wmipc.TitleEvent:
		w.update(e.Window, func(win *wmipc.Window) { win.Title = e.Title })
	case wmipc.AppIDEvent:
		w.update(e.Window, func(win *wmipc.Window) { win.AppID = e.AppID })
	case wmipc.RectEvent:
		w.update(e.Window, func(win *wmipc.Window) { win.Output, win.Rect = e.Output, e.Rect })
	case wmipc.ModeEvent:
		w.update(e.Window, func(win *wmipc.Window) { win.Floating, win.Fullscreen = e.Floating, e.Fullscreen })
	case wmipc.UrgentEvent:
		w.update(e.Window, func(win *wmipc.Window) { win.Urgent = e.Urgent })
	case wmipc.MinimizedEvent:
		w.update(e.Window, func(win *wmipc.Window) { win.Minimized = e.Minimized })
	case wmipc.AsleepEvent:
		w.update(e.Window, func(win *wmipc.Window) { win.Asleep = e.Asleep })
	case wmipc.StackEvent:
		w.update(e.Window, func(win *wmipc.Window) { win.Stack = e.Stack })
	}
}

func (w *WindowsWatcher) index(id wmipc.WindowID) int {
	return slices.IndexFunc(w.windows, func(win wmipc.Window) bool { return win.ID == id })
}

func (w *WindowsWatcher) update(id wmipc.WindowID, set func(*wmipc.Window)) {
	if i := w.index(id); i >= 0 {
		set(&w.windows[i])
	}
}

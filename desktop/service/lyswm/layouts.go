package lyswm

import (
	"encoding/json"
	"sync"

	"github.com/stubbedev/lys/lib/wmipc"
)

// WorkspaceLayouts are the layouts of the numbered workspaces that hold
// a tiled or floating window, in workspace order.
func WorkspaceLayouts() ([]wmipc.WorkspaceLayout, error) {
	var out []wmipc.WorkspaceLayout
	return out, call(request{Request: string(wmipc.KindWorkspaceLayouts)}, &out)
}

// SetWorkspaceLayout builds l: its windows move to its workspace, on its
// output, the workspace's tree is rebuilt as l's and its floating
// windows take their rects. lys-wm refuses it, changing nothing, with
// wmipc.ErrLayoutStale when a window or the output l names is gone and
// with wmipc.ErrLayoutImpossible when l cannot be built.
func SetWorkspaceLayout(l wmipc.WorkspaceLayout) error {
	err := call(request{Request: string(wmipc.KindSetWorkspaceLayout), WorkspaceLayout: &l}, nil)
	return refusedFor(err, wmipc.ErrLayoutStale, wmipc.ErrLayoutImpossible)
}

// OpenedWatcher follows the windows that open, each delivered once on
// Opened, in the order lys-wm maps them.
type OpenedWatcher struct {
	*Watcher
	opened chan wmipc.Window
	done   chan struct{}
	ending sync.Once
}

// WatchOpened opens the event stream and follows the windows that open
// from now on. Opened closes when the stream ends.
func WatchOpened() (*OpenedWatcher, error) {
	ow := &OpenedWatcher{opened: make(chan wmipc.Window), done: make(chan struct{})}
	onEvent := func(e event) {
		if e.Event != wmipc.EventOpen {
			return
		}
		var w wmipc.Window
		if err := json.Unmarshal(e.Window, &w); err != nil || w.ID == 0 {
			return
		}
		select {
		case ow.opened <- w:
		case <-ow.done:
		}
	}
	w, err := watch([]wmipc.EventKind{wmipc.EventOpen}, watchHooks{onEvent: onEvent})
	if err != nil {
		return nil, err
	}
	ow.Watcher = w
	go func() {
		for range w.Ticks() {
		}
		ow.end()
		close(ow.opened)
	}()
	return ow, nil
}

func (w *OpenedWatcher) end() { w.ending.Do(func() { close(w.done) }) }

// Close ends the stream, dropping an opened window no one took.
func (w *OpenedWatcher) Close() {
	w.end()
	w.Watcher.Close()
}

// Opened delivers each window that opens; it closes when the stream
// ends, by Close or because lys-wm went away.
func (w *OpenedWatcher) Opened() <-chan wmipc.Window { return w.opened }

package lyswm

import (
	"context"
	"sync"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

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
func WatchOpened(ctx context.Context, wm *wmclient.Client) (*OpenedWatcher, error) {
	ow := &OpenedWatcher{opened: make(chan wmipc.Window), done: make(chan struct{})}
	w, err := watch(ctx, wm, []wmipc.EventKind{wmipc.EventOpen}, follower{ticks: applied(func(e wmipc.OpenEvent) {
		select {
		case ow.opened <- e.Window.Window:
		case <-ow.done:
		}
	})})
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

package lyswm

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

const openedBacklog = 256

var errOpenedBehind = errors.New("lys-wm: a watch of opened windows ends, for no one takes them")

// OpenedWatcher follows the windows that open, each delivered once on
// Opened, in the order lys-wm maps them.
type OpenedWatcher struct {
	*Watcher
	opened chan wmipc.Window
}

// WatchOpened follows the windows that open from now on. Opened closes
// when the stream ends, or when no one takes from it for openedBacklog
// windows.
func WatchOpened(ctx context.Context, wm *wmclient.Client) (*OpenedWatcher, error) {
	ow := &OpenedWatcher{opened: make(chan wmipc.Window, openedBacklog)}
	w, err := watch(ctx, wm, []wmipc.EventKind{wmipc.EventOpen}, follower{
		take: func(e wmipc.Event) (bool, error) {
			open, ok := e.(wmipc.OpenEvent)
			if !ok {
				return false, nil
			}
			select {
			case ow.opened <- open.Window.Window:
				return true, nil
			default:
				return false, errOpenedBehind
			}
		},
		ended: func() { close(ow.opened) },
	})
	if err != nil {
		return nil, err
	}
	ow.Watcher = w
	return ow, nil
}

// Opened delivers each window that opens; it closes, after those not
// taken yet, when the stream ends, by Close or because lys-wm went away.
func (w *OpenedWatcher) Opened() <-chan wmipc.Window { return w.opened }

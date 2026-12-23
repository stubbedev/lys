package lyswm

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// OutputsWatcher follows lys-wm's outputs: seeded from the outputs
// request once the stream is open, then kept by the output events,
// ticking after each.
type OutputsWatcher struct {
	*Watcher
	mu      sync.Mutex
	outputs map[string]wmipc.Output
	primary string
}

// WatchOutputs follows the outputs.
func WatchOutputs(ctx context.Context, wm *wmclient.Client) (*OutputsWatcher, error) {
	ow := &OutputsWatcher{}
	seed := func(ctx context.Context) (func(), error) {
		outputs, err := wm.Outputs(ctx)
		if err != nil {
			return nil, fmt.Errorf("seed the outputs: %w", err)
		}
		return func() { ow.replace(outputs) }, nil
	}
	w, err := watch(ctx, wm, []wmipc.EventKind{wmipc.EventOutput}, follower{seed: seed, take: applied(ow.apply)})
	if err != nil {
		return nil, err
	}
	ow.Watcher = w
	return ow, nil
}

// Primary is the connector of the primary output as the last event left
// it; empty while lys-wm marks none.
func (w *OutputsWatcher) Primary() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.primary
}

// OLED is the connectors of the outputs lys-wm reports as OLED panels,
// sorted.
func (w *OutputsWatcher) OLED() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var names []string
	for _, name := range slices.Sorted(maps.Keys(w.outputs)) {
		if w.outputs[name].Capabilities.OLED {
			names = append(names, name)
		}
	}
	return names
}

func (w *OutputsWatcher) replace(outputs []wmipc.Output) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.outputs, w.primary = make(map[string]wmipc.Output, len(outputs)), ""
	for _, o := range outputs {
		w.outputs[o.Name] = o
		if o.Primary {
			w.primary = o.Name
		}
	}
}

func (w *OutputsWatcher) apply(changed wmipc.OutputEvent) {
	o, removed := changed.Output, changed.Change == wmipc.OutputRemoved
	w.mu.Lock()
	defer w.mu.Unlock()
	if removed {
		delete(w.outputs, o.Name)
	} else {
		w.outputs[o.Name] = o
	}
	switch {
	case o.Primary && !removed:
		w.primary = o.Name
	case w.primary == o.Name:
		w.primary = ""
	}
}

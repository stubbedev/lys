package bar

import (
	"context"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// launcherOutputs is the compositor's outputs as the launcher's Displays
// source reads and changes them: an output-management connection made
// the first time they are asked for and kept for the shell's lifetime,
// so a change's revert still reaches the compositor once the panel has
// closed, and on lys-wm its outputs with their mirrors and the primary.
type launcherOutputs struct {
	compositor compositor.Kind
	wm         *wmclient.Client

	mu      sync.Mutex
	manager *outputs.Manager
	heads   []outputs.Head
}

// connected is the kept connection and the heads it last heard, made
// now when there is none.
func (o *launcherOutputs) connected() (*outputs.Manager, []outputs.Head, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.manager == nil {
		m, err := outputs.Connect(func(heads []outputs.Head) {
			o.mu.Lock()
			o.heads = heads
			o.mu.Unlock()
		})
		if err != nil {
			return nil, nil, err
		}
		o.manager = m
	}
	return o.manager, slices.Clone(o.heads), nil
}

// View implements search.DisplayOutputs.
func (o *launcherOutputs) View(ctx context.Context) (outputs.View, error) {
	_, heads, err := o.connected()
	if err != nil {
		return outputs.View{}, err
	}
	v := outputs.View{Heads: heads}
	if o.compositor != compositor.LysWM {
		return v, nil
	}
	v.Outputs, err = o.wm.Outputs(ctx)
	return v, err
}

// Control implements search.DisplayOutputs: heads through the kept
// connection, roles through lys-wm.
func (o *launcherOutputs) Control() outputs.Control {
	return outputs.NewControl(launcherLayout{o}, outputs.LysWM{WM: o.wm})
}

// launcherLayout applies layouts through the kept connection.
type launcherLayout struct{ o *launcherOutputs }

func (l launcherLayout) Test(settings []outputs.Setting) error {
	m, _, err := l.o.connected()
	if err != nil {
		return err
	}
	return m.Test(settings)
}

func (l launcherLayout) Apply(settings []outputs.Setting) error {
	m, _, err := l.o.connected()
	if err != nil {
		return err
	}
	return m.Apply(settings)
}

// close closes the kept connection, if one was made.
func (o *launcherOutputs) close() {
	o.mu.Lock()
	m := o.manager
	o.manager = nil
	o.mu.Unlock()
	if m != nil {
		m.Close()
	}
}

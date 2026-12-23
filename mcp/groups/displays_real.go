package groups

import (
	"context"
	"errors"
	"os"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// connectOutputs connects to the compositor's output management, calling
// onHeads with every set of heads it announces, the first ones before it
// returns: outputs.Connect.
type connectOutputs func(onHeads func([]outputs.Head)) (*outputs.Manager, error)

type RealDisplays struct {
	kind    compositor.Kind
	connect connectOutputs
	wm      *wmclient.Client

	mu      sync.Mutex
	manager *outputs.Manager
	heads   []outputs.Head
	// dialing is closed once the connection being made is made or failed,
	// with dialErr its failure; nil while none is being made.
	dialing chan struct{}
	dialErr error
}

func NewRealDisplays(wm *wmclient.Client) *RealDisplays {
	return &RealDisplays{kind: compositor.Detect(os.Getenv), connect: outputs.Connect, wm: wm}
}

// connected is the output manager and the heads it last announced,
// connecting first if no connection is made. The connection is made off
// the caller's goroutine and without r.mu held, as Connect announces its
// first heads through the callback before it returns; ctx ends the wait
// for it.
func (r *RealDisplays) connected(ctx context.Context) (*outputs.Manager, []outputs.Head, error) {
	r.mu.Lock()
	if r.manager != nil {
		defer r.mu.Unlock()
		return r.manager, slices.Clone(r.heads), nil
	}
	if r.dialing == nil {
		r.dialing = make(chan struct{})
		go r.dial(r.dialing)
	}
	done := r.dialing
	r.mu.Unlock()
	select {
	case <-done:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.manager == nil {
		if r.dialing == done {
			r.dialing = nil
		}
		return nil, nil, r.dialErr
	}
	return r.manager, slices.Clone(r.heads), nil
}

func (r *RealDisplays) dial(done chan struct{}) {
	m, err := r.connect(func(heads []outputs.Head) {
		r.mu.Lock()
		r.heads = heads
		r.mu.Unlock()
	})
	r.mu.Lock()
	r.manager, r.dialErr = m, err
	r.mu.Unlock()
	close(done)
}

func (r *RealDisplays) View(ctx context.Context) (outputs.View, error) {
	if err := ctx.Err(); err != nil {
		return outputs.View{}, err
	}
	_, heads, err := r.connected(ctx)
	if err != nil {
		return outputs.View{}, err
	}
	v := outputs.View{Heads: heads}
	if r.kind == compositor.LysWM {
		v.Outputs, err = r.wm.Outputs(ctx)
	}
	return v, err
}

func (r *RealDisplays) control(ctx context.Context) outputs.Control {
	return outputs.NewControl(realLayout{d: r, ctx: ctx}, outputs.LysWM{WM: r.wm})
}

func (r *RealDisplays) Edit(ctx context.Context, name string, edit outputs.Edit) error {
	v, err := r.View(ctx)
	if err != nil {
		return err
	}
	_, err = r.control(ctx).Edit(v, name, edit)
	return err
}

func (r *RealDisplays) Mirror(ctx context.Context, output, source string) error {
	v, err := r.View(ctx)
	if err != nil {
		return err
	}
	_, err = r.control(ctx).Mirror(v, output, source)
	return err
}

func (r *RealDisplays) Unmirror(ctx context.Context, output string) error {
	v, err := r.View(ctx)
	if err != nil {
		return err
	}
	_, err = r.control(ctx).Unmirror(v, output)
	return err
}

func (r *RealDisplays) MakePrimary(ctx context.Context, output string) error {
	v, err := r.View(ctx)
	if err != nil {
		return err
	}
	_, err = r.control(ctx).MakePrimary(v, output)
	return err
}

func (r *RealDisplays) ClearPrimary(ctx context.Context) error {
	if r.kind != compositor.LysWM {
		return errors.New("displays: clearing the primary output needs lys-wm")
	}
	return r.wm.Dispatch(ctx, wmipc.ActionClearPrimaryOutput)
}

type realLayout struct {
	d   *RealDisplays
	ctx context.Context
}

func (l realLayout) Test(settings []outputs.Setting) error {
	m, _, err := l.d.connected(l.ctx)
	if err != nil {
		return err
	}
	return m.Test(settings)
}

func (l realLayout) Apply(settings []outputs.Setting) error {
	m, _, err := l.d.connected(l.ctx)
	if err != nil {
		return err
	}
	return m.Apply(settings)
}

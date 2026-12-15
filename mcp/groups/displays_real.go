package groups

import (
	"context"
	"errors"
	"os"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/desktop/service/outputs"
)

type RealDisplays struct {
	kind compositor.Kind

	mu      sync.Mutex
	manager *outputs.Manager
	heads   []outputs.Head
}

func NewRealDisplays() *RealDisplays {
	return &RealDisplays{kind: compositor.Detect(os.Getenv)}
}

func (r *RealDisplays) connected() (*outputs.Manager, []outputs.Head, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.manager == nil {
		m, err := outputs.Connect(func(heads []outputs.Head) {
			r.mu.Lock()
			r.heads = heads
			r.mu.Unlock()
		})
		if err != nil {
			return nil, nil, err
		}
		r.manager = m
	}
	return r.manager, slices.Clone(r.heads), nil
}

func (r *RealDisplays) View(ctx context.Context) (outputs.View, error) {
	if err := ctx.Err(); err != nil {
		return outputs.View{}, err
	}
	_, heads, err := r.connected()
	if err != nil {
		return outputs.View{}, err
	}
	v := outputs.View{Heads: heads}
	if r.kind == compositor.LysWM {
		v.Outputs, err = lyswm.Outputs()
	}
	return v, err
}

func (r *RealDisplays) control() outputs.Control {
	return outputs.NewControl(realLayout{r}, outputs.LysWM{})
}

func (r *RealDisplays) Edit(ctx context.Context, name string, edit outputs.Edit) error {
	v, err := r.View(ctx)
	if err != nil {
		return err
	}
	_, err = r.control().Edit(v, name, edit)
	return err
}

func (r *RealDisplays) Mirror(ctx context.Context, output, source string) error {
	v, err := r.View(ctx)
	if err != nil {
		return err
	}
	_, err = r.control().Mirror(v, output, source)
	return err
}

func (r *RealDisplays) Unmirror(ctx context.Context, output string) error {
	v, err := r.View(ctx)
	if err != nil {
		return err
	}
	_, err = r.control().Unmirror(v, output)
	return err
}

func (r *RealDisplays) MakePrimary(ctx context.Context, output string) error {
	v, err := r.View(ctx)
	if err != nil {
		return err
	}
	_, err = r.control().MakePrimary(v, output)
	return err
}

func (r *RealDisplays) ClearPrimary(ctx context.Context) error {
	if r.kind != compositor.LysWM {
		return errors.New("displays: clearing the primary output needs lys-wm")
	}
	return outputs.LysWM{}.ClearPrimaryOutput()
}

type realLayout struct{ d *RealDisplays }

func (l realLayout) Test(settings []outputs.Setting) error {
	m, _, err := l.d.connected()
	if err != nil {
		return err
	}
	return m.Test(settings)
}

func (l realLayout) Apply(settings []outputs.Setting) error {
	m, _, err := l.d.connected()
	if err != nil {
		return err
	}
	return m.Apply(settings)
}

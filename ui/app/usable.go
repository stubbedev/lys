package app

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/debug"

	"github.com/stubbedev/lys/ui/internal/layersurface"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// usableNamespace tags the usable-area probes for compositor-side
// rules.
const usableNamespace = "lys-usable-area"

// usableProbe follows one output's usable area: a layer surface
// stretched to all four edges with no buffer, so never mapped, which the
// compositor sizes, as it does every surface that respects exclusive
// zones, to the room the exclusive zones of other surfaces leave. It
// shows nothing and takes no input.
type usableProbe struct {
	out    *wlsession.Output
	ls     *layersurface.Surface
	size   widget.Size
	report func(widget.Size)
}

// WatchUsable follows out's usable area, its logical size less the
// exclusive zones of every client's layer surfaces (a bar's), the room a
// layer surface that respects them is placed in: fn runs on the loop
// with the size the compositor reports first and again whenever it
// changes, a bar coming, going or moving. The size is unknown until the
// compositor first answers, a roundtrip after the call. After a
// reconnect the watch follows the output of the same name; an output
// that went reports no more. stop ends the watch.
func (a *Application) WatchUsable(out *Output, fn func(widget.Size)) (stop func(), err error) {
	if out == nil {
		return nil, errors.New("app: watch the usable area: no output")
	}
	p := &usableProbe{out: out, report: fn}
	if err := a.openProbe(p); err != nil {
		return nil, fmt.Errorf("app: watch the usable area of %s: %w", out.Name, err)
	}
	a.probes = append(a.probes, p)
	return func() {
		a.probes = slices.DeleteFunc(a.probes, func(q *usableProbe) bool { return q == p })
		p.close()
	}, nil
}

// openProbe puts p's layer surface on p.out in the current session and
// commits it bufferless, which asks the compositor for its first
// configure.
func (a *Application) openProbe(p *usableProbe) error {
	surf, err := a.sess.Compositor().CreateSurface()
	if err != nil {
		return fmt.Errorf("create surface: %w", err)
	}
	ls, err := layersurface.New(a.sess, surf, p.out.WL, layersurface.Config{
		Layer:     layersurface.LayerBackground,
		Anchor:    layersurface.AnchorTop | layersurface.AnchorBottom | layersurface.AnchorLeft | layersurface.AnchorRight,
		Keyboard:  layersurface.KeyboardNone,
		Namespace: usableNamespace,
	})
	if err != nil {
		_ = surf.Destroy()
		return err
	}
	p.ls = ls
	ls.OnConfigured(p.configured)
	if err := surf.Commit(); err != nil {
		p.close()
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// configured reports the size the compositor gave the probe when it
// changed.
func (p *usableProbe) configured() {
	w, h := p.ls.Size()
	size := widget.Size{W: w, H: h}
	if size == p.size || w <= 0 || h <= 0 {
		return
	}
	p.size = size
	p.report(size)
}

// close destroys the probe's surface. Idempotent.
func (p *usableProbe) close() {
	if p.ls != nil {
		p.ls.DestroySurface()
		p.ls = nil
	}
}

// reprobe opens every watched probe again on the session a reconnect
// adopted, on the output of the same name; the old session's objects
// died with it. A probe whose output is gone stays closed.
func (a *Application) reprobe() {
	for _, p := range a.probes {
		p.ls = nil
		out := a.sameOutput(p.out)
		if out == nil {
			continue
		}
		p.out = out
		if err := a.openProbe(p); err != nil {
			debug.Log("wire", "app: reprobe the usable area of %s: %v", out.Name, err)
		}
	}
}

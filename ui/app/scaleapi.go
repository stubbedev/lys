package app

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/internal/scale"
	"github.com/stubbedev/lys/ui/widget"
)

// Scale returns the device scale the window presents at; its Denom is
// 120. The compositor reports it before the window's first frame; until
// then it is the scale the window was created at.
func (w *Window) Scale() render.DeviceScale { return w.app.scaleOf(w) }

// OnScaleChanged runs fn on the loop, until cancel, with the device scale
// as Scale reports it: when the compositor first confirms it through the
// fractional-scale protocol, the scale the window was created at
// included, and each time it changes after. Without that protocol the
// scale the window was created at is final, and fn runs for none.
func (w *Window) OnScaleChanged(fn func(render.DeviceScale)) (cancel func()) {
	return w.app.onScaleChanged(w, fn)
}

// Scale returns the device scale the layer surface presents at, as
// Window.Scale does.
func (l *LayerWindow) Scale() render.DeviceScale { return l.app.scaleOf(l) }

// OnScaleChanged runs fn on the loop when the compositor first confirms
// the layer surface's device scale and each time it changes after, as
// Window.OnScaleChanged does.
func (l *LayerWindow) OnScaleChanged(fn func(render.DeviceScale)) (cancel func()) {
	return l.app.onScaleChanged(l, fn)
}

// Scale returns the device scale the popover presents at: its host's,
// when it opened.
func (p *Popover) Scale() render.DeviceScale { return deviceScale(p.frac) }

func (a *Application) scaleOf(h Host) render.DeviceScale {
	return deviceScale(a.fracFor(h))
}

func deviceScale(frac120 uint32) render.DeviceScale {
	return render.DeviceScale{Num: int(frac120), Denom: scale.Denom}
}

func (a *Application) onScaleChanged(h Host, fn func(render.DeviceScale)) (cancel func()) {
	w := a.hostWindowOf(h)
	if w == nil || fn == nil {
		return func() {}
	}
	p := &fn
	w.scaleListeners = append(w.scaleListeners, p)
	return func() {
		w.scaleListeners = slices.DeleteFunc(w.scaleListeners, func(q *func(render.DeviceScale)) bool { return q == p })
	}
}

func (w *hostWindow) noteScale() {
	if !w.scaleKnown || w.router == nil {
		return
	}
	root := w.styleRoot
	if root == nil {
		root = w.router.Root
	}
	if root == nil || (root == w.notedRoot && w.frac120 == w.notedFrac) {
		return
	}
	w.notedRoot, w.notedFrac = root, w.frac120
	widget.SetDeviceScale(root, deviceScale(w.frac120))
}

func (w *hostWindow) scaleChanged() {
	for _, fn := range slices.Clone(w.scaleListeners) {
		(*fn)(deviceScale(w.frac120))
	}
}

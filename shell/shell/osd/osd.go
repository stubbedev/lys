// Package osd is the on-screen display (lys-shell osd/): one layer
// surface on the configured monitor flashing volume, microphone,
// brightness, and lock-key events and toasts,
// styled by the stylesheet's .osd rules and dismissed after
// osd.duration-ms.
package osd

import (
	"log"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/desktop/shell/osdview"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/shell/layering"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// readyDelay is the start-up quiet period: the services report their
// initial state then, which is not an event to flash.
const readyDelay = 500 * time.Millisecond

// Window is the part of a layer window the OSD drives
// (app.LayerWindow).
type Window interface {
	Close()
	SetAnchor(app.Anchor) error
	SetMargin(app.Margins) error
	SetLayer(app.Layer) error
}

// Deps are the OSD's collaborators.
type Deps struct {
	// Open maps a layer surface.
	Open func(app.LayerConfig) (Window, error)
	// Outputs lists the connected outputs, the primary first.
	Outputs func() []*app.Output
	// Invoke runs fn on the UI loop.
	Invoke func(fn func())
	// After runs fn on the UI loop once d has passed; the func it
	// returns cancels it.
	After func(d time.Duration, fn func()) func()
	// Sheet styles the surface: the labels and icons take their ink
	// from its cascade. Font is the labels' face.
	Sheet *widget.Stylesheet
	Font  render.Font
}

// face is the mapped surface and the view an event updates; the view
// outlives the surface.
type face struct {
	win    Window
	output *app.Output
	view   *osdview.View
}

// Osd is the display. Its exported methods may be called from any
// goroutine; its state lives on the UI loop.
type Osd struct {
	d         Deps
	cfg       *config.Config
	ready     bool
	dismissID uint32
	// stopDismiss cancels the one pending dismiss timer.
	stopDismiss func()
	// shown is the latest event.
	shown osdview.Event
	face  *face
	// idle is the tree of a surface that closed, kept for the next one.
	idle *face

	lockKeysWanted  atomic.Bool
	lockKeysChanged chan struct{}
}

// New builds the OSD; nothing maps until the first event after the
// start-up quiet period.
func New(d Deps, cfg *config.Config) *Osd {
	o := &Osd{d: d, cfg: cfg, lockKeysChanged: make(chan struct{}, 1)}
	o.lockKeysWanted.Store(cfg.Osd.Enabled)
	d.After(readyDelay, func() { o.ready = true })
	return o
}

// Show flashes ev.
func (o *Osd) Show(ev osdview.Event) { o.d.Invoke(func() { o.show(ev) }) }

// SetConfig takes a reloaded config; a mapped OSD re-anchors to it.
func (o *Osd) SetConfig(cfg *config.Config) {
	if o.lockKeysWanted.Swap(cfg.Osd.Enabled) != cfg.Osd.Enabled {
		select {
		case o.lockKeysChanged <- struct{}{}:
		default:
		}
	}
	o.d.Invoke(func() {
		o.cfg = cfg
		if o.face != nil {
			o.place()
		}
	})
}

// DetachOutput drops the surface on an unplugged output; the next
// event maps it on the configured monitor again.
func (o *Osd) DetachOutput(name string) {
	o.d.Invoke(func() {
		if o.face != nil && o.face.output.Name == name {
			o.closeFace()
		}
	})
}

func (o *Osd) show(ev osdview.Event) {
	if !o.ready || !ev.Wanted(o.cfg.Osd) {
		return
	}
	o.dismissID++
	if !o.mapFace() {
		return
	}
	o.shown = ev
	o.face.view.Apply(ev, o.cfg.Osd)
	reveal.Show(o.face.view.Root(), o.cfg.Animations, config.AnimOsd)
	o.dismissIn(ev.Duration(o.cfg.Osd))
}

// dismissIn dismisses the event on show after d, in place of what would have
// before.
func (o *Osd) dismissIn(d time.Duration) {
	id := o.dismissID
	o.keep()
	o.stopDismiss = o.d.After(d, func() { o.beginDismiss(id) })
}

// keep has the event on show stay.
func (o *Osd) keep() {
	if o.stopDismiss != nil {
		o.stopDismiss()
		o.stopDismiss = nil
	}
}

// hover keeps an Undo on show while the pointer is over it, one that was
// leaving too.
func (o *Osd) hover(on bool) {
	if o.face == nil || !o.shown.Undoes() {
		return
	}
	if !on {
		o.dismissIn(o.shown.Duration(o.cfg.Osd))
		return
	}
	o.dismissID++
	o.keep()
	reveal.Show(o.face.view.Root(), o.cfg.Animations, config.AnimOsd)
}

// undone dismisses the event whose Undo was pressed.
func (o *Osd) undone() {
	o.shown = osdview.Event{}
	o.keep()
	o.beginDismiss(o.dismissID)
}

// beginDismiss plays the exit for the latest event, then unmaps.
func (o *Osd) beginDismiss(id uint32) {
	if id != o.dismissID || o.face == nil {
		return
	}
	reveal.Hide(o.face.view.Root(), o.cfg.Animations, config.AnimOsd, func() {
		if id == o.dismissID {
			o.closeFace()
		}
	})
}

func (o *Osd) closeFace() {
	f := o.face
	if f == nil {
		return
	}
	o.face = nil
	f.win.Close()
	f.win, f.output = nil, nil
	rev := f.view.Root()
	rev.SetOnTransitionDone(nil)
	rev.SetDuration(0)
	rev.SetRevealed(false)
	o.idle = f
}

// mapFace maps the surface on the configured monitor unless it is
// mapped there already, and reports whether one is mapped.
func (o *Osd) mapFace() bool {
	output := layering.Output(o.d.Outputs(), o.cfg.Osd.Monitor)
	if output == nil {
		return false
	}
	if o.face != nil && o.face.output == output {
		return true
	}
	return o.open(output)
}

// place moves a mapped surface to the config: on the configured
// monitor, anchored and inset per osd.position, on its layer. A
// surface on another output is replaced.
func (o *Osd) place() {
	output := layering.Output(o.d.Outputs(), o.cfg.Osd.Monitor)
	if output == nil {
		return
	}
	if o.face.output != output {
		o.open(output)
		return
	}
	p := o.placement()
	for _, err := range []error{o.face.win.SetAnchor(p.anchor), o.face.win.SetMargin(p.margin), o.face.win.SetLayer(p.layer)} {
		if err != nil {
			log.Printf("osd: re-anchor: %v", err)
		}
	}
	o.face.view.Root().SetGenieEdge(genieEdge(o.cfg.Osd.Position))
}

// placement is where the config puts the surface.
type placement struct {
	anchor app.Anchor
	margin app.Margins
	layer  app.Layer
}

func (o *Osd) placement() placement {
	return placement{
		anchor: layering.ScreenAnchors(o.cfg.Osd.Position),
		margin: margins(o.cfg),
		layer:  layering.For(o.cfg.General, o.cfg.Osd.Layer),
	}
}

// open maps the surface on output, replacing one mapped elsewhere, and
// reports whether it mapped.
func (o *Osd) open(output *app.Output) bool {
	o.closeFace()
	f := o.idle
	if f == nil || f.view.Scale() != o.scale() {
		f = o.build()
	}
	o.idle = nil
	p := o.placement()
	win, err := o.d.Open(app.LayerConfig{
		Output:         output,
		Layer:          p.layer,
		Anchor:         p.anchor,
		Margin:         p.margin,
		Keyboard:       app.KeyboardNone,
		Namespace:      layers.OSD.Name(),
		Title:          layers.OSD.Title(),
		Root:           f.view.Root(),
		BackgroundBlur: o.cfg.Styling.Translucent(),
	})
	if err != nil {
		log.Printf("osd: cannot map on %s: %v", output.Name, err)
		o.idle = f
		return false
	}
	f.win, f.output = win, output
	f.view.Root().SetGenieEdge(genieEdge(o.cfg.Osd.Position))
	o.face = f
	return true
}

// margins are the surface's insets: osd.margin (rem base 150px at the
// styling scale, truncated toward zero) on each anchored edge.
func margins(cfg *config.Config) app.Margins {
	m := int32(cfg.Osd.Margin.ResolvePx(config.OsdMarginBaseRem*styling.RemBase, float64(cfg.Styling.Scale)))
	return layering.Margins(layering.ScreenAnchors(cfg.Osd.Position), m)
}

func (o *Osd) build() *face {
	v := osdview.New(o.d.Font, o.scale())
	v.Host(o.d.Sheet)
	v.Undone = o.undone
	v.Root().SetOnHoverWithin(o.hover)
	return &face{view: v}
}

func (o *Osd) scale() float64 { return float64(o.cfg.Styling.Scale) }

// genieEdge is the edge a genie collapses toward.
func genieEdge(p config.ScreenPosition) widget.Edge {
	h, v := widgets.Placement(p)
	switch {
	case v == widget.AlignStart:
		return widget.EdgeTop
	case v == widget.AlignEnd:
		return widget.EdgeBottom
	case h == widget.AlignStart:
		return widget.EdgeLeft
	}
	return widget.EdgeRight
}

// Package scale owns one surface's buffer scaling: the integer
// wl_surface scale, the optional wp_viewporter and
// wp_fractional_scale_v1 objects, and the output transform. Compositors
// without the fractional-scale protocols keep the exact integer
// behavior; feature detection happens at bind time in internal/wlsession.
//
// With the protocols present, a surface scales fractionally by giving
// the compositor a wp_viewport destination in logical pixels and
// attaching buffers of logical * preferred/120 device pixels rounded to
// nearest; the wl_surface buffer scale stays 1, per the fractional-scale
// protocol.
// preferred_scale is 120-based: 150 is 1.25, 240 is 2.
package scale

import (
	"errors"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/ui/internal/wlsession"
)

var errNoSurface = errors.New("scale: no wl_surface to scale")

// surfaceWire is the wl_surface half of the scale state; an interface so
// tests can record the requests.
type surfaceWire interface {
	SetBufferScale(int32) error
	SetBufferTransform(int32) error
}

// viewportWire is the wp_viewport half; nil without wp_viewporter.
type viewportWire interface {
	SetDestination(width, height int32) error
	SetSource(x, y, width, height float32) error
	Destroy() error
}

// Applier publishes one surface's device scale, sending only what
// changed. A Controller is one; Over makes one for a surface whose
// preferred scale and viewport another owner keeps.
type Applier struct {
	surf     surfaceWire
	viewport viewportWire
	// applied is the scale state Apply last sent: the viewport
	// destination, or the integer buffer scale with no viewport.
	applied applied
	source  image.Rectangle
}

// Over is an Applier for surf, scaled through vp, the wp_viewport its
// owner made for it and destroys, nil without wp_viewporter: a
// subsurface that follows its window's preferred scale.
func Over(surf *wl.Surface, vp *wlr.WpViewport) (*Applier, error) {
	if surf == nil {
		return nil, errNoSurface
	}
	a := &Applier{surf: surf}
	if vp != nil {
		a.viewport = vp
	}
	return a, nil
}

// Controller is one surface's scale state. The zero value is unusable;
// build with New.
type Controller struct {
	Applier
	frac *wlr.WpScaleV1
	// onPreferred receives every preferred_scale event, including the
	// initial one the compositor sends right after get_fractional_scale.
	onPreferred func(frac120 uint32)
}

// New wires surf for scaling on sess. With the fractional-scale protocol
// it attaches wp_viewport and wp_fractional_scale objects and reports
// every preferred_scale event through fn; a compositor without them
// (or no session) leaves the controller on integer
// wl_surface.set_buffer_scale, Fractional false, and fn never fires.
// Failing to create an object of a protocol the compositor offers is an
// error, never a quiet drop to the integer scale.
//
// Only one Controller may exist per surface: wp_viewporter allows a
// single wp_viewport per wl_surface, and a second get_viewport is a
// fatal protocol error that kills the connection (it once took down
// every tooltip, via a duplicate controller on the popup surface).
// Surfaces owned by popup.Popup get their controller from Popup.Scale.
func New(sess *wlsession.Session, surf *wl.Surface, fn func(frac120 uint32)) (*Controller, error) {
	if sess == nil {
		return wire(surf, nil, nil, fn)
	}
	return wire(surf, sess.Viewporter(), sess.FractionalScaleManager(), fn)
}

// wire is New over the bound globals, nil where the compositor lacks
// one.
func wire(surf *wl.Surface, vp *wlr.WpViewporter, mgr *wlr.WpScaleManagerV1, fn func(frac120 uint32)) (*Controller, error) {
	if surf == nil {
		return nil, errNoSurface
	}
	c := &Controller{surf: surf, onPreferred: fn}
	if vp != nil {
		v, err := vp.GetViewport(surf)
		if err != nil {
			v.Unregister()
			return nil, fmt.Errorf("scale: get viewport: %w", err)
		}
		c.viewport = v
	}
	if mgr != nil {
		f, err := mgr.GetScale(surf)
		if err != nil {
			f.Unregister()
			return nil, errors.Join(fmt.Errorf("scale: get fractional scale: %w", err), c.Destroy())
		}
		c.frac = f
		f.AddPreferredScaleHandler(c)
	}
	return c, nil
}

// HandleWpScaleV1PreferredScale implements the wp_fractional_scale_v1
// preferred_scale handler.
func (c *Controller) HandleWpScaleV1PreferredScale(ev wlr.WpScaleV1PreferredScaleEvent) {
	if c.onPreferred != nil && ev.Scale > 0 {
		c.onPreferred(ev.Scale)
	}
}

// Destroy releases the surface's wp_viewport and wp_fractional_scale
// objects, which the client otherwise keeps registered, with their
// handler, for as long as the connection lives. The controller is inert
// afterwards; a nil controller and a second Destroy are no-ops.
func (c *Controller) Destroy() error {
	if c == nil {
		return nil
	}
	var errs []error
	if c.frac != nil {
		c.frac.RemovePreferredScaleHandler(c)
		errs = append(errs, c.frac.Destroy())
		c.frac = nil
	}
	if c.viewport != nil {
		errs = append(errs, c.viewport.Destroy())
		c.viewport = nil
	}
	c.surf, c.onPreferred = nil, nil
	return errors.Join(errs...)
}

// applied is a surface's published scale state: a viewport destination
// w x h, or with no viewport the integer buffer scale. The zero value is
// nothing sent: a destination is positive and a buffer scale at least 1.
type applied struct {
	w, h  int
	scale int32
}

// Fractional reports whether the surface follows the fractional-scale
// protocol; false means the integer set_buffer_scale fallback.
func (c *Controller) Fractional() bool { return c.viewport != nil || c.frac != nil }

// SetTransform publishes the buffer transform (an output's rotation, as
// wl_output.geometry reports it) the surface's buffers are submitted
// for. It is double-buffered state, applied at the next commit.
func (c *Controller) SetTransform(transform int32) error {
	return c.surf.SetBufferTransform(transform)
}

// Apply publishes device scale frac120 (120-based) for a surface of
// logical size w x h. Fractional surfaces get their viewport destination
// set (the buffer scale stays 1); integer surfaces get the rounded-up
// buffer scale. It is a no-op while the surface has no size yet - the
// destination must be positive - so callers re-apply once the first
// configure arrived - and sends nothing when the surface already has
// that state.
func (a *Applier) Apply(frac120 uint32, w, h int) error {
	if a.surf == nil || w <= 0 || h <= 0 {
		return nil
	}
	want := applied{scale: intconv.Clamp[int32](IntegerScale(frac120))}
	if a.viewport != nil {
		want = applied{w: w, h: h}
	}
	if want == a.applied {
		return nil
	}
	var err error
	if a.viewport != nil {
		err = a.viewport.SetDestination(intconv.Clamp[int32](w), intconv.Clamp[int32](h))
	} else {
		err = a.surf.SetBufferScale(want.scale)
	}
	if err != nil {
		return err
	}
	a.applied = want
	return nil
}

// Crops reports whether the surface can show a corner of its buffers
// (Crop): it has a wp_viewport.
func (c *Controller) Crops() bool { return c.viewport != nil }

// Crop shows the w x h buffer pixels at the origin of the buffers from
// the next commit, scaled to the destination Apply set, or, with w and h
// zero, the whole buffer again. It sends nothing when that is what the
// surface shows already, and needs Crops.
func (c *Controller) Crop(w, h int) error { return c.Show(image.Rect(0, 0, w, h)) }

// Show has the viewport show src of the buffers from the next commit,
// scaled to the destination Apply set, or, src empty, the whole buffer
// again, sending nothing when that is what the surface shows already.
func (a *Applier) Show(src image.Rectangle) error {
	if src.Empty() {
		src = image.Rectangle{}
	}
	if src == a.source {
		return nil
	}
	if a.viewport == nil {
		return errors.New("scale: showing part of the buffers of a surface without a wp_viewport")
	}
	x, y, w, h := float32(-1), float32(-1), float32(-1), float32(-1)
	if !src.Empty() {
		x, y, w, h = float32(src.Min.X), float32(src.Min.Y), float32(src.Dx()), float32(src.Dy())
	}
	if err := a.viewport.SetSource(x, y, w, h); err != nil {
		return err
	}
	a.source = src
	return nil
}

// DeviceSize is the logical size v in device pixels at the 120-based
// scale frac120, rounded to nearest with halves away from zero as
// wp_fractional_scale_v1 specifies.
func DeviceSize(v int, frac120 uint32) int {
	if frac120 == 0 {
		frac120 = render.FractionalDenom
	}
	return (v*int(frac120) + render.FractionalDenom/2) / render.FractionalDenom
}

// IntegerScale rounds a 120-based scale up to the integer fallback:
// 150 (1.25) needs a 2x integer buffer scale without the viewporter.
func IntegerScale(frac120 uint32) int {
	return max(1, (int(frac120)+render.FractionalDenom-1)/render.FractionalDenom)
}

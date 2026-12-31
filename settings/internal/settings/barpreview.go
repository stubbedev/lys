package settings

import (
	"math"
	"reflect"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	barPreviewScreenH         = 150
	barPreviewVerticalScreenH = 260
)

// livePreview is a lys-shell surface drawn from the config the window
// edits, redrawn whenever something it draws changes. It only reads the
// config.
type livePreview struct {
	onBox
	k *kit
	// drawn are the paths of the settings draw reads, but for those every
	// surface does.
	drawn []string
	previewDrawing
	// since are the settings changed since the preview was drawn, and shown
	// what else it was drawn from, nil before it was.
	since config.Cursor
	shown *previewSource
}

// previewDrawing is how a live preview draws its surface.
type previewDrawing struct {
	draw previewDraw
	// beside is what draw reads besides the settings, nil for nothing.
	beside func() any
}

type previewDraw func(k *kit, cfg *config.Config, font render.Font) widget.Widget

// previewSource is what a preview is drawn from besides the settings.
type previewSource struct {
	beside any
	// failed is why the preview cannot be drawn, nil for one that can.
	failed error
}

// surfaceSettings are the settings every surface of lys-shell is drawn from:
// its font's and its colors'.
var surfaceSettings = []string{"general", "styling", "bar.scale", "bar.button-label-size"}

func newLivePreview(k *kit, name string, drawn []string, how previewDrawing) *livePreview {
	p := &livePreview{k: k, drawn: append(slices.Clone(surfaceSettings), drawn...), previewDrawing: how, since: k.store.svc.Changes()}
	p.root = rootBox{widget.NewBox(widget.Column, 0, 0), owned{p}}
	p.root.AddClass("settings-live-preview")
	p.root.SetAccessibleName(locale.T().Get(name))
	p.configChanged()
	return p
}

func (p *livePreview) configChanged() {
	changed := slices.ContainsFunc(p.drawn, p.since.Next().Touch)
	cfg := p.k.store.config(p.drawn...)
	font, err := p.k.barFont(cfg)
	now := &previewSource{beside: p.readBeside(), failed: err}
	if !changed && reflect.DeepEqual(now, p.shown) {
		return
	}
	p.root.Clear()
	if err != nil {
		p.root.Append(previewFailed(p.k, err).widget(), false)
	} else {
		p.root.Append(p.draw(p.k, cfg, font), false)
		now.beside = p.readBeside()
	}
	p.shown = now
}

func (p *livePreview) readBeside() any {
	if p.beside == nil {
		return nil
	}
	return p.beside()
}

// previewState is the inline state a preview shows in place of, or
// beside, what it draws.
func previewState(k *kit) *inlineState {
	s := k.inlineState()
	s.root.AddClass("settings-preview-state")
	return s
}

// previewFailed says a preview cannot be drawn, err why.
func previewFailed(k *kit, err error) *inlineState {
	s := previewState(k)
	s.Error(locale.T().Get("settings-preview-failed"), err, nil)
	return s
}

func drawBarOnScreen(k *kit, cfg *config.Config, font render.Font, monitor string) widget.Widget {
	screenH := barPreviewScreenH
	if cfg.Bar.Location.IsVertical() {
		screenH = barPreviewVerticalScreenH
	}
	shown := wallpaperScreen(k, screenH)
	bar, ok := barview.Sampler{Config: cfg, Font: font, On: k.parts.session}.Preview(monitor)
	if !ok {
		none := previewState(k)
		none.Empty("", locale.T().Get("settings-bar-preview-none"))
		shown.AppendAligned(none.widget(), widget.AlignCenter, widget.AlignCenter)
		return shown
	}
	h, v := edgeAlign(bar.Edge())
	shown.AppendAligned(bar, h, v)
	return newFitWidth(shown)
}

// fitWidth draws its child at the child's natural width, scaled down as
// a whole to the width it is given where that is narrower, so a bar
// wider than the column shows whole, smaller, instead of cut at the
// column's edge.
type fitWidth struct {
	*widget.Box
	child widget.Widget
	// scale is how far Paint scales the child down, as Arrange last
	// measured it.
	scale float64
}

func newFitWidth(child widget.Widget) *fitWidth {
	f := &fitWidth{Box: widget.NewBox(widget.Column, 0, 0), child: child, scale: 1}
	f.Append(child, true)
	return f
}

// scaleFor is how far the child scales down to fit w.
func (f *fitWidth) scaleFor(w int) float64 {
	nat := f.child.Measure(widget.Row, -1).Nat
	if w <= 0 || nat <= w {
		return 1
	}
	return float64(w) / float64(nat)
}

// Measure asks for no width of its own, and the child's height at its
// natural width scaled as the width given scales it.
func (f *fitWidth) Measure(axis widget.Axis, forSize int) widget.Sizes {
	if axis == widget.Row {
		return widget.Sizes{Nat: f.child.Measure(widget.Row, -1).Nat}
	}
	nat := f.child.Measure(widget.Row, -1).Nat
	h := f.child.Measure(widget.Column, nat).Nat
	return widget.FixedSizes(int(math.Ceil(float64(h) * f.scaleFor(forSize))))
}

// Arrange lays itself and the child out at the child's natural width,
// and records the scale Paint draws the child at about its top left
// corner.
func (f *fitWidth) Arrange(r render.Rect) {
	s := f.scaleFor(r.W)
	if f.scale != s {
		f.scale = s
		f.Invalidate()
	}
	w := max(r.W, f.child.Measure(widget.Row, -1).Nat)
	f.Box.Arrange(render.Rect{X: r.X, Y: r.Y, W: w, H: int(math.Round(float64(r.H) / s))})
}

// Paint draws the box, scaled down about its top left corner as Arrange
// measured it, through an offscreen layer: the scale is part of the
// drawing, so the widget styles once under the page with no inline
// declaration to restyle it.
func (f *fitWidth) Paint(cv *render.Canvas) {
	if f.scale == 1 {
		f.Box.Paint(cv)
		return
	}
	b := f.Bounds()
	m := render.Scale(f.scale, f.scale).About(float64(b.X), float64(b.Y))
	region := m.MapBounds(b).Union(b)
	sc := cv.DeviceScale()
	k := float64(sc.Num) / float64(sc.Denom)
	toDev, toLogical := render.Scale(k, k), render.Scale(1/k, 1/k)
	l := cv.ScratchLayer(cv.MapRect(region))
	defer l.Release()
	f.Box.Paint(l.Canvas())
	cv.Composite(l, l.Canvas().Rect(), toDev.Mul(m).Mul(toLogical), 1)
}

// wallpaperScreen is a small screen showing the backdrop, h pixels
// tall, for a surface to be placed over.
func wallpaperScreen(k *kit, h int) *widget.Overlay {
	screen := widget.NewDrawingArea(0, h)
	bd := k.backdropFor(screen)
	screen.OnDraw = func(cv *render.Canvas, r render.Rect) {
		previewScreen(cv, r, func(cv *render.Canvas) { bd.paint(cv, r) })
	}
	return widget.NewOverlay().Append(screen)
}

// offScreen is the wallpaper screen of a surface that is off, the
// caption the message key gives saying so on a plate of the card's
// color, so it reads whatever the wallpaper behind it.
func offScreen(k *kit, h int, key string) *widget.Overlay {
	caption := k.label(locale.T().Get(key), "settings-preview-state", css.Caption)
	screen := widget.NewDrawingArea(0, h)
	bd := k.backdropFor(screen)
	screen.OnDraw = func(cv *render.Canvas, r render.Rect) {
		previewScreen(cv, r, func(cv *render.Canvas) { bd.paint(cv, r) })
		th := widget.Current()
		plate := render.Insets{Top: th.Padding / 2, Right: th.Padding, Bottom: th.Padding / 2, Left: th.Padding}.Grow(caption.Bounds())
		cv.RoundedRect(plate, th.Radius, th.CardColor())
	}
	return widget.NewOverlay().Append(screen).AppendAligned(caption, widget.AlignCenter, widget.AlignCenter)
}

// previewScreen paints a preview's screen into r: what paint draws,
// clipped to r with the corners the theme rounds a card with, inside
// its border, so a preview sits among the cards as one of them.
func previewScreen(cv *render.Canvas, r render.Rect, paint func(cv *render.Canvas)) {
	maskedScreen(cv, r, render.UniformCorners(widget.Current().Radius), paint)
}

func edgeAlign(edge widget.BarEdge) (h, v widget.Align) {
	switch edge {
	case widget.BarBottom:
		return widget.AlignFill, widget.AlignEnd
	case widget.BarLeft:
		return widget.AlignStart, widget.AlignFill
	case widget.BarRight:
		return widget.AlignEnd, widget.AlignFill
	}
	return widget.AlignFill, widget.AlignStart
}

func overflowing(w widget.Widget) *widget.Scroll {
	s := widget.NewScroll(w)
	s.FillX, s.FillY, s.PropagateNaturalHeight = true, true, true
	return s
}

// moduleSample is module's button alone on a strip of the bar as s
// samples it, in the first of s.States it is for. The strip stands on no screen,
// so the bar's insets from a screen's edges leave it spanning the
// column it sits in.
func moduleSample(s barview.Sampler, module config.BarModule) widget.Widget {
	strip := *s.Config
	strip.Bar.InsetEdge, strip.Bar.InsetEnds = config.Scale(0), config.Scale(0)
	s.Config = &strip
	return s.Bar(config.BarLayout{Monitor: barview.AllMonitors, Show: true, Center: []config.BarItem{{Module: module}}})
}

// moduleSettings are the settings module's button is drawn from.
func moduleSettings(module config.BarModule) []string {
	section := module.Path()
	if _, custom := module.CustomID(); custom {
		section = customModulesPath
	}
	return []string{"bar", "thresholds", section}
}

// barItemPreview is the button of the module that module names, on a
// strip of the bar as the config sets it; empty while it names none.
func barItemPreview(k *kit, module barModuleOf) *livePreview {
	named, _ := module()
	return newLivePreview(k, "settings-bar-item-preview", moduleSettings(named), previewDrawing{
		draw: func(_ *kit, cfg *config.Config, font render.Font) widget.Widget {
			m, ok := module()
			if !ok {
				return widget.NewBox(widget.Column, 0, 0)
			}
			return moduleSample(barview.Sampler{Config: cfg, Font: font, On: k.parts.session}, m)
		},
		beside: func() any {
			m, _ := module()
			return m
		},
	})
}

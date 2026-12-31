package settings

import (
	"fmt"
	"math"
	"reflect"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	windowPreviewH     = 180
	windowPreviewScale = 0.5
	windowFloatW       = 0.55
	windowFloatH       = 0.62
	cssAngleOfWMAngle  = 90
)

type windowFocus int

const (
	windowFocused windowFocus = iota
	windowUnfocused
	windowFocusStates
)

type borderLook struct {
	colors []render.Color
	angle  float64
}

type titlebarLook struct {
	shown      bool
	height     int
	side       titlebarSide
	buttons    []string
	background [windowFocusStates]render.Color
	lights     map[string]render.Color
	unlit      render.Color
}

type shadowLook struct {
	enabled bool
	reach   int
	scale   float64
	offset  [2]int
	color   [windowFocusStates]render.Color
}

type blurLook struct {
	enabled                          bool
	reach                            int
	tint                             render.Color
	tinted                           bool
	saturation, brightness, contrast float64
	sheen                            sheenLook
}

type sheenLook struct {
	shown    bool
	strength float64
	width    int
}

// windowLook is lys-wm's window decoration as the preview draws it, in
// lys-wm's logical pixels.
type windowLook struct {
	gapInner    int
	gapOuter    [4]int
	borderWidth int
	border      [windowFocusStates]borderLook
	rounding    int
	opacity     [windowFocusStates]float64
	dim         float64
	titlebar    titlebarLook
	shadow      shadowLook
	blur        blurLook
}

// unreadableValue is a value of path the preview cannot draw.
type unreadableValue struct {
	path  string
	value any
}

func (e *unreadableValue) Error() string {
	return fmt.Sprintf("settings: lys-wm's %s holds %v, which the window preview cannot draw", e.path, e.value)
}

// lookReader reads lys-wm's values into a windowLook, keeping the first
// value it cannot read.
type lookReader struct {
	value  func(path string) any
	colour func(text string) (render.Color, bool)
	err    *unreadableValue
}

func (r *lookReader) fail(path string, v any) {
	if r.err == nil {
		r.err = &unreadableValue{path: path, value: v}
	}
}

// lookAt is the value at path as decode reads it, the zero T for one it
// refuses.
func lookAt[T any](r *lookReader, path string, decode func(any) (T, error)) T {
	raw := r.value(path)
	v, err := decode(raw)
	if err != nil {
		r.fail(path, raw)
	}
	return v
}

func (r *lookReader) number(path string) float64 { return lookAt(r, path, decodeAs[float64]) }

func (r *lookReader) pixels(path string) int {
	n := r.number(path)
	if n < 0 {
		r.fail(path, n)
		return 0
	}
	return int(math.Round(n))
}

func (r *lookReader) fraction(path string) float64 {
	n := r.number(path)
	if n < 0 || n > 1 {
		r.fail(path, n)
		return 0
	}
	return n
}

func (r *lookReader) flag(path string) bool { return lookAt(r, path, decodeAs[bool]) }

func (r *lookReader) colourOf(path, name string) render.Color {
	c, ok := r.colour(name)
	if !ok {
		r.fail(path, name)
	}
	return c
}

func (r *lookReader) color(path string) render.Color {
	return r.colourOf(path, lookAt(r, path, decodeAs[string]))
}

func (r *lookReader) optionalColor(path string) (render.Color, bool) {
	if r.value(path) == nil {
		return 0, false
	}
	return r.color(path), true
}

func (r *lookReader) sides(path string) [4]int {
	var out [4]int
	for i, px := range lookAt(r, path, decodeSides).px {
		if px < 0 {
			r.fail(path, r.value(path))
		}
		out[i] = int(math.Round(px))
	}
	return out
}

func (r *lookReader) pair(path string) [2]int {
	o := lookAt(r, path, decodeOffset)
	return [2]int{int(o[0]), int(o[1])}
}

func (r *lookReader) border(path string) borderLook {
	b := lookAt(r, path, decodeBorder)
	if len(b.colors) == 0 {
		r.fail(path, r.value(path))
	}
	out := borderLook{angle: b.angle}
	for _, c := range b.colors {
		out.colors = append(out.colors, r.colourOf(path, c))
	}
	return out
}

func (r *lookReader) words(path string) []string { return lookAt(r, path, decodeAs[[]string]) }

func (r *lookReader) side(path string) titlebarSide {
	switch side := titlebarSide(lookAt(r, path, decodeAs[string])); side {
	case buttonsLeft, buttonsRight:
		return side
	}
	r.fail(path, r.value(path))
	return buttonsRight
}

// readWindowLook is the decoration lys-wm's values describe, or the
// first value the preview cannot draw.
func readWindowLook(value func(path string) any, colour func(text string) (render.Color, bool)) (windowLook, *unreadableValue) {
	r := &lookReader{value: value, colour: colour}
	l := windowLook{
		gapInner:    r.pixels("gaps.inner"),
		gapOuter:    r.sides("gaps.outer"),
		borderWidth: r.pixels("borders.width"),
		border:      [windowFocusStates]borderLook{r.border("borders.active"), r.border("borders.inactive")},
		rounding:    r.pixels("decoration.rounding"),
		opacity:     [windowFocusStates]float64{r.fraction("decoration.active_opacity"), r.fraction("decoration.inactive_opacity")},
		titlebar: titlebarLook{
			shown:      r.flag("titlebars.floating"),
			height:     r.pixels("titlebars.height"),
			side:       r.side("titlebars.side"),
			buttons:    r.words("titlebars.buttons"),
			background: [windowFocusStates]render.Color{r.color("titlebars.active.background"), r.color("titlebars.inactive.background")},
			lights:     map[string]render.Color{},
			unlit:      r.color("titlebars.inactive.text"),
		},
		shadow: shadowLook{
			enabled: r.flag("decoration.shadow.enabled"),
			reach:   r.pixels("decoration.shadow.range"),
			scale:   r.fraction("decoration.shadow.scale"),
			offset:  r.pair("decoration.shadow.offset"),
			color:   [windowFocusStates]render.Color{r.color("decoration.shadow.color"), r.color("decoration.shadow.color_inactive")},
		},
		blur: blurLook{
			enabled:    r.flag("decoration.blur.enabled"),
			reach:      r.pixels("decoration.blur.size") << max(0, r.pixels("decoration.blur.passes")),
			saturation: r.number("decoration.blur.saturation"),
			brightness: r.number("decoration.blur.brightness"),
			contrast:   r.number("decoration.blur.contrast"),
		},
	}
	if r.flag("decoration.dim_inactive") {
		l.dim = r.fraction("decoration.dim_strength")
	}
	if r.flag("decoration.shadow.sharp") {
		l.shadow.reach = 0
	}
	l.blur.tint, l.blur.tinted = r.optionalColor("decoration.blur.tint")
	if isObject(r.value("decoration.blur.specular")) {
		l.blur.sheen = sheenLook{shown: true, strength: r.fraction("decoration.blur.specular.strength"), width: r.pixels("decoration.blur.specular.width")}
	}
	for _, b := range l.titlebar.buttons {
		l.titlebar.lights[b] = r.color("titlebars.lights." + b)
	}
	if r.err != nil {
		return windowLook{}, r.err
	}
	return l, nil
}

// previewPixels is a length of lys-wm's at the preview's scale; a length
// that is there never shrinks to nothing.
func previewPixels(n int) int {
	if n <= 0 {
		return 0
	}
	return max(1, int(math.Round(float64(n)*windowPreviewScale)))
}

// previewShift is a signed distance of lys-wm's at the preview's scale.
func previewShift(n int) int {
	if n < 0 {
		return -previewPixels(-n)
	}
	return previewPixels(n)
}

// windowFrames are where the preview puts the two windows on screen, the
// one painted first first: side by side as tiles, or, while floating
// windows wear title bars, both floating, the focused one over the other.
func windowFrames(l windowLook, screen render.Rect) [windowFocusStates]render.Rect {
	o := l.gapOuter
	area := render.Insets{Top: previewPixels(o[0]), Right: previewPixels(o[1]), Bottom: previewPixels(o[2]), Left: previewPixels(o[3])}.Shrink(screen)
	if l.titlebar.shown {
		w, h := int(float64(area.W)*windowFloatW), int(float64(area.H)*windowFloatH)
		return [windowFocusStates]render.Rect{
			windowFocused:   {X: area.X + area.W - w, Y: area.Y + area.H - h, W: w, H: h},
			windowUnfocused: {X: area.X, Y: area.Y, W: w, H: h},
		}
	}
	gap := previewPixels(l.gapInner)
	left := (area.W - gap) / 2
	return [windowFocusStates]render.Rect{
		windowFocused:   {X: area.X, Y: area.Y, W: left, H: area.H},
		windowUnfocused: {X: area.X + left + gap, Y: area.Y, W: area.W - left - gap, H: area.H},
	}
}

func paintWindows(cv *render.Canvas, l windowLook, screen render.Rect) {
	frames := windowFrames(l, screen)
	for _, f := range []windowFocus{windowUnfocused, windowFocused} {
		paintWindow(cv, l, f, frames[f], screen)
	}
}

func paintWindow(cv *render.Canvas, l windowLook, f windowFocus, frame, screen render.Rect) {
	radius := previewPixels(l.rounding)
	radii := render.UniformCorners(radius)
	width := previewPixels(l.borderWidth)
	inner := render.UniformInsets(width).Shrink(frame)
	innerRadii := render.UniformCorners(max(0, radius-width))
	behind, region := backdrop(cv, l, f, render.FilterShape{Box: inner, Radii: innerRadii}, screen)
	if l.shadow.enabled {
		dw := int(float64(frame.W) * (1 - l.shadow.scale) / 2)
		dh := int(float64(frame.H) * (1 - l.shadow.scale) / 2)
		cast := render.Insets{Top: dh, Right: dw, Bottom: dh, Left: dw}.Shrink(frame)
		cv.BoxShadow(cast, radii, render.BoxShadow{X: previewShift(l.shadow.offset[0]), Y: previewShift(l.shadow.offset[1]), Blur: previewPixels(l.shadow.reach), Color: l.shadow.color[f]})
	}
	if width > 0 {
		paintBorder(cv, frame, radii, l.border[f])
	}
	if behind != nil {
		cv.DrawLayer(behind, region, render.BlendNormal)
		behind.Release()
	}
	th := widget.Current()
	prev := cv.PushAlpha(l.opacity[f])
	cv.RoundedRectCorners(inner, innerRadii, th.CardColor())
	content := inner
	if l.titlebar.shown {
		bar := render.Rect{X: inner.X, Y: inner.Y, W: inner.W, H: min(inner.H, previewPixels(l.titlebar.height))}
		cv.RoundedRectCorners(bar, render.Corners{TopLeft: innerRadii.TopLeft, TopRight: innerRadii.TopRight}, l.titlebar.background[f])
		dots := make([]render.Color, len(l.titlebar.buttons))
		for i, b := range l.titlebar.buttons {
			dots[i] = l.titlebar.unlit
			if f == windowFocused {
				dots[i] = l.titlebar.lights[b]
			}
		}
		titlebarDots(cv, bar, l.titlebar.side, dots)
		content = render.Rect{X: inner.X, Y: bar.Y + bar.H, W: inner.W, H: inner.H - bar.H}
	}
	windowLines(cv, content, th.Border)
	cv.PopAlpha(prev)
	if sheen := l.blur.sheen; sheen.shown && l.blur.enabled && l.opacity[f] < 1 {
		cv.RoundedBorder(inner, innerRadii, render.UniformInsets(previewPixels(sheen.width)), render.RGBA(255, 255, 255, uint8(math.Round(sheen.strength*l.opacity[f]*255))))
	}
	if f == windowUnfocused && l.dim > 0 {
		cv.RoundedRectCorners(inner, innerRadii, render.RGBA(0, 0, 0, uint8(math.Round(float64(l.dim*255)))))
	}
}

func paintBorder(cv *render.Canvas, frame render.Rect, radii render.Corners, b borderLook) {
	if len(b.colors) == 1 {
		cv.RoundedRectCorners(frame, radii, b.colors[0])
		return
	}
	stops := make([]render.GradientStop, len(b.colors))
	for i, c := range b.colors {
		stops[i] = render.GradientStop{Pos: float64(i) / float64(len(b.colors)-1), Color: c}
	}
	cv.PaintGradient(frame, radii, render.Linear(b.angle+cssAngleOfWMAngle, stops...))
}

// backdrop is what lies behind the window's rounded inner edge, blurred
// as lys-wm blurs behind a translucent window, and the device region it
// covers; nil when the window shows nothing of the screen.
func backdrop(cv *render.Canvas, l windowLook, f windowFocus, inner render.FilterShape, screen render.Rect) (*render.Layer, render.Rect) {
	blurred := l.blur.enabled && l.opacity[f] < 1
	reach := 0
	if blurred {
		reach = previewPixels(l.blur.reach)
	}
	region := cv.MapRect(render.UniformInsets(reach).Grow(inner.Box)).Intersect(cv.MapRect(screen)).Intersect(cv.Rect())
	if region.Empty() {
		return nil, region
	}
	layer := cv.ScratchSnapshot(region)
	if blurred {
		var filters render.Filters
		filters.Append(render.FilterOp{Kind: render.FilterBlur, Amount: float64(reach)})
		filters.Append(render.FilterOp{Kind: render.FilterSaturate, Amount: l.blur.saturation})
		filters.Append(render.FilterOp{Kind: render.FilterBrightness, Amount: l.blur.brightness})
		filters.Append(render.FilterOp{Kind: render.FilterContrast, Amount: l.blur.contrast})
		render.ApplyFilters(layer, region, &filters, inner)
		if l.blur.tinted {
			layer.Canvas().FillRect(inner.Box, l.blur.tint)
		}
	}
	p := &render.Path{}
	render.RoundedRectPath(p, inner.Box, inner.Radii)
	layer.ApplyPathMask(p, region)
	return layer, region
}

// windowPreview is two windows, one focused and one not, on a small
// wallpaper, decorated as lys-wm's draft values say; a value it cannot
// draw takes the drawing's place with what it is.
type windowPreview struct {
	onBox
	k     *kit
	area  *widget.DrawingArea
	state *widget.Label
	look  windowLook
	bad   *unreadableValue
	drawn bool
}

func newWindowPreview(k *kit) widget.Widget {
	p := &windowPreview{k: k}
	p.root = rootBox{widget.NewBox(widget.Column, 0, 0), owned{p}}
	p.root.AddClass("settings-live-preview")
	p.root.SetAccessibleName(locale.T().Get("wm-preview-windows"))
	p.area = widget.NewDrawingArea(0, windowPreviewH)
	bd := k.backdropFor(p.area)
	p.area.OnDraw = func(cv *render.Canvas, r render.Rect) {
		previewScreen(cv, r, func(cv *render.Canvas) {
			bd.paint(cv, r)
			paintWindows(cv, p.look, r)
		})
	}
	p.state = k.note("", "settings-preview-state")
	p.state.SetAlignment(render.AlignCenter)
	p.root.Append(p.area, false)
	p.root.Append(p.state, false)
	p.configChanged()
	return p.widget()
}

func (p *windowPreview) configChanged() {
	look, bad := readWindowLook(p.k.wm.value, func(text string) (render.Color, bool) { return wmColorRGB(p.k, text) })
	if p.drawn && reflect.DeepEqual(look, p.look) && reflect.DeepEqual(bad, p.bad) {
		return
	}
	p.look, p.bad, p.drawn = look, bad, true
	if p.bad != nil {
		t := locale.T()
		p.state.SetText(t.Get("wm-preview-unreadable", i18n.Str("setting", t.Get(wmKey(p.bad.path))), i18n.Str("value", fmt.Sprint(p.bad.value))))
	}
	p.area.SetVisible(p.bad == nil)
	p.state.SetVisible(p.bad != nil)
	p.area.Invalidate()
}

func (p *windowPreview) draftChanged() { p.configChanged() }

package inspect

import (
	"fmt"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/sysfont"
	"github.com/stubbedev/lys/ui/widget"
)

// face is what the inspector writes in: the monospace face embedded in
// the binary, so its text reads the same under every theme.
var face = sync.OnceValue(func() *render.Typeface {
	f, err := sysfont.UIMono()
	if err != nil {
		panic(fmt.Errorf("inspect: the embedded monospace face: %w", err))
	}
	return f
})

// labelSize is the label pixel size, and chipPad the padding around a
// label chip.
const (
	labelSize = 11.0
	chipPad   = 2
)

// Overlay palette. Two alternating borders tell nesting depths apart; the
// router's targets, the pick's and the damage have colors of their own.
var (
	borderEven    = render.RGBA(0x6c, 0xc6, 0xff, 0x90) // blue
	borderOdd     = render.RGBA(0xff, 0xc6, 0x6c, 0x90) // orange
	hoverColor    = render.RGBA(0xff, 0x6c, 0xc6, 0xe0) // magenta: router hover target
	focusColor    = render.RGBA(0x6c, 0xff, 0x8a, 0xe0) // green: focus target
	pointedColor  = render.RGBA(0x4a, 0xa8, 0xff, 0xff) // strong blue: what a pick is over
	selectedColor = render.RGBA(0xff, 0xff, 0xff, 0xff) // white: the picked widget
	damageColor   = render.RGBA(0xff, 0xe9, 0x4a, 0xff) // yellow: what the frame changed
	chipBg        = render.RGBA(0x00, 0x00, 0x00, 0xe6)
	chipFg        = render.RGB(0xff, 0xff, 0xff)
)

// washAlpha is how strongly a widget that did work is washed in the
// work's color, and pointedAlpha the widget a pick is over.
const (
	washAlpha    = 0x40
	pointedAlpha = 0x50
)

// kind is one kind of work as the inspector names and colors it.
type kind struct {
	letter, name string
	color        render.Color
	count        func(widget.Work) int
}

// kinds are the kinds of work, the one that implies the most first: a
// widget is washed in the color of the first it did.
var kinds = [...]kind{
	{"M", "measured", render.RGB(0xff, 0x6a, 0x6a), func(w widget.Work) int { return w.Measures }},
	{"A", "arranged", render.RGB(0xff, 0xa8, 0x4c), func(w widget.Work) int { return w.Arranges }},
	{"S", "restyled", render.RGB(0xc4, 0x9c, 0xff), func(w widget.Work) int { return w.Restyles }},
	{"P", "painted", render.RGB(0x4c, 0xdc, 0xc8), func(w widget.Work) int { return w.Paints }},
}

func withAlpha(c render.Color, a uint8) render.Color { return render.RGBA(c.R(), c.G(), c.B(), a) }

// Paint draws the view on a clear canvas over its surface: every widget
// shown outlined and named, those the last frame cost work washed in its
// color and counted, the router's targets, what a pick is over and the
// selected widget outlined in their own colors, and the frame's damage. A
// widget clears the washes of the ones around it in its place, so each
// place is washed for the innermost widget there. It draws the reading
// alone and asks no widget.
func (v *View) Paint(cv *render.Canvas) {
	for _, in := range v.widgets {
		if in.Shown.Empty() {
			continue
		}
		prev := cv.PushClip(in.Shown)
		cv.Clear(in.Shown, 0)
		for _, k := range kinds {
			if k.count(in.Work) > 0 {
				cv.FillRect(in.Bounds, withAlpha(k.color, washAlpha))
				break
			}
		}
		border := borderEven
		if in.Depth%2 == 1 {
			border = borderOdd
		}
		cv.BorderRect(in.Bounds, 1, border)
		cv.PopClip(prev)
	}
	for _, in := range v.widgets {
		if !in.Shown.Empty() {
			v.paintLabel(cv, in)
		}
	}
	v.outline(cv, v.marked.focused, focusColor)
	v.outline(cv, v.marked.hovered, hoverColor)
	v.paintDamage(cv)
	v.outline(cv, v.selected, selectedColor)
	if i := v.index(v.pointed); i >= 0 {
		cv.FillRect(v.widgets[i].Shown, withAlpha(pointedColor, pointedAlpha))
	}
	v.outline(cv, v.pointed, pointedColor)
}

func (v *View) outline(cv *render.Canvas, w widget.Widget, col render.Color) {
	if i := v.index(w); i >= 0 {
		cv.BorderRect(v.widgets[i].Shown, 2, col)
	}
}

// paintDamage outlines the frame's damage, a device pixel at a time so
// that rects a pixel apart read apart.
func (v *View) paintDamage(cv *render.Canvas) {
	for _, r := range v.frame.pass.Damage {
		for _, edge := range []render.Rect{
			{X: r.X, Y: r.Y, W: r.W, H: 1},
			{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1},
			{X: r.X, Y: r.Y, W: 1, H: r.H},
			{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H},
		} {
			cv.FillRectDevice(edge, damageColor)
		}
	}
}

// paintLabel paints in's name, its router marks and its work on a chip in
// its corner; none where the chip would cover the whole widget.
func (v *View) paintLabel(cv *render.Canvas, in widget.Inspected) {
	text := nameOf(in.Widget)
	if marks := v.marked.letters(in.Widget); marks != "" {
		text += " [" + marks + "]"
	}
	if cost := costLetters(in.Work); cost != "" {
		text += " " + cost
	}
	shaped := face().Shape(text, labelSize)
	w := int(shaped.Advance()) + 2*chipPad
	h := shaped.LineHeight() + 2*chipPad
	if w >= in.Bounds.W || h >= in.Bounds.H {
		return
	}
	prev := cv.PushClip(in.Shown)
	chip := render.Rect{X: in.Bounds.X + 1, Y: in.Bounds.Y + 1, W: w, H: h}
	cv.FillRect(chip, chipBg)
	face().Draw(cv, shaped, chip.X+chipPad, chip.Y+chipPad+int(shaped.Ascent()), chipFg)
	cv.PopClip(prev)
}

func (m marks) letters(w widget.Widget) string {
	var out strings.Builder
	for _, t := range []struct {
		target widget.Widget
		letter string
	}{{m.focused, "F"}, {m.hovered, "H"}, {m.pressed, "P"}} {
		if t.target == w {
			out.WriteString(t.letter)
		}
	}
	return out.String()
}

// costLetters is work as a label counts it, "M1 A2": the kinds done.
func costLetters(w widget.Work) string {
	var out []string
	for _, k := range kinds {
		if n := k.count(w); n > 0 {
			out = append(out, fmt.Sprintf("%s%d", k.letter, n))
		}
	}
	return strings.Join(out, " ")
}

// nameOf is w's debug name, or its type without one.
func nameOf(w widget.Widget) string {
	if d, ok := w.(widget.DebugNamer); ok {
		if name := d.DebugName(); name != "" {
			return name
		}
	}
	return typeOf(w)
}

func typeOf(w widget.Widget) string { return shortType(fmt.Sprintf("%T", w)) }

// shortType renders a %T type name for overlay labels: the widget
// package qualifier is noise on screen, so "*widget.Button" becomes
// "Button" and other packages keep "pkg.Type".
func shortType(t string) string {
	t = strings.TrimPrefix(t, "*widget.")
	return strings.TrimPrefix(t, "*")
}

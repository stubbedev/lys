package widget

import (
	"math"

	"github.com/stubbedev/lys/lib/render"
)

// What a run with an icon measures at scale 1: how far the plate goes past it at
// either end, how far the icon is from its text, and how round the plate is.
const (
	chipPad   = 5
	chipGap   = 4
	chipRound = 5
)

// chipAlpha is how strongly the plate is tinted.
const chipAlpha = 0.1

// chipExtra is how much wider st makes what is written in it: its icon and the
// ends of the plate.
func chipExtra(st TextStyle) float64 {
	if st.Icon == nil {
		return 0
	}
	return chipLead(st) + float64(atScale(chipPad))
}

func chipLead(st TextStyle) float64 {
	return float64(atScale(chipPad) + st.Icon.natural().W + atScale(chipGap))
}

// plate gives the runs of a row the room their icons take: the first of a chip
// that of the icon, and the last the end of the plate.
func plate(runs []*richRun) (wider float64) {
	icon := func(i int) *Icon {
		if i < 0 || i >= len(runs) {
			return nil
		}
		return runs[i].style.Icon
	}
	for i, r := range runs {
		if r.style.Icon == nil {
			continue
		}
		lead, end := chipLead(r.style), float64(atScale(chipPad))
		if r.rtl {
			lead, end = end, lead
		}
		if icon(i-1) != r.style.Icon {
			r.left = lead
		}
		if icon(i+1) != r.style.Icon {
			r.right = end
		}
		wider += r.left + r.right
	}
	return wider
}

// advance is how much of its row the run takes.
func (r *richRun) advance() float64 { return r.left + r.sh.Advance() + r.right }

// caret is where a caret before rune k of the run stands, from the run's start:
// at the ends of a plate outside of it.
func (r *richRun) caret(k int) float64 {
	at := r.sh.CaretPositions()
	switch {
	case k > 0 && k < len(at)-1:
		return r.left + at[k]
	case (k == 0) != r.rtl:
		return at[k]
	default:
		return r.left + at[k] + r.right
	}
}

// placeChips puts the icons of the label where their runs left room for them.
func (l *RichLabel) placeChips() {
	if len(l.chips) == 0 {
		return
	}
	top, lineH, _ := l.rowStack()
	row := func(runs []*richRun, x float64, i int) {
		for _, r := range runs {
			if icon := r.style.Icon; icon != nil {
				size, at := icon.natural(), x+float64(atScale(chipPad))
				if r.rtl {
					at = x + r.advance() - float64(atScale(chipPad)+size.W)
				}
				if max(r.left, r.right) >= chipLead(r.style) {
					arrangeChild(icon, render.Rect{X: int(math.Round(at)), Y: top + i*lineH + (lineH-size.H)/2, W: size.W, H: size.H})
				}
			}
			x += r.advance()
		}
	}
	if l.wrap && l.lines != nil {
		for i, line := range l.lines {
			x, _ := l.rowGeom(i)
			row(line.runs, x, i)
		}
		return
	}
	if x, _, ok := l.lineGeom(); ok {
		row(l.shaped, x, 0)
	}
}

// gatherChips finds the icons among the runs.
func (l *RichLabel) gatherChips() {
	l.chips = l.chips[:0]
	for i, r := range l.runs {
		if icon := r.Style.Icon; icon != nil && (i == 0 || l.runs[i-1].Style.Icon != icon) {
			l.chips = append(l.chips, icon)
			setParents(l, icon)
		}
	}
}

// Children are the icons of the chips in the text.
func (l *RichLabel) Children() []Widget { return l.AppendChildren(nil) }

// AppendChildren appends the icons, matching Children.
func (l *RichLabel) AppendChildren(buf []Widget) []Widget {
	for _, icon := range l.chips {
		buf = append(buf, icon)
	}
	return buf
}

// paintPlates fills under the chips of a row, whose glyphs are from top to
// bottom.
func (l *RichLabel) paintPlates(cv *render.Canvas, runs []*richRun, x float64, top, bottom int, ink render.Color) {
	for i := 0; i < len(runs); i++ {
		icon, from := runs[i].style.Icon, x
		x += runs[i].advance()
		if icon == nil {
			continue
		}
		for i+1 < len(runs) && runs[i+1].style.Icon == icon {
			i++
			x += runs[i].advance()
		}
		at := int(math.Round(from))
		cv.RoundedRect(render.Rect{X: at, Y: top, W: int(math.Round(x)) - at, H: bottom - top}, atScale(chipRound), scaleAlpha(ink, chipAlpha))
	}
}

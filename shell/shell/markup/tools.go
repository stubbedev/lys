package markup

import (
	"image"
	"math"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
)

// toolSpec is what makes a tool what it is: its toolbar icon and label,
// the gesture that draws its mark, how the doc prepares the mark it
// applies, whether a mark shows anything, and how it paints.
type toolSpec struct {
	icon, label string
	gesture     *gesture
	prepare     func(d *Doc, m Mark) Mark
	visible     func(m Mark) bool
	paint       func(cv *render.Canvas, m Mark, v View, font render.Font)
}

var toolSpecs = [...]toolSpec{
	ToolArrow:     {symbolic.MoveUpRight, "screenshot-tool-arrow", &spanGesture, asDrawn, pointsApart, paintArrow},
	ToolRect:      {symbolic.Square, "screenshot-tool-rectangle", &spanGesture, asDrawn, spansArea, paintRect},
	ToolEllipse:   {symbolic.Circle, "screenshot-tool-ellipse", &spanGesture, asDrawn, spansArea, paintEllipse},
	ToolFreehand:  {symbolic.Pencil, "screenshot-tool-freehand", &strokeGesture, asDrawn, stroked, paintFreehand},
	ToolText:      {symbolic.Type, "screenshot-tool-text", &textGesture, asDrawn, hasText, paintText},
	ToolHighlight: {symbolic.Highlighter, "screenshot-tool-highlight", &spanGesture, asDrawn, spansArea, paintHighlight},
	ToolMarker:    {symbolic.ListOrdered, "screenshot-tool-marker", &stampGesture, numbered, placed, paintMarker},
	ToolPixelate:  {symbolic.Grid3x3, "screenshot-tool-pixelate", &spanGesture, sampled, spansArea, paintCells},
	ToolCrop:      {symbolic.Crop, "screenshot-tool-crop", &spanGesture, asDrawn, spansArea, paintNothing},
}

func (t Tool) spec() *toolSpec { return &toolSpecs[t] }

func asDrawn(_ *Doc, m Mark) Mark { return m }

func numbered(d *Doc, m Mark) Mark {
	m.Number = d.nextNumber()
	return m
}

func sampled(d *Doc, m Mark) Mark {
	r := m.Rect().Intersect(d.base.Bounds())
	m.Points = []image.Point{r.Min, r.Max}
	m.cells = pixelCells(d.base.RGBA, r)
	return m
}

func hasText(m Mark) bool { return m.Text != "" && len(m.Points) > 0 }

func placed(m Mark) bool { return len(m.Points) > 0 }

func stroked(m Mark) bool { return len(m.Points) > 1 }

func pointsApart(m Mark) bool { return len(m.Points) > 1 && m.Points[0] != m.Points[len(m.Points)-1] }

func spansArea(m Mark) bool {
	r := m.Rect()
	return r.Dx() > 0 && r.Dy() > 0
}

func paintRect(cv *render.Canvas, m Mark, v View, _ render.Font) {
	cv.BorderRect(v.rect(m.Rect()), v.stroke(m.Size), m.Color)
}

func paintHighlight(cv *render.Canvas, m Mark, v View, _ render.Font) {
	cv.FillRect(v.rect(m.Rect()), highlight(m.Color))
}

func paintEllipse(cv *render.Canvas, m Mark, v View, _ render.Font) {
	cv.FillPath(ellipseRing(v, m.Rect(), v.length(float64(m.Size))), m.Color)
}

func paintFreehand(cv *render.Canvas, m Mark, v View, _ render.Font) {
	for i := 1; i < len(m.Points); i++ {
		x0, y0 := v.point(m.Points[i-1])
		x1, y1 := v.point(m.Points[i])
		cv.Line(x0, y0, x1, y1, v.stroke(m.Size), m.Color)
	}
}

func paintText(cv *render.Canvas, m Mark, v View, font render.Font) {
	if font == nil {
		return
	}
	x, y := v.point(m.Points[0])
	st := font.Shape(m.Text, v.length(TextPx(m.Size)))
	st.Draw(cv, x, y+int(math.Round(st.Ascent())), m.Color)
}

func paintNothing(*render.Canvas, Mark, View, render.Font) {}

// gesture is how a press, a drag and the pointer's shape make a tool's
// mark on the canvas.
type gesture struct {
	// points are the mark's points as a press at p starts it.
	points func(p image.Point) []image.Point
	// pressed is what the canvas does with the mark a press starts.
	pressed pressed
	// drag moves the pending mark's end to p.
	drag   func(m *Mark, p image.Point)
	cursor string
	// preview shows the mark a click would place under the pointer.
	preview bool
}

// pressed is what a press does with the mark it starts: drags it out,
// types into it, or applies it at once.
type pressed uint8

const (
	pressedPending pressed = iota
	pressedTyping
	pressedApplied
)

func pressPoint(p image.Point) []image.Point { return []image.Point{p} }

func noDrag(*Mark, image.Point) {}

var (
	spanGesture = gesture{
		points: func(p image.Point) []image.Point { return []image.Point{p, p} },
		drag:   func(m *Mark, p image.Point) { m.Points[1] = p },
		cursor: xcursor.ShapeCrosshair,
	}
	strokeGesture = gesture{
		points: pressPoint,
		drag: func(m *Mark, p image.Point) {
			if m.Points[len(m.Points)-1] != p {
				m.Points = append(m.Points, p)
			}
		},
		cursor: xcursor.ShapeCrosshair,
	}
	textGesture  = gesture{points: pressPoint, pressed: pressedTyping, drag: noDrag, cursor: xcursor.ShapeText}
	stampGesture = gesture{points: pressPoint, pressed: pressedApplied, drag: noDrag, cursor: xcursor.ShapeCrosshair, preview: true}
)

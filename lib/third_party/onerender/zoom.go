package onerender

import (
	"strconv"
	"strings"
)

// The zoom property (CSS Viewport 1, the zoom property). The computed value of
// every length stays the author's; the used value is the computed one times
// the effective zoom, the product of the zoom factors of the element and its
// ancestors. A value inherited from the parent is therefore the parent's
// computed (unzoomed) length, and the element's own effective zoom is applied
// to it again. The cascade hands over unzoomed values, so the style is read in
// full as for zoom 1 and applyZoom multiplies the used lengths at the end.

// zoomOf returns the factor a zoom value stands for: a positive number or a
// percentage. normal, reset, zero, negative and anything unreadable are 1.
func zoomOf(v string) float64 {
	v = trimSpace(v)
	if n := len(v); n > 1 && v[n-1] == '%' {
		if f, ok := parseNumberText(v[:n-1]); ok && f > 0 && f <= 1e6 {
			return f / 100
		}
		return 1
	}
	if f, ok := parseNumberText(v); ok && f > 0 && f <= 1e4 {
		return f
	}
	return 1
}

// effZoom is the style's effective zoom; the zero value means no zoom.
func (s *Style) effZoom() float64 {
	if s == nil || s.zoom == 0 {
		return 1
	}
	return s.zoom
}

// unzoomed returns a view of the parent style whose inherited absolute lengths
// are the computed ones, since an element reads its parent's values before its
// own zoom applies. It returns the style itself when it is not zoomed.
func (s *Style) unzoomed() *Style {
	if s == nil || s.zoom == 0 || s.zoom == 1 {
		return s
	}
	c := *s
	z := s.zoom
	c.FontSize /= z
	c.LineHeight /= z
	c.LetterSpacing /= z
	c.WordSpacing /= z
	if c.TabSizeIsLength {
		c.TabSize /= z
	}
	c.zoom = 1
	return &c
}

// zl scales one length. Numbers inside a calc() are not lengths and stay.
func (l Length) zoomed(z float64) Length {
	switch l.Kind {
	case LengthPx:
		l.Px = float64(l.Px * z)
	case LengthCalc, LengthFitContent:
		l.Px = float64(l.Px * z)
		l.expr = l.expr.zoomed(z)
	case LengthCalcSize:
		l.Px = float64(l.Px * z)
		l.expr = l.expr.zoomed(z)
		if l.basis != nil {
			b := l.basis.zoomed(z)
			l.basis = &b
		}
	}
	return l
}

// zoomed returns a copy of the expression with its length leaves scaled.
func (n *calcNode) zoomed(z float64) *calcNode {
	if n == nil {
		return nil
	}
	c := *n
	if n.op == 'n' && !n.isNum && !n.isPct {
		c.px = float64(n.px * z)
	}
	c.a, c.b, c.c = n.a.zoomed(z), n.b.zoomed(z), n.c.zoomed(z)
	if n.list != nil {
		c.list = make([]*calcNode, len(n.list))
		for i, e := range n.list {
			c.list[i] = e.zoomed(z)
		}
	}
	return &c
}

func zoomLengths(ls []Length, z float64) {
	for i := range ls {
		ls[i] = ls[i].zoomed(z)
	}
}

func (b BgPos) zoomed(z float64) BgPos { return BgPos{Pct: b.Pct, Px: float64(b.Px * z)} }

func (g GridBreadth) zoomed(z float64) GridBreadth {
	if g.Kind == GridLength || g.Kind == GridFitContent {
		g.Len = g.Len.zoomed(z)
	}
	return g
}

func zoomTracks(ts []GridTrackSize, z float64) []GridTrackSize {
	if ts == nil {
		return nil
	}
	out := make([]GridTrackSize, len(ts))
	for i, t := range ts {
		out[i] = GridTrackSize{Min: t.Min.zoomed(z), Max: t.Max.zoomed(z)}
	}
	return out
}

func (t GridTemplate) zoomed(z float64) GridTemplate {
	if t.Parts == nil {
		return t
	}
	parts := make([]GridTrackPart, len(t.Parts))
	for i, p := range t.Parts {
		p.Tracks = zoomTracks(p.Tracks, z)
		parts[i] = p
	}
	t.Parts = parts
	return t
}

func (g *GradientSpec) zoomed(z float64) *GradientSpec {
	if g == nil {
		return nil
	}
	c := *g
	c.RX, c.RY = g.RX.zoomed(z), g.RY.zoomed(z)
	c.PosX, c.PosY = g.PosX.zoomed(z), g.PosY.zoomed(z)
	if g.Stops != nil {
		c.Stops = make([]StopSpec, len(g.Stops))
		for i, s := range g.Stops {
			s.Pos = s.Pos.zoomed(z)
			c.Stops[i] = s
		}
	}
	return &c
}

func (b BgImage) zoomed(z float64) BgImage {
	b.Gradient = b.Gradient.zoomed(z)
	return b
}

func (c *ClipShape) zoomed(z float64) *ClipShape {
	if c == nil {
		return nil
	}
	d := *c
	for i := range d.Args {
		d.Args[i] = d.Args[i].zoomed(z)
	}
	for i := range d.Round {
		d.Round[i] = d.Round[i].zoomed(z)
	}
	d.PosX, d.PosY, d.PolyRound = c.PosX.zoomed(z), c.PosY.zoomed(z), c.PolyRound.zoomed(z)
	if c.Pts != nil {
		d.Pts = append([]Length(nil), c.Pts...)
		zoomLengths(d.Pts, z)
	}
	switch c.Kind {
	case ClipShapePath:
		d.PathData = scaleSVGPath(c.PathData, z)
	case ClipShapeShape:
		d.PathData = scalePxLengths(c.PathData, z)
	}
	return &d
}

func (m *motionSpec) zoomed(z float64) *motionSpec {
	if m == nil {
		return nil
	}
	c := *m
	c.shape = m.shape.zoomed(z)
	c.rayX, c.rayY = m.rayX.zoomed(z), m.rayY.zoomed(z)
	c.dist = m.dist.zoomed(z)
	c.anchorX, c.anchorY = m.anchorX.zoomed(z), m.anchorY.zoomed(z)
	return &c
}

// scaleSVGPath multiplies the coordinates of SVG path data by f. The rotation
// and the two flags of an arc are not lengths and stay.
func scaleSVGPath(d string, f float64) string {
	var b strings.Builder
	cmd := byte(0)
	arg := 0
	for i := 0; i < len(d); {
		c := d[i]
		switch {
		case c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z':
			if c != 'e' && c != 'E' || cmd == 0 {
				cmd, arg = c, 0
			}
			b.WriteByte(c)
			i++
		case c >= '0' && c <= '9' || c == '.' || c == '-' || c == '+':
			j := i + 1
			seenDot := c == '.'
			for j < len(d) {
				e := d[j]
				if e >= '0' && e <= '9' {
					j++
				} else if e == '.' && !seenDot {
					seenDot = true
					j++
				} else if (e == 'e' || e == 'E') && j+1 < len(d) && (d[j+1] >= '0' && d[j+1] <= '9' || d[j+1] == '-' || d[j+1] == '+') {
					j += 2
				} else {
					break
				}
			}
			tok := d[i:j]
			isArc := cmd == 'a' || cmd == 'A'
			keep := isArc && (arg%7 == 2 || arg%7 == 3 || arg%7 == 4)
			arg++
			if v, err := strconv.ParseFloat(tok, 64); err == nil && !keep {
				b.WriteString(strconv.FormatFloat(float64(v*f), 'g', 8, 64))
			} else {
				b.WriteString(tok)
			}
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

// scaleLengthText scales the px lengths of a value that is not a reference.
func scaleLengthText(s string, z float64) string {
	if s == "" || strings.Contains(s, "url(") {
		return s
	}
	return scalePxLengths(s, z)
}

// applyZoom makes st's absolute lengths the used ones for effective zoom z.
// Everything it reaches was read as for zoom 1; dpr is the device pixel ratio
// that border widths snap to after zooming.
func applyZoom(st *Style, z, dpr float64) {
	if z == 1 {
		return
	}
	st.zoom = z
	st.Width, st.Height = st.Width.zoomed(z), st.Height.zoomed(z)
	st.MinWidth, st.MinHeight = st.MinWidth.zoomed(z), st.MinHeight.zoomed(z)
	st.MaxWidth, st.MaxHeight = st.MaxWidth.zoomed(z), st.MaxHeight.zoomed(z)
	for i := 0; i < 4; i++ {
		st.Margin[i] = st.Margin[i].zoomed(z)
		st.Padding[i] = st.Padding[i].zoomed(z)
		st.Inset[i] = st.Inset[i].zoomed(z)
		// Widths floor to whole device pixels after zooming.
		st.BorderWidth[i] = snapBorder(float64(st.BorderWidth[i]*z), dpr)
		for j := 0; j < 2; j++ {
			st.BorderRadius[i][j] = st.BorderRadius[i][j].zoomed(z)
		}
	}
	st.FontSize = float64(st.FontSize * z)
	st.LineHeight = float64(st.LineHeight * z)
	st.LetterSpacing = float64(st.LetterSpacing * z)
	st.WordSpacing = float64(st.WordSpacing * z)
	st.TextIndent = st.TextIndent.zoomed(z)
	if st.TabSizeIsLength {
		st.TabSize = float64(st.TabSize * z)
	}
	st.VerticalAlign.Length = st.VerticalAlign.Length.zoomed(z)
	st.Transform = scaleTransformText(st.Transform, z)
	st.motion = st.motion.zoomed(z)
	st.TransformOrigin[0], st.TransformOrigin[1] = st.TransformOrigin[0].zoomed(z), st.TransformOrigin[1].zoomed(z)
	st.TransformOriginZ = float64(st.TransformOriginZ * z)
	st.ObjectPosition[0], st.ObjectPosition[1] = st.ObjectPosition[0].zoomed(z), st.ObjectPosition[1].zoomed(z)
	st.ShapeOutside = scaleLengthText(st.ShapeOutside, z)
	st.ShapeMargin = st.ShapeMargin.zoomed(z)
	st.ContainIntrinsicW = float64(st.ContainIntrinsicW * z)
	st.ContainIntrinsicH = float64(st.ContainIntrinsicH * z)
	st.ColumnWidth = float64(st.ColumnWidth * z)
	st.ColumnGap = st.ColumnGap.zoomed(z)
	st.ColumnHeight = float64(st.ColumnHeight * z)
	st.ColumnRuleWidth = float64(st.ColumnRuleWidth * z)
	st.gap = st.gap.zoomed(z, dpr)

	f := &st.Flex
	f.Basis = f.Basis.zoomed(z)
	f.RowGap, f.ColumnGap = f.RowGap.zoomed(z), f.ColumnGap.zoomed(z)

	g := &st.Grid
	g.Columns, g.Rows = g.Columns.zoomed(z), g.Rows.zoomed(z)
	g.AutoColumns, g.AutoRows = zoomTracks(g.AutoColumns, z), zoomTracks(g.AutoRows, z)
	g.RowGap, g.ColumnGap = g.RowGap.zoomed(z), g.ColumnGap.zoomed(z)
	g.FlowTolerance = g.FlowTolerance.zoomed(z)

	st.BlockStep.Size = float64(st.BlockStep.Size * z)
	st.Table.SpacingH = float64(st.Table.SpacingH * z)
	st.Table.SpacingV = float64(st.Table.SpacingV * z)

	zoomPaint(&st.Paint, z)
}

// zoomed returns a copy of the gap decoration with rule widths scaled and
// snapped to whole device pixels as border widths are, and the length parts
// of rule insets scaled (percentages stay). Style values may be shared, so
// the receiver is never changed.
func (g *gapStyle) zoomed(z, dpr float64) *gapStyle {
	if g == nil {
		return nil
	}
	c := *g
	for a := range c.axis {
		ax := &c.axis[a]
		w := ax.width
		scale := func(s []float64) []float64 {
			if s == nil {
				return nil
			}
			o := make([]float64, len(s))
			for i, v := range s {
				o[i] = snapBorder(float64(v*z), dpr)
			}
			return o
		}
		w.lead, w.rep, w.trail = scale(w.lead), scale(w.rep), scale(w.trail)
		ax.width = w
		for i := range ax.inset {
			ax.inset[i].l = ax.inset[i].l.zoomed(z)
		}
	}
	return &c
}

func zoomPaint(ps *PaintStyle, z float64) {
	if ps.Layers != nil {
		ls := make([]BgLayer, len(ps.Layers))
		for i, l := range ps.Layers {
			l.Image = l.Image.zoomed(z)
			l.SizeW, l.SizeH = l.SizeW.zoomed(z), l.SizeH.zoomed(z)
			l.PosX, l.PosY = l.PosX.zoomed(z), l.PosY.zoomed(z)
			ls[i] = l
		}
		ps.Layers = ls
	}
	ps.BoxShadow = zoomShadows(ps.BoxShadow, z)
	ps.TextShadow = zoomShadows(ps.TextShadow, z)
	ps.Outline.Width = float64(ps.Outline.Width * z)
	ps.Outline.Offset = float64(ps.Outline.Offset * z)
	ps.Deco.Thickness = float64(ps.Deco.Thickness * z)
	ps.Deco.Offset = float64(ps.Deco.Offset * z) // NaN stays NaN
	ps.Filter = zoomFilters(ps.Filter, z)
	ps.Backdrop = zoomFilters(ps.Backdrop, z)
	ps.Clip = ps.Clip.zoomed(z)
	if ps.Masks != nil {
		ms := make([]MaskLayerSpec, len(ps.Masks))
		for i, m := range ps.Masks {
			m.Image = m.Image.zoomed(z)
			m.SizeW, m.SizeH = m.SizeW.zoomed(z), m.SizeH.zoomed(z)
			m.PosX, m.PosY = m.PosX.zoomed(z), m.PosY.zoomed(z)
			ms[i] = m
		}
		ps.Masks = ms
	}
	if b := ps.BorderImage; b != nil {
		c := *b
		c.Source = b.Source.zoomed(z)
		for i := 0; i < 4; i++ {
			// Slices are in image units; plain numbers are multiples of the
			// border width, which is already zoomed.
			if !c.WidthNum[i] {
				c.Width[i] = c.Width[i].zoomed(z)
			}
			if !c.OutsetNum[i] {
				c.Outset[i] = c.Outset[i].zoomed(z)
			}
		}
		ps.BorderImage = &c
	}
	ps.ObjectPos[0], ps.ObjectPos[1] = ps.ObjectPos[0].zoomed(z), ps.ObjectPos[1].zoomed(z)
	ps.ClipMargin = float64(ps.ClipMargin * z)
	ps.Perspective = float64(ps.Perspective * z)
	ps.PerspectiveOrigin[0], ps.PerspectiveOrigin[1] = ps.PerspectiveOrigin[0].zoomed(z), ps.PerspectiveOrigin[1].zoomed(z)
	if b := ps.BorderShape; b != nil {
		c := *b
		if o := b.Outer.zoomed(z); o != nil {
			c.Outer = *o
		}
		if in := b.Inner.zoomed(z); in != nil {
			c.Inner = *in
		}
		ps.BorderShape = &c
	}
}

func zoomShadows(ss []ShadowSpec, z float64) []ShadowSpec {
	if ss == nil {
		return nil
	}
	out := make([]ShadowSpec, len(ss))
	for i, s := range ss {
		s.X, s.Y = float64(s.X*z), float64(s.Y*z)
		s.Blur, s.Spread = float64(s.Blur*z), float64(s.Spread*z)
		out[i] = s
	}
	return out
}

// zoomFilters scales the lengths of a filter chain: the blur radius and the
// offsets and radius of a drop shadow. The other operations take amounts.
func zoomFilters(fs []FilterOp, z float64) []FilterOp {
	if fs == nil {
		return nil
	}
	out := make([]FilterOp, len(fs))
	for i, f := range fs {
		switch f.Kind {
		case FilterBlur:
			f.A = float64(f.A * z)
		case FilterDropShadow:
			f.A, f.B, f.C = float64(f.A*z), float64(f.B*z), float64(f.C*z)
		}
		out[i] = f
	}
	return out
}

// foldPxCalcs replaces each calc() or math function in s that reduces to one
// px length (as the computed value of a length does) with that length, for
// parsers that read plain lengths.
func foldPxCalcs(s string) string {
	if !strings.Contains(s, "calc(") && !strings.Contains(s, "min(") && !strings.Contains(s, "max(") && !strings.Contains(s, "clamp(") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		j := -1
		for _, f := range [...]string{"calc(", "min(", "max(", "clamp("} {
			if strings.HasPrefix(s[i:], f) && (i == 0 || !isAlpha(s[i-1]) && s[i-1] != '-') {
				j = i + len(f) - 1
				break
			}
		}
		if j < 0 {
			b.WriteByte(s[i])
			i++
			continue
		}
		depth, k := 0, j
		for ; k < len(s); k++ {
			if s[k] == '(' {
				depth++
			} else if s[k] == ')' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if k >= len(s) {
			b.WriteString(s[i:])
			break
		}
		if l, ok := ParseLength(s[i : k+1]); ok && l.Kind == LengthPx {
			b.WriteString(formatPx(l.Px))
		} else {
			b.WriteString(s[i : k+1])
		}
		i = k + 1
	}
	return b.String()
}

// scaleTransformText scales the lengths of a transform list. The translation
// terms of matrix() and matrix3d() are plain numbers that stand for px, so
// they scale too; the other terms of a matrix are factors and stay.
func scaleTransformText(s string, z float64) string {
	if s == "" {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		var name string
		switch {
		case strings.HasPrefix(s[i:], "matrix3d("):
			name = "matrix3d("
		case strings.HasPrefix(s[i:], "matrix("):
			name = "matrix("
		}
		end := -1
		if name != "" && (i == 0 || !isAlpha(s[i-1])) {
			end = strings.IndexByte(s[i:], ')')
		}
		if end < 0 {
			j := strings.IndexByte(s[i:], ')')
			if j < 0 {
				b.WriteString(scalePxLengths(s[i:], z))
				break
			}
			b.WriteString(scalePxLengths(s[i:i+j+1], z))
			i += j + 1
			continue
		}
		args := strings.Split(s[i+len(name):i+end], ",")
		first := 4
		if name == "matrix3d(" {
			first = 12
		}
		for k := first; k < len(args) && (name == "matrix(" || k < 15); k++ {
			if v, err := strconv.ParseFloat(trimSpace(args[k]), 64); err == nil {
				lead := args[k][:len(args[k])-len(strings.TrimLeft(args[k], " \t\n"))]
				args[k] = lead + strconv.FormatFloat(float64(v*z), 'g', -1, 64)
			}
		}
		b.WriteString(name + strings.Join(args, ",") + ")")
		i += end + 1
	}
	return b.String()
}

package onerender

import (
	"image"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"

	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/oneimage/svg"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// CSS Shapes 1: shape-outside gives a float a float area other than its
// margin box, and line boxes next to the float are shortened to that area
// (section 6.1). The shape of a float is reduced here to what wrapping needs:
// for a horizontal band of the line box, the leftmost and rightmost x the
// float area reaches in it.

const (
	// maxShapeSegments bounds the outline segments (or image rows) one float
	// keeps, and maxBFCShapeSegments the sum over one block formatting
	// context, so a hostile document cannot make every line walk an unbounded
	// outline. A float past the budget wraps by its margin box.
	maxShapeSegments    = 8192
	maxBFCShapeSegments = 32768
	// maxShapeRetries bounds the candidate positions tried when a line does
	// not fit beside a shaped float.
	maxShapeRetries = 160
)

// floatShape is the float area of one shaped float in the coordinates of its
// block formatting context.
type floatShape struct {
	// segs is a closed outline (every subpath is closed, as a shape fills).
	segs []shSeg
	// rows holds the leftmost and rightmost opaque x of a shape taken from an
	// image, one entry per row of rowH px starting at rowTop.
	rows         []shRow
	rowTop, rowH float64
	margin       float64 // shape-margin
	clip         Rect    // the margin box: the float area never leaves it
}

type shSeg struct{ x0, y0, x1, y1 float64 }

type shRow struct {
	l, r float64
	ok   bool
}

func (s *floatShape) size() int { return len(s.segs) + len(s.rows) }

// xRangeAt returns the x range of the segment (x0,y0)-(x1,y1) within the
// closed band [y0b, y1b].
func segXRange(sg shSeg, ya, yb float64) (lo, hi float64, ok bool) {
	a, b := sg.y0, sg.y1
	xa, xb := sg.x0, sg.x1
	if a > b {
		a, b = b, a
		xa, xb = xb, xa
	}
	if b < ya || a > yb {
		return 0, 0, false
	}
	at := func(y float64) float64 {
		if b == a {
			return xa
		}
		return xa + (xb-xa)*(y-a)/(b-a)
	}
	if b == a {
		return math.Min(xa, xb), math.Max(xa, xb), true
	}
	s, e := math.Max(a, ya), math.Min(b, yb)
	x1, x2 := at(s), at(e)
	return math.Min(x1, x2), math.Max(x1, x2), true
}

// segXRangeOpen is segXRange for a band that is half open: a segment that only
// touches it, or runs along its edge, does not count.
func segXRangeOpen(sg shSeg, ya, yb float64) (lo, hi float64, ok bool) {
	a, b := sg.y0, sg.y1
	if a > b {
		a, b = b, a
	}
	if a == b {
		return 0, 0, false
	}
	if yb > ya {
		if !(a < yb && b > ya) {
			return 0, 0, false
		}
	} else if !(a <= ya && b > ya) {
		return 0, 0, false
	}
	return segXRange(sg, ya, yb)
}

// extent returns the leftmost and rightmost x the float area reaches in the
// band [y0, y1) (the whole of the point y0 when the band is empty).
func (s *floatShape) extent(y0, y1 float64) (lo, hi float64, ok bool) {
	cy0, cy1 := math.Max(y0, s.clip.Y), math.Min(y1, s.clip.Y+s.clip.H)
	if y1 > y0 {
		if cy1 <= cy0 {
			return 0, 0, false
		}
	} else if y0 < s.clip.Y || y0 >= s.clip.Y+s.clip.H {
		return 0, 0, false
	}
	lo, hi = math.Inf(1), math.Inf(-1)
	add := func(a, b float64) {
		if a < lo {
			lo = a
		}
		if b > hi {
			hi = b
		}
	}
	m := s.margin
	if s.rows != nil {
		s.rowExtent(cy0, cy1, add)
	} else if m <= 0 {
		for _, sg := range s.segs {
			a, b := sg.y0, sg.y1
			if a > b {
				a, b = b, a
			}
			if a == b {
				continue // a horizontal edge: its ends belong to edges that cross the band
			}
			if cy1 > cy0 {
				if !(a < cy1 && b > cy0) {
					continue
				}
			} else if !(a <= cy0 && b > cy0) {
				continue
			}
			if l, h, k := segXRange(sg, cy0, cy1); k {
				add(l, h)
			}
		}
	} else {
		for _, sg := range s.segs {
			s.dilated(sg, cy0, cy1, add)
		}
	}
	if lo > hi {
		return 0, 0, false
	}
	lo, hi = math.Max(lo, s.clip.X), math.Min(hi, s.clip.X+s.clip.W)
	if lo > hi {
		return 0, 0, false
	}
	return lo, hi, true
}

// dilated adds the x range, within the band, of the points within the shape
// margin of one segment: a rounded stadium around it (CSS Shapes 1 section
// 6.3 expands the shape by the margin).
func (s *floatShape) dilated(sg shSeg, ya, yb float64, add func(a, b float64)) {
	m := s.margin
	disc := func(cx, cy float64) {
		dy := 0.0
		if cy < ya {
			dy = ya - cy
		} else if cy > yb {
			dy = cy - yb
		}
		// the half-open band: a disc that only touches it adds nothing
		if dy < m {
			d := math.Sqrt(float64(m*m) - float64(dy*dy))
			add(cx-d, cx+d)
		}
	}
	disc(sg.x0, sg.y0)
	disc(sg.x1, sg.y1)
	dx, dy := sg.x1-sg.x0, sg.y1-sg.y0
	l := gomath.Hypot(dx, dy)
	if l == 0 {
		return
	}
	nx, ny := float64(-dy/l*m), float64(dx/l*m)
	p := [4]shapePt{{sg.x0 + nx, sg.y0 + ny}, {sg.x1 + nx, sg.y1 + ny}, {sg.x1 - nx, sg.y1 - ny}, {sg.x0 - nx, sg.y0 - ny}}
	for i := 0; i < 4; i++ {
		j := (i + 1) & 3
		if lo, hi, ok := segXRangeOpen(shSeg{p[i].x, p[i].y, p[j].x, p[j].y}, ya, yb); ok {
			add(lo, hi)
		}
	}
}

// rowExtent is extent for a shape taken from an image: each row is a
// horizontal span, grown by the margin as a stadium is.
func (s *floatShape) rowExtent(ya, yb float64, add func(a, b float64)) {
	m := s.margin
	if len(s.rows) == 0 || s.rowH <= 0 {
		return
	}
	first := int(math.Floor((ya - m - s.rowTop) / s.rowH))
	last := int(math.Floor((yb + m - s.rowTop) / s.rowH))
	if first < 0 {
		first = 0
	}
	if last >= len(s.rows) {
		last = len(s.rows) - 1
	}
	for i := first; i <= last; i++ {
		r := s.rows[i]
		if !r.ok {
			continue
		}
		t := s.rowTop + float64(float64(i)*s.rowH)
		b := t + s.rowH
		// distance from the row to the band; the half-open ends of a band that
		// only touches a row do not count when there is no margin
		dy := 0.0
		switch {
		case b < ya:
			dy = ya - b
		case t > yb:
			dy = t - yb
		}
		if m <= 0 {
			if yb > ya {
				if !(t < yb && b > ya) {
					continue
				}
			} else if !(t <= ya && b > ya) {
				continue
			}
			add(r.l, r.r)
			continue
		}
		if dy >= m {
			continue
		}
		d := math.Sqrt(float64(m*m) - float64(dy*dy))
		add(r.l-d, r.r+d)
	}
}

// retryYs appends the positions below y at which the extent of a band of
// height h can change: where the band's top or bottom meets a vertex of the
// outline, or an image row boundary.
func (s *floatShape) retryYs(y, h float64, out []float64) []float64 {
	m := s.margin
	add := func(v float64) {
		if v > y+1e-9 && v < s.clip.Y+s.clip.H+1e-9 {
			out = append(out, v)
		}
	}
	for i := range s.segs {
		for _, v := range [2]float64{s.segs[i].y0, s.segs[i].y1} {
			add(v - h)
			add(v)
			if m > 0 {
				add(v - h - m)
				add(v + m)
			}
		}
		if len(out) > 4*maxShapeRetries*8 {
			break
		}
	}
	if s.rows != nil {
		for i := 0; i <= len(s.rows) && len(out) < 4*maxShapeRetries*8; i++ {
			v := s.rowTop + float64(float64(i)*s.rowH)
			add(v)
			add(v - h)
			if m > 0 {
				add(v - h - m)
				add(v + m)
			}
		}
	}
	return out
}

// ---- parsing and building ----

// shapeBoxKind is the reference box of a shape-outside value.
type shapeValue struct {
	box   Area
	clip  *ClipShape // a basic shape, or nil
	image string     // an image value, or ""
	none  bool       // box alone: the shape of the box's own edge
}

// parseShapeOutside records the shape properties of a style. A value that
// does not parse leaves shape-outside at none (CSS Shapes 1 section 6.1).
func parseShapeOutside(st *Style, get, getPx func(string) string) {
	v := trimSpace(get("shape-outside"))
	if v == "" || v == "none" {
		return
	}
	if !containsByte(v, '#') && indexOf(v, "url(") < 0 {
		v = trimSpace(getPx("shape-outside"))
	}
	if _, ok := parseShapeValue(v); !ok {
		return
	}
	st.ShapeOutside = v
	if l, ok := ParseLength(trimSpace(getPx("shape-margin"))); ok && l.IsLengthPercentage() {
		st.ShapeMargin = l
	}
	if f, ok := parseNumberText(get("shape-image-threshold")); ok {
		st.ShapeThreshold = math.Min(math.Max(f, 0), 1)
	}
}

// scalePxLengths multiplies every px length in a serialized value by f, so a
// value follows the zoom of the element it belongs to (CSS Viewport zoom).
func scalePxLengths(s string, f float64) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		ch := s[i]
		isNum := ch >= '0' && ch <= '9' || ch == '.' || (ch == '-' || ch == '+') && i+1 < len(s) && (s[i+1] >= '0' && s[i+1] <= '9' || s[i+1] == '.')
		if !isNum || i > 0 && (isAlpha(s[i-1]) || s[i-1] == '-' || s[i-1] == '_' || s[i-1] >= '0' && s[i-1] <= '9') {
			b.WriteByte(ch)
			i++
			continue
		}
		j := i + 1
		for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
			j++
		}
		k := j
		for k < len(s) && isAlpha(s[k]) {
			k++
		}
		v, err := strconv.ParseFloat(s[i:j], 64)
		if err != nil || s[j:k] != "px" {
			b.WriteString(s[i:k])
			i = k
			continue
		}
		b.WriteString(formatPx(v * f))
		i = k
	}
	return b.String()
}

func parseNumberText(s string) (float64, bool) {
	f, err := strconv.ParseFloat(trimSpace(s), 64)
	if err != nil || math.IsNaN(f) {
		return 0, false
	}
	return f, true
}

// parseShapeValue splits a shape-outside value into its reference box and its
// basic shape or image (CSS Shapes 1 section 6.1: <basic-shape> || <shape-box>
// | <image>).
func parseShapeValue(v string) (sv shapeValue, ok bool) {
	sv.box = AreaMargin
	boxSeen := false
	for _, w := range fieldsTop(v) {
		switch w {
		case "margin-box":
			sv.box, boxSeen = AreaMargin, true
			continue
		case "border-box":
			sv.box, boxSeen = AreaBorder, true
			continue
		case "padding-box":
			sv.box, boxSeen = AreaPadding, true
			continue
		case "content-box":
			sv.box, boxSeen = AreaContent, true
			continue
		}
		if sv.clip != nil || sv.image != "" {
			return sv, false
		}
		open := indexOf(w, "(")
		if open <= 0 || w[len(w)-1] != ')' {
			return sv, false
		}
		switch name := asciiLower(w[:open]); name {
		case "inset", "circle", "ellipse", "polygon", "path", "shape", "rect", "xywh":
			c := parseClipPath(w)
			if c == nil || c.Kind == ClipShapeURL || c.Kind == ClipShapeBox {
				return sv, false
			}
			sv.clip = c
		default:
			sv.image = w
		}
	}
	if sv.clip == nil && sv.image == "" {
		if !boxSeen {
			return sv, false
		}
		sv.none = true
	}
	if sv.image != "" && boxSeen {
		return sv, false
	}
	return sv, true
}

// boxShapePath builds the edge of a reference box: its rectangle with the
// element's border radii, adjusted to the box (CSS Shapes 1 section 5).
func boxShapePath(pb *PathBuilder, st *Style, area Area, margin, border, padding Rect, e *edgeSet) {
	rb := outerRadii(st, border.W, border.H)
	var r Rect
	var rad Radii
	switch area {
	case AreaBorder:
		r, rad = border, rb
	case AreaPadding:
		r, rad = padding, shrinkRadii(rb, e.bt, e.br, e.bb, e.bl)
	case AreaContent:
		rp := shrinkRadii(rb, e.bt, e.br, e.bb, e.bl)
		r = Rect{padding.X + e.pl, padding.Y + e.pt, padding.W - e.pl - e.pr, padding.H - e.pt - e.pb}
		rad = shrinkRadii(rp, e.pt, e.pr, e.pb, e.pl)
	default:
		r = margin
		hx := [4]float64{e.ml, e.mr, e.mr, e.ml}
		vy := [4]float64{e.mt, e.mt, e.mb, e.mb}
		for i := 0; i < 4; i++ {
			rad[2*i], rad[2*i+1] = marginRadius(rb[2*i], hx[i]), marginRadius(rb[2*i+1], vy[i])
		}
	}
	if !(r.W > 0 && r.H > 0) {
		return
	}
	shapeContour(pb, r, rad.Limit(r.W, r.H), [4]float64{1, 1, 1, 1}, [4]float64{})
}

// marginRadius is the corner radius of the margin box: a square corner stays
// square, a radius at least as big as the margin grows by the margin, a
// smaller one by a cubic share of it (CSS Shapes 1 section 5, margin-box).
func marginRadius(r, m float64) float64 {
	if r <= 0 {
		return 0
	}
	if m <= 0 {
		return r
	}
	ratio := r / m
	if ratio >= 1 {
		return r + m
	}
	return r + float64(m*(1+gomath.Pow(ratio-1, 3)))
}

// buildFloatShape returns the float area of a float whose margin box is
// margin and whose border box is border, both in the coordinates of the block
// formatting context, or nil when the float wraps by its margin box.
func (c *layoutCtx) buildFloatShape(b *Box, e *edgeSet, margin, border Rect, cbW float64) *floatShape {
	st := b.Style
	if st.ShapeOutside == "" {
		return nil
	}
	sv, ok := parseShapeValue(st.ShapeOutside)
	if !ok {
		return nil
	}
	// The shape is written in the physical axes of the float. In a vertical
	// frame it is built against the physical box and its points are mapped
	// into the frame the lines are laid out in.
	var to func(x, y float64) shapePt
	pst, pe := st, *e
	pm, pbd := margin, border
	if c.frame.Vertical() {
		if b.phys == nil || b.phys.WritingMode != c.frame {
			return nil
		}
		pst, pe = b.phys, physEdges(c.frame, e)
		pm = Rect{0, 0, margin.H, margin.W}
		pbd = Rect{pe.ml, pe.mt, border.H, border.W}
		mw, mh, ox, oy := margin.W, margin.H, margin.X, margin.Y
		switch c.frame.flow() {
		case flowVRL:
			to = func(x, y float64) shapePt { return shapePt{ox + y, oy + mh - x} }
		case flowVLR:
			to = func(x, y float64) shapePt { return shapePt{ox + y, oy + x} }
		default:
			to = func(x, y float64) shapePt { return shapePt{ox + mw - y, oy + x} }
		}
	} else if st.WritingMode != WritingModeHorizontalTb {
		return nil
	}
	padding := Rect{pbd.X + pe.bl, pbd.Y + pe.bt, pbd.W - pe.bl - pe.br, pbd.H - pe.bt - pe.bb}
	content := Rect{padding.X + pe.pl, padding.Y + pe.pt, padding.W - pe.pl - pe.pr, padding.H - pe.pt - pe.pb}
	var refs = [...]Rect{AreaBorder: pbd, AreaPadding: padding, AreaContent: content, AreaMargin: pm}
	if int(sv.box) >= len(refs) {
		return nil
	}
	s := &floatShape{clip: margin, margin: math.Max(0, st.ShapeMargin.Resolve(cbW))}
	switch {
	case sv.clip != nil:
		var pb PathBuilder
		if !clipShapePath(&pb, sv.clip, refs[sv.box]) {
			return nil
		}
		s.fromPath(pb.P, to)
	case sv.image != "":
		if !c.imageShape(s, sv.image, content, st.ShapeThreshold, to) {
			return nil
		}
	default:
		var pb PathBuilder
		boxShapePath(&pb, pst, sv.box, pm, pbd, padding, &pe)
		s.fromPath(pb.P, to)
	}
	if s.size() > maxShapeSegments {
		return nil
	}
	// An empty shape has an empty float area: lines are not shortened.
	return s
}

// physEdges maps the edges of a box in a vertical frame, which are logical,
// to the physical sides.
func physEdges(m WritingMode, e *edgeSet) edgeSet {
	le := &logicalEdge[m.flow()]
	lm := [4]float64{e.mt, e.mr, e.mb, e.ml}
	lb := [4]float64{e.bt, e.br, e.bb, e.bl}
	lp := [4]float64{e.pt, e.pr, e.pb, e.pl}
	var m4, b4, p4 [4]float64
	for i := 0; i < 4; i++ {
		m4[le[i]], b4[le[i]], p4[le[i]] = lm[i], lb[i], lp[i]
	}
	return edgeSet{
		mt: m4[EdgeTop], mr: m4[EdgeRight], mb: m4[EdgeBottom], ml: m4[EdgeLeft],
		bt: b4[EdgeTop], br: b4[EdgeRight], bb: b4[EdgeBottom], bl: b4[EdgeLeft],
		pt: p4[EdgeTop], pr: p4[EdgeRight], pb: p4[EdgeBottom], pl: p4[EdgeLeft],
	}
}

// fromPath flattens a path into the closed outline segments of the shape.
func (s *floatShape) fromPath(p Path, to func(x, y float64) shapePt) {
	figs, _ := flattenPath(p)
	for _, f := range figs {
		n := len(f)
		if to != nil {
			for i := range f {
				f[i] = to(f[i].x, f[i].y)
			}
		}
		for i := 0; i < n && len(s.segs) <= maxShapeSegments; i++ {
			a, b := f[i], f[(i+1)%n]
			if n < 2 || math.IsNaN(a.x+a.y+b.x+b.y) || math.IsInf(a.x+a.y+b.x+b.y, 0) {
				continue
			}
			s.segs = append(s.segs, shSeg{a.x, a.y, b.x, b.y})
		}
	}
}

// shapeImgRows holds, for each pixel row of an image, the first and one past
// the last pixel whose alpha is above a threshold.
type shapeImgRows struct {
	w, h int
	l, r []int32
}

// imageShape builds the float area from the alpha channel of an image drawn
// over the content box, stretched to it (CSS Shapes 1 section 4: sized as a
// replaced element whose width and height are the content box's). An image
// that cannot be read gives no shape.
func (c *layoutCtx) imageShape(s *floatShape, val string, content Rect, thr float64, to func(x, y float64) shapePt) bool {
	if !(content.W > 0 && content.H > 0) {
		return true
	}
	var rows *shapeImgRows
	im := parseImageValue(val, Color{})
	switch {
	case im.URL != "":
		rows = c.p.shapeRowsFor(cssUnescape(im.URL), thr, content.W, content.H)
	case im.Gradient != nil:
		rows = gradientAlphaRows(im.Gradient, content.W, content.H, thr)
	}
	if rows == nil || rows.h == 0 || rows.w == 0 {
		return false
	}
	nr := int(math.Ceil(content.H))
	if nr > maxShapeSegments || to != nil && nr > maxShapeSegments/4 {
		return false
	}
	rowTop, rowH := content.Y, content.H/float64(nr)
	rect := func(j int) (x0, x1 float64, ok bool) {
		sy := int((float64(j) + 0.5) * float64(rows.h) / float64(nr))
		if sy >= rows.h {
			sy = rows.h - 1
		}
		if rows.l[sy] < rows.r[sy] {
			return content.X + float64(rows.l[sy])*content.W/float64(rows.w), content.X + float64(rows.r[sy])*content.W/float64(rows.w), true
		}
		return 0, 0, false
	}
	if to != nil {
		// In a vertical frame the rows run across the lines, so the shape is
		// kept as outlines of one rectangle per row, mapped into the frame.
		for j := 0; j < nr; j++ {
			if x0, x1, ok := rect(j); ok {
				y0, y1 := rowTop+float64(float64(j)*rowH), rowTop+float64(float64(j+1)*rowH)
				q := [4]shapePt{to(x0, y0), to(x1, y0), to(x1, y1), to(x0, y1)}
				for i := 0; i < 4; i++ {
					s.segs = append(s.segs, shSeg{q[i].x, q[i].y, q[(i+1)&3].x, q[(i+1)&3].y})
				}
			}
		}
		return true
	}
	s.rowTop, s.rowH = rowTop, rowH
	s.rows = make([]shRow, nr)
	for j := range s.rows {
		if x0, x1, ok := rect(j); ok {
			s.rows[j] = shRow{x0, x1, true}
		}
	}
	return true
}

// shapeRowsFor decodes the image at url (once per threshold and size) into
// row spans. A vector image is drawn at the size of the content box it is
// stretched to.
func (p *Page) shapeRowsFor(url string, thr, w, h float64) *shapeImgRows {
	key := url + "\x00" + fmtFloat(thr) + fmtFloat(w) + fmtFloat(h)
	if r, ok := p.shapeRows[key]; ok {
		return r
	}
	var out *shapeImgRows
	if data, mime, ok := p.resource(url); ok && len(data) > 0 && p.opts.Pictures == nil {
		var img image.Image
		if mime == "image/svg+xml" || svgLike(data) {
			sw, sh := int(math.Ceil(w)), int(math.Ceil(h))
			if sw > 0 && sh > 0 && sw*sh <= 1<<22 {
				if pm, err := svg.Render(data, sw, sh); err == nil && pm != nil {
					img = pm
				}
			}
		} else if dec, err := oneimage.DecodeBytes(data); err == nil && len(dec.Frames) > 0 {
			img = dec.Frames[0].Image
		}
		if img != nil {
			bd := img.Bounds()
			if bd.Dx() > 0 && bd.Dy() > 0 && bd.Dx()*bd.Dy() <= 1<<24 {
				out = &shapeImgRows{w: bd.Dx(), h: bd.Dy(), l: make([]int32, bd.Dy()), r: make([]int32, bd.Dy())}
				for y := 0; y < bd.Dy(); y++ {
					l, r := int32(0), int32(0)
					for x := 0; x < bd.Dx(); x++ {
						a := color.NRGBA64Model.Convert(img.At(bd.Min.X+x, bd.Min.Y+y)).(color.NRGBA64).A
						if float64(a)/65535 > thr {
							if r == 0 {
								l = int32(x)
							}
							r = int32(x) + 1
						}
					}
					out.l[y], out.r[y] = l, r
				}
			}
		}
	}
	if p.shapeRows == nil || len(p.shapeRows) >= 64 {
		p.shapeRows = map[string]*shapeImgRows{}
	}
	p.shapeRows[key] = out
	return out
}

func fmtFloat(f float64) string {
	return string(appendFloatKey(nil, f))
}

func appendFloatKey(b []byte, f float64) []byte {
	u := math.Float64bits(f)
	for i := 0; i < 8; i++ {
		b = append(b, byte(u>>(8*i)))
	}
	return b
}

// ---- the line-box side ----

// lineEdges is edges for a line box: floats with a shape narrow the line by
// their float area instead of their margin box (CSS Shapes 1 section 6.1).
func (f *bfcState) lineEdges(cbL, cbR, y0, y1 float64) (l, r float64) {
	l, r = f.edges(cbL, cbR, y0, y1)
	if f.shaped == 0 {
		return l, r
	}
	// Recompute with shapes: floats with a shape contribute their float area.
	l, r = cbL, cbR
	for i := range f.floats {
		fl := &f.floats[i]
		if fl.y1 <= y0 || fl.y0 >= y1 {
			if !(y1 == y0 && fl.y0 <= y0 && fl.y1 > y0) {
				continue
			}
		}
		x0, x1 := fl.x0, fl.x1
		if fl.shape != nil {
			lo, hi, ok := fl.shape.extent(y0, y1)
			if !ok {
				continue
			}
			if fl.side == FloatLeft {
				x1 = hi
			} else {
				x0 = lo
			}
		}
		if fl.side == FloatLeft {
			if x1 > l {
				l = x1
			}
		} else if x0 < r {
			r = x0
		}
	}
	return l, r
}

// lineRetry returns the next position below y to try a line of height h that
// needs need of width between the edges cbL and cbR, when it did not fit at
// y: the nearest one where it fits, or the bottom of the lowest float. Floats
// without a shape offer their bottom edge; a shaped float offers every place
// its edge changes, refined by bisection to where the line first fits.
func (f *bfcState) lineRetry(cbL, cbR, y, h, need float64) float64 {
	if f.shaped == 0 {
		return f.nextBottom(y)
	}
	cands := make([]float64, 0, 64)
	low := math.Inf(-1)
	for i := range f.floats {
		fl := &f.floats[i]
		if fl.y1 > y {
			cands = append(cands, fl.y1)
			if fl.y1 > low {
				low = fl.y1
			}
		}
		if fl.shape != nil && fl.y1 > y {
			cands = fl.shape.retryYs(y, h, cands)
		}
	}
	if len(cands) == 0 {
		return math.Inf(1)
	}
	sort.Float64s(cands)
	fits := func(yy float64) bool {
		l, r := f.lineEdges(cbL, cbR, yy, yy+h)
		return r-l >= need-1e-6
	}
	prev := y
	n := 0
	for _, c := range cands {
		if c <= prev+1e-9 {
			continue
		}
		if n++; n > maxShapeRetries {
			break
		}
		if fits(c) {
			// The first fitting position lies between prev and c.
			lo, hi := prev, c
			for it := 0; it < 40 && hi-lo > 1e-7; it++ {
				mid := float64((lo + hi) / 2)
				if fits(mid) {
					hi = mid
				} else {
					lo = mid
				}
			}
			if c-hi < 1e-5 {
				return c
			}
			return hi
		}
		prev = c
	}
	if n > maxShapeRetries {
		return prev
	}
	return low
}

// gradientAlphaRows samples the alpha channel of a linear gradient painted
// over a w by h box (CSS Shapes 1 section 4: a gradient is an image like any
// other). Other gradient kinds give no shape.
func gradientAlphaRows(g *GradientSpec, w, h, thr float64) *shapeImgRows {
	if g.Kind != PaintLinear {
		return nil
	}
	box := Rect{0, 0, w, h}
	gd, stops, ok := resolveGradient(g, box)
	if !ok || len(stops) == 0 {
		return nil
	}
	pw, ph := int(math.Ceil(w)), int(math.Ceil(h))
	for pw*ph > 1<<20 {
		pw, ph = (pw+1)/2, (ph+1)/2
	}
	if pw < 1 || ph < 1 {
		return nil
	}
	dx, dy := gd.To[0]-gd.From[0], gd.To[1]-gd.From[1]
	ll := float64(dx*dx) + float64(dy*dy)
	out := &shapeImgRows{w: pw, h: ph, l: make([]int32, ph), r: make([]int32, ph)}
	alphaAt := func(t float64) float64 {
		if gd.Repeating {
			first, last := stops[0].Offset, stops[len(stops)-1].Offset
			if last > first {
				t = first + math.Mod(math.Mod(t-first, last-first)+(last-first), last-first)
			}
		}
		if t <= stops[0].Offset {
			return float64(stops[0].Color.A)
		}
		for i := 1; i < len(stops); i++ {
			if t <= stops[i].Offset {
				a, b := stops[i-1], stops[i]
				if b.Offset <= a.Offset {
					return float64(b.Color.A)
				}
				f := (t - a.Offset) / (b.Offset - a.Offset)
				return float64(a.Color.A) + float64((float64(b.Color.A)-float64(a.Color.A))*f)
			}
		}
		return float64(stops[len(stops)-1].Color.A)
	}
	for j := 0; j < ph; j++ {
		y := (float64(j) + 0.5) * h / float64(ph)
		var l, r int32
		for i := 0; i < pw; i++ {
			x := (float64(i) + 0.5) * w / float64(pw)
			t := 0.0
			if ll > 0 {
				t = (float64((x-gd.From[0])*dx) + float64((y-gd.From[1])*dy)) / ll
			}
			if alphaAt(t) > thr {
				if r == 0 {
					l = int32(i)
				}
				r = int32(i) + 1
			}
		}
		out.l[j], out.r[j] = l, r
	}
	return out
}

// translated returns the shape moved by (dx, dy).
func (s *floatShape) translated(dx, dy float64) *floatShape {
	if dx == 0 && dy == 0 {
		return s
	}
	t := *s
	t.clip = Rect{s.clip.X + dx, s.clip.Y + dy, s.clip.W, s.clip.H}
	t.rowTop += dy
	if s.segs != nil {
		t.segs = make([]shSeg, len(s.segs))
		for i, g := range s.segs {
			t.segs[i] = shSeg{g.x0 + dx, g.y0 + dy, g.x1 + dx, g.y1 + dy}
		}
	}
	if s.rows != nil {
		t.rows = make([]shRow, len(s.rows))
		for i, r := range s.rows {
			t.rows[i] = shRow{r.l + dx, r.r + dx, r.ok}
		}
	}
	return &t
}

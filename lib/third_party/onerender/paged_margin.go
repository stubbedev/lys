package onerender

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Margin boxes (CSS Paged Media 3 section 5). Each box's content is laid out
// as a small document of its own, in a page that inherits the root
// element's inherited properties; the sizes of the boxes along one side of
// the page follow the algorithm of section 5.3.

// marginSides groups the boxes of one side of the page area: start, centre
// and end.
var marginSides = [4][3]string{
	{"top-left", "top-center", "top-right"},
	{"bottom-left", "bottom-center", "bottom-right"},
	{"left-top", "left-middle", "left-bottom"},
	{"right-top", "right-middle", "right-bottom"},
}

var marginCorners = [4]string{"top-left-corner", "top-right-corner", "bottom-left-corner", "bottom-right-corner"}

// defaultBoxDecls is the user-agent style of each margin box (CSS Paged
// Media 3 section 5.2).
func defaultBoxDecls(name string) string {
	align, valign := "center", "middle"
	switch name {
	case "top-left", "bottom-left":
		align = "left"
	case "top-right", "bottom-right":
		align = "right"
	case "top-left-corner", "bottom-left-corner":
		align = "right"
	case "top-right-corner", "bottom-right-corner":
		align = "left"
	case "left-top", "right-top":
		valign = "top"
	case "left-bottom", "right-bottom":
		valign = "bottom"
	}
	return "text-align:" + align + ";vertical-align:" + valign + ";"
}

// inheritedRootProps are the properties a margin box inherits from the
// root element.
var inheritedRootProps = []string{"font-family", "font-size", "font-style", "font-weight", "font-variant", "font-stretch",
	"line-height", "color", "direction", "writing-mode", "text-orientation", "letter-spacing", "word-spacing", "text-transform", "quotes", "hyphens"}

func escapeAttr(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '"':
			b.WriteString("&quot;")
		case '<':
			b.WriteString("&lt;")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func escapeText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// mbDoc is one margin box laid out as a small document.
type mbDoc struct {
	rect  Rect // the box's border box in the small page
	text  Rect // union of its text, in the box's own coordinates
	hasT  bool
	frag  *Fragment
	bp    [4]float64 // border plus padding: top, right, bottom, left
	valid bool
}

// rootInherit returns the style attribute text carrying the root element's
// inherited properties.
func (pg *paginator) rootInherit() string {
	if pg.rootProps != "" || pg.p.styles == nil {
		return pg.rootProps
	}
	var b strings.Builder
	id := pg.p.rootBox.Node
	for _, name := range inheritedRootProps {
		if v, ok := pg.p.computedValue(id, "", name); ok && v != "" {
			b.WriteString(name + ":" + v + ";")
		}
	}
	pg.rootProps = b.String()
	if pg.rootProps == "" {
		pg.rootProps = " "
	}
	return pg.rootProps
}

// layoutBox lays one margin box out as a border box: decls are the author's
// declarations, text the generated text. width is the used border-box width,
// or -1 for max-content and -2 for min-content. height is the used border-box
// height, or -1 for the content's own height, -2 for its max-content and -3
// for its min-content height (which differ from it only when the box runs its
// lines vertically); with a height the content sits in the box as
// valign (top, middle or bottom) says. Margins are the caller's business.
func (pg *paginator) layoutBox(name string, decls []pageDecl, text string, width, height float64, valign string) mbDoc {
	var st strings.Builder
	st.WriteString(defaultBoxDecls(name))
	for _, d := range decls {
		if d.name == "content" || d.name == "margin" || strings.HasPrefix(d.name, "margin-") || d.name == "position" || d.name == "float" || d.name == "display" ||
			d.name == "width" || d.name == "height" || d.name == "box-sizing" || !boxPropApplies(d.name) {
			continue
		}
		st.WriteString(d.name + ":" + d.value + ";")
	}
	st.WriteString("margin:0!important;box-sizing:border-box!important;")
	switch {
	case height == -2:
		st.WriteString("display:block!important;height:max-content!important;")
	case height == -3:
		st.WriteString("display:block!important;height:min-content!important;")
	case height < 0:
		st.WriteString("display:block!important;height:auto!important;")
	default:
		just := "center"
		switch valign {
		case "top":
			just = "flex-start"
		case "bottom":
			just = "flex-end"
		}
		st.WriteString("display:flex!important;flex-direction:column!important;justify-content:" + just + "!important;height:" + formatPx(height) + "!important;")
	}
	w := width
	switch {
	case width == -2:
		st.WriteString("width:min-content!important;")
		w = 1e5
	case width < 0:
		st.WriteString("width:max-content!important;")
		w = 1e5
	default:
		st.WriteString("width:" + formatPx(width) + "!important;")
	}
	key := st.String() + "\x00" + text
	if m, ok := pg.mbCache[key]; ok {
		return m
	}
	out := pg.measureBox(st.String(), text, w)
	pg.mbCache[key] = out
	return out
}

// boxPropApplies reports whether a property applies in a margin context:
// layout-changing properties of ordinary boxes (positioning, columns,
// transforms, animation) do not (CSS Paged Media 3 section 6; Appendix A).
func boxPropApplies(name string) bool {
	switch name {
	case "top", "right", "bottom", "left", "clear", "columns", "orphans", "widows", "rotate", "scale", "translate", "transform",
		"transform-origin", "perspective", "overflow", "z-index", "float", "filter", "mask", "clip-path", "contain":
		return false
	}
	for _, p := range [...]string{"column-", "inset", "animation", "transition", "flex", "grid", "align-", "justify-", "break-"} {
		if strings.HasPrefix(name, p) {
			return false
		}
	}
	return true
}

// mbDiv finds the margin box's element in its small page.
func mbDiv(mp *Page) NodeID {
	t := mp.Tree()
	for c := t.FirstChild(t.Root()); c != NoNode; c = t.NextSibling(c) {
		if t.Tag(c) == "body" {
			for d := t.FirstChild(c); d != NoNode; d = t.NextSibling(d) {
				if t.Kind(d) == NodeElement {
					return d
				}
			}
		}
	}
	return NoNode
}

// findFragment returns the first box fragment of node id in a fragment tree.
func findFragment(root *Fragment, id NodeID) *Fragment {
	if root == nil {
		return nil
	}
	stack := []*Fragment{root}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.Node == id && f.Kind == FragBox {
			return f
		}
		for i := len(f.Children) - 1; i >= 0; i-- {
			stack = append(stack, f.Children[i])
		}
	}
	return nil
}

// boxSpec describes one margin box along the axis a side is shared on. The
// sizes are outer sizes: margins included.
type boxSpec struct {
	gen    bool
	fixed  bool
	fixedV float64
	minC   float64
	maxC   float64
}

// flexAuto shares total between two boxes that both have an auto size (CSS
// Paged Media 3 section 5.3.2.2): when both fit at their max-content sizes
// the spare room goes in proportion to those sizes; when only their
// min-content sizes fit, in proportion to how much more room each could use;
// otherwise the boxes start at their min-content sizes and give up room in
// proportion to them. Both factors count as 1 when they sum to zero.
func flexAuto(total float64, a, c [2]float64) (float64, float64) {
	minA, maxA, minC, maxC := a[0], a[1], c[0], c[1]
	var base [2]float64
	var f [2]float64
	switch {
	case maxA+maxC < total:
		base, f = [2]float64{maxA, maxC}, [2]float64{maxA, maxC}
	case minA+minC < total:
		base, f = [2]float64{minA, minC}, [2]float64{maxA - minA, maxC - minC}
	default:
		base, f = [2]float64{minA, minC}, [2]float64{minA, minC}
	}
	if f[0]+f[1] == 0 {
		f = [2]float64{1, 1}
	}
	space := total - base[0] - base[1]
	return base[0] + space*f[0]/(f[0]+f[1]), base[1] + space*f[1]/(f[0]+f[1])
}

// distribute shares total among the start, centre and end boxes of a side
// (CSS Paged Media 3 section 5.3.2). The centre box stays centred, so the
// outer two take equal room unless one of them has a size of its own.
func distribute(total float64, s [3]boxSpec) [3]float64 {
	var out [3]float64
	val := func(x boxSpec) float64 {
		if !x.gen {
			return 0
		}
		if x.fixed {
			return x.fixedV
		}
		return x.maxC
	}
	fill := func(i int, auto float64) {
		if !s[i].gen {
			return
		}
		if s[i].fixed {
			out[i] = s[i].fixedV
		} else {
			out[i] = auto
		}
	}
	if s[1].gen {
		a, c := s[0], s[2]
		m := math.Max(val(a), val(c))
		var b float64
		switch {
		case s[1].fixed:
			b = s[1].fixedV
		case a.gen && a.fixed || c.gen && c.fixed:
			b = math.Max(0, total-2*m)
		default:
			// The two sides count as one imaginary box twice the larger of
			// them, which keeps the centre box centred.
			mn, mx := 0.0, 0.0
			if a.gen {
				mn, mx = a.minC, a.maxC
			}
			if c.gen {
				mn, mx = math.Max(mn, c.minC), math.Max(mx, c.maxC)
			}
			b, _ = flexAuto(total, [2]float64{s[1].minC, s[1].maxC}, [2]float64{2 * mn, 2 * mx})
		}
		out[1] = b
		side := math.Max(0, (total-b)/2)
		fill(0, side)
		fill(2, side)
		return out
	}
	a, c := s[0], s[2]
	switch {
	case a.gen && c.gen:
		switch {
		case a.fixed && c.fixed:
			out[0], out[2] = a.fixedV, c.fixedV
		case a.fixed:
			out[0], out[2] = a.fixedV, math.Max(0, total-a.fixedV)
		case c.fixed:
			out[2], out[0] = c.fixedV, math.Max(0, total-c.fixedV)
		default:
			out[0], out[2] = flexAuto(total, [2]float64{a.minC, a.maxC}, [2]float64{c.minC, c.maxC})
		}
	case a.gen:
		fill(0, total)
	case c.gen:
		fill(2, total)
	}
	return out
}

func lastDecl(decls []pageDecl, name string) (string, bool) {
	for i := len(decls) - 1; i >= 0; i-- {
		if decls[i].name == name {
			return decls[i].value, true
		}
	}
	return "", false
}

// declLength reads a width or height declaration against a basis; ok is
// false for auto and anything that is not a length.
func declLength(decls []pageDecl, name string, basis, fs float64) (float64, bool) {
	v, ok := lastDecl(decls, name)
	if !ok {
		return 0, false
	}
	l, ok := boxLength(v, fs)
	if !ok {
		return 0, false
	}
	return math.Max(0, l.Resolve(basis)), true
}

// boxLength reads a length-percentage as an author wrote it: absolute and
// font-relative units become px, em against fs and rem against the root
// font size (CSS Values 4 section 5). Other values report false.
func boxLength(v string, fs float64) (Length, bool) {
	v = asciiLower(trimSpace(v))
	for _, u := range [...]struct {
		suffix string
		scale  float64
	}{{"rem", -1}, {"em", fs}, {"ex", fs / 2}, {"px", 1}, {"pt", 96.0 / 72}, {"pc", 16}, {"in", 96}, {"cm", 96 / 2.54}, {"mm", 96 / 25.4}, {"q", 96 / 101.6}} {
		if strings.HasSuffix(v, u.suffix) && u.suffix != "px" {
			n, err := strconv.ParseFloat(v[:len(v)-len(u.suffix)], 64)
			if err != nil {
				return Length{}, false
			}
			scale := u.scale
			if scale < 0 {
				scale = 16
			}
			return PxLength(float64(n * scale)), true
		}
	}
	l, ok := ParseLength(v)
	if !ok || (l.Kind != LengthPx && l.Kind != LengthPercent && l.Kind != LengthCalc) {
		return Length{}, false
	}
	return l, true
}

// boxCounters gives a margin box its own view of the counters: a counter it
// resets or increments is in scope for that box alone and hides the page's
// (CSS Paged Media 3 section 6.1). inherit takes the page context's value.
func (pg *paginator) boxCounters(pb *PageBox, ev *pageEval, decls []pageDecl) *pageEval {
	resetV, hasReset := lastDecl(decls, "counter-reset")
	incV, hasInc := lastDecl(decls, "counter-increment")
	if !hasReset && !hasInc {
		return ev
	}
	pageV := func(prop, v string) string {
		if asciiLower(trimSpace(v)) == "inherit" {
			v, _ = lastDecl(pb.style.decls, prop)
		}
		return v
	}
	out := *ev
	out.counters = make(map[string]int, len(ev.counters)+2)
	for k, v := range ev.counters {
		out.counters[k] = v
	}
	if hasReset {
		for _, op := range parseCounterOps(pageV("counter-reset", resetV)) {
			out.counters[op.name] = op.val
		}
	}
	if hasInc {
		for _, op := range parseCounterOps(pageV("counter-increment", incV)) {
			d := 1
			if op.hasVal {
				d = op.val
			}
			out.counters[op.name] += d
		}
	}
	return &out
}

// buildMarginBoxes generates and lays out the margin boxes of a page.
func (pg *paginator) buildMarginBoxes(pb *PageBox, ev *pageEval) {
	info := map[string]*mbInfo{}
	for _, name := range marginBoxNames {
		decls, ok := pb.style.boxes[name]
		if !ok {
			continue
		}
		cv, ok := lastDecl(decls, "content")
		if !ok {
			continue
		}
		items, ok := parsePageContent(cv)
		if !ok {
			continue
		}
		// A margin box inherits the page's own text properties; its own
		// declarations come after and win (CSS Paged Media 3 section 5.2).
		var all []pageDecl
		for _, d := range pb.style.decls {
			if d.name == "font" || d.name == "white-space" {
				all = append(all, d)
				continue
			}
			for _, ip := range inheritedRootProps {
				if d.name == ip {
					all = append(all, d)
					break
				}
			}
		}
		mi := &mbInfo{name: name, decls: append(all, decls...), valign: "middle"}
		qv, _ := lastDecl(mi.decls, "quotes")
		mi.text = evalPageContent(items, pg.boxCounters(pb, ev, decls), qv)
		mi.fs = pg.fontSizeOf(mi.decls)
		if i := strings.Index(defaultBoxDecls(name), "vertical-align:"); i >= 0 {
			mi.valign = strings.TrimSuffix(defaultBoxDecls(name)[i+len("vertical-align:"):], ";")
		}
		if v, ok := lastDecl(mi.decls, "vertical-align"); ok {
			mi.valign = asciiLower(trimSpace(v))
		}
		info[name] = mi
	}
	if len(info) == 0 {
		return
	}
	size := pb.Size
	m := pb.Margin
	// Boxes along a side span the page box's border edges (CSS Paged Media 3
	// section 5.3.1, "available width"), not just the page area.
	var bp [4]float64
	for k := range bp {
		bp[k] = pb.Border[k] + pb.Padding[k]
	}
	ax, ay, aw, ah := pb.Area.X-bp[3], pb.Area.Y-bp[0], pb.Area.W+bp[1]+bp[3], pb.Area.H+bp[0]+bp[2]
	// Each box is measured once at its max-content size, which also tells
	// its border and padding (CSS Paged Media 3 section 5.3).
	nat := map[string]mbDoc{}
	for n, mi := range info {
		nat[n] = pg.layoutBox(n, mi.decls, mi.text, -1, -1, mi.valign)
	}
	// Corners are fixed in size: the margins they sit in.
	corners := [4]Rect{{0, 0, m[3], m[0]}, {size[0] - m[1], 0, m[1], m[0]}, {0, size[1] - m[2], m[3], m[2]}, {size[0] - m[1], size[1] - m[2], m[1], m[2]}}
	for i, n := range marginCorners {
		mi := info[n]
		if mi == nil {
			continue
		}
		c := corners[i]
		x, w := mi.fixedDim(nat[n], 3, c.W, c.H, i%2 == 0)
		y, h := mi.fixedDim(nat[n], 0, c.W, c.H, i < 2)
		pg.placeBox(pb, mi, Rect{c.X + x, c.Y + y, w, h})
	}
	// Top and bottom boxes share the area's width; the margin is their
	// containing block's height.
	for si := 0; si < 2; si++ {
		names := marginSides[si]
		y0, ch := 0.0, m[0]
		if si == 1 {
			y0, ch = size[1]-m[2], m[2]
		}
		var specs [3]boxSpec
		var ml [3][2]float64
		for k, n := range names {
			mi := info[n]
			if mi == nil {
				continue
			}
			specs[k].gen = true
			mg := mi.margins(aw, ch)
			ml[k] = [2]float64{mg[3].used(), mg[1].used()}
			if bw, ok := mi.declSize(nat[n], "width", aw); ok {
				specs[k].fixed, specs[k].fixedV = true, bw+ml[k][0]+ml[k][1]
			}
			specs[k].maxC = nat[n].rect.W + ml[k][0] + ml[k][1]
			specs[k].minC = pg.layoutBox(n, mi.decls, mi.text, -2, -1, mi.valign).rect.W + ml[k][0] + ml[k][1]
		}
		ws := distribute(aw, specs)
		xs := [3]float64{ax, ax + float64((aw-ws[1])/2), ax + aw - ws[2]}
		for k, n := range names {
			if !specs[k].gen {
				continue
			}
			mi := info[n]
			bw := math.Max(0, ws[k]-ml[k][0]-ml[k][1])
			y, bh := mi.fixedDim(nat[n], 0, aw, ch, si == 0)
			pg.placeBox(pb, mi, Rect{xs[k] + ml[k][0], y0 + y, bw, bh})
		}
	}
	// Left and right boxes share the area's height; the margin is their
	// containing block's width.
	for si := 2; si < 4; si++ {
		names := marginSides[si]
		x0, cw := 0.0, m[3]
		if si == 3 {
			x0, cw = size[0]-m[1], m[1]
		}
		var specs [3]boxSpec
		var mt [3][2]float64
		var bws, xo [3]float64
		for k, n := range names {
			mi := info[n]
			if mi == nil {
				continue
			}
			specs[k].gen = true
			mg := mi.margins(cw, ah)
			mt[k] = [2]float64{mg[0].used(), mg[2].used()}
			xo[k], bws[k] = mi.fixedDim(nat[n], 3, cw, ah, si == 2)
			if bh, ok := mi.declSize(nat[n], "height", ah); ok {
				specs[k].fixed, specs[k].fixedV = true, bh+mt[k][0]+mt[k][1]
			}
			// A box that runs its lines down the page has its content size
			// along the side; otherwise its height is the same for both.
			hmax, hmin := -1.0, -1.0
			if mbVertical(mi.decls) {
				hmax, hmin = -2, -3
			}
			specs[k].maxC = pg.layoutBox(n, mi.decls, mi.text, bws[k], hmax, mi.valign).rect.H + mt[k][0] + mt[k][1]
			specs[k].minC = pg.layoutBox(n, mi.decls, mi.text, bws[k], hmin, mi.valign).rect.H + mt[k][0] + mt[k][1]
		}
		hs := distribute(ah, specs)
		ys := [3]float64{ay, ay + float64((ah-hs[1])/2), ay + ah - hs[2]}
		for k, n := range names {
			if specs[k].gen {
				bh := math.Max(0, hs[k]-mt[k][0]-mt[k][1])
				pg.placeBox(pb, info[n], Rect{x0 + xo[k], ys[k] + mt[k][0], bws[k], bh})
			}
		}
	}
	// Keep the paint order of the page context.
	order := map[string]int{}
	for i, n := range marginBoxNames {
		order[n] = i
	}
	boxes := pb.MarginBoxes
	for i := 1; i < len(boxes); i++ {
		for j := i; j > 0 && order[boxes[j].Name] < order[boxes[j-1].Name]; j-- {
			boxes[j], boxes[j-1] = boxes[j-1], boxes[j]
		}
	}
}

// placeBox lays a margin box out in its used border box r and records it on
// the page.
func (pg *paginator) placeBox(pb *PageBox, mi *mbInfo, r Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	decls := mi.decls
	d := pg.layoutBox(mi.name, decls, mi.text, r.W, r.H, mi.valign)
	mb := MarginBox{Name: mi.name, Rect: r, Content: d.frag}
	if v, ok := lastDecl(decls, "background-color"); ok {
		if c, ok := authorColor(v); ok {
			mb.Background = c
		}
	}
	if v, ok := lastDecl(decls, "background"); ok {
		for _, tok := range splitTokens(v) {
			if c, ok := authorColor(tok); ok && c.A > 0 {
				mb.Background = c
			}
		}
	}
	if d.valid && mb.Content != nil {
		c := new(Fragment)
		*c = *mb.Content
		c.X, c.Y = 0, 0
		mb.Content = c
	}
	if d.valid && d.hasT {
		mb.Text = collapseSpace(mi.text)
		// Text bounds as a PDF text extractor reports them: the line's
		// centre sits a little below the middle of its box.
		mb.TextCenter = [2]float64{r.X + d.text.X + float64(d.text.W/2), r.Y + d.text.Y + float64(d.text.H/2) + float64(0.07*pg.fontSizeOf(decls))}
	}
	pb.MarginBoxes = append(pb.MarginBoxes, mb)
}

// mbInfo is a margin box that generates content on a page.
type mbInfo struct {
	name   string
	decls  []pageDecl
	text   string
	valign string
	fs     float64 // the box's font size in px, for em lengths
}

// mbLen is a margin: auto, or a length in px.
type mbLen struct {
	auto bool
	v    float64
}

// used is the length with auto taken as zero.
func (l mbLen) used() float64 {
	if l.auto {
		return 0
	}
	return l.v
}

// margins reads the box's four margins (top, right, bottom, left) against
// the containing block's width and height (CSS Paged Media 3 section 6).
func (mi *mbInfo) margins(cbW, cbH float64) [4]mbLen {
	var out [4]mbLen
	set := func(i int, v string, basis float64) {
		v = asciiLower(trimSpace(v))
		if v == "auto" {
			out[i] = mbLen{auto: true}
			return
		}
		if l, ok := boxLength(v, mi.fs); ok {
			out[i] = mbLen{v: l.Resolve(basis)}
		}
	}
	basis := [4]float64{cbH, cbW, cbH, cbW}
	side := map[string]int{"margin-top": 0, "margin-right": 1, "margin-bottom": 2, "margin-left": 3}
	for _, d := range mi.decls {
		if d.name == "margin" {
			f := strings.Fields(d.value)
			if len(f) == 0 || len(f) > 4 {
				continue
			}
			// One to four values expand to top, right, bottom, left.
			idx := [4][4]int{{0, 0, 0, 0}, {0, 1, 0, 1}, {0, 1, 2, 1}, {0, 1, 2, 3}}[len(f)-1]
			for i := 0; i < 4; i++ {
				set(i, f[idx[i]], basis[i])
			}
		} else if i, ok := side[d.name]; ok {
			set(i, d.value, basis[i])
		}
	}
	return out
}

// declSize reads a declared width or height as a border-box size; ok is
// false for auto. Percentages resolve against basis; sizes are content
// sizes unless box-sizing says otherwise.
func (mi *mbInfo) declSize(nat mbDoc, name string, basis float64) (float64, bool) {
	v, ok := declLength(mi.decls, name, basis, mi.fs)
	if !ok {
		return 0, false
	}
	if bs, _ := lastDecl(mi.decls, "box-sizing"); asciiLower(trimSpace(bs)) == "border-box" {
		return v, true
	}
	if name == "width" {
		return v + nat.bp[1] + nat.bp[3], true
	}
	return v + nat.bp[0] + nat.bp[2], true
}

// fixedDim resolves the box's size and offset along the dimension its page
// margin fixes (CSS Paged Media 3 section 5.3.3): side 0 is the vertical
// dimension, 3 the horizontal one. farFirst says the margin at the start
// is the one away from the page area, the one that absorbs an
// over-constrained box. It returns the border box's offset in the
// containing block and its size.
func (mi *mbInfo) fixedDim(nat mbDoc, side int, cbW, cbH float64, farFirst bool) (off, size float64) {
	mg := mi.margins(cbW, cbH)
	avail, name, first, second := cbH, "height", mg[0], mg[2]
	if side == 3 {
		avail, name, first, second = cbW, "width", mg[3], mg[1]
	}
	size, has := mi.declSize(nat, name, avail)
	if !has {
		// Auto fills what the margins leave (auto margins count as zero).
		return first.used(), math.Max(0, avail-first.used()-second.used())
	}
	if size+first.used()+second.used() > avail {
		if first.auto {
			first = mbLen{}
		}
		if second.auto {
			second = mbLen{}
		}
	}
	switch {
	case first.auto && second.auto:
		return (avail - size) / 2, size
	case first.auto:
		return avail - size - second.v, size
	case second.auto:
		return first.v, size
	case farFirst:
		return avail - size - second.v, size
	}
	return first.v, size
}

func (pg *paginator) fontSizeOf(decls []pageDecl) float64 {
	if v, ok := lastDecl(decls, "font-size"); ok {
		if l, ok := ParseLength(v); ok && l.Kind == LengthPx {
			return l.Px
		}
	}
	return pg.p.rootBox.Style.FontSize
}

// mbPage is a small page that measures margin boxes of one style and width:
// only the text changes from one box to the next, so the page is loaded once
// and the text edited, which restyles and relays out just that text.
type mbPage struct {
	doc *onehtml.Document
	p   *Page
	div NodeID
	txt NodeID
}

// measureBox lays one margin box's text out in a page of width w, with the
// box styled by decls (a style attribute), and reports its geometry.
func (pg *paginator) measureBox(decls, text string, w float64) mbDoc {
	// The page depends on the style text and the width, never on the text.
	key := decls + "\x00" + formatPx(w)
	mp := pg.p.paged.mbPages[key]
	if mp != nil && text != "" {
		if mp.setText(text) {
			return mp.measure()
		}
	}
	if mp == nil || text == "" {
		html := "<!doctype html><meta charset=\"utf-8\"><html style=\"" + escapeAttr(pg.rootInherit()) + "\"><body style=\"margin:0;padding:0\"><div style=\"" + escapeAttr(decls) + "\">" + escapeText(text) + "</div></body></html>"
		doc, err := onehtml.ParseBytes([]byte(html))
		if err != nil {
			return mbDoc{}
		}
		opts := pg.p.opts
		opts.Width, opts.Height, opts.Print = w, 1e5, true
		opts.Resources = nil
		page := NewPage(opts)
		// A measuring page's fragments are copied out, never reclaimed.
		page.fpool.off = true
		if page.LoadDocument(doc) != nil {
			return mbDoc{}
		}
		page.Layout()
		div := mbDiv(page)
		if div == NoNode {
			return mbDoc{}
		}
		mp = &mbPage{doc: doc, p: page, div: div, txt: NoNode}
		if t := page.Tree().FirstChild(div); t != NoNode && page.Tree().Kind(t) == NodeText && page.Tree().NextSibling(t) == NoNode {
			mp.txt = t
		}
		if text != "" && mp.txt != NoNode {
			if pg.p.paged.mbPages == nil {
				pg.p.paged.mbPages = map[string]*mbPage{}
			}
			if len(pg.p.paged.mbPages) < 64 {
				pg.p.paged.mbPages[key] = mp
			}
		}
	}
	return mp.measure()
}

// setText edits the page's text and brings its layout up to date; false
// means the edit could not be made and the caller loads a fresh page.
func (m *mbPage) setText(text string) bool {
	if m.txt == NoNode {
		return false
	}
	n := m.p.DOMNode(m.txt)
	ed := m.doc.Edit()
	if ed.ReplaceText(n, text) != nil {
		return false
	}
	cs := ed.Commit()
	m.doc = cs.New
	if _, err := m.p.Update(m.doc, cs); err != nil {
		return false
	}
	m.p.Layout()
	t := m.p.Tree()
	m.div = mbDiv(m.p)
	m.txt = NoNode
	if m.div != NoNode {
		if c := t.FirstChild(m.div); c != NoNode && t.Kind(c) == NodeText && t.NextSibling(c) == NoNode {
			m.txt = c
		}
	}
	return m.txt != NoNode
}

// measure reads the box's geometry from the page's current layout.
func (m *mbPage) measure() mbDoc {
	var out mbDoc
	mp, div := m.p, m.div
	if div == NoNode {
		return out
	}
	r, ok := mp.BoundingClientRect(div)
	if !ok {
		return out
	}
	out.rect, out.valid = r, true
	for i, side := range [4]string{"top", "right", "bottom", "left"} {
		for _, prop := range [2]string{"border-" + side + "-width", "padding-" + side} {
			if v, ok := mp.ResolvedValue(div, "", prop); ok {
				if l, ok := ParseLength(v); ok && l.Kind == LengthPx {
					out.bp[i] += l.Px
				}
			}
		}
	}
	for c := mp.Tree().FirstChild(div); c != NoNode; c = mp.Tree().NextSibling(c) {
		for _, tr := range mp.TextRects(c) {
			if tr.W <= 0 {
				continue
			}
			if !out.hasT {
				out.text, out.hasT = tr, true
			} else {
				out.text = unionRect(out.text, tr)
			}
		}
	}
	if out.hasT {
		out.text.X -= r.X
		out.text.Y -= r.Y
	}
	if f := findFragment(mp.Root(), div); f != nil {
		// The page lays out again for the next box, so the caller keeps a copy.
		out.frag = copyFragment(f)
	}
	return out
}

// mbVertical reports whether a margin box's own declarations set a vertical
// writing mode.
func mbVertical(decls []pageDecl) bool {
	v, ok := lastDecl(decls, "writing-mode")
	return ok && parseWritingMode(asciiLower(trimSpace(v))).Vertical()
}

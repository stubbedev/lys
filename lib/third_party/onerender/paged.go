package onerender

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
)

// Paged media (CSS Paged Media 3, CSS Fragmentation 3). A document is laid
// out as one strip at the page area's width and cut into pages by the
// fragmentation engine; each page gets its page box from the @page rules,
// its margin boxes and its share of the content.

// PagedOptions configure [Page.Paginate].
type PagedOptions struct {
	// Width and Height are the page size in CSS px used where no @page rule
	// sets one (default A4, 793.7 by 1122.5).
	Width, Height float64
	// Margin is the page margin used where no @page rule sets one, in the
	// order top, right, bottom, left (default 0).
	Margin [4]float64
	// MaxPages bounds the number of pages; the rest of the content stays on
	// the last one (default and ceiling 100000).
	MaxPages int
}

// PageBox is one page of a [PagedDocument].
type PageBox struct {
	// Index is the 0-based position of the page; blank pages count.
	Index int
	// Number is the value of the page counter on this page.
	Number int
	// Name is the page name of the content that starts the page ("" for
	// auto).
	Name string
	// Size is the page box's width and height in CSS px.
	Size [2]float64
	// Margin holds the used page margins: top, right, bottom, left.
	Margin [4]float64
	// Padding and Border are the used widths of the page box's own padding
	// and border: top, right, bottom, left. BorderColor is the colour the
	// border paints in (A == 0 when it paints nothing).
	Padding, Border [4]float64
	BorderColor     Color
	// BorderStyle is the style of each border side: top, right, bottom, left.
	BorderStyle [4]BorderStyle
	// Outline is the page box's outline, drawn outside its border edge (width
	// 0 when none); OutlineStyle and OutlineColor say how.
	Outline       float64
	OutlineStyle  BorderStyle
	OutlineColor  Color
	OutlineOffset float64
	// Area is the page area (the page box less its margins, border and
	// padding) in the page's own coordinates, origin at the page box's
	// top-left corner.
	Area Rect
	// Rotation is the angle in degrees, clockwise, the printed page is turned
	// by page-orientation: 0 (upright), 90 (rotate-right) or 270
	// (rotate-left). Size and Area stay in the page's own upright
	// coordinates; PrintSize is the size of the sheet as it comes out.
	Rotation int
	// Blank is true for a page inserted so that a forced left, right, recto
	// or verso break lands on the right side (CSS Paged Media 3 section 4.4).
	Blank bool
	// Right is true when the page is a right page.
	Right bool
	// Background is the page box's own background colour; Transparent
	// background has A == 0.
	Background Color
	// MarginBoxes are the margin boxes that generate a box on this page, in
	// paint order.
	MarginBoxes []MarginBox
	// Content is the page's share of the document: a copy of the root
	// element's fragment holding the pieces of the content that fall on the
	// page, positioned relative to the page area's origin.
	Content *Fragment

	style pageStyleSet
	// canvasBox is the root element's box over the whole document in this
	// page's coordinates: the area a background propagated to the canvas
	// positions against, so that it runs on from page to page (CSS Paged
	// Media 3 section 3.3; CSS Backgrounds 3 section 2.11.2).
	canvasBox    Rect
	hasCanvasBox bool
}

// PrintSize returns the width and height of the printed sheet: Size, with the
// two swapped when the page is turned by a quarter.
func (pb *PageBox) PrintSize() [2]float64 {
	if pb.Rotation == 90 || pb.Rotation == 270 {
		return [2]float64{pb.Size[1], pb.Size[0]}
	}
	return pb.Size
}

// MarginBox is a margin box that shows on a page.
type MarginBox struct {
	// Name is the margin box's name, such as "top-center".
	Name string
	// Rect is the margin box in page coordinates.
	Rect Rect
	// Text is the box's visible text with white space collapsed.
	Text string
	// TextCenter is the centre of the text's bounds in page coordinates;
	// meaningful when Text is not empty.
	TextCenter [2]float64
	// Background is the box's background colour (A == 0 when none).
	Background Color
	// Content is the laid-out content of the box, relative to Rect's origin.
	Content *Fragment
}

// PagedDocument is a document laid out as pages.
type PagedDocument struct {
	// Pages are the pages in order.
	Pages []*PageBox
	// Truncated is set when the content did not fit in [PagedOptions].MaxPages
	// pages: what did not fit stays on the last page.
	Truncated bool

	frags map[NodeID][]PageFragment
	p     *Page
}

// PageFragment is the part of an element's boxes that falls on one page.
type PageFragment struct {
	// Page is the index of the page.
	Page int
	// Box is the union of the element's border boxes on that page, in the
	// page's own coordinates.
	Box Rect
}

const maxPaginatePages = 100000

// Paginate lays the document out as pages. Style sheets are evaluated for
// the media the page was created with, so set [Options].Print to make
// print-only rules apply. Paginate leaves the page's own layout dirty; call
// [Page.Layout] again before querying screen geometry.
func (p *Page) Paginate(opts PagedOptions) *PagedDocument {
	doc, _ := p.PaginateContext(context.Background(), opts)
	return doc
}

// PaginateContext is [Page.Paginate] that stops when ctx is done. It checks
// the context before each page, and returns ctx.Err() with an empty document.
// A nil ctx never cancels. A MaxPages of zero or below means the ceiling,
// 100000, and a larger value is lowered to it.
func (p *Page) PaginateContext(ctx context.Context, opts PagedOptions) (*PagedDocument, error) {
	if opts.Width <= 0 || opts.Height <= 0 {
		opts.Width, opts.Height = 210*mmPx, 297*mmPx
	}
	if opts.MaxPages <= 0 || opts.MaxPages > maxPaginatePages {
		opts.MaxPages = maxPaginatePages
	}
	// The document keeps fragments past the page's next layout.
	p.fpool.off = true
	doc := &PagedDocument{p: p}
	ps := newPagedState()
	p.paged = ps
	// Print media has no viewport to scroll: pages carry no scrollbars and
	// the page area is not narrowed by one (CSS Paged Media 3 section 3).
	sbMode := p.opts.Scrollbars
	if sbMode != ScrollbarsHidden {
		p.opts.Scrollbars = ScrollbarsHidden
		p.tree.dirty = true
		if p.rootBox != nil {
			p.rootBox.markDirty()
		}
	}
	defer func() {
		p.opts.Scrollbars = sbMode
		p.paged, p.unitVP = nil, nil
		if p.rootBox != nil {
			p.tree.dirty = true
			p.rootBox.markDirty()
		}
	}()
	if p.rootBox != nil {
		p.markMulticolDirty()

	} else if err := p.LayoutContext(ctx); err != nil {
		return doc, err
	}
	if p.rootBox == nil {
		return doc, nil
	}
	env := css.Environment{Print: p.opts.Print, Width: p.opts.Width, Height: p.opts.Height, DevicePixelRatio: p.opts.DevicePixelRatio, ReducedMotion: p.opts.ReducedMotion}
	rules := collectPageRules(p.doc, env)
	// Page numbers and leader widths depend on the pagination they feed, so
	// it runs again with the last values until they hold still.
	for iter := 0; iter < 4; iter++ {
		doc = &PagedDocument{p: p}
		ps.ids = nil
		pg := &paginator{p: p, opts: opts, rules: rules, doc: doc, ctx: ctx}
		pg.run()
		if pg.err != nil {
			return &PagedDocument{}, pg.err
		}
		if !pg.updateTargets(ps) {
			break
		}
		p.tree.dirty = true
		p.rootBox.markDirty()
	}
	return doc, nil
}

// updateTargets records the page number of every element content linked to
// and reports whether any changed since the last run.
func (pg *paginator) updateTargets(ps *pagedState) bool {
	changed := len(ps.wanted) > 0 && ps.total != len(pg.doc.Pages)
	ps.total = len(pg.doc.Pages)
	ids := make([]NodeID, 0, len(ps.wanted))
	for id := range ps.wanted {
		ids = append(ids, id)
	}
	for _, id := range ids {
		n := 0
		if fr := pg.doc.Fragments(id); len(fr) > 0 {
			n = pg.doc.Pages[fr[0].Page].Number
		}
		if ps.pageOf[id] != n {
			ps.pageOf[id] = n
			changed = true
		}
	}
	if sig := ps.counterSig(); sig != ps.sig {
		ps.sig = sig
		changed = true
	}
	return changed
}

type paginator struct {
	p     *Page
	opts  PagedOptions
	rules *pageRules
	doc   *PagedDocument
	rtl   bool
	// mode is the writing mode of the root element. In a vertical mode the
	// document is cut along the logical block axis, which runs across the
	// page area's width, and each page is mapped to physical coordinates
	// afterwards (see paged_vertical.go).
	mode WritingMode
	ctx  context.Context
	// fixedStrip is the strip fixed was collected from (see addFixed).
	fixedStrip *Fragment
	fixed      []fixedBox
	// absOf lists, for each strip, the positioned boxes the pages place
	// themselves (see paged_abs.go).
	absOf map[*Fragment]*stripAbs
	// pushed are the strip offsets where items of flex lines were pushed to
	// the next page; each is a forced break of the strip as it now is.
	pushed []float64
	err    error

	names    map[*Box]string
	nameFn   func(*Box) string
	hasNames bool
	// oofOf remembers, per box, the outermost positioned box holding it.
	oofOf     map[*Box]*Box
	rootProps string
	mbCache   map[string]mbDoc
}

// sideOf says whether page number n (1-based) is a right page.
func (pg *paginator) rightPage(n int) bool { return (n%2 == 1) != pg.rtl }

// context resolves the page box for the page at index i with the given
// content name.
func (pg *paginator) context(i int, name string, blank bool) *PageBox {
	n := i + 1
	facts := pageFacts{name: name, index: i, first: i == 0, blank: blank, right: pg.rightPage(n), recto: n%2 == 1, rtl: pg.rtl}
	set := pg.rules.match(facts)
	pb := &PageBox{Index: i, Name: name, Blank: blank, Right: facts.right, style: set}
	def := [2]float64{pg.opts.Width, pg.opts.Height}
	decls := pageViewportDecls(pg.physicalDecls(set.decls), def)
	size := def
	margin := [4]float64{pg.opts.Margin[0], pg.opts.Margin[1], pg.opts.Margin[2], pg.opts.Margin[3]}
	var marginSet, marginAuto [4]bool
	for _, d := range decls {
		switch d.name {
		case "size":
			if s, ok := parsePageSize(d.value, def); ok {
				size = s
			}
		}
	}
	for _, d := range decls {
		switch d.name {
		case "margin":
			if asciiLower(trimSpace(d.value)) == "inherit" {
				for k := 0; k < 4; k++ {
					if v, ok := pg.rootMargin(Edge(k), size); ok {
						margin[k], marginSet[k] = v, true
					}
				}
			} else if e, ok := expandEdges(d.value); ok {
				for k := 0; k < 4; k++ {
					if v, ok := pageSignedValue(e[k], size, Edge(k)); ok {
						margin[k], marginSet[k], marginAuto[k] = v, true, false
					} else if trimSpace(e[k]) == "auto" {
						margin[k], marginSet[k], marginAuto[k] = 0, true, true
					}
				}
			}
		case "margin-top", "margin-right", "margin-bottom", "margin-left":
			k := [...]string{"margin-top", "margin-right", "margin-bottom", "margin-left"}
			for j := range k {
				if k[j] == d.name {
					if asciiLower(trimSpace(d.value)) == "inherit" {
						if v, ok := pg.rootMargin(Edge(j), size); ok {
							margin[j], marginSet[j] = v, true
						}
					} else if v, ok := pageSignedValue(trimSpace(d.value), size, Edge(j)); ok {
						margin[j], marginSet[j], marginAuto[j] = v, true, false
					} else if trimSpace(d.value) == "auto" {
						margin[j], marginSet[j], marginAuto[j] = 0, true, true
					}
				}
			}
		case "background", "background-color":
			if c, ok := pageBackgroundColor(d.value); ok {
				pb.Background = c
			}
		case "page-orientation":
			// CSS Paged Media 4 section 4.2: the sheet is turned a quarter
			// clockwise or counter-clockwise; anything else leaves it upright.
			switch asciiLower(trimSpace(d.value)) {
			case "rotate-right":
				pb.Rotation = 90
			case "rotate-left":
				pb.Rotation = 270
			case "upright":
				pb.Rotation = 0
			}
		}
	}
	pb.Size = size
	pg.pageBoxEdges(pb, decls, size)
	// A width or height on the page context sizes the page area, and auto
	// margins share what is left (CSS Paged Media 3 section 3.3, with the
	// rules of CSS 2.2 sections 10.3.3 and 10.6.3). Without a size, auto
	// margins are zero.
	for axis := 0; axis < 2; axis++ {
		first, second := 3, 1
		name := "width"
		if axis == 1 {
			first, second, name = 0, 2, "height"
		}
		avail := size[axis] - pb.Border[first] - pb.Border[second] - pb.Padding[first] - pb.Padding[second]
		v, ok := lastDecl(decls, name)
		var used float64
		if ok {
			if l, lok := ParseLength(pageFontRelative(v)); lok && (l.Kind == LengthPx || l.Kind == LengthPercent || l.Kind == LengthCalc) {
				used = math.Max(0, l.Resolve(size[axis]))
			} else {
				ok = false
			}
		}
		if !ok {
			continue
		}
		rest := avail - used
		switch {
		case marginAuto[first] && marginAuto[second]:
			margin[first], margin[second] = rest/2, rest/2
		case marginAuto[first]:
			margin[first] = rest - margin[second]
		case marginAuto[second]:
			margin[second] = rest - margin[first]
		default:
			// Over-constrained: the page box is resized to fit its content
			// box and margins (the containing block of the page is "resized").
			pb.Size[axis] = margin[first] + margin[second] + pb.Border[first] + pb.Border[second] + pb.Padding[first] + pb.Padding[second] + used
			size[axis] = pb.Size[axis]
		}
	}
	pb.Margin = margin
	var inset [4]float64
	for k := range inset {
		inset[k] = margin[k] + pb.Border[k] + pb.Padding[k]
	}
	w := math.Max(0, size[0]-inset[1]-inset[3])
	h := math.Max(0, size[1]-inset[0]-inset[2])
	pb.Area = Rect{inset[3], inset[0], w, h}
	return pb
}

// pageBoxEdges reads the padding and border of a page box from its rules
// (CSS Paged Media 3 section 3.3: the page box has margin, border and padding
// like any box). Percentages resolve against the page's width for the sides
// and its height for the top and bottom, as the margins do.
func (pg *paginator) pageBoxEdges(pb *PageBox, decls []pageDecl, size [2]float64) {
	sides := [4]string{"top", "right", "bottom", "left"}
	var style [4]bool
	var bstyle [4]BorderStyle
	var ow, ooff float64 = 3, 0
	ostyle, ocolor, haveOColor := BorderNone, Color{}, false
	color, haveColor := Color{0, 0, 0, 1}, false
	textColor := Color{0, 0, 0, 1}
	for _, d := range decls {
		v := trimSpace(d.value)
		switch d.name {
		case "color":
			if c, ok := authorColor(v); ok {
				textColor = c
			}
		case "padding":
			if e, ok := expandEdges(v); ok {
				for k := 0; k < 4; k++ {
					if n, ok := pageMarginValue(e[k], size, Edge(k)); ok {
						pb.Padding[k] = n
					}
				}
			}
		case "border-width":
			if e, ok := expandEdges(v); ok {
				for k := 0; k < 4; k++ {
					if n, ok := borderWidthValue(e[k]); ok {
						pb.Border[k] = n
					}
				}
			}
		case "border-style":
			if e, ok := expandEdges(v); ok {
				for k := 0; k < 4; k++ {
					bstyle[k] = borderStyleWord(e[k])
					style[k] = bstyle[k] != BorderNone && bstyle[k] != BorderHidden
				}
			}
		case "border-color":
			if c, ok := authorColor(v); ok {
				color, haveColor = c, true
			}
		case "border":
			var w float64 = 3
			st, hasStyle, bs := false, false, BorderNone
			for _, tok := range splitTokens(v) {
				if n, ok := borderWidthValue(tok); ok {
					w = n
				} else if c, ok := authorColor(tok); ok {
					color, haveColor = c, true
				} else {
					switch asciiLower(tok) {
					case "none", "hidden":
						hasStyle, st, bs = true, false, BorderNone
					case "solid", "dotted", "dashed", "double", "groove", "ridge", "inset", "outset":
						hasStyle, st, bs = true, true, borderStyleWord(tok)
					}
				}
			}
			for k := 0; k < 4; k++ {
				style[k], pb.Border[k], bstyle[k] = st && hasStyle, w, bs
			}
		case "outline":
			ostyle = BorderNone
			for _, tok := range splitTokens(v) {
				if n, ok := borderWidthValue(tok); ok {
					ow = n
				} else if c, ok := authorColor(tok); ok {
					ocolor, haveOColor = c, true
				} else if bs := borderStyleWord(tok); bs != BorderNone {
					ostyle = bs
				}
			}
		case "outline-width":
			if n, ok := borderWidthValue(v); ok {
				ow = n
			}
		case "outline-style":
			ostyle = borderStyleWord(v)
		case "outline-color":
			if c, ok := authorColor(v); ok {
				ocolor, haveOColor = c, true
			}
		case "outline-offset":
			if l, ok := boxLength(v, 16); ok && l.Kind == LengthPx {
				ooff = l.Px
			}
		default:
			for k, s := range sides {
				switch d.name {
				case "padding-" + s:
					if n, ok := pageMarginValue(v, size, Edge(k)); ok {
						pb.Padding[k] = n
					}
				case "border-" + s + "-width":
					if n, ok := borderWidthValue(v); ok {
						pb.Border[k] = n
					}
				}
			}
		}
	}
	// Without a style the border has no width (CSS Backgrounds 3 section
	// 4.2).
	any := false
	for k := range style {
		if !style[k] {
			pb.Border[k] = 0
		} else if pb.Border[k] > 0 {
			any = true
		}
	}
	if any {
		if haveColor {
			pb.BorderColor = color
		} else {
			pb.BorderColor = textColor
		}
		for k := range bstyle {
			if style[k] && bstyle[k] == BorderNone {
				bstyle[k] = BorderSolid
			}
		}
		pb.BorderStyle = bstyle
	}
	if ostyle != BorderNone && ostyle != BorderHidden && ow > 0 {
		pb.Outline, pb.OutlineStyle, pb.OutlineOffset = ow, ostyle, ooff
		pb.OutlineColor = textColor
		if haveOColor {
			pb.OutlineColor = ocolor
		}
	}
}

// borderWidthValue reads a border width: a length or one of the keywords.
func borderWidthValue(v string) (float64, bool) {
	switch asciiLower(trimSpace(v)) {
	case "thin":
		return 1, true
	case "medium":
		return 3, true
	case "thick":
		return 5, true
	}
	l, ok := ParseLength(pageFontRelative(v))
	if !ok || l.Kind != LengthPx {
		return 0, false
	}
	return math.Max(0, math.Floor(l.Px)), true
}

// rootMargin is the root element's margin on one side, which a page margin
// of inherit takes (CSS Paged Media 3 section 3.3: the page context inherits
// from the root element).
func (pg *paginator) rootMargin(side Edge, size [2]float64) (float64, bool) {
	if pg.p.rootBox == nil {
		return 0, false
	}
	l := pg.p.rootBox.Style.Margin[side]
	basis := size[0]
	if side == 0 || side == 2 {
		basis = size[1]
	}
	switch l.Kind {
	case LengthPx, LengthPercent, LengthCalc:
		return math.Max(0, l.Resolve(basis)), true
	}
	return 0, false
}

// pageMarginValue resolves one margin of a page box: percentages of the
// page's width for the sides and of its height for the top and bottom
// (observed in browsers; CSS Paged Media 3 section 7.3 leaves the basis to
// the box model).
func pageMarginValue(v string, size [2]float64, side Edge) (float64, bool) {
	n, ok := pageSignedValue(v, size, side)
	return math.Max(0, n), ok
}

// pageSignedValue is pageMarginValue without the floor at zero, for the
// margins, which may be negative (CSS Box 3 section 4.1).
func pageSignedValue(v string, size [2]float64, side Edge) (float64, bool) {
	if trimSpace(v) == "auto" {
		return 0, false
	}
	l, ok := ParseLength(pageFontRelative(v))
	if !ok {
		return 0, false
	}
	basis := size[0]
	if side == 0 || side == 2 {
		basis = size[1]
	}
	switch l.Kind {
	case LengthPx, LengthPercent, LengthCalc:
		return l.Resolve(basis), true
	}
	return 0, false
}

// pageFontRelative turns a plain em or rem length into px at the initial font
// size, which is what the page context resolves them against (observed in
// browsers). Other text comes back unchanged.
func pageFontRelative(v string) string {
	v = trimSpace(v)
	unit := ""
	switch {
	case strings.HasSuffix(v, "rem"):
		unit = "rem"
	case strings.HasSuffix(v, "em"):
		unit = "em"
	default:
		return v
	}
	n, err := strconv.ParseFloat(v[:len(v)-len(unit)], 64)
	if err != nil {
		return v
	}
	return strconv.FormatFloat(n*16, 'f', -1, 64) + "px"
}

// pageBackgroundColor reads the colour of a background or background-color
// value of a page rule; images and the like are left to the painter.
func pageBackgroundColor(v string) (Color, bool) {
	for _, f := range splitTokens(v) {
		if c, ok := authorColor(f); ok && c.A > 0 {
			return c, true
		}
	}
	return Color{}, false
}

// usedPageName returns the page name a box lays out under: its own page
// value or the nearest ancestor's (CSS Paged Media 3 section 7.2).
func (pg *paginator) usedPageName(b *Box) string {
	if !pg.hasNames {
		return ""
	}
	if o := pg.positionedAncestor(b); o != nil {
		// A positioned box and what it holds are not in the page flow:
		// they take the name of the box they sit in, whatever page values
		// they carry (observed in browsers).
		if o.Parent == nil {
			return ""
		}
		return pg.usedPageName(o.Parent)
	}
	var chain []*Box
	name := ""
	for x := b; x != nil; x = x.Parent {
		if v, ok := pg.names[x]; ok {
			name = v
			break
		}
		chain = append(chain, x)
		if x.Node != NoNode && !pg.orthogonal(x) {
			if flexItemOrZero := pageNameIgnored(x); flexItemOrZero == 2 {
				// A box of zero height takes the name of the block before it, so
				// it neither starts nor ends a run of pages.
				if prev := previousSibling(x); prev != nil {
					name = pg.usedPageName(prev)
					break
				}
			} else if flexItemOrZero == 0 {
				if v := pg.declaredPageName(x.Node); v != "" {
					name = v
					break
				}
			}
		}
	}
	for _, x := range chain {
		pg.names[x] = name
	}
	return name
}

// positionedAncestor returns the outermost absolutely or fixed positioned box
// with a top offset of its own (so its place does not follow the flow) that is
// b or holds it, remembering the answer for every box on the way up.
func (pg *paginator) positionedAncestor(b *Box) *Box {
	if pg.oofOf == nil {
		pg.oofOf = map[*Box]*Box{}
	}
	var chain []*Box
	var found *Box
	for x := b; x != nil; x = x.Parent {
		if v, ok := pg.oofOf[x]; ok {
			found = v
			break
		}
		chain = append(chain, x)
	}
	// The chain runs from b upwards: the last positioned box in it is the
	// outermost.
	for i := len(chain) - 1; i >= 0; i-- {
		x := chain[i]
		if found == nil && x.Node != NoNode && x.Style != nil && (x.Style.Position == PositionAbsolute || x.Style.Position == PositionFixed) && !x.Style.Inset[EdgeTop].IsAuto() {
			found = x
		}
		pg.oofOf[x] = found
	}
	return found
}

// pageNameIgnored says whether a box's own page property is left out of the
// page flow (CSS Paged Media 3 section 7.1; observed in browsers): it returns
// 1 for a flex or grid item, which is not an in-flow block, 2 for a box of
// zero height, which has no place on a page of its own, and 0 otherwise.
func pageNameIgnored(b *Box) int {
	if b.Parent != nil && b.Parent.Style != nil && (b.Parent.Style.IsFlexContainer() || b.Parent.Style.IsGridContainer()) {
		return 1
	}
	if h := b.Style.Height; h.Kind == LengthPx && h.Px == 0 {
		return 2
	}
	return 0
}

// previousSibling returns the box before b in its parent's list, or nil when
// there is none or the list is too long to search.
func previousSibling(b *Box) *Box {
	if b.Parent == nil || len(b.Parent.Children) > 4096 {
		return nil
	}
	for i, c := range b.Parent.Children {
		if c == b {
			if i > 0 {
				return b.Parent.Children[i-1]
			}
			return nil
		}
	}
	return nil
}

func (pg *paginator) declaredPageName(id NodeID) string {
	p := pg.p
	if p.styles == nil || p.tree.Kind(id) != NodeElement {
		return ""
	}
	dn := p.DOMNode(id)
	if !dn.Valid() {
		return ""
	}
	cs := p.styles.ComputedStyle(dn)
	if cs == nil {
		return ""
	}
	v := trimSpace(cs.Get("page"))
	if v == "auto" || v == "" {
		return ""
	}
	return v
}

// maxFlexPushes bounds how many times pagination moves flex items to the next
// page, so a hostile document cannot make it copy the strip without end.
const maxFlexPushes = 512

func (pg *paginator) run() {
	p := pg.p
	rootStyle := p.rootBox.Style
	pg.mode = rootStyle.WritingMode
	pg.rtl = rootStyle.Direction == DirectionRTL
	if pg.mode.Vertical() {
		// Pages follow each other in the direction blocks stack (CSS Paged Media
		// 3 section 3.1, page progression).
		pg.rtl = pg.mode.blocksLeftward()
	}
	pg.names = map[*Box]string{}
	// Measured margin boxes survive the repeated runs of one pagination: the
	// same text at the same width measures the same.
	if p.paged.mbCache == nil {
		p.paged.mbCache = map[string]mbDoc{}
	}
	pg.mbCache = p.paged.mbCache
	pg.hasNames = p.styles != nil
	pg.nameFn = pg.usedPageName
	p.paged.pageName = pg.usedPageName
	pg.markNamedDirty()

	first := pg.context(0, "", false)
	oldW, oldH := p.Viewport()
	// Media features see the default page area, not an @page size (CSS Paged
	// Media 3 section 6): the paged options' size less their margins.
	p.mediaVP = &[2]float64{
		math.Max(pg.opts.Width-pg.opts.Margin[1]-pg.opts.Margin[3], 1),
		math.Max(pg.opts.Height-pg.opts.Margin[0]-pg.opts.Margin[2], 1),
	}
	if m := p.mediaVP; m[0] != oldW || m[1] != oldH {
		// The styles so far were made for the plain viewport.
		// layoutStrip brings the cascade up to date before laying out.
		p.vpStale = true
	}
	defer func() {
		p.paged.hints, p.paged.hintGen, p.paged.columns = nil, 0, nil
		uv, mv := p.unitVP, p.mediaVP
		// The media size stays, so that the pages keep the styles they were
		// laid out with when they are painted; SetViewport ends it.
		p.freshEngine = p.freshEngine || mv != nil
		p.unitVP = nil
		if cw, ch := p.Viewport(); cw != oldW || ch != oldH {
			p.SetViewport(oldW, oldH)
			p.restyleForViewport()
		} else if uv != nil && (uv[0] != oldW || uv[1] != oldH) || mv != nil && (mv[0] != oldW || mv[1] != oldH) {
			// The styles were made for the first page's size.
			p.vpStale = true
			p.restyleForViewport()
		}
		p.tree.dirty = true
		p.rootBox.markDirty()
	}()

	strip := pg.layoutStrip(first.Area.W, first.Area.H)
	if strip == nil {
		pg.doc.Pages = []*PageBox{first}
		return
	}
	stripW := pg.inlineSize(first.Area)
	fr := pg.collect(strip)
	name0 := edgeName(strip, true, pg.nameFn)

	type pageCut struct {
		pb    *PageBox
		strip *Fragment
		cut   Cut
		blank bool
	}
	var pages []pageCut
	skipped := false
	start := 0.0
	cursor := -1
	pb := pg.context(0, name0, false)
	p.unitVP = &[2]float64{math.Max(pb.Area.W, 1), math.Max(pb.Area.H, 1)}
	if math.Abs(pg.inlineSize(pb.Area)-stripW) > 0.01 || math.Abs(pg.blockSize(pb.Area)-pg.blockSize(first.Area)) > 0.01 {
		strip = pg.layoutStrip(pb.Area.W, pb.Area.H)
		stripW = pg.inlineSize(pb.Area)
		fr = pg.collect(strip)
	}
	for iter := 0; iter < maxMulticolPasses-1 && pg.hintColumns(strip, fr, pb); iter++ {
		// Columns that follow the pages need the room each page leaves them.
		strip = pg.layoutStrip(pb.Area.W, pb.Area.H)
		fr = pg.collect(strip)
	}
	for {
		h := pg.blockSize(pb.Area)
		if len(pages) == 0 {
			h -= strip.Y
		}
		cut, next, done, cur2 := fr.nextCursor(start, h, len(pages) >= pg.opts.MaxPages-1, cursor)
		for len(pg.pushed) < maxFlexPushes && !done && len(pages) < pg.opts.MaxPages-1 && (!cut.Forced || cut.End >= start+math.Max(h, 1)-fragEps) {
			// Items of a flex line that the page end would cut start the next
			// page instead (CSS Flexbox 1 section 12).
			limit := start + math.Max(h, 1)
			l, strad := fr.flexStraddle(start, limit)
			if l == nil || slices.ContainsFunc(pg.pushed, func(y float64) bool { return math.Abs(y-limit) < fragEps }) {
				break
			}
			ns := pushFlexItems(strip, l, strad, limit, p.limits.MaxBoxDepth)
			if ns == nil {
				break
			}
			for i := range pages {
				if pages[i].strip == strip {
					pages[i].strip = ns
				}
			}
			strip = ns
			pg.pushed = append(pg.pushed, limit)
			fr = pg.collect(strip)
			for _, y := range pg.pushed {
				fr.addForced(y)
			}
			cut, next, done, cur2 = fr.nextCursor(start, h, len(pages) >= pg.opts.MaxPages-1, -1)
		}
		if !cut.Forced && len(fr.floats) > 0 && len(pages) < pg.opts.MaxPages-1 {
			if c2, n2 := fr.pushMarginFloat(cut, next, start, start+math.Max(h, 1), done); c2.Pushed {
				cut, next, done, cur2 = c2, n2, false, -1
			}
		}
		if len(pages) == 0 && h < 1 && strip.Y > 0 {
			// A margin above the root taller than the first page is cut off
			// at the page's end: the page is empty and the content starts
			// the next one (CSS Fragmentation 3 section 5.2; observed in
			// browsers).
			cut, next, done, cur2 = Cut{}, 0, false, -1
			skipped = true
		}
		cursor = cur2
		pages = append(pages, pageCut{pb, strip, cut, skipped && len(pages) == 0})
		if done || len(pages) >= pg.opts.MaxPages {
			pg.doc.Truncated = fr.cutShort
			break
		}
		if pg.ctx != nil {
			if pg.err = pg.ctx.Err(); pg.err != nil {
				return
			}
		}
		idx := len(pages)
		name := pg.nameAt(fr, next, pb.Name)
		if cut.Side != BreakAuto && cut.Forced {
			if !pg.sideOK(idx+1, cut.Side) {
				blank := pg.context(idx, name, true)
				pages = append(pages, pageCut{blank, strip, Cut{Start: next, End: next}, true})
				idx++
				if len(pages) >= pg.opts.MaxPages {
					pg.doc.Truncated = true
					break
				}
			}
		}
		pb = pg.context(idx, name, false)
		if math.Abs(pg.inlineSize(pb.Area)-stripW) > 0.01 {
			// The next page is a different width, so the rest of the
			// content is laid out again at that width and resumes where the
			// break fell (CSS Paged Media 3 section 7.1: each page's size
			// comes from its own @page rules).
			anchors := pg.anchorsAt(strip, next)
			strip = pg.layoutStrip(pb.Area.W, pb.Area.H)
			stripW = pg.inlineSize(pb.Area)
			fr = pg.collect(strip)
			pg.pushed = nil
			next = pg.resolveAnchors(strip, anchors, next)
			cursor = -1
		}
		start = next
	}
	cutEnds := make([]float64, len(pages))
	for i := range pages {
		cutEnds[i] = pages[i].cut.End
	}
	// Positioned boxes of each strip, cut into the pages that strip's pages
	// make up.
	absPieces := make([][]*Fragment, len(pages))
	ranges := map[*Fragment][]pageRange{}
	for _, pc := range pages {
		ranges[pc.strip] = append(ranges[pc.strip], pageRange{pc.cut.Start, pc.cut.Start + pg.blockSize(pc.pb.Area)})
	}
	last := len(pages)
	for a := 0; a < len(pages); {
		b := a
		for b < len(pages) && pages[b].strip == pages[a].strip {
			b++
		}
		if sa := pg.absOf[pages[a].strip]; sa != nil {
			ap := &absPlacement{breaks: fr.Points()}
			base := 0.0
			for _, pc := range pages[:a] {
				base += pg.blockSize(pc.pb.Area)
			}
			for k := a; k < b; k++ {
				pc := pages[k]
				ap.lo = append(ap.lo, pc.cut.Start)
				ap.size = append(ap.size, pg.blockSize(pc.pb.Area))
				ap.base = append(ap.base, base)
				base += pg.blockSize(pc.pb.Area)
				ry := pc.strip.Y
				if pc.cut.Start > fragEps || skipped && k > 0 {
					ry = 0
				}
				ap.rootY = append(ap.rootY, ry)
			}
			ap.limit = b - a
			if b == len(pages) {
				ap.limit = pg.opts.MaxPages - a
			}
			for k, ps := range pg.absPieces(sa.list, ap, pages[a].strip.X) {
				for a+k >= len(absPieces) {
					// A positioned box that reaches below the last page makes
					// pages of its own (CSS Fragmentation 3 section 3).
					idx := len(pages)
					pbx := pg.context(idx, pages[idx-1].pb.Name, false)
					pages = append(pages, pageCut{pbx, pages[a].strip, Cut{Start: fr.length, End: fr.length}, false})
					cutEnds = append(cutEnds, fr.length)
					absPieces = append(absPieces, nil)
				}
				absPieces[a+k] = ps
			}
		}
		if b == last {
			b = len(pages)
		}
		a = b
	}
	docOff := 0.0
	// The root box ends where the last page's content does: a block pushed
	// to the next page leaves the space it did not fit in as part of the
	// box it was pushed out of, so the canvas background runs through it.
	docEnd := 0.0
	{
		off := 0.0
		for i := range pages {
			if !pages[i].blank {
				docEnd = off + pages[i].cut.End - pages[i].cut.Start
			}
			off += pg.blockSize(pages[i].pb.Area)
		}
	}
	for i := range pages {
		pc := pages[i]
		sh := new(Fragment)
		*sh = *pc.strip
		sh.parent = nil
		sh.Children = nil
		if !pc.blank {
			var grow float64
			sh.Children, grow = sliceChildrenGrow(pc.strip, 0, pc.cut.Start, pc.cut.End, pc.cut.Start+pg.blockSize(pc.pb.Area), p.limits.MaxBoxDepth, 0, FragmentPages, cutEnds[:i], sliceEnv{in: pc.cut.Carry, out: pc.cut.CarryOut, hoisted: pg.absOf[pc.strip].set(), pages: ranges[pc.strip]})
			sh.H = math.Max(0, math.Min(pc.cut.End, pc.strip.H)-pc.cut.Start) + grow
			sh.Continued = pc.cut.End < pc.strip.H-fragEps
			sh.Resumed = pc.cut.Start > fragEps
			for _, k := range sh.Children {
				k.parent = sh
			}
		}
		if sh.Resumed || skipped && i > 0 {
			sh.Y = 0
		}
		for _, k := range absPieces[i] {
			k.parent = sh
			sh.Children = append(sh.Children, k)
		}
		if !pc.blank {
			pg.addFixed(sh, pc.strip)
		}
		if pg.mode.Vertical() {
			sh = pg.physicalPage(sh, pc.pb)
		}
		if !pc.blank {
			// The root box in the page's physical coordinates: in a vertical
			// mode the logical frame is turned onto the page area first.
			// Pages follow each other left to right on the canvas even when
			// the block direction runs right to left, so the background
			// runs on from the first page rightwards.
			cm := pg.mode
			if cm.flow() == flowVRL {
				cm = WritingModeVerticalLr
			}
			x, y, w, h := toPhysical(cm, pc.strip.X, pc.strip.Y-docOff, pc.strip.W, math.Max(pc.strip.H, docEnd-pc.strip.Y), pc.pb.Area.H, pc.pb.Area.W)
			pc.pb.canvasBox = Rect{pc.pb.Area.X + x, pc.pb.Area.Y + y, w, h}
			pc.pb.hasCanvasBox = true
		}
		// Pages follow each other in the document by whole page areas, so a
		// forced break leaves the rest of its page empty.
		docOff += pg.blockSize(pc.pb.Area)
		pc.pb.Content = sh
		pg.doc.Pages = append(pg.doc.Pages, pc.pb)
	}
	pg.decorate()
}

// anchor names a position inside a strip by the box that holds it and the
// distance from that box's top, so it can be found again after the strip is
// laid out at another width.
type anchor struct {
	box *Box
	off float64
}

// anchorsAt lists, from the innermost box outwards, the boxes whose
// fragments span strip offset y.
func (pg *paginator) anchorsAt(strip *Fragment, y float64) []anchor {
	var out []anchor
	f, top := strip, 0.0
	for depth := 0; depth < 256; depth++ {
		var next *Fragment
		for _, c := range f.Children {
			if isInFlowBlock(c) && top+c.Y <= y+fragEps && y < top+c.Y+c.H-fragEps {
				next = c
				break
			}
		}
		if next == nil {
			// A break in the margin between two blocks resumes at the block
			// after it, as far above it as the break lay.
			for _, c := range f.Children {
				if isInFlowBlock(c) && top+c.Y > y {
					out = append(out, anchor{c.Box, y - (top + c.Y)})
					break
				}
			}
			break
		}
		top += next.Y
		out = append(out, anchor{next.Box, y - top})
		f = next
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// resolveAnchors finds the strip offset of the innermost anchor that still
// has a fragment; def is used when none has.
func (pg *paginator) resolveAnchors(strip *Fragment, anchors []anchor, def float64) float64 {
	for _, a := range anchors {
		type item struct {
			f   *Fragment
			top float64
		}
		stack := []item{{strip, 0}}
		for len(stack) > 0 {
			it := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if it.f.Box == a.box && it.f.Kind == FragBox && it.f != strip {
				return it.top + math.Min(a.off, it.f.H)
			}
			for i := len(it.f.Children) - 1; i >= 0; i-- {
				c := it.f.Children[i]
				if c.Kind == FragBox {
					stack = append(stack, item{c, it.top + c.Y})
				}
			}
		}
	}
	return def
}

// sideOK reports whether page number n lies on the side a forced break asked
// for.
func (pg *paginator) sideOK(n int, want BreakValue) bool {
	switch want {
	case BreakRecto:
		return n%2 == 1
	case BreakVerso:
		return n%2 == 0
	case BreakRight:
		return pg.rightPage(n)
	case BreakLeft:
		return !pg.rightPage(n)
	}
	return true
}

// nameAt returns the used page name of the content that starts at strip
// offset y: the name recorded at the break point that resumes there, or the
// previous page's name.
func (pg *paginator) nameAt(fr *Fragmenter, y float64, prev string) string {
	pts := fr.Points()
	for k := range pts {
		if math.Abs(pts[k].Start-y) < fragEps && pts[k].next != nil || math.Abs(pts[k].Start-y) < fragEps && pts[k].name != "" {
			return pts[k].name
		}
	}
	return prev
}

// layoutStrip lays the document out as one tall strip at a page area's size
// and returns its root fragment.
func (pg *paginator) layoutStrip(w, h float64) *Fragment {
	p := pg.p
	// Viewport units and media queries see the page area of the page being
	// laid out (CSS Paged Media 3 section 3.1; observed in browsers).
	if ow, oh := p.Viewport(); ow != math.Max(w, 1) || oh != math.Max(h, 1) {
		p.SetViewport(math.Max(w, 1), math.Max(h, 1))
		p.restyleForViewport()
	} else if p.mediaVP != nil {
		p.restyleForViewport()
	}
	p.Layout()
	if ps := p.paged; ps != nil {
		for i := 0; i < 3 && p.fitLeaders(ps); i++ {
			p.tree.dirty = true
			p.rootBox.markDirty()
			p.Layout()
		}
	}
	if pg.mode.Vertical() {
		return p.logicalStrip()
	}
	return p.root
}

// Fragments returns where an element's boxes fall on the pages: one entry
// per page it paints on, in page order.
func (d *PagedDocument) Fragments(id NodeID) []PageFragment {
	if d.frags == nil {
		d.index()
	}
	return d.frags[id]
}

func (d *PagedDocument) index() {
	d.frags = map[NodeID][]PageFragment{}
	type item struct {
		f      *Fragment
		ox, oy float64
	}
	for _, pb := range d.Pages {
		if pb.Content == nil {
			continue
		}
		stack := []item{{pb.Content, pb.Area.X, pb.Area.Y}}
		union := map[NodeID]Rect{}
		var order []NodeID
		for len(stack) > 0 {
			it := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			f := it.f
			x, y := it.ox+f.X, it.oy+f.Y
			if f.Node != NoNode && !f.ghost && (f.Kind == FragBox || f.Kind == FragInline) && f.W > 0 && f.H > 0 {
				// The box of a table is the grid between its captions.
				r := Rect{x, y + f.capT, f.W, math.Max(0, f.H-f.capT-f.capB)}
				if u, ok := union[f.Node]; ok {
					r = unionRect(u, r)
				} else {
					order = append(order, f.Node)
				}
				union[f.Node] = r
			}
			for i := len(f.Children) - 1; i >= 0; i-- {
				stack = append(stack, item{f.Children[i], x, y})
			}
		}
		for _, id := range order {
			d.frags[id] = append(d.frags[id], PageFragment{Page: pb.Index, Box: union[id]})
		}
	}
}

// decorate numbers the pages, evaluates string-set assignments and builds
// the margin boxes. It needs every page placed, because counter(pages) and
// the strings of a page depend on the whole document.
func (pg *paginator) decorate() {
	p := pg.p
	pages := pg.doc.Pages
	// The page counter: element counter-reset and counter-set of page take
	// effect on the page where the element starts, then each page adds the
	// increment its @page rules ask for (default 1).
	type event struct {
		page, val int
	}
	var events []event
	t := p.tree
	for id := range t.nodes {
		n := &t.nodes[id]
		if n.kind != NodeElement || n.style == nil || n.pseudo != PseudoNone {
			continue
		}
		if n.style.CounterReset == "" && n.style.CounterSet == "" {
			continue
		}
		for _, list := range [2]string{n.style.CounterReset, n.style.CounterSet} {
			for _, op := range parseCounterOps(list) {
				if op.name != "page" {
					continue
				}
				pgi := 0
				if fr := pg.doc.Fragments(NodeID(id)); len(fr) > 0 {
					pgi = fr[0].Page
				}
				events = append(events, event{pgi, op.val})
			}
		}
	}
	// Other counters live on the root element's scope: its counter-reset and
	// counter-set start them, and each page's counter-increment adds to them.
	named := map[string]int{}
	if p.rootBox != nil && int(p.rootBox.Node) < len(t.nodes) {
		if st := t.nodes[p.rootBox.Node].style; st != nil {
			for _, list := range [2]string{st.CounterReset, st.CounterSet} {
				for _, op := range parseCounterOps(list) {
					if op.name != "page" {
						named[op.name] = op.val
					}
				}
			}
		}
	}
	perPage := make([]map[string]int, len(pages))
	cur := 0
	for i, pb := range pages {
		for _, e := range events {
			if e.page == i {
				cur = e.val
			}
		}
		inc := 1
		if v, ok := lastDecl(pb.style.decls, "counter-increment"); ok {
			inc = 0
			for _, op := range parseCounterOps(v) {
				if op.name == "page" {
					inc = 1
					if op.hasVal {
						inc = op.val
					}
				}
			}
		}
		cur += inc
		pb.Number = cur
		// A counter reset in the page context lives only for that page and
		// hides the document's; one only incremented carries on from page to
		// page (CSS Paged Media 3 section 6.1).
		local := make(map[string]int, len(named))
		for k, v := range named {
			local[k] = v
		}
		reset := map[string]bool{}
		for _, prop := range [2]string{"counter-reset", "counter-set"} {
			if v, ok := lastDecl(pb.style.decls, prop); ok {
				for _, op := range parseCounterOps(v) {
					if op.name != "page" {
						local[op.name] = op.val
						reset[op.name] = true
					}
				}
			}
		}
		if v, ok := lastDecl(pb.style.decls, "counter-increment"); ok {
			for _, op := range parseCounterOps(v) {
				if op.name != "page" {
					d := 1
					if op.hasVal {
						d = op.val
					}
					local[op.name] += d
					if !reset[op.name] {
						named[op.name] += d
					}
				}
			}
		}
		if len(local) > 0 {
			perPage[i] = local
		}
	}
	painted := pg.paintedPages()
	for i, pb := range pages {
		pb.Blank = pb.Blank || !painted[i]
	}
	strs := pg.collectStrings()
	carry := map[string]string{}
	for i, pb := range pages {
		ev := &pageEval{number: pb.Number, pages: len(pages), strs: map[string]string{}, counters: perPage[i], cs: p.cstyles}
		onPage := map[string][]strAssign{}
		for _, a := range strs {
			if a.page == i {
				onPage[a.name] = append(onPage[a.name], a)
			}
		}
		names := map[string]bool{}
		for k := range carry {
			names[k] = true
		}
		for k := range onPage {
			names[k] = true
		}
		for name := range names {
			list := onPage[name]
			c := carry[name]
			first, start, last, fe := c, c, c, c
			if len(list) > 0 {
				first = list[0].val
				last = list[len(list)-1].val
				start = c
				if list[0].top {
					start = first
				}
				fe = ""
			}
			ev.strs[name+"\x00first"] = first
			ev.strs[name+"\x00start"] = start
			ev.strs[name+"\x00last"] = last
			ev.strs[name+"\x00first-except"] = fe
			carry[name] = last
		}
		pg.buildMarginBoxes(pb, ev)
	}
}

// strAssign is one string-set assignment placed on a page.
type strAssign struct {
	page      int
	top       bool // the element starts at the top of the page
	name, val string
}

// collectStrings reads the string-set property of every element that paints
// on a page, in document order.
func (pg *paginator) collectStrings() []strAssign {
	p := pg.p
	if p.styles == nil {
		return nil
	}
	found := false
	for _, sh := range p.doc.Stylesheets() {
		if strings.Contains(sh.Text(), "string-set") {
			found = true
			break
		}
	}
	t := p.tree
	if !found {
		for id := range t.nodes {
			if v, ok := t.Attr(NodeID(id), "style"); ok && strings.Contains(v, "string-set") {
				found = true
				break
			}
		}
	}
	if !found {
		return nil
	}
	var out []strAssign
	for id := range t.nodes {
		if t.nodes[id].kind != NodeElement || t.nodes[id].pseudo != PseudoNone {
			continue
		}
		dn := p.DOMNode(NodeID(id))
		if !dn.Valid() {
			continue
		}
		cs := p.styles.ComputedStyle(dn)
		if cs == nil {
			continue
		}
		entries := parseStringSet(cs.Get("string-set"))
		if len(entries) == 0 {
			continue
		}
		fr := pg.doc.Fragments(NodeID(id))
		if len(fr) == 0 {
			continue
		}
		pb := pg.doc.Pages[fr[0].Page]
		top := fr[0].Box.Y <= pb.Area.Y+0.5
		for _, e := range entries {
			out = append(out, strAssign{fr[0].Page, top, e.name, elementStringText(e.items, dn)})
		}
	}
	return out
}

// collect finds the break points of a strip. Absolutely positioned boxes
// stretch the document past the in-flow content, and the pages follow them
// (CSS Fragmentation 3 section 3: a box is fragmented along with its
// containing block).
func (pg *paginator) collect(strip *Fragment) *Fragmenter {
	var hoisted map[*Fragment]bool
	{
		list := findAbs(strip, pg.p.limits.MaxBoxDepth)
		if len(list) > 0 {
			hoisted = make(map[*Fragment]bool, len(list))
			for _, ab := range list {
				hoisted[ab.f] = true
			}
			if pg.absOf == nil {
				pg.absOf = map[*Fragment]*stripAbs{}
			}
			pg.absOf[strip] = &stripAbs{list, hoisted}
		}
	}
	fr := collectBreaks(strip, FragmentPages, pg.p.limits.MaxBoxDepth, pg.nameFn, pg.mode, hoisted)
	ext, content := fragmentExtents(strip, pg.p.limits.MaxBoxDepth, hoisted)
	fr.contentEnd, fr.sliceOverflow = math.Max(content, ext), true
	fr.collectFloats(strip, pg.p.limits.MaxBoxDepth)
	bsize, bmin := pg.blockProps(strip.Box)
	if b := strip.Box; b != nil && b.Style.Display == DisplayBlock && bsize.IsAuto() && (bmin.IsAuto() || bmin.Px == 0) &&
		strip.padT+strip.contH >= strip.H-fragEps && fr.contentEnd > 0 && fr.contentEnd < fr.length-fragEps {
		// A root of automatic height that is only block flow ends where its
		// last box ends; what hangs below that is the box's margin, which never
		// makes a page of its own (observed in browsers).
		fr.length = fr.contentEnd
	}
	return fr
}

// fragmentExtents measures a strip: abs is the lowest bottom edge of any
// absolutely positioned box that no ancestor clips, and content the lowest
// bottom edge of any box or line, both relative to the strip's top. Unbreakable
// boxes in hoisted are left out.
func fragmentExtents(strip *Fragment, maxDepth int, hoisted map[*Fragment]bool) (abs, content float64) {
	type item struct {
		f     *Fragment
		y     float64
		depth int
		clip  bool
	}
	stack := []item{{strip, 0, 0, false}}
	for len(stack) > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, c := range it.f.Children {
			if hoisted[c] && c.Box != nil && isMonolithicIn(c, FragmentPages) {
				// A positioned box that does not break and that the pages place
				// themselves makes pages of its own where it reaches; it does not
				// stretch the flow.
				continue
			}
			y := it.y + c.Y
			if c.H > 0 && y+c.H > content && c.Kind != FragText && !it.clip {
				content = y + c.H
			}
			if c.Kind != FragBox || c.Box == nil {
				if c.Kind == FragLine && it.depth < maxDepth {
					stack = append(stack, item{c, y, it.depth + 1, it.clip})
				}
				continue
			}
			st := c.Box.Style
			if st.Position == PositionAbsolute && !it.clip {
				// The overflow of a box that does not break carries on in the
				// pages below it (CSS Fragmentation 3 section 4.1).
				if r := subtreeReach(c, maxDepth); isMonolithicIn(c, FragmentPages) && y+r > abs {
					abs = y + r
				} else if y+c.H > abs {
					abs = y + c.H
				}
			}
			if it.depth < maxDepth && st.Position != PositionFixed {
				clip := it.clip || st.OverflowX != OverflowVisible || st.OverflowY != OverflowVisible
				stack = append(stack, item{c, y, it.depth + 1, clip})
			}
		}
	}
	return abs, content
}

// addFixed puts a copy of every fixed-position box of the strip on a page:
// fixed boxes repeat on each page at the same place in the page area
// (CSS Paged Media 3 section 3.4).
func (pg *paginator) addFixed(sh, strip *Fragment) {
	// The strip is the same for every page of a flow, so its fixed boxes are
	// found once: searching it again for each page would make a long
	// document quadratic in its pages.
	// Fixed boxes are laid out once, for the first page's size, and drawn
	// again on every page as they are, whatever size the page has (observed
	// in browsers).
	if pg.fixedStrip == nil {
		pg.fixedStrip, pg.fixed = strip, pg.fixed[:0]
		type item struct {
			f      *Fragment
			ox, oy float64
		}
		stack := []item{{strip, 0, 0}}
		for len(stack) > 0 {
			it := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for i := len(it.f.Children) - 1; i >= 0; i-- {
				c := it.f.Children[i]
				if c.Kind != FragBox {
					continue
				}
				x, y := it.ox+it.f.X, it.oy+it.f.Y
				if c.Box != nil && c.Box.Style.Position == PositionFixed {
					pg.fixed = append(pg.fixed, fixedBox{c, x, y})
					continue
				}
				stack = append(stack, item{c, x, y})
			}
		}
	}
	for _, fb := range pg.fixed {
		cc := copyFragment(fb.f)
		cc.X, cc.Y = fb.x+fb.f.X-sh.X, fb.y+fb.f.Y-sh.Y
		cc.parent = sh
		sh.Children = append(sh.Children, cc)
	}
}

// fixedBox is a fixed-position box of a strip and the strip-space offset of
// its parent.
type fixedBox struct {
	f    *Fragment
	x, y float64
}

// paintedPages reports, per page, whether any box below the root paints on
// it.
func (pg *paginator) paintedPages() []bool {
	root := pg.p.rootBox.Node
	out := make([]bool, len(pg.doc.Pages))
	// Each page is searched until the first box that paints; a page that has
	// one is not walked further, and no per-element index is built.
	var stack []*Fragment
	for _, pb := range pg.doc.Pages {
		if pb.Content == nil {
			continue
		}
		stack = append(stack[:0], pb.Content)
		for len(stack) > 0 && !out[pb.Index] {
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if f.Node != NoNode && f.Node != root && !f.ghost && (f.Kind == FragBox || f.Kind == FragInline) && f.W > 0 && f.H > 0 {
				out[pb.Index] = true
				break
			}
			stack = append(stack, f.Children...)
		}
	}
	return out
}

// borderStyleWord reads a border-style keyword; anything else is none.
func borderStyleWord(v string) BorderStyle {
	switch asciiLower(trimSpace(v)) {
	case "hidden":
		return BorderHidden
	case "solid":
		return BorderSolid
	case "dotted":
		return BorderDotted
	case "dashed":
		return BorderDashed
	case "double":
		return BorderDouble
	case "groove":
		return BorderGroove
	case "ridge":
		return BorderRidge
	case "inset":
		return BorderInset
	case "outset":
		return BorderOutset
	}
	return BorderNone
}

// markMulticolDirty makes the multi-column containers of a layout made for
// the screen lay out again: columns in paged media follow the pages, so the
// screen's layout of them is not reused.
func (p *Page) markMulticolDirty() {
	stack := []*Box{p.rootBox}
	budget := 1 << 20
	marked := false
	for len(stack) > 0 && budget > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		budget--
		if b.Style != nil && b.Style.isMulticol() {
			b.markDirty()
			marked = true
			continue
		}
		if b.Style != nil && (isForcedBreak(b.Style.BreakBefore, FragmentPages) || isForcedBreak(b.Style.BreakAfter, FragmentPages)) {
			// A forced break ends the floats of the page before it, which the
			// screen layout did not do.
			b.markDirty()
			marked = true
		}
		stack = append(stack, b.Children...)
	}
	if marked {
		p.tree.dirty = true
	}
}

// stripAbs is the positioned boxes of a strip that its pages place.
type stripAbs struct {
	list    []absBox
	hoisted map[*Fragment]bool
}

// set returns the boxes as a set; a nil receiver has none.
func (s *stripAbs) set() map[*Fragment]bool {
	if s == nil {
		return nil
	}
	return s.hoisted
}

// markNamedDirty makes the boxes that declare a page name lay out again,
// because a change of name between two blocks forces a break that ends the
// floats before it (see layoutBlock). It looks only when the document
// mentions a page property at all.
func (pg *paginator) markNamedDirty() {
	p := pg.p
	if p.styles == nil || !p.docMentions("page") {
		return
	}
	stack := []*Box{p.rootBox}
	budget := 1 << 20
	for len(stack) > 0 && budget > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		budget--
		if b.Node != NoNode && pg.declaredPageName(b.Node) != "" {
			b.markDirty()
		}
		stack = append(stack, b.Children...)
	}
	p.tree.dirty = true
}

// docMentions reports whether a style sheet or style attribute contains the
// word followed by a colon.
func (p *Page) docMentions(prop string) bool {
	for _, sh := range p.doc.Stylesheets() {
		if strings.Contains(sh.Text(), prop+":") || strings.Contains(sh.Text(), prop+" :") {
			return true
		}
	}
	for id := range p.tree.nodes {
		if v, ok := p.tree.Attr(NodeID(id), "style"); ok && strings.Contains(v, prop) {
			return true
		}
	}
	return false
}

// hintColumns tells every multi-column container whose columns follow the
// pages the room the pages leave it, from where the pages would cut the
// strip, and marks the containers dirty when a hint changed (CSS Multi-column
// 1 section 9: columns that overflow a page continue on the next one). pb is
// the first page; later pages are taken to be as tall.
func (pg *paginator) hintColumns(strip *Fragment, fr *Fragmenter, pb *PageBox) bool {
	ps := pg.p.paged
	if len(ps.columns) == 0 {
		return false
	}
	h := pg.blockSize(pb.Area)
	size := func(i int) float64 {
		if i == 0 {
			return math.Max(h-strip.Y, 1)
		}
		return math.Max(h, 1)
	}
	cuts := fr.Slice(size, 1<<12)
	var stack []*Fragment
	stack = append(stack, strip)
	changed := false
	for budget := maxNestedScan; len(stack) > 0 && budget > 0; {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ch := range f.Children {
			budget--
			if ch.Kind != FragBox || ch.Box == nil {
				continue
			}
			if !ps.columns[ch.Box] {
				stack = append(stack, ch)
				continue
			}
			if mh, ok := roomFor(ch, strip, cuts, size, ps.hints[ch.Box]); ok && mh != ps.hints[ch.Box] {
				if ps.hints == nil {
					ps.hints = map[*Box]mcHint{}
				}
				ps.hints[ch.Box] = mh
				ch.Box.markDirty()
				changed = true
			}
		}
	}
	if changed {
		pg.p.tree.dirty = true
		pg.p.mcGen++
		ps.hintGen = pg.p.mcGen
	}
	return changed
}

// pageViewportDecls resolves viewport units in a page context's declarations
// against the default page box, the only size a page context can know before
// its own size is settled (CSS Paged Media 3 section 3.1). The slice it is
// given is left as it was.
func pageViewportDecls(decls []pageDecl, vp [2]float64) []pageDecl {
	var out []pageDecl
	for i, d := range decls {
		v := pageViewportUnits(d.value, vp)
		if v == d.value {
			continue
		}
		if out == nil {
			out = make([]pageDecl, len(decls))
			copy(out, decls)
		}
		out[i].value = v
	}
	if out == nil {
		return decls
	}
	return out
}

// pageViewportUnits replaces every number written with vw, vh, vi, vb, vmin
// or vmax in v by the same length in px.
func pageViewportUnits(v string, vp [2]float64) string {
	if !strings.ContainsAny(v, "vV") {
		return v
	}
	var sb strings.Builder
	i, changed := 0, false
	for i < len(v) {
		c := v[i]
		if !(c >= '0' && c <= '9' || c == '.' || (c == '-' || c == '+') && i+1 < len(v) && (v[i+1] >= '0' && v[i+1] <= '9' || v[i+1] == '.')) || i > 0 && isIdentByte(v[i-1]) {
			sb.WriteByte(c)
			i++
			continue
		}
		j := i + 1
		for j < len(v) && (v[j] >= '0' && v[j] <= '9' || v[j] == '.') {
			j++
		}
		k := j
		for k < len(v) && isIdentByte(v[k]) {
			k++
		}
		n, err := strconv.ParseFloat(v[i:j], 64)
		basis := 0.0
		switch asciiLower(v[j:k]) {
		case "vw", "vi":
			basis = vp[0]
		case "vh", "vb":
			basis = vp[1]
		case "vmin":
			basis = math.Min(vp[0], vp[1])
		case "vmax":
			basis = math.Max(vp[0], vp[1])
		default:
			err = strconv.ErrSyntax
		}
		if err != nil {
			sb.WriteString(v[i:k])
			i = k
			continue
		}
		sb.WriteString(strconv.FormatFloat(n*basis/100, 'f', -1, 64))
		sb.WriteString("px")
		changed = true
		i = k
	}
	if !changed {
		return v
	}
	return sb.String()
}

func isIdentByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_'
}

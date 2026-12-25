package onerender

import (
	"math"
	"strconv"
	"strings"
)

// WheelMode is the unit of a wheel's deltas (UI Events WheelEvent.deltaMode).
type WheelMode uint8

// The wheel modes.
const (
	// WheelPixel deltas are in CSS px.
	WheelPixel WheelMode = iota
	// WheelLine deltas count lines of InputOptions.LineScrollPixels.
	WheelLine
	// WheelPage deltas count pages of InputOptions.PageScrollFraction of the
	// scroller's visible size.
	WheelPage
)

// WheelInput is a wheel turn from the host.
type WheelInput struct {
	// X and Y are the pointer position in viewport px.
	X, Y float64
	// DX and DY are the deltas in Mode units; a positive DY scrolls down.
	DX, DY float64
	// Mode is the unit of the deltas.
	Mode WheelMode
	// Modifiers are the modifier keys held.
	Modifiers Modifiers
}

// Wheel delivers a wheel turn. It dispatches a wheel event at the element
// under the pointer and, unless a listener cancels it, scrolls the nearest
// ancestor scroll container that can still move in the direction of the
// delta, or the viewport (UI Events section 3.4; CSS Overflow 3 section 3).
// The user scrolls only axes whose overflow is scroll or auto.
//
// A turn over an iframe, object or embed that shows a document goes to that
// document: its listeners see the event (the embedder's never do) and its
// scrollers move first. What the document cannot scroll further chains to
// the embedder's scrollers from the frame element.
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) Wheel(in WheelInput) Change {
	m := p.markFrame()
	p.wheel(in)
	return p.changeSince(m)
}

// wheel handles a wheel turn and reports whether it was used up: a listener
// cancelled it or a scroller moved. A frame under the pointer gets the turn
// first; one it cannot use chains to the embedder's scrollers from the frame
// element, with no wheel event of the embedder's own (the event belongs to the
// document under the pointer).
func (p *Page) wheel(in WheelInput) bool {
	st := p.in()
	dx, dy := in.DX, in.DY
	if in.Modifiers&ModShift != 0 && dx == 0 {
		dx, dy = dy, 0 // shift turns a vertical wheel into a horizontal one
	}
	if handled, consumed, el := p.wheelFrames(in); handled {
		return consumed || p.wheelChain(el, dx, dy, in.Mode)
	}
	t := p.hitElement(in.X, in.Y)
	fire := func(cancelable bool) bool {
		target := orBody(p, p.hitElement(in.X, in.Y))
		return p.dispatchTrusted(target, "wheel", true, cancelable, func(e *Event) {
			e.ClientX, e.ClientY = math.Trunc(in.X), math.Trunc(in.Y)
			e.PageX, e.PageY = e.ClientX+p.scrollX, e.ClientY+p.scrollY
			e.Buttons, e.Modifiers = st.buttons, in.Modifiers
			e.DeltaX, e.DeltaY, e.DeltaMode = in.DX, in.DY, int(in.Mode)
			e.PointerType = "mouse"
		})
	}
	if p.hasBlockingListener("wheel", p.eventPath(orBody(p, t))) {
		// A listener that may cancel the wheel sees it before the page scrolls.
		if fire(true) {
			return p.wheelChain(t, dx, dy, in.Mode)
		}
		return true
	}
	// Otherwise the scroll does not wait for the page: the event follows it,
	// can no longer cancel anything, and is hit-tested at the scrolled page
	// (observed in browsers).
	scrolled := p.wheelChain(t, dx, dy, in.Mode)
	fire(false)
	return scrolled
}

// wheelChain scrolls from an element outwards: the nearest ancestor scroller
// that can still move that way, else the viewport.
func (p *Page) wheelChain(t NodeID, dx, dy float64, mode WheelMode) bool {
	for n := t; n != NoNode && p.tree.valid(n); n = p.tree.nodes[n].parent {
		if p.wheelScroll(n, dx, dy, mode) {
			return true
		}
	}
	return p.wheelScroll(p.tree.root, dx, dy, mode)
}

// wheelScroll scrolls one scroller by a wheel delta when it can move that
// way, and reports whether it did.
func (p *Page) wheelScroll(id NodeID, dx, dy float64, mode WheelMode) bool {
	f := p.boxFragment(id)
	if f == nil || f.scr == nil {
		return false
	}
	sd := f.scr
	ox, oy := p.scrollOf(id, sd)
	opt := p.in().opts
	conv := func(d, line, page float64) float64 {
		switch mode {
		case WheelLine:
			return d * opt.LineScrollPixels
		case WheelPage:
			return d * opt.PageScrollFraction * page
		}
		return d
	}
	mx, my := conv(dx, opt.LineScrollPixels, sd.cw), conv(dy, opt.LineScrollPixels, sd.ch)
	canX := sd.userX && mx != 0 && (mx > 0 && ox < sd.hiX || mx < 0 && ox > sd.loX)
	canY := sd.userY && my != 0 && (my > 0 && oy < sd.hiY || my < 0 && oy > sd.loY)
	if !canX && !canY {
		return false
	}
	nx, ny := ox, oy
	if canX {
		nx = ox + mx
	}
	if canY {
		ny = oy + my
	}
	p.scrollToRaw(id, nx, ny)
	p.snapAfterScroll(id, mx, my, false)
	return true
}

// ScrollIntoView scrolls every scroll container above an element so the
// element's border box shows: its top aligns with the top of the scrollport
// and, on the other axis, it moves as little as possible (CSSOM View
// scrollIntoView with block start and inline nearest). scroll-margin on the
// element and scroll-padding on the container apply (CSS Scroll Snap 1
// section 5).
func (p *Page) ScrollIntoView(id NodeID) {
	p.scrollIntoView(id, false)
	// The frame that shows this document scrolls to show it too (CSSOM View:
	// scrolling into view goes on through the ancestor navigables).
	if h := p.host; h != nil && p.fdepth <= maxFrameDepth {
		h.parent.ScrollIntoView(h.el)
	}
}

// scrollToFragment scrolls to an element a fragment navigates to. It is a
// scroll into view that also honours the block-axis scroll-snap-align of the
// target, so a target that asks for the center or end of the scrollport
// lands there even when the container does not snap (CSS Scroll Snap 1
// section 5.1; HTML Standard section 7.4.2.3.3).
func (p *Page) scrollToFragment(id NodeID) { p.scrollIntoView(id, true) }

func (p *Page) scrollIntoView(id NodeID, honourAlign bool) {
	p.Layout()
	if p.tree.Kind(id) != NodeElement {
		return
	}
	if _, ok := p.BoundingClientRect(id); !ok {
		return
	}
	n := p.tree.nodes[id].parent
	for depth := 0; n != NoNode && p.tree.valid(n) && depth < 4096; n, depth = p.tree.nodes[n].parent, depth+1 {
		f := p.boxFragment(n)
		if f == nil || f.scr == nil {
			continue
		}
		er, ok := p.BoundingClientRect(id)
		if !ok {
			return
		}
		sd := f.scr
		var port Rect
		if n == p.tree.root {
			port = Rect{sd.cx, sd.cy, sd.cw, sd.ch}
		} else {
			cr, ok := p.BoundingClientRect(n)
			if !ok {
				continue
			}
			port = Rect{cr.X + sd.cx, cr.Y + sd.cy, sd.cw, sd.ch}
		}
		mt, mr, mb, ml := p.scrollEdges(id, "scroll-margin", 0)
		pt, pr, pb, pl := p.scrollEdges(n, "scroll-padding", port.W)
		_ = pr
		_ = mr
		// the element's margin box against the padded scrollport
		top := er.Y - mt
		left, right := er.X-ml, er.X+er.W+mr
		portTop, portLeft := port.Y+pt, port.X+pl
		portRight := port.X + port.W - pr
		ox, oy := p.scrollOf(n, sd)
		ny := oy + (top - portTop)
		if honourAlign {
			if v, _ := p.computedValue(id, "", "scroll-snap-align"); v != "" && v != "none" {
				bottom := er.Y + er.H + mb
				switch parseSnapAlign(v).y {
				case "center":
					ny = oy + float64((top+bottom)/2) - (portTop + float64((port.H-pt-pb)/2))
				case "end":
					ny = oy + bottom - (port.Y + port.H - pb)
				}
			}
		}
		nx := ox
		switch {
		case left >= portLeft && right <= portRight:
		case left < portLeft || right-left > portRight-portLeft:
			nx = ox + (left - portLeft)
		default:
			nx = ox + (right - portRight)
		}
		p.ScrollTo(n, nx, ny)
	}
}

// scrollEdges reads the four longhands of scroll-margin or scroll-padding of
// an element as px: top, right, bottom, left. Percentages of scroll-padding
// resolve against basis; auto is zero.
func (p *Page) scrollEdges(id NodeID, prefix string, basis float64) (t, r, b, l float64) {
	get := func(side string) float64 {
		v, ok := p.computedValue(id, "", prefix+"-"+side)
		if !ok {
			return 0
		}
		return scrollPx(v, basis)
	}
	return get("top"), get("right"), get("bottom"), get("left")
}

func scrollPx(v string, basis float64) float64 {
	v = strings.TrimSpace(v)
	switch {
	case strings.HasSuffix(v, "px"):
		f, err := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 64)
		if err == nil {
			return f
		}
	case strings.HasSuffix(v, "%"):
		f, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 64)
		if err == nil {
			return f / 100 * basis
		}
	}
	return 0
}

// ElementMetrics are the CSSOM View geometry members of an element
// (offset*, client* and scroll*), in whole px except the scroll offsets.
type ElementMetrics struct {
	// OffsetParent is the element offsetLeft and offsetTop are measured from,
	// or NoNode.
	OffsetParent NodeID
	// OffsetLeft and OffsetTop locate the border box in OffsetParent's padding
	// box (or in the page, with no offset parent), ignoring scrolling and
	// transforms; OffsetWidth and OffsetHeight are the border box size.
	OffsetLeft, OffsetTop, OffsetWidth, OffsetHeight int
	// ClientLeft and ClientTop are the border widths on the start sides;
	// ClientWidth and ClientHeight the padding box without scrollbars.
	ClientLeft, ClientTop, ClientWidth, ClientHeight int
	// ScrollWidth and ScrollHeight are the scrollable overflow size.
	ScrollWidth, ScrollHeight int
	// ScrollLeft and ScrollTop are the scroll offsets.
	ScrollLeft, ScrollTop float64
}

// ElementMetrics returns the geometry members of an element after layout; ok
// is false for an element with no box (CSSOM View: they are all zero).
func (p *Page) ElementMetrics(id NodeID) (ElementMetrics, bool) {
	p.Layout()
	m := ElementMetrics{OffsetParent: NoNode}
	if p.tree.Kind(id) != NodeElement || int(id) >= len(p.fragIndex()) || len(p.fragIndex()[id]) == 0 {
		return m, false
	}
	var rs []fragRect
	for _, fr := range p.fragIndex()[id] {
		if !fr.text {
			rs = append(rs, fr)
		}
	}
	if len(rs) == 0 {
		return m, false
	}
	box := rs[0].r
	x0, y0, x1, y1 := box.X, box.Y, box.X+box.W, box.Y+box.H
	for _, fr := range rs[1:] {
		x0, y0 = math.Min(x0, fr.r.X), math.Min(y0, fr.r.Y)
		x1, y1 = math.Max(x1, fr.r.X+fr.r.W), math.Max(y1, fr.r.Y+fr.r.H)
	}
	st := p.tree.Style(id)
	m.OffsetWidth = roundPx(x1) - roundPx(x0)
	m.OffsetHeight = roundPx(y1) - roundPx(y0)
	var origin Rect
	op := p.offsetParent(id)
	m.OffsetParent = op
	if op != NoNode {
		if of := p.boxFragment(op); of != nil {
			for _, fr := range p.fragIndex()[op] {
				if fr.f == of {
					origin = Rect{fr.r.X + borderUsed(of.Box.Style, EdgeLeft), fr.r.Y + borderUsed(of.Box.Style, EdgeTop), 0, 0}
				}
			}
			if p.tree.Tag(op) == "body" && !p.isPositioned(op) {
				origin = Rect{} // a static body offsets from the page itself
			}
		}
	}
	m.OffsetLeft = roundPx(x0 - origin.X)
	m.OffsetTop = roundPx(y0 - origin.Y)
	if p.tree.Tag(id) == "body" {
		// CSSOM View section 6.1: the body's offsets are zero.
		m.OffsetLeft, m.OffsetTop = 0, 0
	}
	if sm, ok := p.ScrollMetrics(id); ok && st != nil && st.Display != DisplayInline {
		m.ClientWidth, m.ClientHeight = sm.ClientWidth, sm.ClientHeight
		m.ScrollWidth, m.ScrollHeight = sm.ScrollWidth, sm.ScrollHeight
		m.ScrollLeft, m.ScrollTop = sm.ScrollLeft, sm.ScrollTop
		if f := p.boxFragment(id); f != nil && f.Box != nil {
			m.ClientLeft = roundPx(borderUsed(f.Box.Style, EdgeLeft))
			m.ClientTop = roundPx(borderUsed(f.Box.Style, EdgeTop))
		}
	}
	if id == p.tree.root {
		m.ClientWidth, m.ClientHeight = int(p.opts.Width), int(p.opts.Height)
		if f := p.boxFragment(id); f != nil && f.scr != nil {
			m.ClientWidth, m.ClientHeight = roundPx(f.scr.cw), roundPx(f.scr.ch)
			m.ScrollLeft, m.ScrollTop = p.scrollOf(id, f.scr)
		}
	}
	return m, true
}

func (p *Page) isPositioned(id NodeID) bool {
	st := p.tree.Style(id)
	return st != nil && st.Position != PositionStatic
}

// offsetParent finds the element offsetLeft and offsetTop are measured from
// (CSSOM View section 6.1): the nearest positioned ancestor, or a table
// cell or table for a static element, or the body. The root element, the
// body and fixed boxes have none.
func (p *Page) offsetParent(id NodeID) NodeID {
	t := p.tree
	st := t.Style(id)
	if id == t.root || t.Tag(id) == "body" || st == nil || st.Position == PositionFixed {
		return NoNode
	}
	for a := t.nodes[id].parent; a != NoNode && t.valid(a); a = t.nodes[a].parent {
		if a == t.root {
			break
		}
		as := t.Style(a)
		if as == nil || as.Display == DisplayNone {
			continue
		}
		if as.Position != PositionStatic || t.Tag(a) == "body" {
			return a
		}
		if st.Position == PositionStatic {
			switch t.Tag(a) {
			case "td", "th", "table":
				return a
			}
		}
	}
	return NoNode
}

// Cursor is the computed cursor at a point.
type Cursor struct {
	// Kind is the keyword the cursor ends with (the fallback after any
	// images).
	Kind string
	// URL is the first image of the cursor list, empty when there is none.
	URL string
	// HasHotspot says the image names its hotspot; HotspotX and HotspotY are
	// that point in the image's px.
	HasHotspot         bool
	HotspotX, HotspotY float64
}

// CursorAt returns the cursor to show with the pointer at a viewport point:
// the computed cursor of the element under it (CSS UI 4 section 6.1). The
// value auto is resolved to a text cursor over selectable text in a control
// and to the default arrow elsewhere; links show a pointer by the user-agent
// style sheet. A point outside the page has no cursor: ok is false.
func (p *Page) CursorAt(x, y float64) (Cursor, bool) {
	if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return Cursor{}, false
	}
	id := p.hitElement(x, y)
	if id == NoNode {
		return Cursor{}, false
	}
	return p.CursorOf(id), true
}

// CursorOf returns the cursor to show with the pointer over an element, as
// [Page.CursorAt] resolves it.
func (p *Page) CursorOf(id NodeID) Cursor {
	v, _ := p.computedValue(id, "", "cursor")
	return parseCursor(v)
}

func parseCursor(v string) Cursor {
	var c Cursor
	parts := scrollSplitTop(v, ',')
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if i < len(parts)-1 {
			if strings.HasPrefix(asciiLower(part), "url(") && c.URL == "" {
				end := strings.IndexByte(part, ')')
				if end > 0 {
					c.URL = strings.Trim(strings.TrimSpace(part[4:end]), `"'`)
					f := strings.Fields(part[end+1:])
					if len(f) == 2 {
						hx, e1 := strconv.ParseFloat(f[0], 64)
						hy, e2 := strconv.ParseFloat(f[1], 64)
						if e1 == nil && e2 == nil {
							c.HasHotspot, c.HotspotX, c.HotspotY = true, hx, hy
						}
					}
				}
			}
			continue
		}
		c.Kind = asciiLower(part)
	}
	if c.Kind == "" || c.Kind == "auto" {
		c.Kind = "default"
	}
	return c
}

// scrollSplitTop splits at sep outside parentheses and quotes.
func scrollSplitTop(s string, sep byte) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
		case ch == '(':
			depth++
		case ch == ')':
			depth--
		case ch == sep && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// clampScrolls brings stored scroll offsets back into the ranges of the
// latest layout, as a browser does when the content shrinks or the viewport
// grows: the offset is lost, not kept for when the room returns.
func (p *Page) clampScrolls() {
	for id := range p.scrolls {
		if p.scrolls[id] == ([2]float64{}) {
			continue
		}
		f := p.boxFragment(NodeID(id))
		if f == nil || f.scr == nil {
			continue
		}
		x, y := p.scrollOf(NodeID(id), f.scr)
		p.scrolls[id] = [2]float64{x, y}
		if NodeID(id) == p.tree.root {
			p.scrollX, p.scrollY = x, y
		}
	}
}

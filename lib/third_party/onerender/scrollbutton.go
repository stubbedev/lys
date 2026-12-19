package onerender

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Scroll buttons (CSS Overflow 5 section 3.2): ::scroll-button(direction)
// makes a box when its content is not none. The four directions are the flow
// relative ones, in the order block-start, inline-start, inline-end and
// block-end; the cascade maps up, down, left and right and '*' onto them
// through the element's writing mode.
//
// The specification words the boxes as preceding siblings of their element.
// Browsers lay them out after it (observed behaviour: with a negative margin
// on the first button in a flex row, the buttons overlay the element only if
// they follow it), so the boxes are siblings placed after the element and
// before the element's scroll marker group when that follows it. Like the
// group they sit outside the element, so a display: contents element has them
// after its contents.

// scrollButtons names the buttons of the directions in box order.
var scrollButtons = [4]string{"scroll-button(block-start)", "scroll-button(inline-start)", "scroll-button(inline-end)", "scroll-button(block-end)"}

func generates(content string) bool {
	c := trimSpace(content)
	return c != "none" && c != "normal" && c != ""
}

// syncScrollButtons brings the ::scroll-button() boxes of element id in line
// with the cascade.
func (p *Page) syncScrollButtons(id NodeID, n onehtml.Node) {
	t := p.tree
	any := false
	for i, button := range scrollButtons {
		which := PseudoScrollButtonBlockStart + Pseudo(i)
		var bs *Style
		if pcs := p.styles.PseudoStyle(n, button); pcs != nil && generates(pcs.Get("content")) {
			bs = ComputedFrom(pcs, p.opts.DevicePixelRatio)
			parseGridStyle(bs, pcs, nil, onehtml.Node{}, unitCtx{fs: bs.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height})
			applyButtonDefaults(bs, pcs.DeclaredProperties())
		}
		t.SetPseudo(id, which, bs)
		any = any || bs != nil
	}
	if any {
		for _, o := range p.buttonOwners {
			if o == id {
				return
			}
		}
		p.buttonOwners = append(p.buttonOwners, id)
	}
}

// placeScrollButtonOwners puts the buttons of every live owner next to their
// element and drops owners that lost their buttons or left the tree. The
// elements and their parents exist in either order when the styles are
// synchronised, so placement waits for layout.
func (p *Page) placeScrollButtonOwners() {
	t := p.tree
	live := p.buttonOwners[:0]
	for _, o := range p.buttonOwners {
		if !t.valid(o) || t.nodes[o].kind != NodeElement {
			continue
		}
		has := false
		for _, b := range t.nodes[o].psb {
			has = has || b != NoNode && t.valid(b)
		}
		if !has {
			continue
		}
		live = append(live, o)
		p.placeScrollButtons(o)
	}
	p.buttonOwners = live
}

// placeScrollButtons puts the buttons of element id directly after it in its
// parent, in order.
func (p *Page) placeScrollButtons(id NodeID) {
	t := p.tree
	n := &t.nodes[id]
	parent := n.parent
	if !t.valid(parent) {
		return
	}
	cur := n.next
	for _, b := range n.psb {
		if b == NoNode || !t.valid(b) {
			continue
		}
		if cur == b {
			cur = t.nodes[cur].next
			continue
		}
		t.InsertBefore(parent, b, cur)
	}
}

// applyButtonDefaults gives a scroll button the look of a button element
// wherever no rule set the property: an inline-block with a 2px outset
// border, 1px 6px padding, border-box sizing and centred text.
func applyButtonDefaults(s *Style, declared []string) {
	has := func(prefix string) bool {
		for _, d := range declared {
			if len(d) >= len(prefix) && d[:len(prefix)] == prefix {
				return true
			}
		}
		return false
	}
	if !has("display") && s.Display == DisplayInline {
		s.Display = DisplayInlineBlock
	}
	if !has("box-sizing") {
		s.BoxSizing = BoxSizingBorder
	}
	if !has("text-align") {
		s.TextAlign = TextAlignCenter
	}
	if !has("color") {
		s.Color = rgb8(0, 0, 0)
	}
	if !has("background") {
		s.BackgroundColor = rgb8(239, 239, 239)
	}
	for i, side := range [4]string{"top", "right", "bottom", "left"} {
		if !has("border-" + side) {
			s.BorderStyle[i] = BorderOutset
			s.BorderWidth[i] = 2
			s.BorderColor[i] = rgb8(118, 118, 118)
		}
		if !has("padding") && !has("padding-"+side) {
			if i%2 == 0 {
				s.Padding[i] = PxLength(1)
			} else {
				s.Padding[i] = PxLength(6)
			}
		}
	}
}

// lastScrollButton returns the last of element id's scroll buttons that makes
// a box, or NoNode.
func (p *Page) lastScrollButton(id NodeID) NodeID {
	t := p.tree
	n := &t.nodes[id]
	for i := len(n.psb) - 1; i >= 0; i-- {
		if b := n.psb[i]; b != NoNode && t.valid(b) && t.nodes[b].style != nil && t.nodes[b].style.Display != DisplayNone && t.nodes[b].parent == n.parent {
			return b
		}
	}
	return NoNode
}

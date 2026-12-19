package onerender

import "github.com/stubbedev/lys/lib/third_party/onehtml"

// fixRubyDisplay settles the display of the internal ruby elements. The
// default style gives rb and rtc their ruby display only inside a ruby
// container (HTML Standard section 15.5.5 lists them as the elements of
// ruby markup); an internal ruby display outside the parent it needs makes an
// ordinary inline box (CSS Ruby 1 section 2.1: such boxes generate only where
// their parent is the matching ruby box).
//
// A ruby text container with no annotation element in it holds the text of a
// single annotation that spans every base (section 2.4); it is read as one
// annotation box.
func fixRubyDisplay(st, ps *Style, n onehtml.Node, styles *onehtml.Styles) {
	parent := DisplayInline
	if ps != nil {
		parent = ps.Display
	}
	if ps != nil && ps.rubyInternal && (ps.Display == DisplayRuby || ps.Display == DisplayInline) && !st.IsOutOfFlow() {
		// A block-level child of a ruby container, or of ruby markup with no
		// ruby parent, becomes the inline-level box of the same kind (CSS Ruby 1
		// section 4.2). Inside real bases and annotations, which are block
		// containers, browsers leave blocks alone (observed in browsers).
		switch st.Display {
		case DisplayBlock, DisplayFlowRoot:
			st.Display = DisplayInlineBlock
		case DisplayListItem:
			st.Display = DisplayInlineListItem
		case DisplayFlex:
			st.Display = DisplayInlineFlex
		case DisplayGrid:
			st.Display = DisplayInlineGrid
		case DisplayTable:
			st.Display = DisplayInlineTable
		}
	}
	if st.Display == DisplayInline && parent == DisplayRuby || st.Display == DisplayInline && parent == DisplayRubyBaseContainer {
		switch n.Name() {
		case "rb":
			st.Display = DisplayRubyBase
		case "rtc":
			if parent == DisplayRuby {
				st.Display = DisplayRubyTextContainer
			}
		}
	}
	switch st.Display {
	case DisplayRubyBase:
		if parent != DisplayRuby && parent != DisplayRubyBaseContainer {
			st.Display = DisplayInline
		}
	case DisplayRubyBaseContainer, DisplayRubyTextContainer:
		if parent != DisplayRuby {
			st.Display = DisplayInline
		}
	case DisplayRubyText:
		if parent == DisplayRubyBase || parent == DisplayRubyText {
			st.Display = DisplayInline
		}
	}
	if st.Display == DisplayRubyTextContainer && !holdsRubyText(n, styles) {
		st.Display = DisplayRubyText
		st.rubySpan = true
	}
	switch st.Display {
	case DisplayRuby, DisplayRubyBase, DisplayRubyBaseContainer, DisplayRubyText, DisplayRubyTextContainer:
		st.rubyInternal = true
	default:
		switch n.Name() {
		case "ruby", "rb", "rbc", "rt", "rtc":
			// A ruby element with no ruby parent makes an inline box but
			// its children are still read as the content of a ruby box.
			st.rubyInternal = st.Display == DisplayInline
		}
	}
}

// holdsRubyText reports whether an element has a child that is an annotation:
// an rt element, or one an author rule gives display: ruby-text.
func holdsRubyText(n onehtml.Node, styles *onehtml.Styles) bool {
	for c := range n.Children() {
		if c.Kind() != onehtml.ElementNode {
			continue
		}
		if c.Name() == "rt" {
			return true
		}
		for _, r := range styles.MatchedRules(c) {
			if r.Origin == onehtml.OriginUserAgent {
				continue
			}
			for _, d := range r.Declarations {
				if asciiLower(d.Name) == "display" && asciiLower(trimSpace(d.Value)) == "ruby-text" {
					return true
				}
			}
		}
		if a, has := c.Attribute("style"); has {
			for _, d := range splitDeclarations(a.Value()) {
				if d.name == "display" && asciiLower(trimSpace(d.value)) == "ruby-text" {
					return true
				}
			}
		}
	}
	return false
}

// rubyAnnotated reports whether a ruby container has an annotation box: an
// annotation element, or a text container, among its children or the children
// of its base and annotation containers.
func rubyAnnotated(p *Page, a *Box) bool {
	t := p.tree
	found := false
	var scan func(id NodeID, depth int)
	scan = func(id NodeID, depth int) {
		for c := t.nodes[id].first; c != NoNode && !found; c = t.nodes[c].next {
			cs := t.nodes[c].style
			if cs == nil {
				continue
			}
			switch cs.Display {
			case DisplayRubyText, DisplayRubyTextContainer:
				found = true
			case DisplayRubyBaseContainer:
				if depth == 0 {
					scan(c, 1)
				}
			}
		}
	}
	if a.Node != NoNode {
		scan(a.Node, 0)
	}
	return found
}

// betweenRubyBoxes reports whether a text node lies between two elements of
// ruby markup (or at the edge of a ruby container's content) so that the white
// space in it is discarded.
func betweenRubyBoxes(t *Tree, id NodeID) bool {
	internal := func(n NodeID) bool {
		if n == NoNode || t.nodes[n].kind != NodeElement || t.nodes[n].style == nil {
			return false
		}
		return t.nodes[n].style.rubyInternal && t.nodes[n].style.Display != DisplayRuby
	}
	n := &t.nodes[id]
	if n.prev == NoNode || n.next == NoNode {
		return false
	}
	return internal(n.prev) && internal(n.next)
}

// generatedAnnotationDefaults gives a generated box with display: ruby-text
// the default look of an annotation element: half the size of its base,
// centred, with a normal line height (CSS Ruby 1 section 3.1; browsers'
// default sheets give the rt element these, and an author's own values win).
// Outside a ruby container the box is an ordinary inline box.
func generatedAnnotationDefaults(ps *Style, cs *onehtml.ComputedStyle, parent *Style) {
	switch parent.Display {
	case DisplayRuby, DisplayRubyTextContainer, DisplayRubyBaseContainer:
	default:
		ps.Display = DisplayInline
		return
	}
	var size, align, height bool
	for _, d := range cs.DeclaredProperties() {
		switch d {
		case "font-size":
			size = true
		case "text-align":
			align = true
		case "line-height":
			height = true
		}
	}
	if !size {
		ps.FontSize = parent.FontSize / 2
		if !ps.LineHeightNormal && ps.LineHeightNumber > 0 {
			ps.LineHeight = float64(ps.LineHeightNumber * ps.FontSize)
		}
	}
	if !align {
		ps.TextAlign = TextAlignCenter
		if ps.RubyStart {
			ps.TextAlign = TextAlignStart
		}
		if ps.RubyBetween {
			ps.TextAlign, ps.TextAlignLast = TextAlignJustify, TextAlignJustify
		}
	}
	if !height {
		ps.LineHeightNormal, ps.LineHeightNumber, ps.LineHeight = true, 0, 0
	}
}

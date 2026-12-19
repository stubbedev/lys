package onehtml

// FirstLineStyle returns the computed style element n has for the text it puts
// on the first formatted line of its block container (CSS Pseudo-Elements 4,
// section 3.1.1): the inline descendants of a block with a ::first-line style
// inherit from that style rather than from the block, so a font-relative
// length such as 2em in them resolves against the first line's font size.
// Which text is on the first line is a layout fact, so [Styles.ComputedStyle]
// cannot give this: a consumer that lays out lines asks for it for the
// fragments it finds on the first line.
//
// The style is computed from the nearest block container, n's ancestors
// included, that has a ::first-line style, through the elements between it
// and n. When there is none, or n is itself that block container, the result
// is the ordinary computed style. It is nil for a node that is not an element
// of the document. The result is not cached.
func (s *Styles) FirstLineStyle(n Node) *ComputedStyle {
	if !s.ok() || n.doc != s.doc || n.Kind() != ElementNode {
		return nil
	}
	d := s.doc
	var chain []int32 // n first, up to just below the block container
	var fl *ComputedStyle
	x := n.id
	for hops := 0; x >= 0 && d.nodes[x].kind == ElementNode && hops < maxShadowHops; hops++ {
		if x != n.id && firstLineContainer(s.ComputedStyle(d.h(x)).Get("display")) {
			if fl = s.PseudoStyle(d.h(x), "first-line"); fl != nil {
				break
			}
		}
		chain = append(chain, x)
		x = s.flatParentLocked(x)
	}
	if fl == nil || fl.st == nil {
		return s.ComputedStyle(n)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	parent := fl.st
	for i := len(chain) - 1; i >= 0; i-- {
		parent = s.computeFor(chain[i], parent, s.winners(chain[i]), false)
	}
	return &ComputedStyle{parent}
}

// flatParentLocked is flatParent for callers that do not hold the lock; the
// flat tree is immutable.
func (s *Styles) flatParentLocked(x int32) int32 { return s.flatParent(x) }

// firstLineContainer reports whether an element with this computed display is
// a block container that has a first line.
func firstLineContainer(display string) bool {
	switch display {
	case "block", "list-item", "inline-block", "flow-root", "table-cell", "table-caption":
		return true
	}
	return false
}

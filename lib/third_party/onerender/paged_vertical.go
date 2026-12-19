package onerender

// Paged media under a vertical writing mode (CSS Paged Media 3 section 3.1;
// CSS Writing Modes 4 section 7). The document is cut along the root's block
// axis, which runs across the page area's width, so the strip the pages are
// cut from is the root's fragment tree in its logical frame, and every page
// is mapped to physical coordinates once it is cut.

// vlogRoot is the root element's fragment in its logical frame, as the last
// layout made it, with the offset of its border box in that frame.
type vlogRoot struct {
	frag *Fragment
	x, y float64
}

// logicalStrip returns the root fragment in the logical frame of its vertical
// writing mode, placed as the layout placed it.
func (p *Page) logicalStrip() *Fragment {
	v := p.vlog
	if v == nil {
		return p.root
	}
	s := new(Fragment)
	*s = *v.frag
	s.X, s.Y, s.parent = v.x, v.y, nil
	return s
}

// inlineSize is the size of a page area along the lines of the document.
func (pg *paginator) inlineSize(a Rect) float64 {
	if pg.mode.Vertical() {
		return a.H
	}
	return a.W
}

// blockSize is the size of a page area along the stacking of the document's
// blocks: the length of the strip one page takes.
func (pg *paginator) blockSize(a Rect) float64 {
	if pg.mode.Vertical() {
		return a.W
	}
	return a.H
}

// blockProps returns the block-axis size and its minimum of the box.
func (pg *paginator) blockProps(b *Box) (size, min Length) {
	if b == nil {
		return Length{}, Length{}
	}
	if pg.mode.Vertical() {
		return b.Style.Width, b.Style.MinWidth
	}
	return b.Style.Height, b.Style.MinHeight
}

// physicalPage maps a page's content, cut in the logical frame, to the
// physical page area: the area is the container, its inline size the height.
func (pg *paginator) physicalPage(sh *Fragment, pb *PageBox) *Fragment {
	x, y, _, _ := toPhysical(pg.mode, sh.X, sh.Y, sh.W, sh.H, pb.Area.H, pb.Area.W)
	c := &layoutCtx{p: pg.p}
	m := c.mapFragments(sh, pg.mode, WritingModeHorizontalTb)
	m.X, m.Y = x, y
	return m
}

// orthogonal reports whether the box runs its lines along the other axis than
// the root element's: a page name it declares is not used, because a page name
// applies only to boxes of the root's flow (CSS Paged Media 3 section 7.2).
func (pg *paginator) orthogonal(b *Box) bool {
	return b.Style != nil && b.Style.WritingMode.Vertical() != pg.mode.Vertical()
}

// physicalDecls returns the declarations of a page rule with its logical
// margin, padding and border properties written as the physical ones of the
// page's writing mode (CSS Writing Modes 4 section 6; CSS Logical 1). The mode
// and direction are the rule's own, else the root element's.
func (pg *paginator) physicalDecls(decls []pageDecl) []pageDecl {
	logical := false
	mode, rtl := pg.mode, pg.p.rootBox.Style.Direction == DirectionRTL
	for _, d := range decls {
		switch d.name {
		case "writing-mode":
			mode = parseWritingMode(asciiLower(trimSpace(d.value)))
		case "direction":
			rtl = asciiLower(trimSpace(d.value)) == "rtl"
		}
		if !logical {
			logical = hasInfix(d.name, "-block") || hasInfix(d.name, "-inline")
		}
	}
	if !logical {
		return decls
	}
	out := make([]pageDecl, 0, len(decls)+4)
	for _, d := range decls {
		out = pageLogicalDecl(out, d, mode, rtl)
	}
	return out
}

func hasInfix(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// pageLogicalDecl appends d to out, as physical declarations when it is a
// logical margin, padding or border property.
func pageLogicalDecl(out []pageDecl, d pageDecl, mode WritingMode, rtl bool) []pageDecl {
	for _, pre := range [...]string{"margin-", "padding-", "border-"} {
		if len(d.name) <= len(pre) || d.name[:len(pre)] != pre {
			continue
		}
		r := d.name[len(pre):]
		axis := ""
		switch {
		case hasPrefix(r, "block"):
			axis = "block"
		case hasPrefix(r, "inline"):
			axis = "inline"
		default:
			continue
		}
		r = r[len(axis):]
		side := ""
		switch {
		case hasPrefix(r, "-start"):
			side, r = "start", r[len("-start"):]
		case hasPrefix(r, "-end"):
			side, r = "end", r[len("-end"):]
		}
		if pre == "border-" {
			if r != "-width" && r != "-style" && r != "-color" {
				continue
			}
		} else if r != "" {
			continue
		}
		if side != "" {
			return append(out, pageDecl{pre + pageEdgeName(mode, rtl, axis, side) + r, d.value})
		}
		vals := splitTokens(d.value)
		if len(vals) == 0 {
			return out
		}
		a, b := vals[0], vals[0]
		if len(vals) > 1 {
			b = vals[1]
		}
		out = append(out, pageDecl{pre + pageEdgeName(mode, rtl, axis, "start") + r, a})
		return append(out, pageDecl{pre + pageEdgeName(mode, rtl, axis, "end") + r, b})
	}
	return append(out, d)
}

// pageEdgeName names the physical side that the start or end of an axis is,
// in a writing mode and direction (CSS Logical 1 section 4).
func pageEdgeName(m WritingMode, rtl bool, axis, side string) string {
	start := side == "start"
	if axis == "block" {
		switch m.flow() {
		case flowHorizontal:
			if start {
				return "top"
			}
			return "bottom"
		case flowVRL:
			if start {
				return "right"
			}
			return "left"
		}
		if start {
			return "left"
		}
		return "right"
	}
	if rtl {
		start = !start
	}
	switch m.flow() {
	case flowHorizontal:
		if start {
			return "left"
		}
		return "right"
	case flowSLR:
		if start {
			return "bottom"
		}
		return "top"
	}
	if start {
		return "top"
	}
	return "bottom"
}

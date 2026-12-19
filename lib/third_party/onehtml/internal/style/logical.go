package style

// Logical properties (CSS Logical Properties 1, sections 3-4). A logical
// longhand such as margin-inline-start stands for the physical one the
// element's writing mode and direction select. The cascade orders a logical
// declaration with the physical ones of its group by precedence and order of
// appearance, so a Style files every declaration of a logical longhand under
// the physical property it maps to for that element, and reads a logical
// property through the same mapping.

import "sync"

// Writing modes, as far as they decide the mapping.
const (
	wmHorizontal uint8 = iota // horizontal-tb
	wmVerticalRL              // vertical-rl, sideways-rl
	wmVerticalLR              // vertical-lr
	wmSidewaysLR              // sideways-lr
)

// side indexes the physical sides.
type side uint8

const (
	sideTop side = iota
	sideRight
	sideBottom
	sideLeft
)

var sideNames = [4]string{"top", "right", "bottom", "left"}

// logicalKind is what a logical longhand names relative to the element's axes.
type logicalKind uint8

const (
	lkBlockStart logicalKind = iota
	lkBlockEnd
	lkInlineStart
	lkInlineEnd
	lkBlockAxis  // block-size and kin: height in a horizontal mode
	lkInlineAxis // inline-size and kin: width in a horizontal mode
	lkCorner     // border-*-*-radius; corner holds block-start/end and inline-start/end
)

type logicalInfo struct {
	kind logicalKind
	// phys holds, per physical side (or axis: 0 vertical-ish "y"/height, 1
	// "x"/width), the physical property for a side-based or axis-based
	// property; for a corner it is unused.
	sides [4]Prop
	axis  [2]Prop // [0] the property for the vertical axis, [1] for the horizontal
	// corner: block side (start=false/end=true) and inline side.
	blockEnd, inlineEnd bool
}

var (
	logicalOnce              sync.Once
	logicalMap               []*logicalInfo
	cornerProps              [4]Prop // top-left, top-right, bottom-right, bottom-left
	pWritingMode, pDirection Prop
)

func initLogical() {
	logicalOnce.Do(func() {
		logicalMap = make([]*logicalInfo, NumProps)
		pWritingMode, pDirection = mustProp("writing-mode"), mustProp("direction")
		add := func(name string, li *logicalInfo) {
			if p, ok := Lookup(name); ok {
				logicalMap[p] = li
			}
		}
		kinds := [4]struct {
			name string
			k    logicalKind
		}{{"block-start", lkBlockStart}, {"block-end", lkBlockEnd}, {"inline-start", lkInlineStart}, {"inline-end", lkInlineEnd}}
		// Side groups: the logical name and the physical name around the side.
		groups := []struct{ logical, phys string }{
			{"margin-%", "margin-%"}, {"padding-%", "padding-%"},
			{"scroll-margin-%", "scroll-margin-%"}, {"scroll-padding-%", "scroll-padding-%"},
			{"border-%-width", "border-%-width"}, {"border-%-style", "border-%-style"}, {"border-%-color", "border-%-color"},
			{"inset-%", "%"},
		}
		fill := func(tmpl, s string) string {
			for i := 0; i < len(tmpl); i++ {
				if tmpl[i] == '%' {
					return tmpl[:i] + s + tmpl[i+1:]
				}
			}
			return tmpl
		}
		for _, g := range groups {
			var sides [4]Prop
			for i, sn := range sideNames {
				sides[i], _ = Lookup(fill(g.phys, sn))
			}
			for _, k := range kinds {
				add(fill(g.logical, k.name), &logicalInfo{kind: k.k, sides: sides})
			}
		}
		// Axis groups: [vertical-axis property, horizontal-axis property].
		axes := []struct{ block, inline, y, x string }{
			{"block-size", "inline-size", "height", "width"},
			{"min-block-size", "min-inline-size", "min-height", "min-width"},
			{"max-block-size", "max-inline-size", "max-height", "max-width"},
			{"contain-intrinsic-block-size", "contain-intrinsic-inline-size", "contain-intrinsic-height", "contain-intrinsic-width"},
			{"overflow-block", "overflow-inline", "overflow-y", "overflow-x"},
			{"overscroll-behavior-block", "overscroll-behavior-inline", "overscroll-behavior-y", "overscroll-behavior-x"},
		}
		for _, a := range axes {
			y, _ := Lookup(a.y)
			x, _ := Lookup(a.x)
			add(a.block, &logicalInfo{kind: lkBlockAxis, axis: [2]Prop{y, x}})
			add(a.inline, &logicalInfo{kind: lkInlineAxis, axis: [2]Prop{y, x}})
		}
		cornerProps = [4]Prop{mustProp("border-top-left-radius"), mustProp("border-top-right-radius"), mustProp("border-bottom-right-radius"), mustProp("border-bottom-left-radius")}
		for _, bs := range []bool{false, true} {
			for _, is := range []bool{false, true} {
				b, i := "start", "start"
				if bs {
					b = "end"
				}
				if is {
					i = "end"
				}
				add("border-"+b+"-"+i+"-radius", &logicalInfo{kind: lkCorner, blockEnd: bs, inlineEnd: is})
			}
		}
	})
}

// physSides returns the physical sides of block-start, block-end,
// inline-start and inline-end for a writing mode and direction (Logical 1
// section 4.1; sideways-lr runs its inline axis bottom to top for ltr).
func physSides(wm uint8, rtl bool) (bs, be, is, ie side) {
	switch wm {
	case wmVerticalRL:
		bs, be = sideRight, sideLeft
	case wmVerticalLR, wmSidewaysLR:
		bs, be = sideLeft, sideRight
	default:
		bs, be = sideTop, sideBottom
	}
	if wm == wmHorizontal {
		is, ie = sideLeft, sideRight
	} else {
		is, ie = sideTop, sideBottom
		if wm == wmSidewaysLR {
			is, ie = sideBottom, sideTop
		}
	}
	if rtl {
		is, ie = ie, is
	}
	return
}

// physical maps a property to the physical one it stands for under the given
// modes; a property that is not a logical longhand maps to itself.
func physical(p Prop, wm uint8, rtl bool) Prop {
	initLogical()
	if int(p) >= len(logicalMap) {
		return p
	}
	li := logicalMap[p]
	if li == nil {
		return p
	}
	bs, be, is, ie := physSides(wm, rtl)
	switch li.kind {
	case lkBlockStart:
		return li.sides[bs]
	case lkBlockEnd:
		return li.sides[be]
	case lkInlineStart:
		return li.sides[is]
	case lkInlineEnd:
		return li.sides[ie]
	case lkBlockAxis, lkInlineAxis:
		// The block axis is vertical in a horizontal mode.
		vertical := (li.kind == lkBlockAxis) == (wm == wmHorizontal)
		if vertical {
			return li.axis[0]
		}
		return li.axis[1]
	case lkCorner:
		b, i := bs, is
		if li.blockEnd {
			b = be
		}
		if li.inlineEnd {
			i = ie
		}
		var top, left bool
		switch b {
		case sideTop:
			top = true
		case sideLeft:
			left = true
		}
		switch i {
		case sideTop:
			top = true
		case sideLeft:
			left = true
		}
		switch {
		case top && left:
			return cornerProps[0]
		case top:
			return cornerProps[1]
		case left:
			return cornerProps[3]
		}
		return cornerProps[2]
	}
	return p
}

// modeOf reads the writing mode and direction a list of winning declarations
// (ascending precedence) gives an element, taking what it inherits from its
// parent. A value held in var() is not looked into: it counts as not set.
func modeOf(parent *Style, decls []*Declaration) (wm uint8, rtl bool) {
	initLogical()
	if parent != nil {
		wm, rtl = parent.mode()
	}
	for _, d := range decls {
		if d.Custom != "" || d.hasVar {
			continue
		}
		switch d.Prop {
		case pWritingMode:
			switch d.val.kw {
			case wideInitial, wideRevert, wideRevertLayer:
				wm = wmHorizontal
			case wideInherit, wideUnset:
				if parent != nil {
					wm, _ = parent.mode()
				} else {
					wm = wmHorizontal
				}
			default:
				if m, ok := writingModeOf(d.val.text()); ok {
					wm = m
				}
			}
		case pDirection:
			switch d.val.kw {
			case wideInitial, wideRevert, wideRevertLayer:
				rtl = false
			case wideInherit, wideUnset:
				if parent != nil {
					_, rtl = parent.mode()
				} else {
					rtl = false
				}
			default:
				switch asciiLower(d.val.text()) {
				case "rtl":
					rtl = true
				case "ltr":
					rtl = false
				}
			}
		}
	}
	return
}

// writingModeOf maps a writing-mode keyword, including the SVG 1.1 values
// CSS Writing Modes 4 keeps as aliases, to the mapping it selects.
func writingModeOf(s string) (uint8, bool) {
	switch asciiLower(s) {
	case "horizontal-tb", "lr", "lr-tb", "rl", "rl-tb":
		return wmHorizontal, true
	case "vertical-rl", "sideways-rl", "tb", "tb-rl":
		return wmVerticalRL, true
	case "vertical-lr":
		return wmVerticalLR, true
	case "sideways-lr":
		return wmSidewaysLR, true
	}
	return 0, false
}

// mode returns the element's writing mode and direction.
func (s *Style) mode() (wm uint8, rtl bool) {
	b := uint8(s.id >> 56)
	return b & 0x7f, b&0x80 != 0
}

func (s *Style) setMode(wm uint8, rtl bool) {
	b := wm & 0x7f
	if rtl {
		b |= 0x80
	}
	s.id = s.id&(1<<56-1) | uint64(b)<<56
}

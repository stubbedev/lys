package onerender

import (
	"strings"
)

// CSS Anchor Positioning 1: the properties an anchored box is styled with.
// Everything lives in one pointer on the style (nil when a box uses none of
// it), so documents without anchors pay nothing.

// anchorProp indexes the properties a position option can set: the accepted
// @position-try properties (CSS Anchor Positioning 1 section 6.4), which are
// also the ones an anchor function can appear in.
type anchorProp uint8

const (
	apTop anchorProp = iota
	apRight
	apBottom
	apLeft
	apWidth
	apHeight
	apMinW
	apMinH
	apMaxW
	apMaxH
	apMarginT
	apMarginR
	apMarginB
	apMarginL
	apAlignSelf
	apJustifySelf
	apArea
	apAnchor
	nAnchorProps
)

// anchorPropNames are the physical longhands in anchorProp order.
var anchorPropNames = [nAnchorProps]string{
	"top", "right", "bottom", "left",
	"width", "height", "min-width", "min-height", "max-width", "max-height",
	"margin-top", "margin-right", "margin-bottom", "margin-left",
	"align-self", "justify-self", "position-area", "position-anchor",
}

// declSet holds the written text of declarations by property; an empty
// string is a property nothing declared.
type declSet [nAnchorProps]string

func (d *declSet) empty() bool {
	for _, s := range d {
		if s != "" {
			return false
		}
	}
	return true
}

// Kinds of position-anchor.
const (
	paNormal uint8 = iota
	paNone
	paAuto
	paName
	paMatchParent
)

// posAnchor is a computed position-anchor.
type posAnchor struct {
	kind uint8
	name string
}

// tryTactic bits: the flips of a position-try option.
const (
	tacBlock uint8 = 1 << iota
	tacInline
	tacStart
	tacX
	tacY
)

// tryOption is one entry of position-try-fallbacks.
type tryOption struct {
	name    string  // the @position-try rule, "" for none
	tactics []uint8 // flips in the order written
	area    areaSpec
	hasArea bool
}

// Kinds of position-try-order.
const (
	toNormal uint8 = iota
	toMostWidth
	toMostHeight
	toMostBlock
	toMostInline
)

// position-visibility bits.
const (
	pvAnchorValid uint8 = 1 << iota
	pvAnchorVisible
	pvNoOverflow
)

// anchorStyle is the anchor positioning part of a style.
type anchorStyle struct {
	names    []string // anchor-name
	scopeAll bool     // anchor-scope: all
	scope    []string // anchor-scope: names
	pos      posAnchor
	area     areaSpec
	tries    []tryOption
	order    uint8
	vis      uint8 // position-visibility; pvAnchorVisible by default
	// decl holds the declarations the cascade dropped because they hold an
	// anchor function, as written.
	decl declSet
	// u resolves the font-relative units of lengths read from text.
	u unitCtx
}

// active reports whether laying the box out needs the anchor machinery: a
// reference to an anchor in an inset or a size, a position-area, an
// anchor-center alignment or a fallback list.
func (a *anchorStyle) active(st *Style) bool {
	if a == nil {
		return false
	}
	return !a.decl.empty() || a.area.set || len(a.tries) > 0 ||
		st.Grid.AlignSelf.Kind == AlignAnchorCenter || st.Grid.JustifySelf.Kind == AlignAnchorCenter ||
		a.vis&(pvAnchorValid|pvNoOverflow) != 0 || a.pos.kind == paName || a.pos.kind == paAuto
}

func (a *anchorStyle) coversName(n string) bool {
	if a == nil {
		return false
	}
	if a.scopeAll {
		return true
	}
	for _, s := range a.scope {
		if s == n {
			return true
		}
	}
	return false
}

func (a *anchorStyle) hasName(n string) bool {
	if a == nil {
		return false
	}
	for _, s := range a.names {
		if s == n {
			return true
		}
	}
	return false
}

// isDashedIdent reports whether s is a <dashed-ident>.
func isDashedIdent(s string) bool {
	if len(s) < 3 || s[0] != '-' || s[1] != '-' {
		return false
	}
	for i := 2; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == ',' || c == '(' || c == ')' || c == '\t' || c == '\n' || c == '"' || c == '\'' {
			return false
		}
	}
	return true
}

// parseDashedList reads a comma separated list of dashed identifiers; ok is
// false when anything else is in it.
func parseDashedList(v string) (out []string, ok bool) {
	for _, p := range strings.Split(v, ",") {
		p = trimSpace(p)
		if !isDashedIdent(p) {
			return nil, false
		}
		out = append(out, p)
		if len(out) > 64 {
			return out, true
		}
	}
	return out, len(out) > 0
}

func parsePositionAnchor(v string) posAnchor {
	v = trimSpace(v)
	switch asciiLower(v) {
	case "", "normal":
		return posAnchor{kind: paNormal}
	case "none":
		return posAnchor{kind: paNone}
	case "auto":
		return posAnchor{kind: paAuto}
	case "match-parent":
		return posAnchor{kind: paMatchParent}
	}
	if isDashedIdent(v) {
		return posAnchor{kind: paName, name: v}
	}
	return posAnchor{kind: paNormal}
}

// parseTryFallbacks reads position-try-fallbacks: none or a list of
// [ [<dashed-ident> || <try-tactic>] | <position-area> ]. An entry that does
// not parse makes the whole value invalid.
func parseTryFallbacks(v string) []tryOption {
	v = trimSpace(v)
	if v == "" || asciiLower(v) == "none" {
		return nil
	}
	var out []tryOption
	for _, ent := range splitTopCommas(v) {
		ent = trimSpace(ent)
		var o tryOption
		words := splitTokens(ent)
		if len(words) == 0 {
			return nil
		}
		isTactic := func(w string) uint8 {
			switch asciiLower(w) {
			case "flip-block":
				return tacBlock
			case "flip-inline":
				return tacInline
			case "flip-start":
				return tacStart
			case "flip-x":
				return tacX
			case "flip-y":
				return tacY
			}
			return 0
		}
		okEntry := true
		var seen uint8
		for _, w := range words {
			switch t := isTactic(w); {
			case t != 0:
				if seen&t != 0 {
					okEntry = false
				}
				seen |= t
				o.tactics = append(o.tactics, t)
			case isDashedIdent(w) && o.name == "":
				o.name = w
			default:
				okEntry = false
			}
		}
		if !okEntry {
			// Not a name and tactics: it may be a position-area.
			a := parsePositionArea(ent)
			if !a.set {
				return nil
			}
			o = tryOption{area: a, hasArea: true}
		}
		out = append(out, o)
		if len(out) > 64 {
			break
		}
	}
	return out
}

func parseTryOrder(v string) uint8 {
	switch asciiLower(trimSpace(v)) {
	case "most-width":
		return toMostWidth
	case "most-height":
		return toMostHeight
	case "most-block-size":
		return toMostBlock
	case "most-inline-size":
		return toMostInline
	}
	return toNormal
}

func parsePositionVisibility(v string) uint8 {
	var m uint8
	any := false
	words := splitTokens(asciiLower(trimSpace(v)))
	for _, w := range words {
		switch w {
		case "always":
			if any || len(words) > 1 {
				return pvAnchorVisible
			}
			return 0
		case "anchor-valid", "anchors-valid":
			m |= pvAnchorValid
		case "anchor-visible", "anchors-visible":
			m |= pvAnchorVisible
		case "no-overflow":
			m |= pvNoOverflow
		default:
			return pvAnchorVisible
		}
		any = true
	}
	if !any {
		return pvAnchorVisible
	}
	return m
}

// parseAnchorStyle reads the anchor positioning properties from the computed
// style text. It returns nil when none is in use.
func parseAnchorStyle(get func(string) string, u unitCtx) *anchorStyle {
	a := &anchorStyle{u: u, vis: pvAnchorVisible}
	used := false
	if v := get("anchor-name"); v != "" && asciiLower(v) != "none" {
		if l, ok := parseDashedList(v); ok {
			a.names, used = l, true
		}
	}
	if v := get("anchor-scope"); v != "" && asciiLower(v) != "none" {
		if asciiLower(trimSpace(v)) == "all" {
			a.scopeAll, used = true, true
		} else if l, ok := parseDashedList(v); ok {
			a.scope, used = l, true
		}
	}
	a.pos = parsePositionAnchor(get("position-anchor"))
	if a.pos.kind != paNormal {
		used = true
	}
	if v := get("position-area"); v != "" {
		a.area = parsePositionArea(v)
		used = used || a.area.set
	}
	fb, ord := get("position-try-fallbacks"), get("position-try-order")
	if sh := get("position-try"); sh != "" && (fb == "" || fb == "none") && (ord == "" || ord == "normal") {
		// The shorthand arrives unexpanded.
		o, f := splitTryShorthand(sh)
		fb, ord = f, o
	}
	a.tries = parseTryFallbacks(fb)
	a.order = parseTryOrder(ord)
	used = used || len(a.tries) > 0
	if v := get("position-visibility"); v != "" {
		a.vis = parsePositionVisibility(v)
		used = used || a.vis != pvAnchorVisible
	}
	if !used {
		return nil
	}
	return a
}

// splitTryShorthand splits position-try: <'position-try-order'>?
// <'position-try-fallbacks'>.
func splitTryShorthand(v string) (order, fallbacks string) {
	v = trimSpace(v)
	for _, k := range [...]string{"normal", "most-width", "most-height", "most-block-size", "most-inline-size"} {
		if len(v) > len(k) && asciiLower(v[:len(k)]) == k && v[len(k)] == ' ' {
			return k, trimSpace(v[len(k)+1:])
		}
	}
	return "", v
}

// eqanchorStyle reports whether a and b hold the same values.
func eqanchorStyle(a, b *anchorStyle) bool {
	if len(a.names) != len(b.names) || len(a.scope) != len(b.scope) || len(a.tries) != len(b.tries) {
		return false
	}
	for i := range a.names {
		if a.names[i] != b.names[i] {
			return false
		}
	}
	for i := range a.scope {
		if a.scope[i] != b.scope[i] {
			return false
		}
	}
	for i := range a.tries {
		x, y := &a.tries[i], &b.tries[i]
		if x.name != y.name || x.area != y.area || x.hasArea != y.hasArea || len(x.tactics) != len(y.tactics) {
			return false
		}
		for j := range x.tactics {
			if x.tactics[j] != y.tactics[j] {
				return false
			}
		}
	}
	return a.scopeAll == b.scopeAll && a.pos == b.pos && a.area == b.area && a.order == b.order && a.vis == b.vis && a.decl == b.decl && a.u == b.u
}

// demoteAnchorCenter turns anchor-center into center: it only differs from it
// on an absolutely positioned box with a default anchor.
func demoteAnchorCenter(a Alignment) Alignment {
	if a.Kind == AlignAnchorCenter {
		a.Kind = AlignCenter
	}
	return a
}

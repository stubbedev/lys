package style

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Dialect is the value syntax a style source is read with.
type Dialect uint8

const (
	// StandardDialect takes the values the property table does.
	StandardDialect Dialect = iota
	// QuirkyDialect also takes the lengths without a unit and the hex colours
	// without a "#" of a quirks-mode document (Quirks Mode Standard, sections
	// 3.1 and 3.2). Neither is taken inside a function other than clip's
	// rect(), nor beside a var().
	QuirkyDialect
)

// quirk rewrites one token to the standard value it stands for, and reports
// false for one that stands for none.
type quirk func(t *css.Tokens, i int) (string, bool)

func quirkOf(property string) quirk {
	switch property {
	case "background-color", "border-color", "border-top-color", "border-right-color",
		"border-bottom-color", "border-left-color", "color":
		return hashlessColor
	case "background-position", "border-spacing", "border-top-width", "border-right-width",
		"border-bottom-width", "border-left-width", "border-width", "bottom", "clip", "font-size",
		"height", "left", "letter-spacing", "margin-right", "margin-left", "margin-top",
		"margin-bottom", "margin", "max-height", "max-width", "min-height", "min-width",
		"padding-top", "padding-bottom", "padding-left", "padding-right", "padding", "right",
		"text-indent", "top", "vertical-align", "width", "word-spacing":
		return unitlessLength
	}
	return nil
}

func unitlessLength(t *css.Tokens, i int) (string, bool) {
	if t.Kind(i) != css.Number || t.Number(i) == 0 {
		return "", false
	}
	return t.Repr(i) + "px", true
}

func hashlessColor(t *css.Tokens, i int) (string, bool) {
	var digits string
	switch t.Kind(i) {
	case css.Ident:
		digits = t.Value(i)
	case css.Number, css.Dimension:
		if !t.IsInteger(i) || t.Number(i) < 0 {
			return "", false
		}
		digits = strconv.FormatFloat(t.Number(i), 'f', -1, 64) + t.Unit(i)
		digits = strings.Repeat("0", max(0, 6-len(digits))) + digits
	}
	if len(digits) != 3 && len(digits) != 6 || strings.Trim(digits, "0123456789abcdefABCDEF") != "" {
		return "", false
	}
	return "#" + digits, true
}

// standardValue is the value in tokens [lo, hi) of t as a standards-mode
// document would write it, and reports whether that differs.
func standardValue(property string, t *css.Tokens, lo, hi int) (string, bool) {
	rewrite := quirkOf(property)
	if rewrite == nil || lo >= hi || hasSubstFn(t, lo, hi) {
		return "", false
	}
	var b strings.Builder
	from := t.Span(lo).Start
	var walk func(lo, hi int)
	walk = func(lo, hi int) {
		for i := lo; i < hi; i = t.Next(i) {
			if t.Kind(i) == css.Function && property == "clip" && t.ValueEquals(i, "rect") {
				walk(t.Inner(i))
				continue
			}
			if text, ok := rewrite(t, i); ok {
				at := t.Span(i)
				b.WriteString(t.Src[from:at.Start])
				b.WriteString(text)
				from = at.End
			}
		}
	}
	walk(lo, hi)
	if b.Len() == 0 {
		return "", false
	}
	b.WriteString(t.Src[from:t.Span(hi-1).End])
	return b.String(), true
}

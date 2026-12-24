package style

import (
	"math"
	"slices"
)

// keywords are the keyword longhands' spellings: the longhand's value is
// the index of its keyword, false and true being 0 and 1. The parsers
// read a keyword out of its list and Values.Text writes it back.
var keywords = [numProps][]string{
	PropBorderTopStyle:        lineStyleNames,
	PropBorderRightStyle:      lineStyleNames,
	PropBorderBottomStyle:     lineStyleNames,
	PropBorderLeftStyle:       lineStyleNames,
	PropOutlineStyle:          append(slices.Clone(lineStyleNames), "auto"),
	PropTextTransform:         {"none", "uppercase", "lowercase", "capitalize"},
	PropFontPalette:           {"normal", "light", "dark"},
	PropOverflowWrap:          {"normal", "break-word", "anywhere"},
	PropTextAlign:             {"start", "end", "left", "right", "center", "justify"},
	PropWhiteSpace:            {"normal", "pre", "nowrap", "pre-wrap", "pre-line", "break-spaces"},
	PropWordBreak:             {"normal", "break-all", "keep-all"},
	PropLineBreak:             {"auto", "loose", "normal", "strict", "anywhere"},
	PropHyphens:               {"none", "manual", "auto"},
	PropTextOverflow:          {"clip", "ellipsis"},
	PropFontVariantCaps:       {"normal", "small-caps", "all-small-caps", "petite-caps", "all-petite-caps", "unicase", "titling-caps"},
	PropFontVariantPosition:   {"normal", "sub", "super"},
	PropFontVariantAlternates: {"normal", "historical-forms"},
	PropFontOpticalSizing:     {"none", "auto"},
	PropFontStyle:             {"normal", "italic"},
	PropDirection:             {directionUnset, "ltr", "rtl"},
	PropUnicodeBidi:           {"normal", "embed", "isolate", "bidi-override", "isolate-override", "plaintext"},
	PropWritingMode:           {"horizontal-tb", "vertical-rl", "vertical-lr"},
	PropTextDecorationStyle:   {"solid", "double", "dotted", "dashed", "wavy"},
	PropPointerEvents:         {"auto", "none"},
	PropUserSelect:            {"auto", "text", "none", "all", "contain"},
	PropCaretShape:            {"auto", "bar", "block", "underscore"},
	PropAppearance:            {"auto", "none"},
	PropScrollBehavior:        {"auto", "smooth"},
	PropScrollSnapStop:        {"normal", "always"},
	PropOverscrollX:           overscrollNames,
	PropOverscrollY:           overscrollNames,
	PropScrollbarWidth:        {"auto", "thin", "none"},
	PropIsolation:             {"auto", "isolate"},
	PropTransformStyle:        {"flat", "preserve-3d"},
	PropBackfaceVisibility:    {"visible", "hidden"},
	PropLayoutMotion:          {"none", "smooth", "snappy", "bouncy"},
	PropMaskMode:              {"alpha", "luminance"},
	PropContainerType:         {"normal", "inline-size", "size"},
	PropDisplay: {
		"block", "inline", "inline-block", "flow-root", "flex", "inline-flex", "grid", "inline-grid", "contents", "none",
	},
	PropPosition:      {"static", "relative", "absolute", "fixed", "sticky"},
	PropBoxSizing:     {"content-box", "border-box"},
	PropFlexDirection: {"row", "row-reverse", "column", "column-reverse"},
	PropFlexWrap:      {"nowrap", "wrap", "wrap-reverse"},
	PropOverflowX:     overflowNames,
	PropOverflowY:     overflowNames,
	PropVisibility:    {"visible", "hidden", "collapse"},
	PropFloat:         {"none", "left", "right", "inline-start", "inline-end"},
	PropClear:         {"none", "left", "right", "both", "inline-start", "inline-end"},
}

// The keyword lists more than one longhand takes.
var (
	lineStyleNames  = []string{"none", "hidden", "solid", "dashed", "dotted", "double", "groove", "ridge", "inset", "outset"}
	overscrollNames = []string{"auto", "contain", "none"}
	overflowNames   = []string{"visible", "hidden", "clip", "scroll", "auto"}
)

// directionUnset holds the place of a direction no declaration set: no
// identifier is empty, so nothing parses to it.
const directionUnset = ""

// enumInto parses one of longhand p's keywords.
//
//go:noinline
func enumInto[T ~uint8](p Prop) propDef {
	get := fieldOf[T](p)
	return propDef{setOf(p), func(ts []token, _ *ctx, v *Values) bool {
		k, ok := keywordOf[T](components(ts), keywords[p])
		if ok {
			*get(v) = k
		}
		return ok
	}}
}

// flagInto parses one of longhand p's two keywords, the second meaning
// true.
//
//go:noinline
func flagInto(p Prop) propDef {
	get := fieldOf[bool](p)
	return propDef{setOf(p), func(ts []token, _ *ctx, v *Values) bool {
		k, ok := keywordOf[uint8](components(ts), keywords[p])
		if ok {
			*get(v) = k != 0
		}
		return ok
	}}
}

// keywordOf finds the single identifier comps holds in names.
func keywordOf[E ~uint8](comps [][]token, names []string) (E, bool) {
	s, ok := identOf(comps)
	if !ok {
		return 0, false
	}
	return keywordNamed[E](s, names)
}

// keywordNamed is the value names spells s: s's index there.
func keywordNamed[E ~uint8](s string, names []string) (E, bool) {
	i := slices.Index(names, s)
	if i < 0 || i > math.MaxUint8 {
		return 0, false
	}
	return E(i), true
}

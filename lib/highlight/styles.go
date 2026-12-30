package highlight

// broader is GtkSourceView's def.lang style map: the style whose look one
// without a look of its own takes (def:decimal that of def:number, and that of
// def:constant), "" for none. Those of markup and of differences have one too,
// so that a scheme without them still sets their parts apart.
func broader(class string) string {
	switch class {
	case StyleShebang, StyleDocComment:
		return StyleComment
	case StyleChar, StyleString, StyleNumber, StyleSpecialConst:
		return StyleConstant
	case StyleFloat, StyleDecimal, StyleBaseN, StyleComplex:
		return StyleNumber
	case StyleBoolean:
		return StyleSpecialConst
	case StyleFunction, StyleBuiltin:
		return StyleIdentifier
	case StyleOperator, StyleKeyword, StyleListMarker, StyleQuoteMarker, StyleBreak:
		return StyleStatement
	case StyleReserved, StyleDeleted:
		return StyleError
	case StyleUnderlined, StyleLinkDest:
		return StyleNetAddress
	case StyleHeading:
		return StyleKeyword
	case StyleInlineCode:
		return StylePreformatted
	case StylePreformatted:
		return StyleString
	case StyleLinkText:
		return StyleUnderlined
	case StyleInserted:
		return StyleType
	}
	return ""
}

// Nearest is the look for class, following the def.lang map to the nearest
// style that looks has; false when none is styled.
func Nearest[T any](looks map[string]T, class string) (T, bool) {
	for ; class != ""; class = broader(class) {
		if look, ok := looks[class]; ok {
			return look, true
		}
	}
	var none T
	return none, false
}

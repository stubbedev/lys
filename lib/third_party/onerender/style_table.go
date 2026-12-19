package onerender

// TableStyle holds the computed table properties (CSS 2.2 chapter 17,
// CSS Tables 3). Border-collapse, border-spacing, caption-side and
// empty-cells are inherited; table-layout is not.
type TableStyle struct {
	// Collapse is border-collapse: collapse.
	Collapse bool
	// Fixed is table-layout: fixed.
	Fixed bool
	// CaptionBottom is caption-side: bottom.
	CaptionBottom bool
	// EmptyCellsHide is empty-cells: hide.
	EmptyCellsHide bool
	// SpacingH and SpacingV are border-spacing in px, horizontal and
	// vertical.
	SpacingH, SpacingV float64
}

// inheritFrom copies the inherited table properties of p.
func (t *TableStyle) inheritFrom(p *TableStyle) {
	t.Collapse, t.CaptionBottom, t.EmptyCellsHide = p.Collapse, p.CaptionBottom, p.EmptyCellsHide
	t.SpacingH, t.SpacingV = p.SpacingH, p.SpacingV
}

// parseTableStyle reads the table properties from computed values; get
// returns the computed text of a property and px returns the computed text of a property with font-relative
// lengths turned into px.
func parseTableStyle(st *Style, get func(string) string, px func(string) string) {
	t := &st.Table
	t.Collapse = get("border-collapse") == "collapse"
	t.Fixed = get("table-layout") == "fixed"
	switch get("caption-side") {
	case "bottom", "block-end":
		t.CaptionBottom = true
	}
	t.EmptyCellsHide = get("empty-cells") == "hide"
	var fBuf [4]string
	f := appendSpaces(fBuf[:0], px("border-spacing"))
	switch len(f) {
	case 1:
		v := nonNegPx(f[0])
		t.SpacingH, t.SpacingV = v, v
	case 2:
		t.SpacingH, t.SpacingV = nonNegPx(f[0]), nonNegPx(f[1])
	}
}

func nonNegPx(s string) float64 {
	v := pxOr(s, 0)
	if v < 0 {
		return 0
	}
	return v
}

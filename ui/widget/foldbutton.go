package widget

// FoldButton is the line that shows or hides what stands under it: a
// chevron before its content, to the right while that is folded and down
// while it shows.
type FoldButton struct {
	// Button is the widget to show; the content's click is its to handle.
	Button  *Button
	chevron *Symbol
}

// NewFoldButton heads something folded or not with content, gap after a
// chevron px in size.
func NewFoldButton(content Widget, gap int, px float64, folded bool) *FoldButton {
	chevron := NewSymbol(SymbolChevronRight, int(roundHalfUp(px)))
	inner := NewBox(Row, gap, 0)
	inner.AppendAligned(chevron, false, AlignCenter)
	inner.AppendAligned(content, true, AlignCenter)
	b := &FoldButton{Button: NewButton(inner, 0, 0), chevron: chevron}
	b.SetFolded(folded)
	return b
}

// SetFolded turns the chevron and tells assistive technology.
func (b *FoldButton) SetFolded(folded bool) {
	kind, x := SymbolChevronDown, ExpansionExpanded
	if folded {
		kind, x = SymbolChevronRight, ExpansionCollapsed
	}
	b.chevron.SetKind(kind)
	b.Button.SetAccessibleExpansion(x)
}

package widget

import "github.com/stubbedev/lys/lib/render"

// tooltipTextPx is a tooltip's text size at scale 1.
const tooltipTextPx = 12

// NewTooltipCard is a tooltip's card: text in the small size on the
// primary fill. It styles as the `tooltip` element.
func NewTooltipCard(face render.Font, text string) *Box {
	return tooltipCard(NewLabel(TextFace{Font: requireFace("widget.NewTooltipCard", face), Px: lengths().PxF(tooltipTextPx)}, text, 0))
}

// NewMarkupTooltipCard is NewTooltipCard over markup, rich text.
func NewMarkupTooltipCard(face render.Font, markup string) *Box {
	return tooltipCard(NewRichLabel(TextFace{Font: requireFace("widget.NewMarkupTooltipCard", face), Px: lengths().PxF(tooltipTextPx)}, markup, 0))
}

func tooltipCard(label Widget) *Box {
	card := NewBox(Row, 0, 0)
	card.SetElement("tooltip")
	card.Append(label, false)
	return card
}

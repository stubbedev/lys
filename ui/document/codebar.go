package document

import (
	"math"
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// chipStrength is how much of the text's color, of 255, tints the ground
// of inline code.
const chipStrength = 26

// chip is the ground of inline code: the text's color, faint; none
// unless the view sets inline code on one.
func (p *page) chip() render.Color {
	if !p.chips {
		return 0
	}
	return widget.Current().Text.Scale(chipStrength)
}

// onChips is runs with the inline code in them on the chip's ground.
func (p *page) onChips(runs []widget.MarkupRun) []widget.MarkupRun {
	if p.m.chip == 0 || !slices.ContainsFunc(runs, isCodeSpan) {
		return runs
	}
	out := slices.Clone(runs)
	for i := range out {
		if isCodeSpan(out[i]) {
			out[i].Style.Background = p.m.chip
		}
	}
	return out
}

func isCodeSpan(r widget.MarkupRun) bool { return r.Style.Family == css.Monospace }

// CodeBar is the strip over each block of code: its language, and a
// button showing Icon, named Name, that hands Run the code.
type CodeBar struct {
	Icon, Name string
	Run        func(code string)
}

// strip is the code bar over a block in language, whose button hands on
// source.
func (p *page) strip(language, source string) (*widget.Box, *widget.Button) {
	small := math.Round(p.px * 0.85)
	b := widget.NewBox(widget.Row, 0, 0)
	b.AddClass(p.class + "-code-bar")
	name := widget.NewLabel(widget.TextFace{Font: p.font, Px: small}, language, 0)
	name.SetEllipsize(widget.EllipsizeEnd)
	b.AppendAligned(name, true, widget.AlignCenter)
	button := widget.NewButton(widget.NewThemeIcon(p.codeBar.Icon, int(small)), int(math.Round(p.px/4)), plateRadius)
	button.AddClass(p.class + "-code-button")
	button.SetAccessibleName(p.codeBar.Name)
	button.SetTooltip(p.codeBar.Name)
	button.OnClick = func() { p.codeBar.Run(source) }
	b.AppendAligned(button, false, widget.AlignCenter)
	p.leaveFocus(b, name, button)
	return b, button
}

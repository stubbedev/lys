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

// barScale is the size of what a code bar shows against the text's.
const barScale = 0.85

// CodeBar is the strip over each block of code: its language, and a
// button showing Icon, named Name, that hands Run the code. A block in no
// language has the button alone, in its corner.
type CodeBar struct {
	Icon, Name string
	Run        func(code string)
}

// strip is the code bar over a block in language, whose button hands on
// source.
func (p *page) strip(language, source string) (*widget.Box, *widget.Button) {
	b := widget.NewBox(widget.Row, 0, 0)
	b.AddClass(p.class + "-code-bar")
	pad := p.platePad()
	b.SetPadding(render.Insets{Top: pad / 2, Right: pad, Bottom: 0, Left: pad})
	name := widget.NewLabel(widget.TextFace{Font: p.font, Px: math.Round(p.px * barScale)}, language, 0)
	name.SetEllipsize(widget.EllipsizeEnd)
	b.AppendAligned(name, true, widget.AlignCenter)
	button := p.copyButton(source)
	b.AppendAligned(button, false, widget.AlignCenter)
	p.leaveFocus(b, name)
	return b, button
}

// copyButton hands on source.
func (p *page) copyButton(source string) *widget.Button {
	button := p.iconButton(p.codeBar.Icon, p.codeBar.Name, func() { p.codeBar.Run(source) })
	button.AddClass(p.class + "-code-button")
	return button
}

// iconButton is a small button that shows icon and goes by name.
func (p *page) iconButton(icon, name string, do func()) *widget.Button {
	button := widget.NewButton(widget.NewThemeIcon(icon, int(math.Round(p.px*barScale))), int(math.Round(p.px/4)), plateRadius)
	button.SetAccessibleName(name)
	button.SetTooltip(name)
	button.OnClick = do
	p.leaveFocus(button)
	return button
}

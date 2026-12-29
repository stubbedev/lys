package widgets

import (
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// LinkRow is where the address of a link in a widget.BlockEditor is typed:
// Enter links the text selected there to it, Esc goes back to the text. It is
// out of sight until Ask.
type LinkRow struct {
	*widget.Box
	Entry   *widget.Entry
	Problem *widget.Label
	Unlink  *widget.Button
	// OnShown runs once the row came or went.
	OnShown func()

	text      *widget.BlockEditor
	focus     func(widget.Widget)
	ateEscape bool
}

// NewLinkRow is the row of the links in text; focus puts the keyboard in a
// widget.
func NewLinkRow(m Metrics, text *widget.BlockEditor, focus func(widget.Widget)) *LinkRow {
	body, word := m.Face(styling.Body), shelllocale.T
	r := &LinkRow{Box: widget.NewBox(widget.Row, m.Space(tokens.SpaceSM), 0), text: text, focus: focus}
	r.AddClass("link-row")
	label := widget.NewLabel(body, word("blocks-link-address"), 0)
	label.AddClass(css.DimLabel)
	r.Entry = widget.NewEntry(body, 0)
	r.Entry.SetAccessibleName(word("blocks-link-address"))
	r.Entry.SetPlaceholder(word("blocks-link-placeholder"))
	r.Entry.OnChanged = func(string) { r.Problem.SetText("") }
	r.Problem = widget.NewLabel(m.Face(styling.Caption), "", 0)
	r.Problem.AddClass("problem")
	r.Unlink = widget.NewButton(widget.NewLabel(body, word("blocks-unlink"), 0), 0, 0)
	r.Unlink.AddClass(css.Flat)
	r.Unlink.OnClick = func() { r.link(richtext.Link{}) }
	apply := widget.NewButton(widget.NewLabel(body, word("blocks-link-apply"), 0), 0, 0)
	apply.AddClass(css.SuggestedAction)
	apply.OnClick = r.apply
	end := widget.NewButton(m.Icon(symbolic.Close), 0, 0)
	end.AddClass(css.Flat, css.Icon)
	end.SetTooltip(word("blocks-link-cancel"))
	end.SetAccessibleName(word("blocks-link-cancel"))
	end.OnClick = r.Close
	r.AppendAligned(label, false, widget.AlignCenter)
	r.AppendAligned(r.Entry, true, widget.AlignCenter)
	r.AppendAligned(r.Problem, false, widget.AlignCenter)
	r.AppendAligned(r.Unlink, false, widget.AlignCenter)
	r.AppendAligned(apply, false, widget.AlignCenter)
	r.AppendAligned(end, false, widget.AlignCenter)
	r.SetVisible(false)
	return r
}

// Ask shows the row with the link at the caret, or with none, and the keyboard
// in it.
func (r *LinkRow) Ask() {
	l, linked := r.text.Link()
	r.Entry.SetText(l.String())
	r.Problem.SetText("")
	r.Unlink.SetVisible(linked)
	r.show(true)
	r.focus(r.Entry)
}

// Close hides the row and goes back to the text.
func (r *LinkRow) Close() {
	r.show(false)
	r.focus(r.text)
}

func (r *LinkRow) show(on bool) {
	r.SetVisible(on)
	if r.OnShown != nil {
		r.OnShown()
	}
}

func (r *LinkRow) link(l richtext.Link) {
	r.text.SetLink(l)
	r.Close()
}

// apply links the text to the address typed, unlinks it for none, and says so
// of one that does not read.
func (r *LinkRow) apply() {
	if r.Entry.Text() == "" {
		r.link(richtext.Link{})
		return
	}
	l, err := richtext.ParseLink(r.Entry.Text())
	if err != nil {
		r.Problem.SetText(shelllocale.T("blocks-link-invalid"))
		return
	}
	r.link(l)
}

// InterceptKey implements widget.KeyInterceptor.
func (r *LinkRow) InterceptKey(_ widget.Widget, a widget.KeyAction, _ widget.Mods) bool {
	switch a {
	case widget.KeyEnter:
		r.apply()
		return true
	case widget.KeyDismiss:
		r.ateEscape = true
		r.Close()
		return true
	}
	return false
}

// TookEscape reports, once, an Esc that closed the row.
func (r *LinkRow) TookEscape() bool {
	took := r.ateEscape
	r.ateEscape = false
	return took
}

package client

import (
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const (
	linkIcon     = symbolic.Link
	headingIcon  = symbolic.Type
	bulletsIcon  = symbolic.List
	numberedIcon = symbolic.ListOrdered
)

// markTool is a toolbar button switching a mark: the letter it shows,
// set in the mark, and its tooltip.
type markTool struct {
	mark   richtext.Marks
	markup string
	action composerAction
}

// kindTool is a toolbar button making lines a kind of block: its icon and
// its tooltip.
type kindTool struct {
	kind richtext.Kind
	icon string
	tip  string
}

var (
	boldKeys      = composerAction{"mail-format-bold", []keymap.Chord{keymap.Ctrl('b')}, func(m *composer) { m.toggleMarks(richtext.Bold) }}
	italicKeys    = composerAction{"mail-format-italic", []keymap.Chord{keymap.Ctrl('i')}, func(m *composer) { m.toggleMarks(richtext.Italic) }}
	underlineKeys = composerAction{"mail-format-underline", []keymap.Chord{keymap.Ctrl('u')}, func(m *composer) { m.toggleMarks(richtext.Underline) }}
	linkKeys      = composerAction{"mail-format-link", []keymap.Chord{keymap.Ctrl('k')}, (*composer).askLink}
)

var markTools = [...]markTool{
	{richtext.Bold, "<b>B</b>", boldKeys},
	{richtext.Italic, "<i>I</i>", italicKeys},
	{richtext.Underline, "<u>U</u>", underlineKeys},
}

var kindTools = [...]kindTool{
	{kind: richtext.Heading2, icon: headingIcon, tip: "mail-format-heading"},
	{kind: richtext.Bullet, icon: bulletsIcon, tip: "mail-format-bullets"},
	{kind: richtext.Numbered, icon: numberedIcon, tip: "mail-format-numbered"},
}

// formatting is the toolbar over the message's text, which shows the
// style at the caret and sets it, and the row a link's address is
// typed in.
type formatting struct {
	bar     *widget.Box
	marks   []markToggle
	kinds   []kindToggle
	quote   *widget.ToggleButton
	link    *widget.ToggleButton
	linkRow *linkRow
	// picture puts pictures in the text; attach attaches the picture
	// selected in its place, shown while one is.
	picture *widget.Button
	attach  *widget.Button
}

// markToggle is a toolbar toggle on while the text at the caret has
// its mark.
type markToggle struct {
	mark richtext.Marks
	*widget.ToggleButton
}

// kindToggle is a toolbar toggle on while the lines at the caret are
// its kind.
type kindToggle struct {
	kind richtext.Kind
	*widget.ToggleButton
}

// linkRow is where the address of a link is typed: Enter links the
// text to it, Esc goes back to the text.
type linkRow struct {
	*widget.Box
	entry     *widget.Entry
	problem   *widget.Label
	unlink    *widget.Button
	apply     func()
	dismiss   func()
	ateEscape bool
}

func (r *linkRow) InterceptKey(_ widget.Widget, a widget.KeyAction, _ widget.Mods) bool {
	switch a {
	case widget.KeyEnter:
		r.apply()
		return true
	case widget.KeyDismiss:
		r.ateEscape = true
		r.dismiss()
		return true
	}
	return false
}

// tookEscape reports, once, an Esc that closed the row.
func (r *linkRow) tookEscape() bool {
	took := r.ateEscape
	r.ateEscape = false
	return took
}

// toolButton is a toolbar toggle showing content, which leaves the
// keyboard in the text.
func (m *composer) toolButton(content widget.Widget, tip string, do func()) *widget.ToggleButton {
	b := widget.NewToggleButton(content, 0, 0)
	b.AddClass(css.Flat, css.Icon, "mail-compose-tool")
	b.SetTooltip(tip)
	b.SetAccessibleName(tip)
	b.SetFocusOnClick(false)
	b.OnClick = func() {
		do()
		m.syncFormat()
	}
	return b
}

func (m *composer) glyph(markup string) widget.Widget {
	l := widget.NewRichLabel(m.cfg.Face(styling.Body), markup, 0)
	l.SetVariants(m.variants())
	return l
}

// formatBar builds the toolbar and the link row.
func (m *composer) formatBar() *formatting {
	t := locale.T()
	f := &formatting{
		bar:   widget.NewBox(widget.Row, m.cfg.Space(tokens.SpaceXS), 0),
		marks: make([]markToggle, len(markTools)),
		kinds: make([]kindToggle, len(kindTools)),
	}
	f.bar.AddClass("mail-compose-format")
	f.bar.SetAccessibleName(t.Get("mail-format"))
	for i, tool := range markTools {
		f.marks[i] = markToggle{tool.mark, m.toolButton(m.glyph(tool.markup), tool.action.tooltip(), func() { tool.action.do(m) })}
		f.bar.AppendAligned(f.marks[i], false, widget.AlignCenter)
	}
	f.link = m.toolButton(m.cfg.Icon(linkIcon), linkKeys.tooltip(), m.askLink)
	f.bar.AppendAligned(f.link, false, widget.AlignCenter)
	for i, tool := range kindTools {
		f.kinds[i] = kindToggle{tool.kind, m.toolButton(m.cfg.Icon(tool.icon), t.Get(tool.tip), func() { m.text.ToggleKind(tool.kind) })}
		f.bar.AppendAligned(f.kinds[i], false, widget.AlignCenter)
	}
	f.quote = m.toolButton(m.glyph("<b>“</b>"), t.Get("mail-format-quote"), m.text.ToggleQuote)
	f.bar.AppendAligned(f.quote, false, widget.AlignCenter)
	f.picture = m.toolAction(m.cfg.Icon(pictureIcon), t.Get("mail-format-picture"), m.choosePictures)
	f.bar.AppendAligned(f.picture, false, widget.AlignCenter)
	f.attach = m.toolAction(m.cfg.Icon(attachIcon), t.Get("mail-format-picture-attach"), m.attachSelected)
	f.bar.AppendAligned(f.attach, false, widget.AlignCenter)
	f.linkRow = m.newLinkRow()
	return f
}

// toolAction is a toolbar button doing do, which leaves the keyboard
// in the text.
func (m *composer) toolAction(content widget.Widget, tip string, do func()) *widget.Button {
	b := widget.NewButton(content, 0, 0)
	b.AddClass(css.Flat, css.Icon, "mail-compose-tool")
	b.SetTooltip(tip)
	b.SetAccessibleName(tip)
	b.SetFocusOnClick(false)
	b.OnClick = do
	return b
}

func (m *composer) newLinkRow() *linkRow {
	t := locale.T()
	body := m.cfg.Face(styling.Body)
	r := &linkRow{Box: widget.NewBox(widget.Row, m.cfg.Space(tokens.SpaceSM), 0), apply: m.applyLink, dismiss: m.closeLink}
	r.AddClass("mail-compose-row", "mail-compose-link")
	r.SetPadding(m.rowPadding())
	label := widget.NewLabel(body, t.Get("mail-format-link-address"), 0)
	label.AddClass(css.DimLabel)
	r.entry = widget.NewEntry(body, 0)
	r.entry.AddClass("mail-compose-field")
	r.entry.SetAccessibleName(t.Get("mail-format-link-address"))
	r.entry.SetPlaceholder(t.Get("mail-format-link-placeholder"))
	r.entry.OnChanged = func(string) { r.problem.SetText("") }
	r.problem = widget.NewLabel(m.cfg.Face(styling.Caption), "", 0)
	r.problem.AddClass("mail-compose-link-problem")
	apply := widget.NewButton(widget.NewLabel(body, t.Get("mail-format-link-apply"), 0), 0, 0)
	apply.AddClass(css.SuggestedAction)
	apply.OnClick = m.applyLink
	r.unlink = widget.NewButton(widget.NewLabel(body, t.Get("mail-format-unlink"), 0), 0, 0)
	r.unlink.AddClass(css.Flat)
	r.unlink.OnClick = func() { m.setLink(richtext.Link{}) }
	r.AppendAligned(label, false, widget.AlignCenter)
	r.AppendAligned(r.entry, true, widget.AlignCenter)
	r.AppendAligned(r.problem, false, widget.AlignCenter)
	r.AppendAligned(r.unlink, false, widget.AlignCenter)
	r.AppendAligned(apply, false, widget.AlignCenter)
	r.AppendAligned(m.iconButton(symbolic.Close, t.Get("mail-close"), t.Get("mail-close"), m.closeLink), false, widget.AlignCenter)
	r.SetVisible(false)
	return r
}

// toggleMarks switches marks on the selection, or on what is typed
// next, and shows it on the toolbar.
func (m *composer) toggleMarks(marks richtext.Marks) {
	m.text.ToggleMarks(marks)
	m.syncFormat()
}

// syncFormat shows the style at the caret on the toolbar.
func (m *composer) syncFormat() {
	f := m.format
	marks := m.text.Marks()
	for _, t := range f.marks {
		t.SetActive(marks.Has(t.mark))
	}
	f.quote.SetActive(m.text.Quoted())
	kind, uniform := m.text.Kind()
	for _, t := range f.kinds {
		t.SetActive(uniform && kind == t.kind)
	}
	_, linked := m.text.Link()
	f.link.SetActive(linked || f.linkRow.Visible())
	_, picked := m.text.SelectedPicture()
	f.attach.SetVisible(picked)
}

// askLink opens the link row on the link at the caret, or an empty one.
func (m *composer) askLink() {
	r := m.format.linkRow
	l, linked := m.text.Link()
	r.entry.SetText(l.String())
	r.problem.SetText("")
	r.unlink.SetVisible(linked)
	r.SetVisible(true)
	m.syncFormat()
	m.focus(r.entry)
}

// applyLink links the text to the address typed, unlinks it for none,
// and says so where an address does not read.
func (m *composer) applyLink() {
	r := m.format.linkRow
	if r.entry.Text() == "" {
		m.setLink(richtext.Link{})
		return
	}
	l, err := richtext.ParseLink(r.entry.Text())
	if err != nil {
		m.cfg.Log.Printf("mail: compose: %v", err)
		r.problem.SetText(locale.T().Get("mail-format-link-invalid"))
		return
	}
	m.setLink(l)
}

func (m *composer) setLink(l richtext.Link) {
	m.text.SetLink(l)
	m.closeLink()
}

// closeLink hides the link row and goes back to the text.
func (m *composer) closeLink() {
	m.format.linkRow.SetVisible(false)
	m.syncFormat()
	m.focus(m.text)
}

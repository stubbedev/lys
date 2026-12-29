package editing

import (
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// FindBar finds words in a note, and puts others in their place. It is out of
// sight until Open or OpenReplace.
type FindBar struct {
	*widget.Box
	Query, With *widget.Entry

	text    *widget.BlockEditor
	focus   func(widget.Widget)
	count   *widget.Label
	replace *widget.Box
}

func newFindBar(m widgets.Metrics, text *widget.BlockEditor, focus func(widget.Widget)) *FindBar {
	t := locale.T()
	b := &FindBar{Box: widget.NewBox(widget.Column, m.Space(tokens.Space2XS), 0), text: text, focus: focus}
	b.AddClass("note-find")
	field := func(name string) *widget.Entry {
		e := widget.NewEntry(m.Face(styling.Body), 0)
		e.SetAccessibleName(t.Get(name))
		e.SetPlaceholder(t.Get(name))
		return e
	}
	button := func(icon, name string, do func()) *widget.Button {
		w := widget.NewButton(m.Icon(icon), 0, 0)
		w.AddClass(css.Ghost, css.Icon, css.Small)
		w.SetTooltip(t.Get(name))
		w.SetAccessibleName(t.Get(name))
		w.SetFocusOnClick(false)
		w.OnClick = do
		return w
	}
	worded := func(name string, do func()) *widget.Button {
		w := widget.NewButton(widget.NewLabel(m.Face(styling.Body), t.Get(name), 0), 0, 0)
		w.AddClass(css.Ghost, css.Small)
		w.SetFocusOnClick(false)
		w.OnClick = do
		return w
	}
	line := func(of ...widget.Widget) *widget.Box {
		row := widget.NewBox(widget.Row, m.Space(tokens.SpaceXS), 0)
		for i, w := range of {
			row.AppendAligned(w, i == 0, widget.AlignCenter)
		}
		return row
	}
	b.Query, b.With = field("notes-find-here"), field("notes-replace-with")
	b.Query.OnChanged = func(string) { b.find(widget.FindHere) }
	b.count = widget.NewLabel(m.Face(styling.Caption), "", 0)
	b.count.AddClass(css.Caption, css.DimLabel, css.Numeric)
	b.replace = line(b.With, worded("notes-replace", b.swap), worded("notes-replace-all", b.swapAll))
	b.replace.SetVisible(false)
	b.Append(line(b.Query, b.count,
		button(symbolic.ChevronUp, "notes-find-previous", func() { b.find(widget.FindPrevious) }),
		button(symbolic.ChevronDown, "notes-find-next", func() { b.find(widget.FindNext) }),
		button(symbolic.Close, "notes-find-close", b.Close),
	), false)
	b.Append(b.replace, false)
	b.SetVisible(false)
	return b
}

// Open shows the bar with what is selected to find, and the keyboard in it.
func (b *FindBar) Open() {
	b.SetVisible(true)
	if picked, ok := b.text.SelectedText(); ok && len(picked) <= maxPicked {
		b.Query.SetText(picked)
	}
	b.Query.SelectAll()
	b.focus(b.Query)
	b.find(widget.FindHere)
}

// maxPicked is the longest selection, in bytes, that is taken to be what is
// looked for.
const maxPicked = 200

// OpenReplace is Open with the field for what is to stand there instead.
func (b *FindBar) OpenReplace() {
	b.replace.SetVisible(true)
	b.Open()
}

// Close hides the bar and goes back to the text, at what was found.
func (b *FindBar) Close() {
	b.SetVisible(false)
	b.replace.SetVisible(false)
	b.text.SetSought("")
	b.focus(b.text)
}

// Look finds query from the beginning, without taking the keyboard.
func (b *FindBar) Look(query string) {
	b.SetVisible(true)
	b.text.SetCaret(0)
	b.Query.SetText(query)
}

func (b *FindBar) find(dir widget.FindDirection) {
	b.text.SetSought(b.Query.Text())
	b.tell(b.text.Find(b.Query.Text(), dir))
}

func (b *FindBar) tell(which, of int) {
	text := ""
	switch {
	case of > 0:
		text = locale.T().Get("notes-find-match", i18n.Int("match", int64(which)), i18n.Int("matches", int64(of)))
	case b.Query.Text() != "":
		text = locale.T().Get("notes-find-none")
	}
	b.count.SetText(text)
}

func (b *FindBar) swap() { b.tell(b.text.ReplaceFound(b.Query.Text(), b.With.Text())) }

func (b *FindBar) swapAll() {
	n := b.text.ReplaceAllFound(b.Query.Text(), b.With.Text())
	b.count.SetText(locale.T().Get("notes-replaced", i18n.Int("count", int64(n))))
}

// InterceptKey implements widget.KeyInterceptor: Enter goes on to the next
// match, or in the other field puts what it has there, and Shift goes back.
func (b *FindBar) InterceptKey(at widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	switch {
	case a == widget.KeyDismiss:
		b.Close()
	case a != widget.KeyEnter:
		return false
	case at == widget.Widget(b.With):
		b.swap()
	case mods&widget.ModShift != 0:
		b.find(widget.FindPrevious)
	default:
		b.find(widget.FindNext)
	}
	return true
}

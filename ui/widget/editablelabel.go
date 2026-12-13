package widget

import (
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/widget/css"
)

// EditableLabel is a label that edits in place (GTK EditableLabel):
// at rest it paints as plain text - the entry flat, read-only, caret
// hidden; a click or Enter starts editing with the text selected; Enter
// or losing focus commits, Escape reverts. It is the entry throughout,
// so editing inherits every Entry behavior (selection, undo, IME) and
// focus never has to move between two widgets.
type EditableLabel struct {
	*Entry
	editing bool
	before  string

	// OnChanged fires when an edit committed a different text.
	OnChanged func(text string)
}

// NewEditableLabel returns a resting label showing s.
func NewEditableLabel(face render.Font, sizePx float64, color render.Color, s string) *EditableLabel {
	l := &EditableLabel{Entry: NewEntry(face, sizePx, color)}
	l.SetElement("editablelabel")
	l.SetText(s)
	l.OnActivate = func(string) { l.CommitEditing() }
	l.OnEscape = func() bool {
		if !l.editing {
			return false
		}
		l.CancelEditing()
		return true
	}
	l.SetOnFocusChanged(func(focused bool) {
		if !focused {
			l.CommitEditing()
		}
	})
	l.rest()
	return l
}

// Editing reports whether the label is in edit mode.
func (l *EditableLabel) Editing() bool { return l.editing }

// StartEditing enters edit mode with the whole text selected.
func (l *EditableLabel) StartEditing() {
	if l.editing || !IsEnabled(l) {
		return
	}
	l.editing = true
	l.before = l.Text()
	l.RemoveClass(css.Flat)
	l.caretHidden = false
	l.SetReadOnly(false)
	l.SelectAll()
}

// CommitEditing leaves edit mode keeping the edit, firing OnChanged
// when the text differs from before.
func (l *EditableLabel) CommitEditing() {
	if !l.editing {
		return
	}
	l.editing = false
	l.rest()
	if l.Text() != l.before && l.OnChanged != nil {
		l.OnChanged(l.Text())
	}
}

// CancelEditing leaves edit mode restoring the text from before.
func (l *EditableLabel) CancelEditing() {
	if !l.editing {
		return
	}
	l.editing = false
	l.SetText(l.before)
	l.rest()
}

// rest applies the resting look.
func (l *EditableLabel) rest() {
	l.AddClass(css.Flat)
	l.caretHidden = true
	l.SetReadOnly(true)
	l.anchor = l.cursor
}

// ClickAt starts editing at rest; while editing it places the caret.
func (l *EditableLabel) ClickAt(p Point) {
	if !l.editing {
		l.StartEditing()
		return
	}
	l.Entry.ClickAt(p)
}

// KeyAction starts editing on Enter at rest; while editing every key
// is the entry's.
func (l *EditableLabel) KeyAction(a KeyAction, mods Mods) {
	if !l.editing {
		if a == KeyEnter {
			l.StartEditing()
		}
		return
	}
	l.Entry.KeyAction(a, mods)
}

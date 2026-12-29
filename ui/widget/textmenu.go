package widget

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/transfer"
)

// ClipboardHost is a SurfaceHost that reaches the seat's clipboard: the
// text menu's Cut, Copy and Paste act through it, and stay disabled
// under a host that is no ClipboardHost or reports no clipboard.
type ClipboardHost interface {
	Clipboard() (TextClipboard, bool)
}

// TextClipboard is the seat's clipboard as the text menu reaches it.
type TextClipboard interface {
	// CopyText puts s on the clipboard and reports whether it landed;
	// a failure goes to the host's error report.
	CopyText(s string) bool
	// CopyContent is CopyText for a selection that holds more than text.
	CopyContent(c transfer.Content) bool
	// PasteText reads the clipboard's text and hands it to paste on the
	// loop goroutine; a read that fails goes to the host's error report
	// and never to paste.
	PasteText(paste func(string))
	// PasteContent reads the best of what p takes and hands it to p, as
	// PasteText does text.
	PasteContent(p ContentPaster)
	// Holds reports whether the clipboard offers one of mimes.
	Holds(mimes []string) bool
}

// ContentCopier is a widget whose selection copies as more than text:
// SelectedContent is the selection in every type it has, false for none.
type ContentCopier interface {
	SelectedContent() (transfer.Content, bool)
}

// CopySelection puts what t has selected on clip, everything it copies as
// where that is more than text, and reports whether it landed there.
func CopySelection(t SelectedTexter, clip TextClipboard) bool {
	if c, ok := t.(ContentCopier); ok {
		content, ok := c.SelectedContent()
		return ok && clip.CopyContent(content)
	}
	text, ok := t.SelectedText()
	return ok && clip.CopyText(text)
}

// TextMenuTarget is a text surface the standard text menu acts on: its
// selected text and select-all. A view gets Copy and Select All; an
// editable Entry or TextArea gets Undo, Redo, Cut, Paste and Delete
// too. A surface takes the menu by implementing ContextMenuOpener with
// OpenTextMenu.
type TextMenuTarget interface {
	Widget
	SelectedTexter
	SelectAller
}

type textEditor interface {
	TextMenuTarget
	TextInserter
	Undoer
	Delete()
	editable() bool
	selectionActive() bool
	undoPending() (undo, redo bool)
}

// OpenTextMenu opens t's standard text menu at the pointer's pixel at,
// labelled in face: Cut, Copy and Paste through the host's clipboard,
// each row enabled exactly when its command applies, then the rows of more
// under a rule.
func OpenTextMenu(t TextMenuTarget, face render.Font, at Point, more ...MenuItem) {
	clip, _ := clipboardOf(t, "widget.OpenTextMenu")
	items := textMenuItems(t, clip)
	if len(more) > 0 {
		items = append(append(items, MenuSeparator()), more...)
	}
	OpenContextMenuAt(t, face, at, items)
}

// clipboardOf is the clipboard the host of w's tree reaches, false for
// none.
func clipboardOf(w Widget, what string) (TextClipboard, bool) {
	h, ok := hostOf(w, what).(ClipboardHost)
	if !ok {
		return nil, false
	}
	clip, ok := h.Clipboard()
	if !ok {
		return nil, false
	}
	return clip, true
}

func textMenuItems(t TextMenuTarget, clip TextClipboard) []MenuItem {
	_, copyable := t.SelectedText()
	copyItem := MenuItem{
		Label: Tr("Copy"), Accel: EditCopy.accel(),
		Disabled: !copyable || clip == nil, OnClick: func() { CopySelection(t, clip) },
	}
	selectAll := MenuItem{
		Label: Tr("Select All"), Accel: EditSelectAll.accel(),
		Disabled: holdsNoText(t), OnClick: t.SelectAll,
	}
	ed, ok := t.(textEditor)
	if !ok || !ed.editable() {
		return []MenuItem{copyItem, selectAll}
	}
	undo, redo := ed.undoPending()
	mimes, paste := transfer.TextMimes(), func() { clip.PasteText(ed.Insert) }
	if p, ok := t.(ContentPaster); ok {
		mimes, paste = p.PasteMimes(), func() { clip.PasteContent(p) }
	}
	return []MenuItem{
		{
			Label: Tr("Undo"), Accel: EditUndo.accel(),
			Disabled: !undo, OnClick: func() { ed.Undo() },
		},
		{
			Label: Tr("Redo"), Accel: EditRedo.accel(),
			Disabled: !redo, OnClick: func() { ed.Redo() },
		},
		MenuSeparator(),
		{
			Label: Tr("Cut"), Accel: EditCut.accel(),
			Disabled: copyItem.Disabled, OnClick: func() {
				if CopySelection(t, clip) {
					ed.Delete()
				}
			},
		},
		copyItem,
		{
			Label: Tr("Paste"), Accel: EditPaste.accel(),
			Disabled: clip == nil || !clip.Holds(mimes), OnClick: paste,
		},
		{
			Label: Tr("Delete"), Accel: AccelLabel(keySymOf(KeyDelete), 0),
			Disabled: !ed.selectionActive(), OnClick: ed.Delete,
		},
		MenuSeparator(),
		selectAll,
	}
}

func holdsNoText(w Widget) bool {
	t, ok := w.(textHolder)
	return ok && !t.hasTextContent()
}

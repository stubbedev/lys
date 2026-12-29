package widget

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// SelectedContent implements ContentCopier: the selection as Markdown, as HTML
// and as plain text.
func (e *BlockEditor) SelectedContent() (transfer.Content, bool) {
	start, end := e.Selection()
	if start == end {
		return transfer.Content{}, false
	}
	part := e.doc.Slice(start, end)
	return transfer.Merge(transfer.Bytes(mediatype.Markdown, []byte(part.Markdown())), transfer.HTML(part.HTML(), part.Plain())), true
}

// PasteMimes implements ContentPaster: formatted text first, then a picture
// where the application takes one, then plain text.
func (e *BlockEditor) PasteMimes() []string {
	mimes := []string{mediatype.Markdown, mediatype.HTML}
	if e.OnPastePicture != nil {
		mimes = append(mimes, transfer.ImageMimes()...)
	}
	return append(mimes, transfer.TextMimes()...)
}

// PasteContent implements ContentPaster: Markdown and HTML paste formatted, a
// picture goes to OnPastePicture and any other text pastes plain, but a link
// alone, which links the selection or itself.
func (e *BlockEditor) PasteContent(mime string, data []byte) {
	switch {
	case !e.editable():
	case mime == mediatype.Markdown:
		e.InsertDocument(richtext.ReadMarkdown(string(data)))
	case mime == mediatype.HTML:
		frag, err := richtext.ParseHTML(transfer.DecodeHTML(data))
		if err != nil {
			e.pasteText(string(data))
			return
		}
		e.InsertDocument(frag)
	case slices.Contains(transfer.ImageMimes(), mime):
		e.OnPastePicture(mime, data)
	default:
		e.pasteText(string(data))
	}
}

func (e *BlockEditor) pasteText(s string) {
	if e.markdown && formOf(e.doc.Block(e.caret.Block)) != formCode && strings.Contains(s, "://") {
		if l, err := richtext.ParseLink(s); err == nil {
			e.pasteLink(l)
			return
		}
	}
	e.Insert(s)
}

// pasteLink links the selection to l, or puts l's address in the text.
func (e *BlockEditor) pasteLink(l richtext.Link) {
	if e.selectionActive() {
		e.SetLink(l)
		return
	}
	e.InsertLink(l, l.Shown())
	if e.OnPasteLink != nil {
		e.OnPasteLink(l)
	}
}

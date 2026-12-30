package widget

import "github.com/stubbedev/lys/ui/widget/richtext"

// blockTitleScale is how much larger than the text the title of a page sets.
const blockTitleScale = 2.1

// BlockPage makes an editor a page: a first heading of the first level is its
// title.
type BlockPage struct {
	// Title stands in an empty title.
	Title string
}

// SetPage makes the editor a page.
func (e *BlockEditor) SetPage(p BlockPage) {
	e.page = &p
	e.settle()
}

// SetPlaceholder sets what stands in the document, or under the title of a page,
// while nothing is written there.
func (e *BlockEditor) SetPlaceholder(s string) {
	e.placeholder = s
	e.settle()
}

// pageLook is whether block i is the title of a page, and what stands in it while
// nothing is written there.
func (e *BlockEditor) pageLook(i int) (title bool, hint string) {
	if i > 1 {
		return false, ""
	}
	titled := e.page != nil && e.doc.Block(0).Kind == richtext.Heading1
	switch empty := e.doc.Block(i); {
	case i == 0 && titled:
		return true, e.page.Title
	case e.doc.Len() == i+1 && titled == (i == 1) && empty.Equal(richtext.Block{}):
		return false, e.placeholder
	}
	return false, ""
}

// underTitle is the empty line that waits under the title of the page, false for
// a caret that is not at the title's end and for a page without one.
func (e *BlockEditor) underTitle(at richtext.Pos) (richtext.Pos, bool) {
	title, _ := e.pageLook(0)
	if !title || at != (richtext.Pos{Offset: e.doc.Block(0).Len()}) || e.doc.Len() < 2 || !e.doc.Block(1).Equal(richtext.Block{}) {
		return richtext.Pos{}, false
	}
	return richtext.Pos{Block: 1}, true
}

// hintBody is an empty block with what stands in it until something does.
type hintBody struct{ *textBody }

func (h *hintBody) show(b richtext.Block, _ composing) {
	base := h.base(b)
	base.Alpha = blockHintAlpha
	h.label.SetRuns([]MarkupRun{{Text: h.row.place.hint, Style: base}})
}

// blockHintAlpha is how strongly what stands in an empty block shows.
const blockHintAlpha = 0.4

func (h *hintBody) caretAt(int) (x, top, height int) { return h.label.caretAt(0) }
func (h *hintBody) runeAt(Point) int                 { return 0 }
func (h *hintBody) rowSpan(int) (start, end int)     { return 0, 0 }
func (h *hintBody) next(int, int, int) (int, bool)   { return 0, false }
func (h *hintBody) mark(int, int)                    {}
func (h *hintBody) found([]RuneRange)                {}
func (h *hintBody) labels() []*RichLabel             { return nil }

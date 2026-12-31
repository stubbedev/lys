package widget

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/ui/widget/richtext"
)

// SpellChecker finds the misspelled words of a text and what they may have
// meant to be. The editor asks it as it lays a block out: one that checks away
// from the loop answers from what it knows, and has the editor ask again
// (Respell) once it knows more.
type SpellChecker interface {
	// Misspelled are the misspelled words of text, in order.
	Misspelled(text string) []RuneRange
	// Suggest is what word may have meant to be, best first.
	Suggest(word string) []string
}

// RuneRange is the runes from Start up to End of a text.
type RuneRange struct{ Start, End int }

// SetSpelling sets what checks the spelling, nil for nothing.
func (e *BlockEditor) SetSpelling(c SpellChecker) {
	if same(c, e.spelling) {
		return
	}
	e.spelling = c
	e.refresh()
}

// Respell checks the blocks on show again, as what is known of their words
// changed.
func (e *BlockEditor) Respell() { e.refresh() }

// misspelled are the words of spans to tell of: none in code or in a link, nor
// the one the caret of c is at the end of, which may be half typed.
func (e *BlockEditor) misspelled(spans []richtext.Span, c composing) []RuneRange {
	if e.spelling == nil {
		return nil
	}
	var text strings.Builder
	for _, sp := range spans {
		text.WriteString(sp.Text)
	}
	wrong := e.spelling.Misspelled(text.String())
	return slices.DeleteFunc(slices.Clone(wrong), func(w RuneRange) bool {
		if w.End == c.caret && e.focused {
			e.unspelled, e.isUnspelled = e.caret, true
			return true
		}
		off := 0
		for _, sp := range spans {
			end := off + len([]rune(sp.Text))
			if w.Start < end && w.End > off && (sp.Style.Marks.Has(richtext.Monospace) || !sp.Style.Link.IsZero()) {
				return true
			}
			off = end
		}
		return false
	})
}

// respell tells of the misspelled word the caret left.
func (e *BlockEditor) respell() {
	if !e.isUnspelled || e.unspelled == e.caret {
		return
	}
	e.isUnspelled = false
	if i := e.unspelled.Block; i < len(e.places) {
		e.refill(i)
	}
}

// misspelledAt is the misspelled word at is in and where it stands in its
// block, false for none.
func (e *BlockEditor) misspelledAt(at richtext.Pos) (word string, start, end richtext.Pos, ok bool) {
	b := e.doc.Block(at.Block)
	if e.spelling == nil || formOf(b) != formText {
		return "", at, at, false
	}
	for _, w := range e.misspelled(b.Spans, composing{caret: -1}) {
		if at.Offset >= w.Start && at.Offset <= w.End {
			start.Block, start.Offset = at.Block, w.Start
			end.Block, end.Offset = at.Block, w.End
			return string(e.runes(at.Block)[w.Start:w.End]), start, end, true
		}
	}
	return "", at, at, false
}

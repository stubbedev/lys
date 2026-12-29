package widget

import (
	"slices"

	"github.com/stubbedev/lys/ui/widget/richtext"
)

// SetSought shows every match of query, the one that is selected apart from the
// others, until another is set; none with an empty one.
func (e *BlockEditor) SetSought(query string) {
	if query == e.sought {
		return
	}
	e.sought = query
	for i := range e.places {
		if r := e.places[i].row; r != nil {
			r.body.found(e.soughtIn(r.place.block, e.composingIn(i)))
		}
	}
}

// soughtIn is where b has what is sought, nowhere while c composes text there.
func (e *BlockEditor) soughtIn(b richtext.Block, c composing) []RuneRange {
	if c.on() {
		return nil
	}
	var at []RuneRange
	for from, to := range b.Find(e.sought) {
		at = append(at, RuneRange{Start: from, End: to})
	}
	return at
}

// Find selects where query stands next after the selection, or before it when
// back is set, round the ends of the document, and has it in view. It returns
// which of how many it is, from 1; no match is of 0 and leaves the selection.
func (e *BlockEditor) Find(query string, dir FindDirection) (which, of int) {
	at := e.doc.Find(query)
	if len(at) == 0 {
		return 0, 0
	}
	start, end := e.Selection()
	i := e.nextOf(at, start, end, dir)
	e.pick(at[i])
	return i + 1, len(at)
}

// FindDirection is where BlockEditor.Find looks from the selection.
type FindDirection uint8

const (
	// FindHere stays on a match that starts at the selection: what a query
	// that is still being typed looks for.
	FindHere FindDirection = iota
	// FindNext goes on to the match after the selection.
	FindNext
	// FindPrevious goes back to the match before it.
	FindPrevious
)

func (e *BlockEditor) nextOf(at []richtext.Range, start, end richtext.Pos, dir FindDirection) int {
	i := -1
	switch dir {
	case FindHere:
		i = slices.IndexFunc(at, func(r richtext.Range) bool { return !r.Start.Before(start) })
	case FindNext:
		i = slices.IndexFunc(at, func(r richtext.Range) bool { return !r.Start.Before(end) })
	case FindPrevious:
		for k, r := range at {
			if r.Start.Before(start) {
				i = k
			}
		}
		if i < 0 {
			return len(at) - 1
		}
	}
	return max(i, 0)
}

func (e *BlockEditor) pick(r richtext.Range) {
	e.bare(e.doc.Clamp(r.Start).Block)
	e.moveTo(r.End, r.Start)
	e.revealPlace()
}

// ReplaceFound puts with in place of the selection where that is a match of
// query, and goes on to the next as Find does.
func (e *BlockEditor) ReplaceFound(query, with string) (which, of int) {
	start, end := e.Selection()
	if e.editable() && slices.Contains(e.doc.Find(query), richtext.Range{Start: start, End: end}) {
		d, at := e.doc.Swap(richtext.Range{Start: start, End: end}, with)
		e.edit(d, at)
	}
	return e.Find(query, FindNext)
}

// ReplaceAllFound puts with in place of every match of query, as one step of
// the history, and returns how many there were.
func (e *BlockEditor) ReplaceAllFound(query, with string) int {
	at := e.doc.Find(query)
	if !e.editable() || len(at) == 0 {
		return 0
	}
	e.edit(e.doc.SwapAll(at, with), e.caret)
	return len(at)
}

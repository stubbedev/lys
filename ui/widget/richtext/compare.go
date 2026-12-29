package richtext

import (
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/diff"
)

// Change is what became of a run of text between two documents that are shown
// as one. No Markdown writes it.
type Change uint8

// The changes.
const (
	Unchanged Change = iota
	Added
	Removed
)

// Compare is now with what it has not of was in its place, each run marked as
// what became of it. A block of which little stayed stands whole beside what it
// became.
func Compare(was, now Doc) Doc {
	old, new := was.all(), now.all()
	d := diff.Lines(comparable(old), comparable(new))
	var out []Block
	at := 0
	for _, c := range d.Changes {
		out = append(out, new[at:c.New.From]...)
		at = c.New.To
		for _, p := range d.Pairs(c) {
			switch {
			case p.New == diff.Alone:
				out = append(out, old[p.Old].marked(Removed))
			case p.Old == diff.Alone:
				out = append(out, new[p.New].marked(Added))
			default:
				out = append(out, compareBlocks(old[p.Old], new[p.New])...)
			}
		}
	}
	return now.of(nested(append(out, new[at:]...)))
}

// FirstChange is where the first run is that Compare marked, false for none.
func (d Doc) FirstChange() (Pos, bool) {
	for i, b := range d.all() {
		at := 0
		for _, s := range b.Spans {
			if s.Style.Change != Unchanged {
				return Pos{Block: i, Offset: at}, true
			}
			at += utf8.RuneCountInString(s.Text)
		}
	}
	return Pos{}, false
}

// comparable is blocks as text of a line for each.
func comparable(blocks []Block) string {
	var out strings.Builder
	for _, b := range blocks {
		out.WriteString(strings.ReplaceAll(Doc{blocks: []Block{b.fresh()}}.Markdown(), "\n", string(LineBreak)))
		out.WriteByte('\n')
	}
	return out.String()
}

// marked is b with all of its text as c.
func (b Block) marked(c Change) Block {
	spans := make([]Span, len(b.Spans))
	for i, s := range b.Spans {
		s.Style.Change = c
		spans[i] = s
	}
	return b.with(spans).fresh()
}

// compareBlocks is now with the words of was that went in their place, or both
// where they differ in more than their words.
func compareBlocks(was, now Block) []Block {
	both := []Block{was.marked(Removed), now.marked(Added)}
	if was.Kind != now.Kind || was.Done != now.Done || len(was.Columns) != len(now.Columns) {
		return both
	}
	before, after := was.Text(), now.Text()
	edits, ok := diff.Edits(before, after)
	if !ok || len(edits) == 0 {
		return both
	}
	old, new := []rune(before), []rune(after)
	var spans []Span
	put := func(b Block, at diff.Span, c Change) {
		for _, s := range between(b.Spans, at.From, at.To) {
			s.Style.Change = c
			spans = append(spans, s)
		}
	}
	at := 0
	for _, e := range edits {
		if now.Kind == Table && (cuts(old, e.Old) || cuts(new, e.New)) {
			return both
		}
		put(now, diff.Span{From: at, To: e.New.From}, Unchanged)
		put(was, e.Old, Removed)
		put(now, e.New, Added)
		at = e.New.To
	}
	put(now, diff.Span{From: at, To: len(new)}, Unchanged)
	return []Block{now.with(spans).fresh()}
}

// cuts reports an edit of the cells of a table rather than of what is in one.
func cuts(text []rune, at diff.Span) bool {
	return strings.ContainsAny(string(text[at.From:at.To]), "\t\n")
}

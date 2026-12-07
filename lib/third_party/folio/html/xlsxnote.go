package html

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// xlsxMaxNotes bounds the notes a sheet lists.
const xlsxMaxNotes = 1 << 12

// xlsxNote is a note on a cell, or a threaded comment and its replies:
// the cell it is on, who wrote each part, and what they wrote, as
// markup.
type xlsxNote struct {
	ref   string
	x, y  int
	parts []xlsxNotePart
}

type xlsxNotePart struct{ author, markup string }

// targetsOfType are the parts the relationships of from of a type
// ending in suffix name, in the order of their identifiers.
func (o *ooxml) targetsOfType(from, suffix string) []string {
	o.loadRels(from)
	var out []string
	for _, id := range slices.Sorted(maps.Keys(o.kinds[from])) {
		if strings.HasSuffix(o.kinds[from][id], suffix) && o.rels[from][id] != "" {
			out = append(out, o.rels[from][id])
		}
	}
	return out
}

// sheetNotes are the notes on the cells of the sheet at part, in the
// order of their cells: its threaded comments, replies under each, and
// the legacy notes on cells no thread is on.
func (c *xlsx) sheetNotes(part string) []xlsxNote {
	byRef := map[string]*xlsxNote{}
	var notes []*xlsxNote
	add := func(ref string, p xlsxNotePart) {
		n, ok := byRef[ref]
		if !ok {
			if len(notes) >= xlsxMaxNotes {
				return
			}
			x, y := cellRef(strings.ReplaceAll(ref, "$", ""))
			if x < 0 {
				return
			}
			n = &xlsxNote{ref: ref, x: x, y: y}
			byRef[ref] = n
			notes = append(notes, n)
		}
		n.parts = append(n.parts, p)
	}
	for _, t := range c.o.targetsOfType(part, "/threadedComment") {
		root, err := c.o.part(t)
		if err != nil {
			continue
		}
		for _, tc := range root.all("threadedComment") {
			add(tc.at("ref"), xlsxNotePart{author: c.person(tc.at("personId")), markup: esc(tc.child("text").content())})
		}
	}
	threaded := len(notes)
	for _, t := range c.o.targetsOfType(part, "/comments") {
		root, err := c.o.part(t)
		if err != nil {
			continue
		}
		var authors []string
		for _, a := range root.child("authors").all("author") {
			authors = append(authors, a.text)
		}
		for _, cm := range root.child("commentList").all("comment") {
			ref := cm.at("ref")
			if n, ok := byRef[ref]; ok && slices.Index(notes, n) < threaded {
				continue
			}
			add(ref, xlsxNotePart{author: pickOf(authors, cm.at("authorId")), markup: c.runsHTML(cm.child("text"))})
		}
	}
	slices.SortStableFunc(notes, func(a, b *xlsxNote) int {
		if a.y != b.y {
			return a.y - b.y
		}
		return a.x - b.x
	})
	out := make([]xlsxNote, len(notes))
	for i, n := range notes {
		out[i] = *n
	}
	return out
}

// person is the name the workbook's people list gives the person id.
func (c *xlsx) person(id string) string {
	if c.people == nil {
		c.people = map[string]string{}
		for _, t := range c.o.targetsOfType("xl/workbook.xml", "/person") {
			if root, err := c.o.part(t); err == nil {
				for _, p := range root.all("person") {
					c.people[p.at("id")] = p.at("displayName")
				}
			}
		}
	}
	return c.people[id]
}

// writeNotes lists a sheet's notes under its table, each by its cell,
// its anchor the cell's row's note id, every part by its author.
func writeNotes(b *strings.Builder, notes []xlsxNote) {
	if len(notes) == 0 {
		return
	}
	b.WriteString(`<div class="notes">`)
	for _, n := range notes {
		b.WriteString(`<p id="note-` + strconv.Itoa(n.y) + "-" + strconv.Itoa(n.x) + `"><b>` + esc(n.ref) + "</b>")
		for i, p := range n.parts {
			if i > 0 {
				b.WriteString("<br/>")
			}
			b.WriteString(" ")
			if p.author != "" {
				b.WriteString("<i>" + esc(p.author) + "</i>: ")
			}
			b.WriteString(p.markup)
		}
		b.WriteString("</p>")
	}
	b.WriteString("</div>")
}

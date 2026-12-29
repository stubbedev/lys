package richtext

import (
	"html"
	"regexp"
	"slices"
	"strings"
)

// Thing is what a block that is no text and no picture shows.
type Thing uint8

// The things: a rule across the page, the headings of the document, and the
// head of a quote that says what kind of note the quote is, as GitHub has them.
const (
	NoThing Thing = iota
	RuleLine
	ContentsList
	NoteAlert
	TipAlert
	ImportantAlert
	WarningAlert
	CautionAlert
)

// alertNames are what Markdown calls the alerts.
var alertNames = map[Thing]string{NoteAlert: "NOTE", TipAlert: "TIP", ImportantAlert: "IMPORTANT", WarningAlert: "WARNING", CautionAlert: "CAUTION"}

// Alerts are the kinds of note a quote can be.
func Alerts() []Thing {
	return []Thing{NoteAlert, TipAlert, ImportantAlert, WarningAlert, CautionAlert}
}

// kind is the kind of the block that shows t.
func (t Thing) kind() Kind {
	switch t {
	case RuleLine:
		return Rule
	case ContentsList:
		return Contents
	}
	return Callout
}

// block is the block that shows t.
func (t Thing) block() Block {
	return Block{Kind: t.kind(), Spans: []Span{{Text: string(objectRune), Thing: t}}}
}

// RuleBlock is a rule across the page.
func RuleBlock() Block { return RuleLine.block() }

// ContentsBlock lists the headings of the document it is in.
func ContentsBlock() Block { return ContentsList.block() }

// AlertBlock is the head of a quote that is the note a says, one of Alerts.
func AlertBlock(a Thing) Block {
	b := a.block()
	b.Quotes = 1
	return b
}

// Thing is what the block shows, NoThing for text and for a picture.
func (b Block) Thing() Thing {
	if len(b.Spans) == 0 {
		return NoThing
	}
	return b.Spans[0].Thing
}

// contentsMark is the paragraph that stands for the headings of a document.
const contentsMark = "[TOC]"

var alertMark = regexp.MustCompile(`(?i)^\[!([a-z]+)\]$`)

// alertOf is the alert that s, the first line of a quote, makes of it.
func alertOf(s string) (Thing, bool) {
	m := alertMark.FindStringSubmatch(s)
	if m == nil {
		return NoThing, false
	}
	for _, a := range Alerts() {
		if strings.EqualFold(alertNames[a], m[1]) {
			return a, true
		}
	}
	return NoThing, false
}

// plain is t in plain text.
func (t Thing) plain() string {
	switch t {
	case NoThing, ContentsList:
		return ""
	case RuleLine:
		return plainRule
	}
	name := alertNames[t]
	return name[:1] + strings.ToLower(name[1:])
}

// The lines a fold is written in: what opens it, its summary, and what ends it.
const (
	foldTag     = "<details>"
	openFoldTag = "<details open>"
	foldEnd     = "</details>"
	summaryTag  = "<summary>"
	summaryEnd  = "</summary>"
)

var (
	foldStart   = regexp.MustCompile(`(?i)^<details([ \t]+open(?:="")?)?[ \t]*>[ \t]*(.*)$`)
	foldSummary = regexp.MustCompile(`(?i)^<summary>([^<]*)</summary>$`)
)

// fold is the head of the fold that starts at c, on line r.next, and how many
// lines it is written in; false for one whose content is no Markdown, which has
// no end, or whose summary holds more than text.
func (r *reader) fold(c cursor) (b Block, lines int, ok bool) {
	m := foldStart.FindStringSubmatch(c.trimmed())
	if m == nil {
		return b, 0, false
	}
	lines = 1
	summary := m[2]
	if summary == "" {
		d, stands := r.standsAt(r.next + 1)
		if !stands {
			return b, 0, false
		}
		summary, lines = d.trimmed(), 2
	}
	says := foldSummary.FindStringSubmatch(summary)
	if says == nil {
		return b, 0, false
	}
	if d, stands := r.standsAt(r.next + lines); !stands || !d.blank() || !r.folds(r.next+lines) {
		return b, 0, false
	}
	b = Block{Kind: Fold, Open: m[1] != "", Spans: joined(nil, Span{Text: strings.TrimSpace(html.UnescapeString(says[1]))})}
	return b, lines, true
}

// standsAt is stands, false past the last line.
func (r *reader) standsAt(i int) (cursor, bool) {
	if i >= len(r.lines) {
		return cursor{}, false
	}
	return r.stands(i)
}

// folds reports whether a fold whose content starts at line i has an end.
func (r *reader) folds(i int) bool {
	within := 0
	for ; ; i++ {
		c, ok := r.standsAt(i)
		switch {
		case !ok:
			return false
		case strings.EqualFold(c.trimmed(), foldEnd):
			if within == 0 {
				return true
			}
			within--
		case foldStart.MatchString(c.trimmed()):
			within++
		}
	}
}

// unfold ends the innermost fold the next line is in where that is what c
// says.
func (r *reader) unfold(c cursor) bool {
	if !strings.EqualFold(c.trimmed(), foldEnd) {
		return false
	}
	for i, it := range slices.Backward(r.items) {
		if it.fold {
			r.items = r.items[:i:i]
			r.closed++
			r.next++
			return true
		}
	}
	return false
}

// foldLines are the lines that open the fold b.
func (b Block) foldLines() []string {
	tag := foldTag
	if b.Open {
		tag = openFoldTag
	}
	return []string{tag, summaryTag + html.EscapeString(strings.TrimSpace(b.Text())) + summaryEnd}
}

// flatText is the text of spans as one line without a style.
func flatText(spans []Span) []Span {
	out := verbatim(spans)
	for i := range out {
		out[i].Text = strings.ReplaceAll(out[i].Text, string(LineBreak), " ")
	}
	return out
}

// Hidden are the blocks that stand in a fold which is closed.
func (d Doc) Hidden() []bool {
	bs := d.all()
	out := make([]bool, len(bs))
	closed := -1
	for i, b := range bs {
		if closed >= 0 && (b.Depth <= closed || b.Quotes != bs[i-1].Quotes) {
			closed = -1
		}
		out[i] = closed >= 0
		if closed < 0 && b.Kind == Fold && !b.Open {
			closed = b.Depth
		}
	}
	return out
}

// SetOpen opens the fold block i is, or closes it.
func (d Doc) SetOpen(i int, open bool) Doc {
	bs := slices.Clone(d.all())
	if bs[i].Kind == Fold {
		bs[i].Open = open
	}
	return d.of(bs)
}

// Shown is the document with every fold open that block i stands in.
func (d Doc) Shown(i int) Doc {
	bs := slices.Clone(d.all())
	depth := bs[i].Depth
	for at := i - 1; at >= 0 && depth > 0 && bs[at].Quotes == bs[i].Quotes; at-- {
		if bs[at].Depth < depth {
			depth = bs[at].Depth
			if bs[at].Kind == Fold {
				bs[at].Open = true
			}
		}
	}
	return d.of(bs)
}

// Headed is a heading of a document: its block, how far it stands under the
// ones before it, and its text.
type Headed struct {
	Block, Under int
	Text         string
}

// Headings are the document's headings that hold text, but for a first one of
// the first level, which is its title.
func (d Doc) Headings() []Headed {
	var out []Headed
	var levels []int
	for i, b := range d.all() {
		level := b.Kind.Level()
		text := strings.TrimSpace(strings.ReplaceAll(b.Text(), string(LineBreak), " "))
		if level == 0 || text == "" || i == 0 && level == 1 {
			continue
		}
		for len(levels) > 0 && levels[len(levels)-1] >= level {
			levels = levels[:len(levels)-1]
		}
		out = append(out, Headed{Block: i, Under: len(levels), Text: text})
		levels = append(levels, level)
	}
	return out
}

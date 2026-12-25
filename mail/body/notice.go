package body

import (
	"fmt"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Notice is what a reader is told about a message above what it shows.
type Notice string

const (
	// NoticeEncrypted is a message sealed for a key that is not at hand.
	NoticeEncrypted Notice = "encrypted"
	// NoticeSigned is one whose signature nothing checks.
	NoticeSigned Notice = "signed"
	// NoticeCut is one whose text goes on past the longest that is shown.
	NoticeCut Notice = "cut"
	// NoticeEmpty is one that has nothing to show.
	NoticeEmpty Notice = "no-text"
	// NoticeTextOnly is one of which the beginning of its text stands in for
	// the layout it has.
	NoticeTextOnly Notice = "text-only"
)

// Notices are all of them.
var Notices = []Notice{NoticeEncrypted, NoticeSigned, NoticeCut, NoticeEmpty, NoticeTextOnly}

const (
	noticeField     = "X-Lys-Notice"
	noticeSeparator = ", "
)

func writeNotices(d *displayWriter, list []Notice) {
	names := make([]string, len(list))
	for i, n := range list {
		names[i] = string(n)
	}
	if len(names) > 0 {
		d.field(noticeField, strings.Join(names, noticeSeparator))
	}
}

func readNotices(v string) []Notice {
	var out []Notice
	for name := range strings.SplitSeq(v, noticeSeparator) {
		if n := Notice(name); slices.Contains(Notices, n) {
			out = append(out, n)
		}
	}
	return out
}

// Beginning is up to limit bytes of the text of shown, in place of the page
// it makes.
func Beginning(shown Shown, limit int) (Text, error) {
	switch s := shown.(type) {
	case Markup:
		text, err := htmlText(s.HTML, toRead, limit)
		if err != nil {
			return Text{}, fmt.Errorf("%w: its HTML: %w", ErrDamaged, err)
		}
		return Text{Text: []byte(text), Notices: append(slices.Clone(s.Notices), NoticeTextOnly), Invitation: s.Invitation}, nil
	case Text:
		return Text{Text: clip(s.Text, limit), Notices: append(slices.Clone(s.Notices), NoticeTextOnly), Invitation: s.Invitation}, nil
	default:
		return Text{}, fmt.Errorf("the beginning of a %T", shown)
	}
}

// note is a notice of the message itself, once.
func (w *walker) note(n Notice) {
	if !slices.Contains(w.notices, n) {
		w.notices = append(w.notices, n)
	}
}

const noteStyle = "margin:0 0 1em;padding:.25em .75em;border-left:3px solid rgba(128,128,128,.5);opacity:.8"

// Under is page under what is told of its message: each of notes on a line, then
// each of cards.
func Under(page []byte, notes []string, cards []Card) ([]byte, error) {
	if len(notes) == 0 && len(cards) == 0 {
		return page, nil
	}
	root, within, err := parsePage(page)
	if err != nil {
		return nil, err
	}
	first := within.FirstChild
	for _, note := range notes {
		n := element(atom.Div, html.Attribute{Key: "style", Val: noteStyle})
		n.AppendChild(&html.Node{Type: html.TextNode, Data: note})
		within.InsertBefore(n, first)
	}
	for _, c := range cards {
		within.InsertBefore(cardNode(c), first)
	}
	return rendered(root)
}

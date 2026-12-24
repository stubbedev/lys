package body

import (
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
)

// Notices are all of them.
var Notices = []Notice{NoticeEncrypted, NoticeSigned, NoticeCut, NoticeEmpty}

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

// note is a notice of the message itself, once.
func (w *walker) note(n Notice) {
	if !slices.Contains(w.notices, n) {
		w.notices = append(w.notices, n)
	}
}

const noteStyle = "margin:0 0 1em;padding:.25em .75em;border-left:3px solid rgba(128,128,128,.5);opacity:.8"

// WithNotes is page with each of notes on a line above what it shows.
func WithNotes(page []byte, notes []string) ([]byte, error) {
	if len(notes) == 0 {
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
	return rendered(root)
}

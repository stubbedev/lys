package richtext

import (
	"net/url"
	"strings"
)

// cardTitle is the title of a link that shows as a card where it has a
// paragraph to itself. Another program shows a link with that title.
const cardTitle = "card"

// Card is the link b is all of and shows as a card, false for any other block.
func (b Block) Card() (Link, bool) {
	l, ok := b.LinkAlone()
	return l, ok && l.title == cardTitle
}

// LinkAlone is the link to the web that a paragraph is all of, false for any
// other block.
func (b Block) LinkAlone() (Link, bool) {
	if b.Kind != Paragraph || len(b.Spans) == 0 {
		return Link{}, false
	}
	l := b.Spans[0].Style.Link
	for _, sp := range b.Spans {
		if sp.Style.Link != l {
			return Link{}, false
		}
	}
	return l, l.web() && l.Site() != ""
}

// Carded is the document with the link that block i is all of as a card, or as
// text again where it is one.
func (d Doc) Carded(i int) Doc {
	b := d.Block(i)
	l, ok := b.LinkAlone()
	if !ok {
		return d
	}
	if l.title == cardTitle {
		l.title = ""
	} else {
		l.title = cardTitle
	}
	return d.SetLink(Pos{Block: i}, Pos{Block: i, Offset: b.Len()}, l)
}

// Site is the host the link leads to, without the "www." many have, "" for one
// that leads to none.
func (l Link) Site() string {
	u, err := url.Parse(l.target)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

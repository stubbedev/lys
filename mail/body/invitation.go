package body

import (
	"bytes"
	"mime"
	"slices"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/mediatype"
)

// maxInvitation is the largest calendar a message shows.
const maxInvitation = 256 << 10

// calendars are the types an invitation is sent as, beside the message and as a
// file of it.
var calendars = map[string]bool{mediatype.Calendar: true, "application/ics": true}

// invitation is the calendar a message invites with, and the part it is.
type invitation struct {
	data []byte
	part string
}

func (i invitation) display() displayPart {
	return displayPart{media: mime.FormatMediaType(mediatype.Calendar, map[string]string{"charset": "utf-8"}), data: i.data}
}

// invite takes in the first calendar with an event as the message's
// invitation.
func (w *walker) invite(declared structured, data []byte, part string) {
	if w.invited.data != nil || len(data) > maxInvitation {
		return
	}
	text := utf8Text(declared, data)
	if cal, err := ical.Read(text, time.UTC); err == nil && len(cal.Events()) > 0 {
		w.invited = invitation{text, part}
	}
}

// listCalendar lists the calendar a among the files of the message. An
// invitation sent as a file as well is listed as that file alone.
func (w *walker) listCalendar(a Attachment, declared structured, data []byte) {
	if w.invited.data != nil && a.Part != w.invited.part && bytes.Equal(utf8Text(declared, data), w.invited.data) {
		w.attachments = slices.DeleteFunc(w.attachments, func(b Attachment) bool { return b.Part == w.invited.part && b.Name == "" })
	}
	w.list(a)
}

// Card is what is known of something a message is about, such as an event it
// invites to: its title and a line each of the rest.
type Card struct {
	Title string
	Lines []CardLine
}

// CardLine is a line of a card: its label, "" for none, and its text, a link to
// Href or, where that is "", with the addresses in it links.
type CardLine struct{ Label, Text, Href string }

const (
	cardStyle     = "margin:0 0 1em;padding:.75em 1em;border:1px solid rgba(128,128,128,.5);border-radius:8px"
	cardLineStyle = "margin-top:.25em;" + wrapStyle
)

func cardNode(c Card) *html.Node {
	n := element(atom.Div, html.Attribute{Key: "style", Val: cardStyle})
	title := element(atom.B)
	title.AppendChild(&html.Node{Type: html.TextNode, Data: c.Title})
	n.AppendChild(title)
	for _, l := range c.Lines {
		row := element(atom.Div, html.Attribute{Key: "style", Val: cardLineStyle})
		if l.Label != "" {
			label := element(atom.B)
			label.AppendChild(&html.Node{Type: html.TextNode, Data: l.Label})
			row.AppendChild(label)
			row.AppendChild(&html.Node{Type: html.TextNode, Data: " "})
		}
		within := row
		if l.Href != "" {
			within = element(atom.A, html.Attribute{Key: "href", Val: l.Href})
			row.AppendChild(within)
			within.AppendChild(&html.Node{Type: html.TextNode, Data: l.Text})
		} else {
			for _, text := range linkedText(l.Text) {
				within.AppendChild(text)
			}
		}
		n.AppendChild(row)
	}
	return n
}

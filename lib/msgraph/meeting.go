package msgraph

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/htmlnode"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
)

// errMeeting refuses a description that an online meeting would not outlive.
var errMeeting = errors.New("the description of an online meeting ends in how to join it, which cannot be told apart from what is to change")

// online reports an event that is a meeting at Microsoft too. How to join it
// is at the end of its body, and it is one for as long as that is there.
func (e event) online() bool { return e.IsOnline || e.Meeting != nil }

// keepMeeting has props, which the event e is to be given, leave how to join
// it in its body.
func (r *Calendar) keepMeeting(ctx context.Context, e event, props restsync.Props) error {
	to, changes := props[fieldBody].(body)
	if !changes || !e.online() || e.Body.Content == "" {
		return nil
	}
	if e.Meeting == nil {
		return restsync.Refused(errMeeting)
	}
	own, err := besides(restsync.Plain(e.Body.Content), to.Content)
	if err != nil {
		return restsync.Refused(err)
	}
	u := r.items.At(itemsync.Ref(e.ID))
	u.RawQuery = url.Values{paramSelect: {fieldBody}}.Encode()
	var held event
	request := dav.Request{Method: http.MethodGet, URL: u, Header: preferring(asMarkup)}
	if err := restsync.Send(ctx, r.client.http, request, nil, &held); err != nil {
		return fmt.Errorf("read the body of a meeting: %w", restsync.Meaning(err))
	}
	if held.ETag != e.ETag {
		return fmt.Errorf("%w: the event %s changed as it was read", itemsync.ErrConflict, e.ID)
	}
	content, err := rewritten(held.Body.Content, own, e.Meeting.JoinURL)
	if err != nil {
		return restsync.Refused(err)
	}
	props[fieldBody] = body{ContentType: asMarkup, Content: content}
	return nil
}

// separates reports the line that Microsoft puts between what a body says and
// how to join the meeting.
func separates(line string) bool {
	line = strings.TrimSpace(line)
	return len(line) >= 20 && strings.Trim(line, "_") == ""
}

// parted is a text before how to join a meeting, and from there on, "" for a
// text without that.
func parted(text string) (own, joining string) {
	at := 0
	for line := range strings.Lines(text) {
		if separates(line) {
			return text[:at], text[at:]
		}
		at += len(line)
	}
	return text, ""
}

// besides is what now, which was the text was, says besides how to join the
// meeting. Where none of that is in it, all of it is.
func besides(was, now string) (string, error) {
	_, joining := parted(was)
	own, kept := parted(now)
	switch {
	case joining == "":
		return "", errMeeting
	case kept == joining:
		return restsync.Plain(own), nil
	case kept != "":
		return "", errMeeting
	}
	lines := strings.Split(now, "\n")
	for line := range strings.Lines(joining) {
		if line = strings.TrimSpace(line); line != "" && slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, line) }) {
			return "", errMeeting
		}
	}
	return now, nil
}

// rewritten is the markup of a body that says own before how to join the
// meeting at joinURL, which stays as it is.
func rewritten(markup, own, joinURL string) (string, error) {
	address, err := url.Parse(joinURL)
	if err != nil || address.Host == "" {
		return "", errMeeting
	}
	doc, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return "", fmt.Errorf("read the body of a meeting: %w", err)
	}
	var top, line *html.Node
	joins := false
	for n := range doc.Descendants() {
		switch {
		case n.DataAtom == atom.Body && top == nil:
			top = n
		case line == nil && n.Type == html.TextNode && separates(n.Data):
			line = n
		case line != nil && n.DataAtom == atom.A:
			to, err := url.Parse(htmlnode.Attribute(n, "href"))
			joins = joins || err == nil && strings.EqualFold(to.Host, address.Host)
		}
	}
	if top == nil || !joins {
		return "", errMeeting
	}
	for n := line; n != top; n = n.Parent {
		for n.PrevSibling != nil {
			n.Parent.RemoveChild(n.PrevSibling)
		}
	}
	if own != "" {
		top.InsertBefore(paragraph(own), top.FirstChild)
	}
	var out strings.Builder
	if err := html.Render(&out, doc); err != nil {
		return "", fmt.Errorf("write the body of a meeting: %w", err)
	}
	return out.String(), nil
}

// paragraph is a text as markup.
func paragraph(text string) *html.Node {
	div := &html.Node{Type: html.ElementNode, Data: atom.Div.String(), DataAtom: atom.Div}
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			div.AppendChild(&html.Node{Type: html.ElementNode, Data: atom.Br.String(), DataAtom: atom.Br})
		}
		div.AppendChild(&html.Node{Type: html.TextNode, Data: line})
	}
	return div
}

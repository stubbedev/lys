package body

import (
	"errors"
	"fmt"
	"iter"
	"mime"
	"strings"

	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/mailpart"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
)

// Shown is what a display message shows: Markup or Text.
type Shown interface{ shown() }

// Markup is a display message's sanitised HTML and the pictures it
// names, keyed by their cid: URL, and the calendar it invites with, nil for
// none.
type Markup struct {
	HTML       []byte
	Pictures   map[string][]byte
	Notices    []Notice
	Invitation []byte
}

// Text is a display message's text, and the calendar it invites with, nil for
// none.
type Text struct {
	Text       []byte
	Notices    []Notice
	Invitation []byte
}

func (Markup) shown() {}
func (Text) shown()   {}

// ErrNoDisplay is a message Show did not write.
var ErrNoDisplay = errors.New("not a display message")

// ContentURL is the URL a document names the part with Content-ID cid by.
func ContentURL(cid string) string { return urischeme.CID + cid }

// ReadDisplay reads what a display message Show wrote shows, in slices of it.
func ReadDisplay(message []byte) (Shown, error) {
	h, rest, err := mailheader.Split(message)
	if err != nil {
		return nil, fmt.Errorf("%w: its header: %w", ErrNoDisplay, err)
	}
	notices := readNotices(h.Fields.Get(noticeField))
	if media, _, err := mime.ParseMediaType(h.Fields.Get("Content-Type")); err == nil && media == mediatype.Text {
		text, err := written(h, rest)
		if err != nil {
			return nil, err
		}
		return Text{Text: text, Notices: notices}, nil
	}
	pictures := map[string][]byte{}
	var page, invited []byte
	kind := ""
	for p, err := range partsOf(h, rest) {
		switch {
		case err != nil:
			return nil, err
		case p.cid != "":
			pictures[ContentURL(p.cid)] = p.data
		case kind == "":
			kind, page = essence(p.media), p.data
		case essence(p.media) == mediatype.Calendar:
			invited = p.data
		default:
			return nil, fmt.Errorf("%w: a picture with no Content-ID", ErrNoDisplay)
		}
	}
	switch kind {
	case mediatype.HTML:
		return Markup{HTML: page, Pictures: pictures, Notices: notices, Invitation: invited}, nil
	case mediatype.Text:
		return Text{Text: page, Notices: notices, Invitation: invited}, nil
	}
	return nil, fmt.Errorf("%w: it has no HTML part and no text", ErrNoDisplay)
}

// ReadPictures reads what RemotePictures wrote, in slices of it, keyed by the
// URL a message to show names each picture by.
func ReadPictures(message []byte) (map[string][]byte, error) {
	h, rest, err := mailheader.Split(message)
	if err != nil {
		return nil, fmt.Errorf("%w: its header: %w", ErrNoDisplay, err)
	}
	pictures := map[string][]byte{}
	for p, err := range partsOf(h, rest) {
		if err != nil {
			return nil, err
		}
		if p.cid == "" {
			return nil, fmt.Errorf("%w: a picture with no Content-ID", ErrNoDisplay)
		}
		pictures[ContentURL(p.cid)] = p.data
	}
	return pictures, nil
}

// partsOf are the parts that related wrote below h.
func partsOf(h mailheader.Header, rest []byte) iter.Seq2[displayPart, error] {
	return func(yield func(displayPart, error) bool) {
		fail := func(what string, err error) { yield(displayPart{}, fmt.Errorf("%w: %s: %w", ErrNoDisplay, what, err)) }
		media, params, err := mime.ParseMediaType(h.Fields.Get("Content-Type"))
		if err != nil {
			fail("its content type", err)
			return
		}
		if media != mediatype.Related {
			yield(displayPart{}, fmt.Errorf("%w: it is %s", ErrNoDisplay, media))
			return
		}
		for part, err := range mailpart.Split(rest, params["boundary"]) {
			if err != nil {
				fail("its parts", err)
				return
			}
			data, err := written(part.Header, part.Body)
			cid := part.Header.Fields.Get(contentIDField)
			if !yield(displayPart{part.Header.Fields.Get("Content-Type"), strings.Trim(cid, "<>"), data}, err) || err != nil {
				return
			}
		}
	}
}

// written is the body Show wrote under h.
func written(h mailheader.Header, body []byte) ([]byte, error) {
	if enc := h.Fields.Get("Content-Transfer-Encoding"); enc != unencoded {
		return nil, fmt.Errorf("%w: a part encoded %q, not %s", ErrNoDisplay, enc, unencoded)
	}
	return body, nil
}

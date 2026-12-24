package body

import (
	"errors"
	"fmt"
	"mime"

	"github.com/stubbedev/lys/lib/mailheader"
	"github.com/stubbedev/lys/lib/mailpart"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
)

// Shown is what a display message shows: Markup or Text.
type Shown interface{ shown() }

// Markup is a display message's sanitised HTML and the pictures it
// names, keyed by their cid: URL.
type Markup struct {
	HTML     []byte
	Pictures map[string][]byte
	Notices  []Notice
}

// Text is a display message's text.
type Text struct {
	Text    []byte
	Notices []Notice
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
	media, params, err := mime.ParseMediaType(h.Fields.Get("Content-Type"))
	if err != nil {
		return nil, fmt.Errorf("%w: its content type: %w", ErrNoDisplay, err)
	}
	notices := readNotices(h.Fields.Get(noticeField))
	switch media {
	case mediatype.Text:
		text, err := written(h, rest)
		if err != nil {
			return nil, err
		}
		return Text{Text: text, Notices: notices}, nil
	case mediatype.Related:
		return readRelated(rest, params["boundary"], notices)
	default:
		return nil, fmt.Errorf("%w: it is %s", ErrNoDisplay, media)
	}
}

func readRelated(rest []byte, boundary string, notices []Notice) (Shown, error) {
	m := Markup{Notices: notices}
	for part, err := range mailpart.Split(rest, boundary) {
		if err != nil {
			return nil, fmt.Errorf("%w: its parts: %w", ErrNoDisplay, err)
		}
		data, err := written(part.Header, part.Body)
		if err != nil {
			return nil, err
		}
		if m.HTML == nil {
			m.HTML = data
			m.Pictures = map[string][]byte{}
			continue
		}
		cid := part.Header.Fields.Get("Content-ID")
		if len(cid) < 2 || cid[0] != '<' || cid[len(cid)-1] != '>' {
			return nil, fmt.Errorf("%w: a picture's Content-ID %q", ErrNoDisplay, cid)
		}
		m.Pictures[ContentURL(cid[1:len(cid)-1])] = data
	}
	if m.HTML == nil {
		return nil, fmt.Errorf("%w: it has no HTML part", ErrNoDisplay)
	}
	return m, nil
}

// written is the body Show wrote under h.
func written(h mailheader.Header, body []byte) ([]byte, error) {
	if enc := h.Fields.Get("Content-Transfer-Encoding"); enc != unencoded {
		return nil, fmt.Errorf("%w: a part encoded %q, not %s", ErrNoDisplay, enc, unencoded)
	}
	return body, nil
}

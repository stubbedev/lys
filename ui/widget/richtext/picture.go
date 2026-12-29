package richtext

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/lib/urischeme"
)

// Picture is a picture a document shows on a line of its own: the address
// its pixels are at, and the name it goes by. In a message that is a cid:
// URL naming the part that holds them. The zero Picture is no picture.
type Picture struct{ url, name string }

// ErrPicture is a picture refused: its content id is not one a cid:
// URL names as it is, or no Markdown writes its address.
var ErrPicture = errors.New("not a content id")

// objectRune is the one rune a picture or a rule is in a document's text.
const objectRune = '￼'

// contentIDBanned are the characters beside spaces, controls and
// letters beyond ASCII a content id holds none of: what a header's
// angle brackets, an HTML attribute or a URL's escapes would read
// otherwise.
const contentIDBanned = `<>"%\`

// NewPicture is the picture with content id id, named name: its name
// on one line, the id where it has none.
func NewPicture(id, name string) (Picture, error) {
	if id == "" || strings.ContainsFunc(id, func(r rune) bool {
		return r <= ' ' || r > '~' || strings.ContainsRune(contentIDBanned, r)
	}) {
		return Picture{}, fmt.Errorf("the picture %q: the content id %q: %w", name, id, ErrPicture)
	}
	name = onOneLine(name)
	if name == "" {
		name = id
	}
	return Picture{url: urischeme.CID + id, name: name}, nil
}

func onOneLine(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}

// PictureAt is the picture at the address url, a path beside the document
// say, named name.
func PictureAt(url, name string) (Picture, error) {
	if _, err := LinkTo(url); err != nil {
		return Picture{}, fmt.Errorf("the picture %q: %w: %w", name, err, ErrPicture)
	}
	return Picture{url: url, name: onOneLine(name)}, nil
}

// ID is the picture's content id, "" for a picture at any other address.
func (p Picture) ID() string {
	id, ok := strings.CutPrefix(p.url, urischeme.CID)
	if !ok {
		return ""
	}
	return id
}

// Name is the name the picture goes by.
func (p Picture) Name() string { return p.name }

// IsZero reports no picture.
func (p Picture) IsZero() bool { return p.url == "" }

// URL is the address of the picture, a cid: URL for a part of a message.
func (p Picture) URL() string { return p.url }

// placeholder is the picture in plain text.
func (p Picture) placeholder() string { return "[picture: " + p.name + "]" }

// PictureBlock is the block showing p.
func PictureBlock(p Picture) Block {
	return Block{Spans: []Span{{Text: string(objectRune), Picture: p}}}
}

// Picture is the picture the block shows, false for a block of text.
func (b Block) Picture() (Picture, bool) {
	if b.Kind != Paragraph || len(b.Spans) != 1 || b.Spans[0].Picture.IsZero() {
		return Picture{}, false
	}
	return b.Spans[0].Picture, true
}

// InsertPicture puts p, on a line of its own, in place of the text from
// start to end, returning the document and the place after p.
func (d Doc) InsertPicture(start, end Pos, p Picture) (Doc, Pos) {
	return d.Replace(start, end, New(PictureBlock(p)))
}

// Pictures are the pictures the document shows, in order.
func (d Doc) Pictures() []Picture {
	var out []Picture
	for _, b := range d.all() {
		if p, ok := b.Picture(); ok {
			out = append(out, p)
		}
	}
	return out
}

// WithPictures is the document with what as gives for each picture in its place.
func (d Doc) WithPictures(as func(Picture) Picture) Doc {
	out := slices.Clone(d.all())
	for i, b := range out {
		if p, ok := b.Picture(); ok {
			out[i] = b.with([]Span{{Text: string(objectRune), Picture: as(p)}}).fresh()
		}
	}
	return d.of(out)
}

// WithPictureAddresses is the document with the address that as gives for that
// of each picture, on a line of its own or among text.
func (d Doc) WithPictureAddresses(as func(address string) string) Doc {
	out := slices.Clone(d.all())
	for i, b := range out {
		spans := slices.Clone(b.Spans)
		moved := false
		for k := range spans {
			s := &spans[k]
			was, among := s.Style.Link.Picture()
			if !among {
				was = s.Picture.url
			}
			if was == "" {
				continue
			}
			switch now := as(was); {
			case now == was:
				continue
			case among:
				s.Style.Link.target = now
			default:
				s.Picture.url = now
			}
			moved = true
		}
		if moved {
			out[i] = b.with(spans).fresh()
		}
	}
	return d.of(out)
}

// WithoutPictures is the document without the pictures drop reports,
// the lines they stood on gone with them.
func (d Doc) WithoutPictures(drop func(Picture) bool) Doc {
	out := make([]Block, 0, len(d.blocks))
	for _, b := range d.all() {
		if p, ok := b.Picture(); ok && drop(p) {
			continue
		}
		out = append(out, b)
	}
	return d.of(nested(out))
}

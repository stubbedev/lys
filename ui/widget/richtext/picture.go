package richtext

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/lib/urischeme"
)

// Picture is a picture a document shows on a line of its own: the
// content id of the message part its pixels are, which an HTML
// document names it by as a cid: URL, and the name it goes by. The
// zero Picture is no picture.
type Picture struct{ id, name string }

// ErrPicture is a picture refused: its content id is not one a cid:
// URL names as it is.
var ErrPicture = errors.New("not a content id")

// pictureRune is the one rune a picture is in a document's text.
const pictureRune = '￼'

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
	name = strings.Join(strings.FieldsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if name == "" {
		name = id
	}
	return Picture{id: id, name: name}, nil
}

// ID is the picture's content id.
func (p Picture) ID() string { return p.id }

// Name is the name the picture goes by.
func (p Picture) Name() string { return p.name }

// IsZero reports no picture.
func (p Picture) IsZero() bool { return p.id == "" }

// URL is the cid: URL an HTML document names the picture by.
func (p Picture) URL() string { return urischeme.CID + p.id }

// placeholder is the picture in plain text.
func (p Picture) placeholder() string { return "[picture: " + p.name + "]" }

// PictureBlock is the block showing p.
func PictureBlock(p Picture) Block {
	return Block{Spans: []Span{{Text: string(pictureRune), Picture: p}}}
}

// Picture is the picture the block shows, false for a block of text.
func (b Block) Picture() (Picture, bool) {
	if len(b.Spans) != 1 || b.Spans[0].Picture.IsZero() {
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
	return Doc{blocks: out}
}

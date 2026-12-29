package preview

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"log"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/urischeme"
	uidoc "github.com/stubbedev/lys/ui/document"
)

// ProseBlocks lays src, Markdown somebody or something wrote as a message
// rather than as a file, out as blocks: a line of dashes that begins it is
// a rule, not front matter.
func ProseBlocks(src string) []uidoc.Block {
	blocks, _ := bodyBlocks(src, false)
	return blocks
}

// NewDocumentView is the view Markdown shows in, its widgets of class.
func NewDocumentView(font render.Font, class string) *uidoc.View { return newMarkdown(font, class) }

// ProsePictures are the pictures of messages: those of local files, by an
// absolute path, one from the home directory (~/) or a file URL, and
// those a message holds itself, by a data URL. Any other is left to its
// description, one on the network above all: its address could carry what
// was said to whoever serves it. A picture is held as large as it shows,
// so a long conversation holds little. It is used from one goroutine.
type ProsePictures struct {
	src  Sources
	home string
	fit  image.Point
	held map[string]prosePicture
}

type prosePicture struct {
	img  image.Image
	size image.Point
}

// NewProsePictures reads pictures through src, home the user's home
// directory, and holds each within fit pixels.
func NewProsePictures(src Sources, home string, fit image.Point) *ProsePictures {
	return &ProsePictures{src: src, home: home, fit: fit, held: map[string]prosePicture{}}
}

// Resolve fills in the pixels of the pictures in blocks, in place.
func (p *ProsePictures) Resolve(ctx context.Context, blocks []uidoc.Block) {
	resolvePictures(blocks, func(destination string) (image.Image, image.Point) {
		if pic, ok := p.held[destination]; ok {
			return pic.img, pic.size
		}
		pic, ok := p.load(ctx, destination)
		if ok {
			p.held[destination] = pic
		}
		return pic.img, pic.size
	})
}

func (p *ProsePictures) load(ctx context.Context, destination string) (prosePicture, bool) {
	path := ProsePath(p.home, destination)
	if path == "" {
		data, ok := DataPicture(destination)
		if !ok {
			return prosePicture{}, false
		}
		return p.show(PictureOfData(ctx, p.src, data, p.fit))
	}
	return p.show(PictureOfFile(ctx, p.src, path, p.fit))
}

func (*ProsePictures) show(pic FittedPicture, err error) (prosePicture, bool) {
	if err != nil {
		if !errors.Is(err, ErrNoPicture) {
			log.Printf("preview: a picture in a message: %v", err)
		}
		return prosePicture{}, false
	}
	return prosePicture{img: pic.Image, size: pic.Size}, true
}

// ErrNoPicture is a file, or bytes, that show as no picture.
var ErrNoPicture = errors.New("preview: not a picture that shows")

// FittedPicture is a picture upright and scaled down to a box, and the
// size it has unscaled.
type FittedPicture struct {
	Image *image.RGBA
	Size  image.Point
}

// PictureNamed reports whether a file named name is a picture or a drawing.
func PictureNamed(db *mime.Database, name string) bool {
	t := db.TypeByName(name)
	return isPicture(db, t) || db.IsA(t, mediatype.SVG)
}

// PictureOfFile is the picture in the file at path within fit pixels.
func PictureOfFile(ctx context.Context, src Sources, path string, fit image.Point) (FittedPicture, error) {
	info, err := stat(src.MIME, path)
	if err != nil {
		return FittedPicture{}, fmt.Errorf("%w: %w", ErrNoPicture, err)
	}
	if RendererFor(src.MIME, info.Type) != Image {
		return FittedPicture{}, fmt.Errorf("%w: %s is %s", ErrNoPicture, path, info.Type)
	}
	return fittedPicture(ctx, src, Request{Path: path, Fit: fit})
}

// PictureOfData is the picture a file holding data shows, within fit
// pixels.
func PictureOfData(ctx context.Context, src Sources, data []byte, fit image.Point) (FittedPicture, error) {
	return fittedPicture(ctx, src, Request{Memory: &Memory{Read: func() ([]byte, error) { return data, nil }}, Fit: fit})
}

func fittedPicture(ctx context.Context, src Sources, req Request) (FittedPicture, error) {
	c := Load(ctx, src, req)
	if c.picture.free != nil {
		defer c.picture.free()
	}
	if c.renderer != Image || c.picture.img == nil {
		if c.err != nil {
			return FittedPicture{}, fmt.Errorf("%w: %w", ErrNoPicture, c.err)
		}
		return FittedPicture{}, ErrNoPicture
	}
	img, err := upright(c.picture.img, c.picture.orient, req.Fit)
	if err != nil {
		return FittedPicture{}, fmt.Errorf("preview: turn a picture upright: %w", err)
	}
	return FittedPicture{Image: img, Size: c.picture.size}, nil
}

// ProsePath is the local file destination names in a message, home the
// user's home directory: "" for one that names none by a whole path.
func ProsePath(home, destination string) string {
	if rest, ok := strings.CutPrefix(destination, "~/"); ok {
		destination = filepath.Join(home, rest)
	} else if u, err := url.Parse(destination); err == nil {
		if u.Scheme != "" && u.Scheme != "file" || u.Host != "" && u.Host != "localhost" {
			return ""
		}
		if u.Path != "" {
			destination = u.Path
		}
	}
	if !filepath.IsAbs(destination) {
		return ""
	}
	return filepath.Clean(destination)
}

// PictureURL is the data URL of a picture of a media type, which DataPicture
// reads.
func PictureURL(mediaType string, data []byte) string {
	return urischeme.Data + mediaType + urischeme.Base64 + "," + base64.StdEncoding.EncodeToString(data)
}

// DataPicture is the bytes of the picture a message holds itself, by the
// data URL destination.
func DataPicture(destination string) ([]byte, bool) {
	kind, data, ok := strings.Cut(destination, ",")
	if !ok || !strings.HasPrefix(kind, urischeme.Picture) || !strings.HasSuffix(kind, urischeme.Base64) {
		return nil, false
	}
	out, err := base64.StdEncoding.DecodeString(data)
	return out, err == nil
}

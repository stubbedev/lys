package preview

import (
	"context"
	"encoding/base64"
	"image"
	"log"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/lib/render"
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
	req := Request{Path: ProsePath(p.home, destination), Fit: p.fit}
	if req.Path == "" {
		data, ok := DataPicture(destination)
		if !ok {
			return prosePicture{}, false
		}
		req.Memory = &Memory{Read: func() ([]byte, error) { return data, nil }}
	} else if info, err := stat(p.src.MIME, req.Path); err != nil || RendererFor(p.src.MIME, info.Type) != Image {
		return prosePicture{}, false
	}
	c := Load(ctx, p.src, req)
	if c.picture.free != nil {
		defer c.picture.free()
	}
	if c.renderer != Image || c.picture.img == nil {
		return prosePicture{}, false
	}
	img, err := upright(c.picture.img, c.picture.orient, p.fit)
	if err != nil {
		log.Printf("preview: a picture in a message: %v", err)
		return prosePicture{}, false
	}
	return prosePicture{img: img, size: c.picture.size}, true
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

// DataPicture is the bytes of the picture a message holds itself, by the
// data URL destination.
func DataPicture(destination string) ([]byte, bool) {
	kind, data, ok := strings.Cut(destination, ",")
	if !ok || !strings.HasPrefix(kind, "data:image/") || !strings.HasSuffix(kind, ";base64") {
		return nil, false
	}
	out, err := base64.StdEncoding.DecodeString(data)
	return out, err == nil
}

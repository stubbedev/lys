package preview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/mediatype"
)

// loadPictureFile decodes page req.Page of the picture file at
// req.Path, with the pages the file holds counted: the first whole, as
// loadPicture decodes it, or through the helper where only it decodes
// it, and any other as loadPage decodes it.
func loadPictureFile(ctx context.Context, src Sources, req Request, info Info) Content {
	f, err := os.Open(req.Path)
	if err != nil {
		return failed(info, Unreadable, err)
	}
	defer func() { _ = f.Close() }()
	b := pictureBytes{name: req.Path, r: f, size: info.Size}
	if req.Page > 0 {
		return b.counted(b.loadPage(ctx, src, info, req.Page))
	}
	return b.counted(loadFirstPage(ctx, src, req, info))
}

// loadFirstPage decodes the picture file at req.Path whole, through the
// helper where only it decodes it.
func loadFirstPage(ctx context.Context, src Sources, req Request, info Info) Content {
	if !imagedecode.NeedsHelperFile(req.Path) {
		if c := loadPicture(ctx, src.Pictures, shownFile{path: req.Path, info: info}, req.Fit); !errors.Is(c.err, imagedecode.ErrNeedsHelper) {
			return c
		}
	}
	return loadConfined(ctx, src, shownFile{path: req.Path, info: info}, imagedecode.Orientation(req.Path))
}

// pictureBytes is a picture's bytes: size of them r holds, named name.
type pictureBytes struct {
	name string
	r    io.ReaderAt
	size int64
}

// loadPage decodes page (from zero) of the picture b holds as a picture
// of its own within the budget, through the helper where only it
// decodes it. A picture of no known type takes its page's. A page past
// those the picture holds, and one that does not decode, is
// Undecodable.
func (b pictureBytes) loadPage(ctx context.Context, src Sources, info Info, page int) Content {
	name := b.name
	p, err := imagedecode.OpenPage(b.r, b.size, page)
	if err != nil {
		return failed(info, Undecodable, fmt.Errorf("preview: page %d of %s: %w", page+1, name, err))
	}
	mimeType, need, err := p.Measure()
	if err != nil {
		return failed(info, Undecodable, fmt.Errorf("preview: page %d of %s: %w", page+1, name, err))
	}
	if info.Type == mediatype.AnyImage {
		info.Type, info.Description = mimeType, src.MIME.Comment(mimeType)
	}
	orient := func() exif.Orientation { return p.Orientation(name) }
	c := src.Pictures.hold(ctx, decoding{info: info, name: name, need: need, orient: orient, decode: func() (imagedecode.Decoded, error) {
		img, err := p.Decode(name)
		return imagedecode.Decoded{Image: img}, err
	}})
	if errors.Is(c.err, imagedecode.ErrNeedsHelper) {
		return loadWrittenConfined(ctx, src, p, info, orient())
	}
	return c
}

// counted is c, a page of the picture b holds, with the pages the
// picture holds and why those past them do not show.
func (b pictureBytes) counted(c Content) Content {
	c.pages, c.pagesErr = imagedecode.Pages(b.r, b.size)
	if c.pagesErr != nil {
		c.pagesErr = fmt.Errorf("preview: the pages of %s: %w", b.name, c.pagesErr)
	}
	return c
}

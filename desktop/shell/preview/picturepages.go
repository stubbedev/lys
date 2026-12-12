package preview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/stubbedev/lys/lib/exif"

	"github.com/stubbedev/lys/desktop/imagedecode"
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
	if req.Page > 0 {
		return counted(loadPage(ctx, src, req.Path, f, info.Size, info, req.Page), req.Path, f, info.Size)
	}
	return counted(loadFirstPage(ctx, src, req, info), req.Path, f, info.Size)
}

// loadFirstPage decodes the picture file at req.Path whole, through the
// helper where only it decodes it.
func loadFirstPage(ctx context.Context, src Sources, req Request, info Info) Content {
	if !imagedecode.NeedsHelperFile(req.Path) {
		if c := loadPicture(ctx, src.Pictures, req.Path, req.Fit, info); !errors.Is(c.err, imagedecode.ErrNeedsHelper) {
			return c
		}
	}
	return loadConfined(ctx, src, req.Path, info, imagedecode.Orientation(req.Path))
}

// loadPage decodes page (from zero) of the picture r holds, size bytes
// named name, as a picture of its own within the budget, through the
// helper where only it decodes it. A picture of no known type takes its
// page's. A page past those the picture holds, and one that does not
// decode, is Undecodable.
func loadPage(ctx context.Context, src Sources, name string, r io.ReaderAt, size int64, info Info, page int) Content {
	p, err := imagedecode.OpenPage(r, size, page)
	if err != nil {
		return failed(info, Undecodable, fmt.Errorf("preview: page %d of %s: %w", page+1, name, err))
	}
	mimeType, need, err := p.Measure()
	if err != nil {
		return failed(info, Undecodable, fmt.Errorf("preview: page %d of %s: %w", page+1, name, err))
	}
	if info.Type == anyPicture {
		info.Type, info.Description = mimeType, src.MIME.Comment(mimeType)
	}
	orient := func() exif.Orientation { return p.Orientation(name) }
	c := src.Pictures.hold(ctx, info, name, need, orient, func() (imagedecode.Decoded, error) {
		img, err := p.Decode(name)
		return imagedecode.Decoded{Image: img}, err
	})
	if errors.Is(c.err, imagedecode.ErrNeedsHelper) {
		return loadWrittenConfined(ctx, src, p, info, orient())
	}
	return c
}

// counted is c, a page of the picture r holds, size bytes named name,
// with the pages the picture holds and why those past them do not show.
func counted(c Content, name string, r io.ReaderAt, size int64) Content {
	c.pages, c.pagesErr = imagedecode.Pages(r, size)
	if c.pagesErr != nil {
		c.pagesErr = fmt.Errorf("preview: the pages of %s: %w", name, c.pagesErr)
	}
	return c
}

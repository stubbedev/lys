package preview

import (
	"fmt"
	"image"
	"os"

	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/mediatype"
)

// Shape is what a file shows as and how large: the renderer, and for a
// picture, a thumbnail or a video its size in pixels as it shows,
// oriented; zero when that is not known.
type Shape struct {
	Renderer Renderer
	Size     image.Point
}

// ProbeShape is the shape the file at path will show in before it
// loads: the renderer its type names and, for a picture, its size from
// its header alone, no pixel decoded. A picture whose header does not
// say, and a video, are of unknown size, and a file on a network
// location, read only by its load, is still Loading. It fails only for
// a local file it cannot stat. Safe off the loop.
func ProbeShape(db *mime.Database, path string) (Shape, error) {
	if vfs.IsRemote(path) {
		return Shape{Renderer: Loading}, nil
	}
	info, err := stat(db, path)
	if err != nil {
		return Shape{}, fmt.Errorf("preview: the shape of %s: %w", path, err)
	}
	s := Shape{Renderer: RendererFor(db, info.Type)}
	if info.Dir {
		s.Renderer = Folder
	}
	if s.Renderer != Image || db.IsA(info.Type, mediatype.SVG) {
		return s, nil
	}
	size, ok := headerSize(path)
	if !ok {
		return s, nil
	}
	w, h := imagedecode.Orientation(path).Size(size.X, size.Y)
	s.Size = image.Pt(w, h)
	return s, nil
}

// headerSize is the size the header of the picture at path gives,
// false for a header no registered format reads: its load then says
// why it cannot show.
func headerSize(path string) (image.Point, bool) {
	f, err := os.Open(path) //nolint:gosec // the file being previewed
	if err != nil {
		return image.Point{}, false
	}
	defer func() { _ = f.Close() }()
	cfg, _, err := image.DecodeConfig(f)
	return image.Pt(cfg.Width, cfg.Height), err == nil && cfg.Width > 0 && cfg.Height > 0
}

// Fitted is the size a view showing s takes fitted into box, its title
// strip and padding aside: a picture's, a thumbnail's or a video's own
// shape, text and a document the box at most page wide; false while
// that cannot be known yet (a load running, a picture or video of
// unknown size). Zero and true is what has no size of its own: a
// file's icon, a folder, a message.
func (s Shape) Fitted(box image.Point, page int) (image.Point, bool) {
	return presentationOf(s.Renderer).fitted(s.Size, box, page)
}

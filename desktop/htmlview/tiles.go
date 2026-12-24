package htmlview

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"maps"
	"slices"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/lib/render"
)

// tile is a drawn tile: the straight pixels the page is drawn into, and
// the same pixels as the versioned image a renderer uploads again only
// where a redraw changed them, and that image as the image.Image a frame
// draws without boxing it anew.
type tile struct {
	mem   memory.Slice[byte]
	pix   *image.NRGBA
	shown render.VersionedImage
	boxed image.Image
}

// drawn versions the tile after region of it was drawn.
func (t *tile) drawn(region image.Rectangle) {
	t.shown.Version++
	t.shown.DirtySince, t.shown.Dirty = t.shown.Version-1, region
	t.boxed = t.shown
}

// held is where the tiles drawn so far lie, row by row.
func (d *Document) held() []place {
	return slices.SortedFunc(maps.Keys(d.tiles), func(a, b place) int {
		return cmp.Or(cmp.Compare(a.row, b.row), cmp.Compare(a.col, b.col))
	})
}

func newRaster(mem *memory.Shared, w, h int) (*image.NRGBA, memory.Slice[byte], error) {
	img, pix, err := offheap.NewRGBA(mem, w, h)
	if err != nil {
		return nil, pix, fmt.Errorf("htmlview: a tile: %w", err)
	}
	return &image.NRGBA{Pix: img.Pix, Stride: img.Stride, Rect: img.Rect}, pix, nil
}

// fresh is a tile to draw the document into: a spare as wide, else a
// new one.
func (d *Document) fresh() (*tile, error) {
	w := d.laid.deviceWidth()
	for i, t := range d.spare {
		if t.pix.Rect.Dx() == w {
			d.spare = append(d.spare[:i], d.spare[i+1:]...)
			return t, nil
		}
	}
	if err := d.free(d.spare...); err != nil {
		return nil, err
	}
	d.spare = d.spare[:0]
	pix, mem, err := newRaster(d.mem, w, tileRows)
	if err != nil {
		return nil, err
	}
	return &tile{mem: mem, pix: pix, shown: render.VersionedImage{RGBA: &image.RGBA{Pix: pix.Pix, Stride: pix.Stride, Rect: pix.Rect}, ID: render.NewImageID()}}, nil
}

// letGo keeps t to draw into again, up to spareTiles.
func (d *Document) letGo(t *tile) error {
	if len(d.spare) < spareTiles {
		d.spare = append(d.spare, t)
		return nil
	}
	return d.free(t)
}

func (d *Document) free(tiles ...*tile) error {
	if len(tiles) == 0 {
		return nil
	}
	bufs := make([]memory.Slice[byte], len(tiles))
	for i, t := range tiles {
		bufs[i] = t.mem
	}
	return offheap.Free(d.mem, bufs...)
}

// Close drops the document and waits for a decode it gave up to let go of
// the document's memory, for a host that closes that next.
func (d *Document) Close() error {
	return errors.Join(d.Drop(), d.pictures.bench.rest())
}

// Drop lets go of every tile drawn of the document and every picture
// decoded of it, and frees the memory they lie in: at once, but for what a
// decode under way works in, which is freed as it ends. The document draws
// and decodes again into new memory.
func (d *Document) Drop() error {
	d.forget()
	errs := []error{d.pictures.drop()}
	for k, t := range d.tiles {
		errs = append(errs, d.free(t))
		delete(d.tiles, k)
	}
	errs = append(errs, d.free(d.spare...))
	d.spare = nil
	if d.shift != nil {
		errs = append(errs, offheap.Free(d.mem, d.shiftMem))
		d.shift, d.shiftMem = nil, memory.Slice[byte]{}
	}
	return errors.Join(errs...)
}

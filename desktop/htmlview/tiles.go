package htmlview

import (
	"image"

	"github.com/stubbedev/lys/lib/render"
)

// tile is a drawn tile: the straight pixels the page is drawn into, and
// the same pixels as the versioned image a renderer uploads again only
// where a redraw changed them, and that image as the image.Image a frame
// draws without boxing it anew.
type tile struct {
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

// fresh is a tile to draw the document into: a spare as wide, else a
// new one.
func (d *Document) fresh() *tile {
	w := d.laid.deviceWidth()
	for i, t := range d.spare {
		if t.pix.Rect.Dx() == w {
			d.spare = append(d.spare[:i], d.spare[i+1:]...)
			return t
		}
	}
	d.spare = d.spare[:0]
	pix := image.NewNRGBA(image.Rect(0, 0, w, tileRows))
	return &tile{pix: pix, shown: render.VersionedImage{RGBA: &image.RGBA{Pix: pix.Pix, Stride: pix.Stride, Rect: pix.Rect}, ID: render.NewImageID()}}
}

// letGo keeps t to draw into again, up to spareTiles.
func (d *Document) letGo(t *tile) {
	if len(d.spare) < spareTiles {
		d.spare = append(d.spare, t)
	}
}

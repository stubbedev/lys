package htmlview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"maps"
	"math"
	"slices"

	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// Landing is what Land changed of the document: the boxes drawn again, and
// whether it was laid out anew instead, where a picture gave way to its
// alternative text. Failed is why a picture did not decode.
type Landing struct {
	Boxes  []Box
	Relaid bool
	Failed error
}

// OnPicture has told called whenever Land has something to do, on any
// goroutine: the host comes back to the document's own to call Land.
func (d *Document) OnPicture(told func()) { d.pictures.bench.onNews(told) }

// Land draws the picture decoded since the last Land, where the tiles drawn
// so far show it, and decodes the next. Once none waits, a document that
// lost pictures is laid out again, one time for them all.
func (d *Document) Land() (Landing, error) {
	p, failed, err := d.pictures.land()
	d.pictures.next()
	out := Landing{Failed: failed}
	if d.pictures.unlaid && d.pictures.running == nil {
		d.pictures.unlaid = false
		out.Relaid = true
		return out, errors.Join(err, d.layout(context.Background()))
	}
	if p == nil {
		return out, err
	}
	boxes, repaintErr := d.repaint(p)
	out.Boxes = boxes
	return out, errors.Join(err, repaintErr)
}

// Settle draws the tiles of device rows [from, to) of the document with
// every picture they show in place, waiting for each to decode: for a
// caller with no loop to come back to. It gives up with ctx's error once
// ctx is done.
func (d *Document) Settle(ctx context.Context, from, to int) error {
	first, last := tileSpan(from, to)
	for {
		for k := first; k <= last; k++ {
			if _, err := d.tile(k); err != nil {
				return err
			}
		}
		if d.pictures.running == nil && !d.pictures.unlaid {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("htmlview: waiting for the document's pictures: %w", ctx.Err())
		case <-d.pictures.bench.news:
		}
		if _, err := d.Land(); err != nil {
			return err
		}
	}
}

// repaint draws p again where the tiles drawn so far show it.
func (d *Document) repaint(p *picture) ([]Box, error) {
	var boxes []Box
	for _, k := range slices.Sorted(maps.Keys(d.tiles)) {
		t := d.tiles[k]
		region, err := d.shows(k, p)
		if err != nil {
			return boxes, err
		}
		if region = region.Intersect(t.pix.Rect); region.Empty() {
			continue
		}
		if err := d.draw(k, t, region); err != nil {
			return boxes, err
		}
		boxes = append(boxes, d.box(region.Add(image.Pt(0, k*tileRows))))
	}
	return boxes, nil
}

// shows is what p covers of tile k, in the tile's pixels.
func (d *Document) shows(k int, p *picture) (image.Rectangle, error) {
	asked, at := d.look(k)
	if err := d.page.Paint(&d.list, onerender.PaintOptions{Selection: d.sel.paint}); err != nil {
		return image.Rectangle{}, fmt.Errorf("htmlview: painting tile %d: %w", k, err)
	}
	var damage onerender.DamageRegion
	d.page.PictureDamage(&d.list, p, &damage)
	x0, y0, x1, y1 := damage.Device(d.laid.DPR)
	return image.Rect(x0, y0, x1, y1).Sub(image.Pt(0, int(math.Round((asked-at)*d.laid.DPR)))), nil
}

// box is r, device pixels of the document, in CSS px.
func (d *Document) box(r image.Rectangle) Box {
	px := d.at.DPR
	return Box{X: float64(r.Min.X) / px, Y: float64(r.Min.Y) / px, W: float64(r.Dx()) / px, H: float64(r.Dy()) / px}
}

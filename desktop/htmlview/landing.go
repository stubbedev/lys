package htmlview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// news tells a document's host that Land has something to do.
type news struct {
	// ready holds a token once there is.
	ready chan struct{}

	mu   sync.Mutex
	told func()
}

func (n *news) tell() {
	select {
	case n.ready <- struct{}{}:
	default:
	}
	n.mu.Lock()
	told := n.told
	n.mu.Unlock()
	if told != nil {
		told()
	}
}

// Landing is what Land changed of the document: the boxes drawn again, and
// whether another layout took its place instead. Failed is why a picture did
// not decode.
type Landing struct {
	Boxes  []Box
	Relaid bool
	Failed error
}

// OnNews has told called whenever Land has something to do, on any
// goroutine: the host comes back to the document's own to call Land. News
// there is already is told at once.
func (d *Document) OnNews(told func()) {
	d.news.mu.Lock()
	d.news.told = told
	d.news.mu.Unlock()
	if len(d.news.ready) > 0 {
		told()
	}
}

// Land puts in place what was made for the document since the last Land. A
// layout for the viewport asked for takes that of the one shown. A picture is
// drawn where the tiles drawn so far show it, and the next decoded; once none
// waits, a document whose pictures changed is laid out again, one time for
// them all.
func (d *Document) Land() (Landing, error) {
	select {
	case <-d.news.ready:
	default:
	}
	halted := d.halt()
	relaid, layoutErr := d.landLayout()
	p, failed, err := d.pictures.land()
	d.pictures.next()
	out := Landing{Relaid: relaid, Failed: failed}
	err = errors.Join(halted, layoutErr, err)
	d.keepUp()
	if p == nil {
		return out, err
	}
	boxes, repaintErr := d.repaint(p)
	out.Boxes = boxes
	return out, errors.Join(err, repaintErr)
}

// keepUp lays the document out again where its pictures are not what it is
// laid out with, once none decodes.
func (d *Document) keepUp() {
	if d.pictures.running == nil && d.changes != d.pictures.changes() {
		d.layOut(d.another())
	}
}

// Supply gives the document the pictures that were to come ([Source.ToCome]),
// by their URLs: one that is not in got shows as its alternative text. One
// whose box has its size already is drawn there once Land puts it in place;
// for the others the document is laid out again, one time for them all. A
// picture left out may come with a later call.
func (d *Document) Supply(got map[string][]byte) error {
	halted := d.halt()
	came := d.pictures.arrive(got)
	if !d.page.PicturesCame() {
		d.pictures.change()
	}
	_, err := d.repaint(came...)
	d.pictures.start()
	d.keepUp()
	return errors.Join(halted, err)
}

// settled reports whether nothing is being made for the document.
func (d *Document) settled() bool {
	return d.reflow == nil && d.pictures.running == nil && d.changes == d.pictures.changes()
}

// Settle draws the tiles of part of the document, in device pixels, laid out
// for the viewport asked for and with every picture they show in place,
// waiting for each: for a caller with no loop to come back to. It gives up
// with ctx's error once ctx is done.
func (d *Document) Settle(ctx context.Context, part image.Rectangle) error {
	for {
		if d.reflow == nil {
			if err := d.drawn(part); err != nil {
				return err
			}
		}
		if d.settled() {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("htmlview: waiting for the document: %w", ctx.Err())
		case <-d.news.ready:
		}
		if _, err := d.Land(); err != nil {
			return err
		}
	}
}

// drawn draws the tiles part of the document lies in.
func (d *Document) drawn(part image.Rectangle) error {
	tiled := d.inTiles(part)
	if tiled.Empty() {
		return nil
	}
	first, last := d.span(tiled)
	for row := first.row; row <= last.row; row++ {
		for col := first.col; col <= last.col; col++ {
			if _, err := d.tile(place{col: col, row: row}); err != nil {
				return err
			}
		}
	}
	return nil
}

// repaint draws the pictures again where the tiles drawn so far show them.
func (d *Document) repaint(shown ...*picture) ([]Box, error) {
	if len(shown) == 0 {
		return nil, nil
	}
	var boxes []Box
	for _, at := range d.held() {
		t := d.tiles[at]
		region, err := d.shows(at, shown)
		if err != nil {
			return boxes, err
		}
		if region = region.Intersect(t.pix.Rect); region.Empty() {
			continue
		}
		if err := d.draw(at, t, region); err != nil {
			return boxes, err
		}
		boxes = append(boxes, d.box(region.Add(d.origin(at))))
	}
	return boxes, nil
}

// shows is what the pictures cover of the tile at, in the tile's pixels.
func (d *Document) shows(at place, shown []*picture) (image.Rectangle, error) {
	if err := d.paint(at); err != nil {
		return image.Rectangle{}, err
	}
	return d.covered(shown...), nil
}

// covered is what the pictures cover of the tile whose display list was made
// last, in its pixels.
func (d *Document) covered(shown ...*picture) image.Rectangle {
	var damage onerender.DamageRegion
	for _, p := range shown {
		d.page.PictureDamage(&d.list, p, &damage)
	}
	x0, y0, x1, y1 := damage.Device(d.laid.DPR)
	return image.Rect(x0, y0, x1, y1)
}

// box is r, device pixels of the document, in CSS px.
func (d *Document) box(r image.Rectangle) Box {
	px := d.at.DPR
	return Box{X: float64(r.Min.X) / px, Y: float64(r.Min.Y) / px, W: float64(r.Dx()) / px, H: float64(r.Dy()) / px}
}

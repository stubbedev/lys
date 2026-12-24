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
// goroutine: the host comes back to the document's own to call Land.
func (d *Document) OnNews(told func()) {
	d.news.mu.Lock()
	defer d.news.mu.Unlock()
	d.news.told = told
}

// Land puts in place what was made for the document since the last Land. A
// layout for the viewport asked for takes that of the one shown. A picture is
// drawn where the tiles drawn so far show it, and the next decoded; once none
// waits, a document that lost pictures is laid out again, one time for them
// all.
func (d *Document) Land() (Landing, error) {
	relaid, layoutErr := d.landLayout()
	p, failed, err := d.pictures.land()
	d.pictures.next()
	out := Landing{Relaid: relaid, Failed: failed}
	err = errors.Join(layoutErr, err)
	if d.pictures.running == nil && d.lost != d.pictures.losses() {
		d.layOut(d.another())
	}
	if p == nil {
		return out, err
	}
	boxes, repaintErr := d.repaint(p)
	out.Boxes = boxes
	return out, errors.Join(err, repaintErr)
}

// settled reports whether nothing is being made for the document.
func (d *Document) settled() bool {
	return d.reflow == nil && d.pictures.running == nil && d.lost == d.pictures.losses()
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
	first, last := d.span(part)
	for row := first.row; row <= last.row; row++ {
		for col := first.col; col <= last.col; col++ {
			if _, err := d.tile(place{col: col, row: row}); err != nil {
				return err
			}
		}
	}
	return nil
}

// repaint draws p again where the tiles drawn so far show it.
func (d *Document) repaint(p *picture) ([]Box, error) {
	var boxes []Box
	for _, at := range d.held() {
		t := d.tiles[at]
		region, err := d.shows(at, p)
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

// shows is what p covers of the tile at, in the tile's pixels.
func (d *Document) shows(at place, p *picture) (image.Rectangle, error) {
	short := d.look(at)
	if err := d.paint(); err != nil {
		return image.Rectangle{}, fmt.Errorf("htmlview: painting tile %+v: %w", at, err)
	}
	var damage onerender.DamageRegion
	d.page.PictureDamage(&d.list, p, &damage)
	x0, y0, x1, y1 := damage.Device(d.laid.DPR)
	return image.Rect(x0, y0, x1, y1).Sub(short), nil
}

// box is r, device pixels of the document, in CSS px.
func (d *Document) box(r image.Rectangle) Box {
	px := d.at.DPR
	return Box{X: float64(r.Min.X) / px, Y: float64(r.Min.Y) / px, W: float64(r.Dx()) / px, H: float64(r.Dy()) / px}
}

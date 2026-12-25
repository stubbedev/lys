package htmlview

import (
	"context"
	"errors"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/third_party/onerender/raster"
)

// ahead is a tile being drawn before it is in view, off the goroutine the
// document belongs to. Until done is closed the display list is that
// goroutine's, and so are the page's fonts and pictures: what draws or changes
// the page halts it first.
type ahead struct {
	at   place
	tile *tile
	stop context.CancelFunc
	done chan struct{}
	err  error
}

func (a *ahead) over() bool {
	select {
	case <-a.done:
		return true
	default:
		return false
	}
}

// scrolling is where a document was drawn last, from which the tile it
// scrolls to next follows: top is the device row it was drawn from, and up
// says it lay lower before that.
type scrolling struct {
	top   int
	up    bool
	ahead *ahead
}

// drawAhead has the tile the document scrolls to next drawn, which part, in
// the tiles from first to last, does not show yet: one at a time, below part
// until the document is scrolled up.
func (d *Document) drawAhead(part image.Rectangle, first, last place) error {
	if part.Min.Y != d.top {
		d.top, d.up = part.Min.Y, part.Min.Y < d.top
	}
	if d.ahead != nil {
		return nil
	}
	next := place{col: first.col, row: last.row + 1}
	if d.up {
		next.row = first.row - 1
	}
	if next.row < 0 || next.row*tileRows >= d.deviceHeight() {
		return nil
	}
	for ; next.col <= last.col; next.col++ {
		if d.tiles[next] == nil {
			return d.start(next)
		}
	}
	return nil
}

// start draws the tile at p on a goroutine of its own, from a display list
// made on this one.
func (d *Document) start(p place) error {
	t, err := d.fresh(d.tileHeight(p.row))
	if err != nil {
		return err
	}
	if err := d.paint(p); err != nil {
		return errors.Join(err, d.letGo(t))
	}
	d.noteMoving(t)
	ctx, stop := context.WithCancel(context.Background())
	a := &ahead{at: p, tile: t, stop: stop, done: make(chan struct{})}
	d.ahead = a
	list, opts, pictures := &d.list, d.rasterOptions(), d.pictures
	go func() {
		waits := false
		defer func() {
			if p := recover(); p != nil {
				a.err = fmt.Errorf("%w: %v", ErrPanicked, p)
			}
			close(a.done)
			if waits {
				pictures.bench.news.tell()
			}
		}()
		a.err = raster.DrawRegionContext(ctx, t.pix, t.pix.Rect, list, opts)
		waits = len(pictures.waiting) > 0
	}()
	return nil
}

// halt ends the drawing of a tile ahead. One drawn is kept; one that is not is
// drawn by the frame that shows it, which tells why where it cannot be.
func (d *Document) halt() error {
	a := d.ahead
	if a == nil {
		return nil
	}
	a.stop()
	<-a.done
	d.ahead = nil
	if a.err != nil {
		return d.letGo(a.tile)
	}
	a.tile.drawn(a.tile.pix.Rect)
	d.tiles[a.at] = a.tile
	return nil
}

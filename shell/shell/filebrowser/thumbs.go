package filebrowser

import (
	"context"
	"errors"
	"log"
	"slices"

	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

type thumbKey struct {
	path string
	px   int
}

// thumbMaker makes a thumbnail px device pixels square, off the loop.
type thumbMaker func(ctx context.Context, th *thumbnail.Thumbnailer, px int) (thumbnail.Raster, error)

// defaultThumbBudget is the most bytes of thumbnails a browse keeps of
// the folder it shows: well over a screen of them at any scale.
const defaultThumbBudget = 64 << 20

// thumbSet is the thumbnails of the folder a browse shows: found (nil
// for a file without one), within a byte budget that lets go of those
// drawn least recently, evicted those it let go of and not freed yet,
// waiting the lookups asked for and not landed, queue those of them
// not started, in the order they were asked, running how many are
// started, and the context the lookups run under, cancelled when the
// browse ends or leaves the folder.
type thumbSet struct {
	dir         string
	found       *lru.Cache[thumbKey, *thumbnail.Raster]
	evicted     []thumbnail.Raster
	waiting     map[thumbKey]*thumbJob
	queue       []*thumbJob
	running     int
	dispatching bool
	ctx         context.Context
	cancel      context.CancelFunc
}

// newThumbSet is the thumbnails of dir, holding at most budget bytes.
func newThumbSet(dir string, budget int) *thumbSet {
	ctx, cancel := context.WithCancel(context.Background())
	ts := &thumbSet{dir: dir, waiting: map[thumbKey]*thumbJob{}, ctx: ctx, cancel: cancel}
	ts.found = lru.NewEvicting(budget, func(_ thumbKey, r *thumbnail.Raster) {
		if r != nil {
			ts.evicted = append(ts.evicted, *r)
		}
	})
	return ts
}

// takeEvicted hands over the thumbnails the budget let go of.
func (ts *thumbSet) takeEvicted() []thumbnail.Raster {
	out := ts.evicted
	ts.evicted = nil
	return out
}

// release ends the set's lookups and hands over every thumbnail it
// holds, keeping none.
func (ts *thumbSet) release() []thumbnail.Raster {
	ts.cancel()
	rasters := ts.takeEvicted()
	ts.found.Each(func(_ thumbKey, r *thumbnail.Raster) {
		if r != nil {
			rasters = append(rasters, *r)
		}
	})
	ts.found.DropAll()
	ts.waiting, ts.queue = map[thumbKey]*thumbJob{}, nil
	return rasters
}

// forgetThumbs frees thumbnails nothing draws any more: the renderer
// forgets their textures, and their pixels go once every List recorded
// until now has ended.
func (c *Browser) forgetThumbs(rasters []thumbnail.Raster) {
	if len(rasters) == 0 {
		return
	}
	for _, r := range rasters {
		c.d.ForgetImage(r.Image.ID)
	}
	th := c.thumbnailer
	render.Retire(func() {
		if err := th.Free(rasters...); err != nil {
			log.Printf("file browser: freeing %d thumbnails: %v", len(rasters), err)
		}
	})
}

// showThumbsOf makes dir the folder whose thumbnails the browse keeps,
// freeing those of the folder before.
func (c *Browser) showThumbsOf(dir string) {
	if c.thumbs.dir == dir {
		return
	}
	c.forgetThumbs(c.thumbs.release())
	c.thumbs = newThumbSet(dir, c.thumbBudget)
}

// thumbJob is a thumbnail lookup asked for: the slots showing their
// fallback icon until it lands, and, once it is started, what stops it.
type thumbJob struct {
	key   thumbKey
	make  thumbMaker
	slots []*thumbSlot
	stop  context.CancelFunc
}

// thumbSlot is the themed icon a row shows for a file until its
// thumbnail lands, when set puts the thumbnail in its place. A slot
// that paints is in view, so it asks for its thumbnail again (want)
// when the lookup was let go of as its row left the view; again builds
// the row's icon anew.
type thumbSlot struct {
	*widget.Icon
	set   func(widget.Widget)
	want  func(*thumbSlot)
	again func()
}

// Paint draws the icon and asks for the thumbnail.
func (s *thumbSlot) Paint(cv *render.Canvas) {
	s.Icon.Paint(cv)
	s.want(s)
}

// thumb is the file at path's thumbnail, a px square, when a lookup
// found it, else the themed icon named fallback, which set replaces
// with the thumbnail when it lands; each file is looked up once per
// browse however often its row is rebuilt, and every row draws the one
// raster. The lookups run thumbnail.Workers at a time, those of the
// rows in view first and only theirs: a lookup whose row left the view
// is let go of, and one running is stopped. A lookup that ends after
// its browse did lands nowhere: its raster is freed at once.
func (c *Browser) thumb(path string, px int, fallback string, set func(widget.Widget), make thumbMaker) widget.Widget {
	key := thumbKey{path, px}
	ts := c.thumbs
	again := func() { set(c.thumb(path, px, fallback, set, make)) }
	done, landed := ts.found.Get(key)
	if landed && done != nil {
		return c.thumbPicture(ts, key, done.Image, again)
	}
	icon := widget.NewThemeIcon(fallback, px)
	if landed || ts.ctx.Err() != nil {
		return icon
	}
	slot := &thumbSlot{Icon: icon, set: set, again: again}
	slot.want = func(s *thumbSlot) { c.wantThumb(ts, key, s, make) }
	slot.want(slot)
	return slot
}

// wantThumb asks for key's thumbnail for slot, unless it landed or the
// browse ended, and has the lookups started once the loop is free.
func (c *Browser) wantThumb(ts *thumbSet, key thumbKey, slot *thumbSlot, make thumbMaker) {
	if ts.ctx.Err() != nil {
		return
	}
	if _, landed := ts.found.Get(key); landed {
		return
	}
	j := ts.waiting[key]
	if j == nil {
		j = &thumbJob{key: key, make: make}
		ts.waiting[key] = j
		ts.queue = append(ts.queue, j)
	}
	if !slices.Contains(j.slots, slot) {
		j.slots = append(j.slots, slot)
	}
	if !ts.dispatching {
		ts.dispatching = true
		c.d.Invoke(func() {
			ts.dispatching = false
			c.dispatchThumbs(ts)
		})
	}
}

// dispatchThumbs starts the lookups of the rows in view, top to
// bottom, while fewer than thumbnail.Workers run; lets go of the
// lookups queued for rows out of view and stops those running for
// them. A view not laid out yet shows no row, so nothing is known to
// be out of it: its lookups start in the order they were asked.
func (c *Browser) dispatchThumbs(ts *thumbSet) {
	if ts.ctx.Err() != nil {
		return
	}
	shown := c.shownThumbs()
	if shown == nil {
		for _, j := range ts.queue {
			if ts.running == thumbnail.Workers {
				break
			}
			c.startThumb(ts, j)
		}
		ts.queue = slices.DeleteFunc(ts.queue, func(j *thumbJob) bool { return j.stop != nil })
		return
	}
	for _, key := range shown {
		if ts.running == thumbnail.Workers {
			break
		}
		if j := ts.waiting[key]; j != nil && j.stop == nil {
			c.startThumb(ts, j)
		}
	}
	ts.queue = slices.DeleteFunc(ts.queue, func(j *thumbJob) bool {
		if j.stop != nil {
			return true
		}
		if slices.Contains(shown, j.key) {
			return false
		}
		delete(ts.waiting, j.key)
		return true
	})
	for _, j := range ts.waiting {
		if j.stop != nil && !slices.Contains(shown, j.key) {
			j.stop()
		}
	}
}

// shownThumbs are the thumbnail keys of the active view's rows in
// view, top to bottom; nil while it shows none.
func (c *Browser) shownThumbs() []thumbKey {
	view := c.activeView()
	rows := view.Children()
	if len(rows) == 0 {
		return nil
	}
	px := rowIconPx
	if c.s.view.grid {
		px = gridIconPx
	}
	keys := make([]thumbKey, 0, len(rows))
	for _, r := range rows {
		row, ok := r.(widget.Boundser)
		if !ok {
			continue
		}
		b := row.Bounds()
		if i := view.IndexAt(widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}); i >= 0 && i < len(c.s.entries) {
			keys = append(keys, thumbKey{c.s.entries[i].Path, px})
		}
	}
	return keys
}

// startThumb runs j's lookup on a worker, at the device size its slot
// shows at.
func (c *Browser) startThumb(ts *thumbSet, j *thumbJob) {
	ctx, stop := context.WithCancel(ts.ctx)
	j.stop = stop
	ts.running++
	th, make, px := c.thumbnailer, j.make, c.thumbPx(j.key.px)
	c.thumbWork.Go(c.spawnThumb, func() {
		if err := ctx.Err(); err != nil {
			c.d.Invoke(func() { c.landThumb(ts, j, thumbnail.Raster{}, err) })
			return
		}
		done, err := make(ctx, th, px)
		if err != nil {
			c.d.Invoke(func() { c.landThumb(ts, j, thumbnail.Raster{}, err) })
			return
		}
		c.thumbWork.Deliver(c.d.Invoke, func() { c.landThumb(ts, j, done, nil) }, func() {
			if err := th.Free(done); err != nil {
				log.Printf("file browser: freeing the thumbnail of %s that landed after shutdown: %v", j.key.path, err)
			}
		})
	})
}

// thumbPx is the device size of a px thumbnail in the browse's tree:
// made at it, a thumbnail draws pixel for pixel, never resampled on
// the loop. While the tree's scale is not known yet it is twice px.
func (c *Browser) thumbPx(px int) int {
	num, denom := widget.DeviceScaleOf(c.activeView())
	if num == 0 {
		return 2 * px
	}
	return (px*num + denom - 1) / denom
}

// landThumb fills j's slots with the thumbnail done, records a file
// without one on err, and starts the next lookups; a lookup stopped as
// its rows left the view is asked for again, which starts it should
// they be back in view and lets it go otherwise. A thumbnail landing
// after its browse ended is freed.
func (c *Browser) landThumb(ts *thumbSet, j *thumbJob, done thumbnail.Raster, err error) {
	j.stop()
	if ts.ctx.Err() != nil {
		if err == nil {
			if err := c.thumbnailer.Free(done); err != nil {
				log.Printf("file browser: freeing the thumbnail of %s that landed after its browse: %v", j.key.path, err)
			}
		}
		return
	}
	ts.running--
	delete(ts.waiting, j.key)
	switch {
	case err == nil:
		ts.found.Put(j.key, &done, len(done.Image.Pix))
		for _, s := range j.slots {
			s.set(c.thumbPicture(ts, j.key, done.Image, s.again))
		}
		c.forgetThumbs(ts.takeEvicted())
	case errors.Is(err, context.Canceled):
		again := &thumbJob{key: j.key, make: j.make, slots: j.slots}
		ts.waiting[j.key] = again
		ts.queue = append(ts.queue, again)
	default:
		ts.found.Put(j.key, nil, 0)
	}
	c.dispatchThumbs(ts)
}

// thumbPicture is a landed thumbnail a row shows, a px square. It draws
// only while its set holds the raster, and draws it as recently used:
// one the budget let go of is freed, so the row asks for its thumbnail
// again (lost) instead.
type thumbPicture struct {
	*widget.Image
	held  func() bool
	lost  func()
	asked bool
}

// Paint draws the thumbnail while it is held.
func (p *thumbPicture) Paint(cv *render.Canvas) {
	if p.held() {
		p.Image.Paint(cv)
		return
	}
	if !p.asked {
		p.asked = true
		p.lost()
	}
}

// thumbPicture shows done, key's thumbnail in ts, building the row's
// icon again once ts lets go of it.
func (c *Browser) thumbPicture(ts *thumbSet, key thumbKey, done render.StillImage, again func()) *thumbPicture {
	img := widget.NewImage(done)
	img.SetScale(widget.ImageCover)
	img.AddClass("file-chooser-thumb")
	widgets.Pin(img, key.px, key.px)
	return &thumbPicture{
		Image: img,
		held: func() bool {
			r, ok := ts.found.Get(key)
			return ok && r != nil && r.Image.ID == done.ID
		},
		lost: func() {
			c.d.Invoke(func() {
				if c.thumbs == ts {
					again()
				}
			})
		},
	}
}

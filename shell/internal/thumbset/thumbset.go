// Package thumbset keeps the thumbnails a virtualized view of files
// shows: each file is looked up once per set, off the loop, the cells
// in view first and only theirs, within a byte budget that lets go of
// those drawn least recently. A cell shows its file's themed icon until
// the thumbnail lands, and for good when there is none.
package thumbset

import (
	"context"
	"errors"
	"log"
	"slices"

	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/internal/handoff"
	"github.com/stubbedev/lys/ui/widget"
)

// Key is a thumbnail of the file at Path, Px logical pixels square.
type Key struct {
	Path string
	Px   int
}

// Maker makes a thumbnail px device pixels square through th, off the
// loop.
type Maker func(ctx context.Context, th *thumbnail.Thumbnailer, px int) (thumbnail.Raster, error)

// Deps are what a Set looks thumbnails up and shows them through.
type Deps struct {
	// Thumbnailer makes the thumbnails and frees them.
	Thumbnailer *thumbnail.Thumbnailer
	// Invoke runs fn on the loop; Spawn starts a lookup's worker off it.
	Invoke, Spawn func(fn func())
	// Work carries the thumbnails made onto the loop, and frees those
	// the loop never takes.
	Work *handoff.Handoffs
	// ForgetImage drops the renderer's copy of a thumbnail nothing
	// draws any more (app.Application.ForgetImage).
	ForgetImage func(render.ImageID)
	// Shown are the keys of the cells in view, in order; nil while the
	// view shows none, so nothing is known to be out of it (InView).
	Shown func() []Key
	// DevicePx is the device size a px thumbnail draws at pixel for
	// pixel (DevicePx).
	DevicePx func(px int) int
	// Class styles a thumbnail that landed.
	Class string
}

// Set is the thumbnails of one view of files: found (nil for a file
// without one), within a byte budget that lets go of those drawn least
// recently, evicted those it let go of and not freed yet, waiting the
// lookups asked for and not landed, queue those of them not started, in
// the order they were asked, running how many are started, and the
// context the lookups run under, cancelled once the set ends. Its
// methods run on the loop.
type Set struct {
	d           Deps
	found       *lru.Cache[Key, *thumbnail.Raster]
	evicted     []thumbnail.Raster
	waiting     map[Key]*job
	queue       []*job
	running     int
	dispatching bool
	ctx         context.Context
	cancel      context.CancelFunc
}

// New is a set over d holding at most budget bytes of thumbnails.
func New(d Deps, budget int) *Set {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Set{d: d, waiting: map[Key]*job{}, ctx: ctx, cancel: cancel}
	s.found = lru.NewEvicting(budget, func(_ Key, r *thumbnail.Raster) {
		if r != nil {
			s.evicted = append(s.evicted, *r)
		}
	})
	return s
}

// Found is the thumbnail the set found for key, nil for a file without
// one, and whether its lookup landed.
func (s *Set) Found(key Key) (*thumbnail.Raster, bool) { return s.found.Get(key) }

// Each runs fn over every lookup that landed, nil for a file without a
// thumbnail.
func (s *Set) Each(fn func(Key, *thumbnail.Raster)) { s.found.Each(fn) }

// Len is how many lookups landed and are held.
func (s *Set) Len() int { return s.found.Len() }

// Cost is the bytes of the thumbnails held.
func (s *Set) Cost() int { return s.found.Cost() }

// Asked reports key's lookup asked for and not landed.
func (s *Set) Asked(key Key) bool {
	_, ok := s.waiting[key]
	return ok
}

// Waiting is how many lookups are asked for and not landed.
func (s *Set) Waiting() int { return len(s.waiting) }

// End stops the set's lookups: none starts again, and those landing
// later are freed.
func (s *Set) End() { s.cancel() }

// Release ends the set and frees every thumbnail it holds: the
// renderer forgets their textures, and their pixels go once every List
// recorded until now has ended.
func (s *Set) Release() {
	s.cancel()
	s.found.DropAll()
	s.waiting, s.queue = map[Key]*job{}, nil
	s.forget(s.takeEvicted())
}

func (s *Set) takeEvicted() []thumbnail.Raster {
	out := s.evicted
	s.evicted = nil
	return out
}

func (s *Set) forget(rasters []thumbnail.Raster) {
	if len(rasters) == 0 {
		return
	}
	for _, r := range rasters {
		s.d.ForgetImage(r.Image.ID)
	}
	th := s.d.Thumbnailer
	render.Retire(func() {
		if err := th.Free(rasters...); err != nil {
			log.Printf("thumbnails: freeing %d thumbnails: %v", len(rasters), err)
		}
	})
}

// job is a lookup asked for: the slots showing their fallback icon
// until it lands, and, once it is started, what stops it.
type job struct {
	key   Key
	make  Maker
	slots []*Slot
	stop  context.CancelFunc
}

// Slot is the themed icon a cell shows for a file until its thumbnail
// lands, when set puts the thumbnail in its place. A slot that paints
// is in view, so it asks for its thumbnail again (want) when the lookup
// was let go of as its cell left the view; again builds the cell's
// icon anew.
type Slot struct {
	*widget.Icon
	set   func(widget.Widget)
	want  func(*Slot)
	again func()
}

// Paint draws the icon and asks for the thumbnail.
func (s *Slot) Paint(cv *render.Canvas) {
	s.Icon.Paint(cv)
	s.want(s)
}

// Thumb is key's thumbnail when a lookup found it, else the themed icon
// named fallback, which set replaces with the thumbnail when it lands;
// make makes it. Every cell draws the one raster, however often it is
// rebuilt. The lookups run thumbnail.Workers at a time, those of the
// cells in view first and only theirs: a lookup whose cell left the
// view is let go of, and one running is stopped.
func (s *Set) Thumb(key Key, fallback string, set func(widget.Widget), make Maker) widget.Widget {
	again := func() { set(s.Thumb(key, fallback, set, make)) }
	done, landed := s.found.Get(key)
	if landed && done != nil {
		return s.picture(key, done.Image, again)
	}
	icon := widget.NewThemeIcon(fallback, key.Px)
	if landed || s.ctx.Err() != nil {
		return icon
	}
	slot := &Slot{Icon: icon, set: set, again: again}
	slot.want = func(sl *Slot) { s.want(key, sl, make) }
	slot.want(slot)
	return slot
}

// want asks for key's thumbnail for slot, unless it landed or the set
// ended, and has the lookups started once the loop is free.
func (s *Set) want(key Key, slot *Slot, make Maker) {
	if s.ctx.Err() != nil {
		return
	}
	if _, landed := s.found.Get(key); landed {
		return
	}
	j := s.waiting[key]
	if j == nil {
		j = &job{key: key, make: make}
		s.waiting[key] = j
		s.queue = append(s.queue, j)
	}
	if !slices.Contains(j.slots, slot) {
		j.slots = append(j.slots, slot)
	}
	if !s.dispatching {
		s.dispatching = true
		s.d.Invoke(func() {
			s.dispatching = false
			s.dispatch()
		})
	}
}

// dispatch starts the lookups of the cells in view, in order, while
// fewer than thumbnail.Workers run; lets go of the lookups queued for
// cells out of view and stops those running for them. A view not laid
// out yet shows no cell, so nothing is known to be out of it: its
// lookups start in the order they were asked.
func (s *Set) dispatch() {
	if s.ctx.Err() != nil {
		return
	}
	shown := s.d.Shown()
	if shown == nil {
		for _, j := range s.queue {
			if s.running == thumbnail.Workers {
				break
			}
			s.start(j)
		}
		s.queue = slices.DeleteFunc(s.queue, func(j *job) bool { return j.stop != nil })
		return
	}
	for _, key := range shown {
		if s.running == thumbnail.Workers {
			break
		}
		if j := s.waiting[key]; j != nil && j.stop == nil {
			s.start(j)
		}
	}
	s.queue = slices.DeleteFunc(s.queue, func(j *job) bool {
		if j.stop != nil {
			return true
		}
		if slices.Contains(shown, j.key) {
			return false
		}
		delete(s.waiting, j.key)
		return true
	})
	for _, j := range s.waiting {
		if j.stop != nil && !slices.Contains(shown, j.key) {
			j.stop()
		}
	}
}

// start runs j's lookup on a worker, at the device size its slot shows
// at.
func (s *Set) start(j *job) {
	ctx, stop := context.WithCancel(s.ctx)
	j.stop = stop
	s.running++
	th, make, px, work := s.d.Thumbnailer, j.make, s.d.DevicePx(j.key.Px), s.d.Work
	work.Go(s.d.Spawn, func() {
		if err := ctx.Err(); err != nil {
			s.d.Invoke(func() { s.land(j, thumbnail.Raster{}, err) })
			return
		}
		done, err := make(ctx, th, px)
		if err != nil {
			s.d.Invoke(func() { s.land(j, thumbnail.Raster{}, err) })
			return
		}
		work.Deliver(s.d.Invoke, func() { s.land(j, done, nil) }, func() {
			if err := th.Free(done); err != nil {
				log.Printf("thumbnails: freeing the thumbnail of %s that landed after shutdown: %v", j.key.Path, err)
			}
		})
	})
}

// land fills j's slots with the thumbnail done, records a file without
// one on err, and starts the next lookups; a lookup stopped as its
// cells left the view is asked for again, which starts it should they
// be back in view and lets it go otherwise. A thumbnail landing after
// its set ended is freed.
func (s *Set) land(j *job, done thumbnail.Raster, err error) {
	j.stop()
	if s.ctx.Err() != nil {
		if err == nil {
			if err := s.d.Thumbnailer.Free(done); err != nil {
				log.Printf("thumbnails: freeing the thumbnail of %s that landed after its set ended: %v", j.key.Path, err)
			}
		}
		return
	}
	s.running--
	delete(s.waiting, j.key)
	switch {
	case err == nil:
		s.found.Put(j.key, &done, len(done.Image.Pix))
		for _, sl := range j.slots {
			sl.set(s.picture(j.key, done.Image, sl.again))
		}
		s.forget(s.takeEvicted())
	case errors.Is(err, context.Canceled):
		again := &job{key: j.key, make: j.make, slots: j.slots}
		s.waiting[j.key] = again
		s.queue = append(s.queue, again)
	default:
		s.found.Put(j.key, nil, 0)
	}
	s.dispatch()
}

// Picture is a landed thumbnail a cell shows, a px square. It draws
// only while its set holds the raster, and draws it as recently used:
// one the budget let go of is freed, so the cell asks for its thumbnail
// again (lost) instead.
type Picture struct {
	*widget.Image
	held  func() bool
	lost  func()
	asked bool
}

// Held reports the set still holding the raster the picture draws.
func (p *Picture) Held() bool { return p.held() }

// Paint draws the thumbnail while it is held.
func (p *Picture) Paint(cv *render.Canvas) {
	if p.held() {
		p.Image.Paint(cv)
		return
	}
	if !p.asked {
		p.asked = true
		p.lost()
	}
}

// picture shows done, key's thumbnail, building the cell's icon again
// once the set lets go of it.
func (s *Set) picture(key Key, done render.StillImage, again func()) *Picture {
	img := widget.NewImage(done)
	img.SetScale(widget.ImageCover)
	img.AddClass(s.d.Class)
	widgets.Pin(img, key.Px, key.Px)
	return &Picture{
		Image: img,
		held: func() bool {
			r, ok := s.found.Get(key)
			return ok && r != nil && r.Image.ID == done.ID
		},
		lost: func() {
			s.d.Invoke(func() {
				if s.ctx.Err() == nil {
					again()
				}
			})
		},
	}
}

// InView are the keys of view's cells in view, in order, key naming
// each by its index (false for one without a thumbnail); nil while view
// shows none.
func InView(view *widget.List, key func(i int) (Key, bool)) []Key {
	cells := view.Children()
	if len(cells) == 0 {
		return nil
	}
	keys := make([]Key, 0, len(cells))
	for _, c := range cells {
		cell, ok := c.(widget.Boundser)
		if !ok {
			continue
		}
		b := cell.Bounds()
		if k, ok := key(view.IndexAt(widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})); ok {
			keys = append(keys, k)
		}
	}
	return keys
}

// DevicePx is the device size of a px thumbnail in w's tree: made at
// it, a thumbnail draws pixel for pixel, never resampled on the loop.
// While the tree's scale is not known yet it is twice px.
func DevicePx(w widget.Widget, px int) int {
	scale := widget.DeviceScaleOf(w)
	if scale.Num == 0 {
		return 2 * px
	}
	return (px*scale.Num + scale.Denom - 1) / scale.Denom
}

package htmlview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"iter"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/imagedecode"
)

// motion is where a picture that plays is: at frame, after plays times through
// them all. next is the frame after that, decoded while this one shows, and
// late says it was due before that. bytes is what the picture holds as it
// plays, and still says it is to play no more.
type motion struct {
	of    *imagedecode.Moving
	bytes int64
	frame int
	plays int
	next  bitmap
	late  bool
	still bool
}

func (m *motion) after() int { return (m.frame + 1) % m.of.Len() }

// ended reports whether the picture stays at the frame it is at.
func (m *motion) ended() bool {
	return m.of.Loops() > 0 && m.after() == 0 && m.plays+1 >= m.of.Loops()
}

// playing are the pictures of a document that move, those of them whose next
// frame is to be decoded, those yet to be opened, and the bytes they hold as
// they play.
type playing struct {
	pictures []*picture
	frames   []*picture
	unopened []*picture
	bytes    int64
}

// Playing is a picture of a document that moves.
type Playing struct{ picture *picture }

// moved is a picture that moves in a tile, and where in it.
type moved struct {
	picture *picture
	region  image.Rectangle
}

// moves notes that p moves, by the bytes it holds as it does, 0 for one that
// does not. One past the budget stands still.
func (ps *pictures) moves(p *picture, bytes int64) {
	m := &p.motion
	if bytes == 0 || m.of != nil || m.still || m.bytes > 0 || ps.playing.bytes+bytes > ps.budget.moving {
		return
	}
	m.bytes = bytes
	ps.playing.bytes += bytes
	ps.playing.unopened = append(ps.playing.unopened, p)
}

// openNext has the picture that waited longest opened, once nothing else is to
// be decoded: that decodes each of its frames.
func (ps *pictures) openNext() {
	if ps.running != nil || len(ps.playing.unopened) == 0 {
		return
	}
	p := ps.playing.unopened[0]
	ps.playing.unopened = ps.playing.unopened[1:]
	ctx, stop := context.WithCancel(context.Background())
	ps.running = &decode{picture: p, opens: true, stop: stop}
	go ps.bench.finish(ctx, func() done {
		moving, err := p.encoded.Moving()
		return done{moving: moving, err: err}
	})
}

// landOpened has p play from the frame it shows.
func (ps *pictures) landOpened(p *picture, got done) (landed *picture, failed, err error) {
	if got.err != nil {
		return nil, ps.stop(p, got.err), nil
	}
	p.motion.of = got.moving
	ps.playing.pictures = append(ps.playing.pictures, p)
	return p, nil, nil
}

// stop has p stand still, and says why.
func (ps *pictures) stop(p *picture, why error) error {
	ps.playing.bytes -= p.motion.bytes
	ps.playing.pictures = slices.DeleteFunc(ps.playing.pictures, func(q *picture) bool { return q == p })
	p.motion = motion{still: true}
	return fmt.Errorf("htmlview: playing the picture %.64q: %w", p.name.Address, why)
}

// awaitFrame has the frame after the one p shows decoded.
func (ps *pictures) awaitFrame(p *picture) {
	under := ps.running != nil && ps.running.picture == p && ps.running.frame == p.motion.after()
	if p.motion.next.pix == nil && !under && !slices.Contains(ps.playing.frames, p) {
		ps.playing.frames = append(ps.playing.frames, p)
	}
}

// nextFrame starts the decode of the frame that waited longest and that there
// is room for.
func (ps *pictures) nextFrame() {
	for ps.running == nil && len(ps.playing.frames) > 0 {
		p := ps.playing.frames[0]
		ps.playing.frames = ps.playing.frames[1:]
		if ps.held+p.shown.bytes() <= ps.budget.held {
			ps.decode(p, p.motion.after(), p.shown.size())
		}
	}
}

// landFrame keeps frame of p, decoded ahead, or shows it where it was due. One
// the picture has gone past meanwhile is let go.
func (ps *pictures) landFrame(p *picture, frame int, got done) (landed *picture, failed, err error) {
	switch {
	case got.err != nil:
		err = p.motion.next.held.Free()
		ps.held -= p.motion.next.bytes()
		return nil, ps.stop(p, got.err), err
	case frame != p.motion.after():
		return nil, nil, got.bitmap.held.Free()
	}
	ps.held += got.bitmap.bytes()
	p.motion.next = got.bitmap
	if !p.motion.late {
		return nil, nil, nil
	}
	return p, nil, ps.step(p)
}

// step shows the next frame of p, which is decoded.
func (ps *pictures) step(p *picture) error {
	m := &p.motion
	if m.after() == 0 {
		m.plays++
	}
	ps.held -= p.shown.bytes()
	ps.reduced.Drop()
	err := p.shown.held.Free()
	p.shown, m.next, m.frame, m.late = m.next, bitmap{}, m.after(), false
	return err
}

// noteMoving notes where in t the pictures that play lie, by the display list t
// is drawn from.
func (d *Document) noteMoving(t *tile) {
	for _, p := range d.pictures.playing.pictures {
		if slices.ContainsFunc(t.moving, func(m moved) bool { return m.picture == p }) {
			continue
		}
		if region := d.covered(p).Intersect(t.pix.Rect); !region.Empty() {
			t.moving = append(t.moving, moved{p, region})
		}
	}
}

// Playing are the pictures that move in part of the document, in device pixels,
// as it is drawn, and how long each is to show the frame it shows, which Step
// ends. It has their next frames decoded. A picture asked for no more stands
// still.
func (d *Document) Playing(part image.Rectangle) iter.Seq2[Playing, time.Duration] {
	return func(yield func(Playing, time.Duration) bool) {
		part = d.inTiles(part)
		if len(d.pictures.playing.pictures) == 0 || part.Empty() {
			return
		}
		defer d.pictures.next()
		first, last := d.span(part)
		for row := first.row; row <= last.row; row++ {
			for col := first.col; col <= last.col; col++ {
				at := place{col: col, row: row}
				t := d.tiles[at]
				if t == nil {
					continue
				}
				for _, m := range t.moving {
					of := &m.picture.motion
					if of.of == nil || of.late || of.ended() || !m.region.Add(d.origin(at)).Overlaps(part) {
						continue
					}
					d.pictures.awaitFrame(m.picture)
					if !yield(Playing{m.picture}, of.of.Hold(of.frame)) {
						return
					}
				}
			}
		}
	}
}

// Step shows the next frame of a picture that moves, whose boxes are drawn
// again: at once, or as soon as it is decoded, by Land.
func (d *Document) Step(of Playing) ([]Box, error) {
	p := of.picture
	switch {
	case p.motion.of == nil || p.motion.ended():
		return nil, nil
	case p.motion.next.pix == nil:
		p.motion.late = true
		d.pictures.awaitFrame(p)
		d.pictures.next()
		return nil, nil
	}
	halted, stepped := d.halt(), d.pictures.step(p)
	boxes, err := d.repaint(p)
	return boxes, errors.Join(halted, stepped, err)
}

package htmlview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"maps"
	"sync"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/lib/third_party/onerender/raster"
)

// pictureBudget is the most the pictures of one document cost together:
// pixels at their own sizes, which are what a decode reads, the bytes any
// one decode works in, and the bytes the decoded ones hold.
type pictureBudget struct {
	pixels  int64
	working int64
	held    int64
	// moving is what those that play hold beside their files.
	moving int64
}

// perDocument is every document's budget. Ordinary mail stays under it:
// sixty photos of 1600x1200 and one of 48 megapixels are 164 megapixels
// together, the sixty hold 440 MiB drawn at their full size, and the one
// works in 350 MiB where it is a progressive JPEG.
var perDocument = pictureBudget{pixels: 3 << 26, working: 512 << 20, held: 512 << 20, moving: 128 << 20}

// Why a picture that decodes shows as its alternative text.
var (
	errPastBudget = errors.New("htmlview: past what a document's pictures may cost")
	errNotHeld    = errors.New("htmlview: the document does not hold the picture")
)

const bytesPerPixel = 4

func area(size image.Point) int64 { return int64(size.X) * int64(size.Y) }

func covers(have, want image.Point) bool { return have.X >= want.X && have.Y >= want.Y }

func larger(a, b image.Point) image.Point { return image.Pt(max(a.X, b.X), max(a.Y, b.Y)) }

// bitmap is a decoded picture and what frees it.
type bitmap struct {
	pix  *image.NRGBA
	held imagedecode.Decoded
}

func (b bitmap) size() image.Point {
	if b.pix == nil {
		return image.Point{}
	}
	return b.pix.Rect.Size()
}

func (b bitmap) bytes() int64 { return bytesPerPixel * area(b.size()) }

// picture is a picture the document names, as an onerender.Picture: turned
// as it shows, size large so.
type picture struct {
	of      *pictures
	name    onerender.PictureName
	encoded imagedecode.Encoded
	turned  exif.Orientation
	size    image.Point
	// shown is what is decoded of it and want the largest it has been drawn
	// since the document was fitted; queued says it waits for its decode.
	shown  bitmap
	want   image.Point
	queued bool
	// capped says it stays as large as shown is, and lost why it shows as
	// its alternative text, nil for one that does not. One to come has no size
	// yet.
	capped, toCome bool
	lost           error
	motion         motion
}

// Size implements onerender.Picture.
func (p *picture) Size() (w, h int) {
	p.of.mu.Lock()
	defer p.of.mu.Unlock()
	return p.size.X, p.size.Y
}

// Pixels implements onerender.Picture: what is decoded of the picture,
// which waits for a larger decode when it has none as large as w by h.
func (p *picture) Pixels(w, h int) (onerender.PicturePixels, bool) {
	if size := image.Pt(w, h); !covers(p.shown.size(), size) && !p.capped {
		p.want = larger(p.want, size)
		p.of.wait(p)
	}
	if p.shown.pix == nil {
		return onerender.PicturePixels{}, false
	}
	have := p.shown.size()
	return onerender.PicturePixels{W: have.X, H: have.Y, Pix: p.shown.pix.Pix}, true
}

// decode is the decode under way: of a frame of picture, at size, until stop,
// or of how the picture moves (opens).
type decode struct {
	picture *picture
	opens   bool
	frame   int
	size    image.Point
	stop    context.CancelFunc
}

// pictures are the pictures a document names. They decode one at a time,
// off the goroutine the document belongs to, each at the size it is drawn
// at, into mem, where they stay until drop. A layout made off that goroutine
// opens them (open); what it does not touch is that goroutine's own.
type pictures struct {
	mem     *memory.Shared
	budget  pictureBudget
	waiting []*picture
	running *decode
	// read are the pixels of the pictures decoded since the document was
	// fitted, and held the bytes of what is decoded.
	read, held int64
	// reduced are the decoded pictures drawn at less than half their size.
	reduced raster.Reductions
	bench   bench
	playing playing

	files *files

	// mu guards what a layout reads and adds to: the pictures named so far, in
	// order, the size of each and why it is lost, the pixels of those the
	// budget let in, and how many times a picture turned out not to be what a
	// page was laid out with: lost after it was let in, or come after the page
	// showed its alternative text.
	mu       sync.Mutex
	named    map[onerender.PictureName]*picture
	order    []*picture
	admitted int64
	changed  int
}

// files are the pictures a document names, encoded, by their URLs, and the
// URLs of those to come. They are read by the layouts made of it.
type files struct {
	mu     sync.Mutex
	held   map[string][]byte
	toCome map[string]bool
}

func (f *files) read(url string) ([]byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.held[url]
	return data, ok
}

func (f *files) awaits(url string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.toCome[url]
}

// add adds the files got, after which none is to come.
func (f *files) add(got map[string][]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	maps.Copy(f.held, got)
	f.toCome = nil
}

// changes is how many times a picture turned out not to be what a page was
// laid out with.
func (ps *pictures) changes() int {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return ps.changed
}

// change notes that a picture turned out not to be what a page was laid out
// with.
func (ps *pictures) change() {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	ps.changed++
}

func newPictures(mem *memory.Shared, held map[string][]byte, toCome []string) *pictures {
	f := &files{held: map[string][]byte{}, toCome: map[string]bool{}}
	maps.Copy(f.held, held)
	for _, url := range toCome {
		f.toCome[url] = true
	}
	return &pictures{mem: mem, budget: perDocument, files: f, named: map[onerender.PictureName]*picture{}, bench: bench{news: &news{ready: make(chan struct{}, 1)}}}
}

// resource implements onerender.Resolver.
func (ps *pictures) resource(url string) ([]byte, bool) { return ps.files.read(url) }

// arrive takes up the files got: it returns the pictures named so far that
// came with them, of those that were to come.
func (ps *pictures) arrive(got map[string][]byte) []*picture {
	ps.files.add(got)
	ps.mu.Lock()
	defer ps.mu.Unlock()
	var came []*picture
	for _, p := range ps.order {
		if !p.toCome && !errors.Is(p.lost, errNotHeld) {
			continue
		}
		wasToCome := p.toCome
		p.toCome = false
		p.lost = ps.admit(p, func() ([]byte, bool) { return ps.files.read(p.name.Address) })
		switch {
		case wasToCome && p.lost == nil:
			came = append(came, p)
		case wasToCome || p.lost == nil:
			ps.changed++
		}
	}
	return came
}

// open implements onerender.PictureSource. The header of a picture is read
// when it is first named, and its place in the budget taken then.
func (ps *pictures) open(name onerender.PictureName, read func() ([]byte, bool)) (onerender.Picture, bool) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	p, ok := ps.named[name]
	if !ok {
		p = &picture{of: ps, name: name}
		ps.named[name], ps.order = p, append(ps.order, p)
		if p.toCome = ps.files.awaits(name.Address); !p.toCome {
			p.lost = ps.admit(p, read)
		}
	}
	return p, p.lost == nil
}

func (ps *pictures) admit(p *picture, read func() ([]byte, bool)) error {
	data, ok := read()
	if !ok {
		return errNotHeld
	}
	encoded, err := imagedecode.ReadEncoded(data)
	if err != nil {
		return err
	}
	p.encoded, p.turned = encoded, encoded.Orientation
	if p.name.Stored {
		p.turned = exif.TopLeft
	}
	p.size = image.Pt(p.turned.Size(encoded.Size.X, encoded.Size.Y))
	if ps.admitted+area(p.size) > ps.budget.pixels || encoded.DecodeBytes > ps.budget.working {
		return errPastBudget
	}
	ps.admitted += area(p.size)
	return nil
}

func (ps *pictures) wait(p *picture) {
	if p.queued || ps.running != nil && ps.running.picture == p && ps.running.frame == p.motion.frame && covers(ps.running.size, p.want) {
		return
	}
	p.queued = true
	ps.waiting = append(ps.waiting, p)
}

// next starts the decode of the picture that waited longest and is within
// the budget, unless one is under way.
func (ps *pictures) next() {
	for ps.running == nil && len(ps.waiting) > 0 {
		p := ps.waiting[0]
		ps.waiting = ps.waiting[1:]
		p.queued = false
		size := larger(p.want, p.shown.size())
		if ps.read+area(p.size) > ps.budget.pixels || ps.held-p.shown.bytes()+bytesPerPixel*area(size) > ps.budget.held {
			ps.refuse(p, errPastBudget)
			continue
		}
		ps.read += area(p.size)
		ps.decode(p, p.motion.frame, size)
	}
	ps.nextFrame()
	ps.openNext()
}

func (ps *pictures) decode(p *picture, frame int, size image.Point) {
	ctx, stop := context.WithCancel(context.Background())
	ps.running = &decode{picture: p, frame: frame, size: size, stop: stop}
	of := p.motion.of
	go ps.bench.decode(ctx, func() done { return decoded(ctx, ps.mem, p.encoded, of, frame, p.turned, size) })
}

// start is next, for a tile just drawn: where it lost a picture and nothing
// is under way that would tell of it, the document's host hears of it now.
func (ps *pictures) start() {
	before := ps.changes()
	ps.next()
	if ps.running == nil && ps.changes() != before {
		ps.bench.news.tell()
	}
}

// refuse gives up decoding p, larger than it is or at all: a picture with
// nothing decoded is lost.
func (ps *pictures) refuse(p *picture, why error) {
	p.capped = true
	if p.shown.pix == nil {
		ps.mu.Lock()
		defer ps.mu.Unlock()
		p.lost, ps.changed = why, ps.changed+1
	}
}

// land puts what the bench has done in its picture, which it returns: nil
// when nothing is done or the picture did not decode, and why it did not.
func (ps *pictures) land() (landed *picture, failed, err error) {
	done, ok := ps.bench.take()
	if !ok {
		return nil, nil, nil
	}
	was := ps.running
	p := was.picture
	was.stop()
	ps.running = nil
	switch {
	case was.opens:
		return ps.landOpened(p, done)
	case was.frame != p.motion.frame:
		return ps.landFrame(p, was.frame, done)
	}
	if done.err != nil {
		failed = fmt.Errorf("htmlview: the picture %.64q: %w", p.name.Address, done.err)
		ps.refuse(p, failed)
		return nil, failed, nil
	}
	ps.held += done.bitmap.bytes() - p.shown.bytes()
	ps.reduced.Drop()
	err = p.shown.held.Free()
	p.shown = done.bitmap
	ps.moves(p, done.moves)
	return p, nil, err
}

// refit forgets the sizes the pictures were drawn at, for a document laid
// out at another viewport: what is decoded of them stays.
func (ps *pictures) refit() {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for _, p := range ps.named {
		p.want, p.queued, p.capped = image.Point{}, false, false
	}
	ps.waiting, ps.read = nil, 0
	ps.reduced.Drop()
}

// drop gives up the decode under way and frees what is decoded. What that
// decode works in is freed as it ends, which rest waits for.
func (ps *pictures) drop() error {
	ps.refit()
	if ps.running != nil {
		ps.running.stop()
		ps.running = nil
	}
	done, _ := ps.bench.take()
	errs := []error{done.bitmap.held.Free()}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for _, p := range ps.named {
		errs = append(errs, p.shown.held.Free(), p.motion.next.held.Free())
		p.shown, p.motion = bitmap{}, motion{}
	}
	ps.held, ps.playing = 0, playing{}
	return errors.Join(errs...)
}

// done is a decode that ended: of a frame, and what the picture holds as it
// plays, for the first of one that moves, or of how it moves.
type done struct {
	bitmap bitmap
	moves  int64
	moving *imagedecode.Moving
	err    error
}

// bench is where the pictures of a document decode: one at a time, each on
// a goroutine of its own, which leaves what it did there for take.
type bench struct {
	// working is held by the goroutine that writes to the document's memory.
	working sync.Mutex
	// news hears of what there is to take.
	news *news

	mu     sync.Mutex
	done   *done
	unfree error
}

// decode runs a decode, unless stopped before that.
func (b *bench) decode(ctx context.Context, run func() done) {
	b.working.Lock()
	defer b.working.Unlock()
	if ctx.Err() != nil {
		return
	}
	b.finish(ctx, run)
}

// finish runs a decode and leaves what it did to take. What does not write to
// the document's memory needs no more than this.
func (b *bench) finish(ctx context.Context, run func() done) {
	if b.leave(ctx, guarded(run)) {
		b.news.tell()
	}
}

// leave leaves got to take; a decode stopped meanwhile is freed, as nobody
// takes it.
func (b *bench) leave(ctx context.Context, got done) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ctx.Err() != nil {
		b.unfree = errors.Join(b.unfree, got.bitmap.held.Free())
		return false
	}
	b.done = &got
	return true
}

func (b *bench) take() (done, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done == nil {
		return done{}, false
	}
	got := *b.done
	b.done = nil
	return got, true
}

// rest waits for the decode stopped last to end.
func (b *bench) rest() error {
	b.working.Lock()
	defer b.working.Unlock()
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.unfree
}

// errPanicked is a picture whose decoder panicked, which costs the
// document that picture and not the program.
var errPanicked = errors.New("its decoder panicked")

func guarded(run func() done) (got done) {
	defer func() {
		if p := recover(); p != nil {
			got = done{err: fmt.Errorf("%w: %v", errPanicked, p)}
		}
	}()
	return run()
}

// decoded is a frame of the picture e, by how it moves: the first of one not
// known to.
func decoded(ctx context.Context, mem *memory.Shared, e imagedecode.Encoded, moving *imagedecode.Moving, frame int, o exif.Orientation, size image.Point) done {
	if moving != nil {
		held, pix, err := moving.Decode(mem, frame, o, size)
		return done{bitmap: bitmap{pix: pix, held: held}, err: err}
	}
	held, pix, err := e.Decode(ctx, mem, o, size)
	if err != nil {
		return done{err: err}
	}
	return done{bitmap: bitmap{pix: pix, held: held}, moves: e.MovingBytes()}
}

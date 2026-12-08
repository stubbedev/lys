// Package buffer owns the wl_shm buffer lifecycle for a session: one
// shared shm pool (Arena) whose sub-allocations rotate through
// per-surface pools, so the shell never draws into a buffer the
// compositor is still reading from and no memfd is ever created twice.
package buffer

import (
	"errors"
	"time"

	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
)

// ErrBusy reports that every buffer in the pool is held by the compositor.
// The caller skips the frame and retries after the next release event or
// frame callback.
var ErrBusy = errors.New("buffer: all pool buffers busy")

// ErrClosed reports the pool was closed for its surface's teardown; it
// hands out nothing anymore.
var ErrClosed = errors.New("buffer: pool closed")

// Format is the wl_shm pixel format every buffer this package creates
// advertises to the compositor: ARGB8888, premultiplied. XRGB is
// deliberately never used - a translucent surface (an app background
// with alpha < 255, the default panel shape) would lose its alpha
// channel and composite as garbage. In memory the format is
// little-endian, so a pixel sits as bytes B, G, R, A - the layout
// render.ColorFromBytes decodes and format_test.go pins.
const Format = wl.ShmFormatArgb8888

// Buffer is one wl_shm-backed pixel buffer: in production a
// sub-allocation of the session arena's shared pool, sharing its fd and
// mapping.
type Buffer struct {
	// WL is the wayland buffer object; nil only in tests of pool
	// bookkeeping.
	WL *wl.Buffer

	// Data is the mmap view of the buffer: Height rows of Stride bytes,
	// ARGB8888 premultiplied, byte order B, G, R, A. Nil for a dmabuf
	// buffer.
	Data []byte

	Timeline *Timeline

	// Target is a dmabuf buffer's GPU target (NewDmabuf), which a frame
	// renders into; nil for a shm buffer.
	Target *gpu.Target

	// Width and Height are the content, in buffer pixels (output scale
	// already applied): what a frame draws and the surface shows, at the
	// buffer's origin. Storage is the allocated extent, which may exceed
	// them while its surface's size streams (Pool.Reshape); a shm
	// buffer's Data and wl_buffer span all of it.
	Width, Height int
	Storage       Size
	Stride        int
	Scale         int

	// Stale is the region where this buffer's content lags what is on
	// screen: the damage painted into other buffers since this one was
	// last presented. A frame drawn here must repaint Stale plus the
	// frame's own damage; a fresh buffer starts fully stale.
	Stale Region

	busy bool
	// pinned marks the last frame of a size a resize left: its storage
	// stays while the first buffer of the new size copies its pixels,
	// whatever the compositor releases meanwhile.
	pinned bool
	// used marks a buffer Acquire handed out since the pool's last
	// Trim.
	used bool
	// pending marks a dmabuf buffer whose target is on its way or whose import
	// the compositor has not answered yet: it has no wl_buffer, and its pool
	// counts it busy.
	pending bool

	// arena owns this buffer's storage; nil for wire-free test buffers.
	arena *Arena
	// slot is the buffer's byte range in the arena's pool.
	slot slot
	// freed marks a buffer its owner dropped: the slot returns to the
	// arena when the compositor releases the buffer (now, if it already
	// has). A freed buffer is never handed out again.
	freed bool
	// gen is the arena mapping generation the Data window was built
	// against; refresh re-points it when the arena remapped on growth.
	gen int
	// pool is the rotation this buffer belongs to; nil for one-shot
	// buffers. Release events use it to leave the retired list.
	pool *Pool

	dmabufs *Dmabufs
	mods    []fourcc.Modifier
	keptAt  time.Time
}

// Release marks the buffer free for the next frame. Only the wayland
// release event handler should call it; calling it earlier allows drawing
// into a buffer the compositor may still read.
//
// A pool buffer goes back to its rotation; a buffer no pool owns - a
// one-shot surface's frame - is done after its release: the slot returns
// to the session arena right here. And a buffer its owner already
// dropped (resize, close, Cancel) has its deferred slot return now.
func (b *Buffer) Release() {
	b.busy = false
	if b.pinned || !b.freed && b.pool != nil {
		return // still in its pool's rotation, or pinned for a copy
	}
	if b.pool != nil {
		b.pool.dropRetired(b)
		b.pool = nil
	}
	b.free()
}

func (b *Buffer) hasContent() bool { return b.Data != nil || b.Target != nil }

// Size is an extent in buffer pixels.
type Size struct{ W, H int }

// Extent is what a new buffer holds: Content, what its frames draw and
// show, in Storage, what is allocated.
type Extent struct{ Content, Storage Size }

// Exact is an Extent whose storage is its content.
func Exact(content Size) Extent { return Extent{Content: content, Storage: content} }

// bucket is the step Bucketed rounds a resizing window's storage up to.
const bucket = 256

// Bucketed is an Extent whose storage is content rounded up to whole
// buckets of 256 buffer pixels: a window resizing interactively keeps
// one target for every step within it (Pool.Reshape).
func Bucketed(content Size) Extent {
	up := func(v int) int { return (v + bucket - 1) / bucket * bucket }
	return Extent{Content: content, Storage: Size{W: up(content.W), H: up(content.H)}}
}

// Cropped reports whether the buffer's storage exceeds its content, so
// the surface must show only the content's corner of it.
func (b *Buffer) Cropped() bool {
	return b.Storage != (Size{}) && b.Storage != (Size{W: b.Width, H: b.Height})
}

func (b *Buffer) holds(content Size) bool {
	return b.Storage.W >= content.W && b.Storage.H >= content.H
}

// Busy reports whether the compositor still holds the buffer.
func (b *Buffer) Busy() bool {
	return b.busy
}

// refresh re-points the buffer's view into the arena's current mapping.
// Growth remaps, and a pool's rotation may hold a buffer across that:
// slots are file offsets and survive the move, only the window has to be
// rebuilt.
func (b *Buffer) refresh() {
	if b.arena == nil || b.gen == b.arena.gen {
		return
	}
	b.Data = b.arena.data[b.slot.offset : b.slot.offset+b.Stride*b.Storage.H]
	b.gen = b.arena.gen
}

// NewFile allocates a bufW x bufH buffer of buffer pixels at the given
// integer output scale. The signature predates the session pool and is
// kept for its callers: the buffer is no longer a fresh memfd plus a
// throwaway wl_shm pool but a sub-allocation of shm's session arena, so
// N windows and resizes still mean exactly one fd and one mapping.
//
// shm may be nil in wire-free tests: the arena then runs without the
// wl_shm pool proxy and hands out buffers with a nil WL.
func NewFile(shm *wl.Shm, bufW, bufH, scale int) (*Buffer, error) {
	return forShm(shm).Acquire(bufW, bufH, scale)
}

// NewFileExtent is NewFile of a buffer holding ext, in storage that may
// exceed its content (Bucketed).
func NewFileExtent(shm *wl.Shm, ext Extent, scale int) (*Buffer, error) {
	return forShm(shm).AcquireExtent(ext, scale)
}

// Cancel gives up a buffer whose commit never went out: the compositor
// never saw it, no release can arrive, and the slot returns to the
// arena immediately. Committed one-shot buffers need no call at all:
// their release event retires them.
func Cancel(b *Buffer) {
	if b == nil || b.freed || b.arena == nil {
		return
	}
	b.freed = true
	b.arena.retire(b)
}

// Pool is a fixed-capacity set of buffers for one surface, backed by the
// session arena through create.
type Pool struct {
	// create allocates a buffer at the pool's current size; swapped out
	// by Resize.
	create   func() (*Buffer, error)
	capacity int
	buffers  []*Buffer
	// front is the buffer presented last: its content is the screen's.
	front *Buffer

	// prior is the buffer the last size presented last, pinned: the
	// first buffer of the new size keeps its pixels at their origin
	// (CopyForward) and repaints only the band the window grew by and
	// what the frame damaged.
	prior *Buffer
	// priorFrames counts down the presents a GPU frame carrying from
	// prior may still read it through.
	priorFrames int

	// retired holds buffers Resize or Close found still held by the
	// compositor: at the previous size they can never be handed out
	// again, but destroying them would orphan their arena slots while
	// the compositor reads - so they survive until the release event
	// retires them. The list is capped; overflow drops the oldest.
	retired []*Buffer

	copied    int
	deferrals int
}

// SurfaceBuffers is the capacity of a surface's pool: the buffer on
// screen, the one whose release is still on its way when the frame
// callback comes, and the one the next frame draws into.
const SurfaceBuffers = 3

// New returns a pool holding at most capacity buffers, allocated on demand
// through create. A capacity below 1 is treated as 1.
func New(create func() (*Buffer, error), capacity int) *Pool {
	if capacity < 1 {
		capacity = 1
	}
	return &Pool{create: create, capacity: capacity}
}

// Acquire returns a buffer to draw the next frame into and marks it busy.
// Free buffers are reused before new ones are allocated; a new buffer
// still pending its import joins the pool busy, and the call reports
// ErrBusy until the compositor's answer frees it. ErrBusy means
// every buffer is held by the compositor: skip the frame and retry after
// a release event - the pool never grows past capacity to dodge it, and
// pending buffers never stack beyond the cap. Allocation failures are
// returned verbatim.
func (p *Pool) Acquire() (*Buffer, error) {
	if p.create == nil {
		return nil, ErrClosed
	}
	for _, b := range p.buffers {
		if !b.busy {
			b.refresh()
			b.busy, b.used = true, true
			return b, nil
		}
	}
	if len(p.buffers) < p.capacity {
		b, err := p.create()
		if err != nil {
			return nil, err
		}
		b.busy, b.used = true, true
		b.pool = p
		p.buffers = append(p.buffers, b)
		if b.pending {
			p.deferrals++
			return nil, ErrBusy
		}
		return b, nil
	}
	p.deferrals++
	return nil, ErrBusy
}

// Deferrals counts the Acquires that reported ErrBusy, each a frame that
// could not go out when it wanted to.
func (p *Pool) Deferrals() int { return p.deferrals }

// Prepare allocates the second buffer ahead of the frame that needs it:
// the buffer a frame just committed stays the compositor's until the
// next commit, so a following frame finds nothing free. A dmabuf import
// answers before that frame then, rather than holding it back. Call it
// after a commit while frames are coming; a pool that holds two already,
// or none, does nothing.
func (p *Pool) Prepare() error {
	if p.create == nil || len(p.buffers) != 1 || p.capacity < 2 {
		return nil
	}
	return p.add()
}

// Warm allocates the first buffer ahead of the first frame, which then
// finds its target allocated and imported while the surface waited for
// its configure. A pool that holds a buffer already does nothing.
func (p *Pool) Warm() error {
	if p.create == nil || len(p.buffers) != 0 {
		return nil
	}
	return p.add()
}

func (p *Pool) add() error {
	b, err := p.create()
	if err != nil {
		return err
	}
	b.pool = p
	b.busy = b.pending
	p.buffers = append(p.buffers, b)
	return nil
}

// dropRetired removes a buffer from the retired list once its release
// landed (Buffer.Release calls this).
func (p *Pool) dropRetired(b *Buffer) {
	for i, r := range p.retired {
		if r == b {
			p.retired = append(p.retired[:i], p.retired[i+1:]...)
			return
		}
	}
}

// Presented records a committed frame. changed is the region where the
// screen actually differs after this commit (the frame's own damage, not
// the buffer-initialization paint a fresh buffer also performs): b's
// content now matches the screen, while every other buffer in the pool
// lags by changed and must repaint it before its next reuse. This is
// what makes partial damage safe with a rotating pool: whichever buffer
// comes back next carries the accumulated damage of every frame missed
// since its content was on screen. Retired buffers are skipped: they
// were replaced by a resize and will never be shown again.
func (p *Pool) Presented(b *Buffer, changed *Region) {
	if p.priorFrames > 0 {
		if p.priorFrames--; p.priorFrames == 0 {
			p.unpinPrior()
		}
	}
	// b was just repainted to match the screen, whatever it owed before.
	b.Stale.Clear()
	p.front = b
	for _, o := range p.buffers {
		if o != b {
			o.Stale.AddRegion(changed)
		}
	}
}

// Front is the buffer presented last, whose content is what the screen
// shows: a reused buffer can copy what it owes from it (CopyRect)
// rather than paint it again. Nil before the first present and after a
// resize.
func (p *Pool) Front() *Buffer { return p.front }

// CopyRect copies r, in buffer pixels, from src's pixels into dst's:
// two shared-memory buffers of one size. Both views follow the arena's
// current mapping first: a buffer that sat out frames can still point
// at the one a growth unmapped.
func CopyRect(dst, src *Buffer, r render.Rect) {
	r = r.Intersect(render.Rect{W: dst.Width, H: dst.Height})
	if r.Empty() {
		return
	}
	dst.refresh()
	src.refresh()
	for y := r.Y; y < r.Y+r.H; y++ {
		at := y*dst.Stride + r.X*4
		copy(dst.Data[at:at+r.W*4], src.Data[at:at+r.W*4])
	}
}

// MovedArea is the part of r that moving r's pixels by dx, dy writes.
func MovedArea(r render.Rect, dx, dy int) render.Rect {
	return render.Rect{X: r.X + dx, Y: r.Y + dy, W: r.W, H: r.H}.Intersect(r)
}

// MoveRect puts src's pixels of r, in buffer pixels, into dst moved by
// dx, dy, whatever falls outside r dropped. dst and src may be one
// buffer: the rows and pixels copy in the order the overlap needs.
func MoveRect(dst, src *Buffer, r render.Rect, dx, dy int) {
	to := MovedArea(r, dx, dy)
	if to.Empty() {
		return
	}
	dst.refresh()
	src.refresh()
	rows := to.H
	for i := range rows {
		y := to.Y + i
		if dy > 0 {
			y = to.Y + rows - 1 - i
		}
		at := y*dst.Stride + to.X*4
		from := (y-dy)*src.Stride + (to.X-dx)*4
		copy(dst.Data[at:at+to.W*4], src.Data[from:from+to.W*4])
	}
}

// FrameOutcome is what became of a frame handed to a GPU renderer.
type FrameOutcome uint8

const (
	// FrameDrawn went to the GPU: the buffer may be committed.
	FrameDrawn FrameOutcome = iota
	// FrameRefused did nothing, the GPU being too far behind: the buffer
	// goes back and the frame stays owed, stale rects and damage alike,
	// for the retry the renderer armed.
	FrameRefused
	// FrameIncomplete went to the GPU without something still on its way
	// there, a large image: the buffer may be committed, and what the frame
	// painted stays owed for the next one, which the commit's frame callback
	// brings.
	FrameIncomplete
	// FrameLost failed: the surface turns to the CPU.
	FrameLost
)

// CopyForward brings b up to the screen where it is stale by copying
// that region from the front buffer, which shows what the screen does,
// instead of painting it: a buffer that sat out frames (the third,
// taken while frames outpace releases) can owe most of the surface.
// Shared-memory buffers copy here. A GPU target copies inside the
// submission that draws it, so the front buffer comes back for the
// frame to carry b.Stale from, and b stays stale until the frame is
// Presented: a refused frame carried nothing. A nil result with b still
// stale leaves the frame to paint it.
func (p *Pool) CopyForward(b *Buffer) (carryFrom *Buffer) {
	if p.front == nil && p.prior != nil {
		return p.keepPrior(b)
	}
	front := p.front
	if b.Stale.Empty() || front == nil || front == b || front.Width != b.Width || front.Height != b.Height {
		return nil
	}
	if b.Target != nil && front.Target != nil {
		return front
	}
	if b.Data == nil || front.Data == nil {
		return nil
	}
	for _, r := range b.Stale.Rects() {
		CopyRect(b, front, r)
	}
	p.copied += b.Stale.Area()
	b.Stale.Clear()
	return nil
}

// keepPrior copies the pixels the last size's front buffer and b share,
// at their origin, from that buffer into b, a shared-memory buffer of the
// new size, leaving b stale only where the window grew, and unpins it. A
// GPU target copies them inside the submission that draws it: the last
// size's buffer comes back to carry from (Carried says where) and stays
// pinned for the two presents its copy can still be reading it in.
func (p *Pool) keepPrior(b *Buffer) (carryFrom *Buffer) {
	prior := p.prior
	if b.Target != nil && prior.Target != nil {
		p.priorFrames = 2
		return prior
	}
	defer p.unpinPrior()
	if b.Data == nil || prior.Data == nil {
		return nil
	}
	prior.refresh()
	b.refresh()
	w, h := min(b.Width, prior.Width), min(b.Height, prior.Height)
	for y := range h {
		copy(b.Data[y*b.Stride:y*b.Stride+w*4], prior.Data[y*prior.Stride:y*prior.Stride+w*4])
	}
	p.copied += w * h
	b.Stale.Clear()
	b.Stale.Add(render.Rect{X: w, W: b.Width - w, H: b.Height})
	b.Stale.Add(render.Rect{Y: h, W: w, H: b.Height - h})
	return nil
}

// unpinPrior lets the last size's front buffer go: its storage returns
// to the arena now if the compositor released it, else at its release.
func (p *Pool) unpinPrior() {
	prior := p.prior
	if prior == nil {
		return
	}
	p.prior, p.priorFrames = nil, 0
	prior.pinned = false
	if prior.freed && !prior.busy {
		prior.free()
		p.dropRetired(prior)
		prior.pool = nil
	}
}

// Carried is the part of b a frame copies from from (CopyForward), where
// it paints none of b's staleness: what both hold at their origin,
// nothing when from is nil.
func Carried(b, from *Buffer) render.Rect {
	if from == nil {
		return render.Rect{}
	}
	return render.Rect{W: min(b.Width, from.Width), H: min(b.Height, from.Height)}
}

// MoveSource is the buffer the moves a frame drawn into b makes copy
// from: the front buffer, else after a resize the last size's on the GPU,
// whose target a frame copies from at another size, and b itself in
// shared memory, which holds the last size's pixels once CopyForward
// kept them.
func (p *Pool) MoveSource(b *Buffer) *Buffer {
	switch {
	case p.front != nil:
		return p.front
	case p.prior == nil:
		return nil
	case b.Target != nil:
		return p.prior
	}
	return b
}

// CopiedPixels counts the pixels CopyForward copied on the CPU so far.
func (p *Pool) CopiedPixels() int { return p.copied }

// Content is what the first buffer a Resize leads to makes of the pixels
// the pool showed last.
type Content uint8

const (
	// KeepContent carries them over at their origin: the window changed
	// size at the device scale and buffer kind it had, so the new buffer
	// repaints only the bands it grew by and what the frame damaged.
	KeepContent Content = iota
	// DropContent discards them: a rescale, a renderer change or new
	// buffer modifiers, after which the frame repaints the whole surface.
	DropContent
)

// Resize swaps the pool to a new buffer source, keeping or dropping the
// pixels shown last as content says. Free buffers are disposed
// on the spot; buffers the compositor still holds are preserved - their
// wl_buffer objects and arena slots stay alive until the release event
// lands, so a resize never paints over memory the compositor reads.
// The retired list is capped at the pool capacity: overflow drops the
// oldest frame's buffer instead of stacking unbounded pending buffers
// (destroying a busy wl_buffer is allowed; its release simply never
// arrives, and its slot stays reserved until the arena closes).
func (p *Pool) Resize(create func() (*Buffer, error), content Content) {
	p.create = create
	p.unpinPrior()
	if content == KeepContent && p.front != nil && p.front.hasContent() {
		p.prior, p.front.pinned = p.front, true
	}
	p.front = nil
	for _, b := range p.buffers {
		dispose(b) // free: fully gone; held: dropped, storage waits for release
		if b.busy {
			p.retired = append(p.retired, b)
		}
	}
	p.buffers = p.buffers[:0]
	p.capRetired()
}

// Close drops the pool for a closing surface: free buffers return to
// the arena now, held ones survive until the compositor releases them.
func (p *Pool) Close() {
	p.create = nil
	p.unpinPrior()
	p.front = nil
	for _, b := range p.buffers {
		dispose(b)
		if b.busy {
			p.retired = append(p.retired, b)
		}
	}
	p.buffers = nil
	p.capRetired()
}

// Reclaim ends the wait on the buffers a closed pool's surface still
// held. Call it once the compositor has processed the surface's
// destruction: a compositor need not release what a destroyed surface
// held (sway does not release the buffer current at the destroy), so
// a held buffer would otherwise keep its slot resident for the rest of
// the session. The compositor no longer reads them; each is destroyed
// and its slot returns to the arena. None is kept for another surface:
// the release a compositor may still send for it would free it a second
// time, after another surface took it.
func (p *Pool) Reclaim() {
	for _, b := range p.retired {
		b.busy, b.pool = false, nil
		b.discard()
	}
	clear(p.retired)
	p.retired = p.retired[:0]
}

// Reserve is how many buffers a Trim keeps beyond the one a frame
// needs, used or not.
type Reserve uint8

const (
	// NoReserve keeps none: the surface draws rarely, and its next frame
	// may allocate.
	NoReserve Reserve = iota
	// OneSpare keeps one: the surface is about to draw, and its next
	// frame finds a free buffer while the compositor holds the front.
	OneSpare
)

// Trim disposes of the free buffers no Acquire handed out since the
// previous Trim, the front aside and up to reserve kept: a surface that
// stopped drawing, or draws slower than the compositor releases, keeps
// only what its frames use. Acquire allocates again on demand, and a new
// buffer repaints or copies forward what it lacks.
func (p *Pool) Trim(reserve Reserve) {
	kept := p.buffers[:0]
	var scratch [SurfaceBuffers]*Buffer
	idle := scratch[:0]
	for _, b := range p.buffers {
		used := b.used
		b.used = false
		if used || b.busy || b == p.front {
			kept = append(kept, b)
			continue
		}
		idle = append(idle, b)
	}
	for _, b := range idle {
		if len(kept) < 1+int(reserve) {
			kept = append(kept, b)
			continue
		}
		dispose(b)
	}
	clear(p.buffers[len(kept):])
	p.buffers = kept
}

// Reshape gives every buffer in the rotation content of size content
// in place, when each one's storage holds it, and reports whether it
// did. A buffer keeps its pixels at the origin and is stale where its
// content grew; the front, stale there too, no longer shows the screen.
// A pool that cannot reshape needs a Resize.
func (p *Pool) Reshape(content Size) bool {
	if p.create == nil || len(p.buffers) == 0 {
		return false
	}
	for _, b := range p.buffers {
		if !b.holds(content) {
			return false
		}
	}
	bounds := render.Rect{W: content.W, H: content.H}
	var cut [4]render.Rect
	for _, b := range p.buffers {
		was := render.Rect{W: b.Width, H: b.Height}
		b.Stale.Clip(bounds)
		for _, grown := range bounds.AppendSubtract(cut[:0], was) {
			if !grown.Empty() {
				b.Stale.Add(grown)
				if b == p.front {
					p.front = nil
				}
			}
		}
		b.Width, b.Height = content.W, content.H
	}
	return true
}

// Spares reports whether the rotation holds a buffer beyond the one a
// frame needs and reserve: what Trim may free.
func (p *Pool) Spares(reserve Reserve) bool { return len(p.buffers) > 1+int(reserve) }

// Footprint is how many buffers the pool holds, rotation and retired,
// and their pixel bytes.
func (p *Pool) Footprint() (n, bytes int) {
	for _, list := range [][]*Buffer{p.buffers, p.retired} {
		for _, b := range list {
			n++
			s := b.Storage
			if s == (Size{}) {
				s = Size{W: b.Width, H: b.Height}
			}
			bytes += s.W * s.H * 4
		}
	}
	return n, bytes
}

// capRetired bounds the pending stack: beyond the capacity, the oldest
// frame's buffer is destroyed and its slot abandoned rather than kept
// forever.
func (p *Pool) capRetired() {
	for len(p.retired) > p.capacity {
		oldest := p.retired[0]
		p.retired = p.retired[1:]
		if oldest.arena != nil {
			oldest.arena.abandon(oldest)
		}
		oldest.freed = true
		oldest.destroy()
	}
}

// Pending reports how many buffers the pool still tracks: the rotation
// plus buffers waiting for the compositor's release. Zero after Close
// means every slot came back.
func (p *Pool) Pending() int {
	return len(p.buffers) + len(p.retired)
}

// dispose drops a buffer the pool no longer rotates through: its slot
// goes back to the arena when it is already free, and otherwise when the
// compositor's release lands (the wl_buffer stays alive until then, so
// the release can arrive and the compositor keeps a valid read).
func dispose(b *Buffer) {
	if b == nil || b.freed {
		return
	}
	b.freed = true
	if !b.busy && !b.pinned {
		b.free()
	}
}

// free returns a buffer nobody reads anymore: its target, its wayland
// object and its arena slot.
func (b *Buffer) free() {
	if b.recycle() {
		return
	}
	b.discard()
}

// discard destroys a buffer for good: its target, its wayland object and
// its arena slot, never kept for another surface.
func (b *Buffer) discard() {
	b.destroy()
	if b.arena != nil {
		b.arena.retire(b)
	}
}

// ReleaseHandler adapts a Buffer to the wayland release event so the pool
// refills as the compositor returns buffers. The arena wires it once per
// buffer at allocation; test-created buffers without a wl object are
// released by hand.
// A buffer with a Timeline ignores it: its release point frees it.
type ReleaseHandler struct {
	B *Buffer
}

// HandleBufferRelease implements wl.BufferReleaseHandler.
func (h ReleaseHandler) HandleBufferRelease(wl.BufferReleaseEvent) {
	if h.B.Timeline != nil {
		return
	}
	h.B.Release()
}

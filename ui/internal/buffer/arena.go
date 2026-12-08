// Arena: one wl_shm pool per session. A single anonymous file backs the
// whole session's buffers; each buffer is a sub-allocation (a byte range)
// of the shared mapping. Growth goes through file truncate +
// wl_shm_pool.resize + remap, so a session holds exactly one fd and one
// mapping no matter how many windows resize how often - the memfd churn
// and per-buffer mappings this package used to leak are gone.
package buffer

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"slices"
	"sync"
	"unsafe"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/third_party/wayland/wlclient"
	"golang.org/x/sys/unix"
)

// slot is a byte range in the arena's pool file. Buffer geometry (width,
// height, stride) is independent of the slot: any buffer that fits in a
// slot's bytes can live at its offset.
type slot struct {
	offset   int
	bytes    int
	resident bool
	freedAt  int
}

// Arena is one session's shared wl_shm pool. It is not safe for
// concurrent use: like the rest of the buffer lifecycle it belongs to
// the event loop that draws the frames. A nil shm is allowed for
// wire-free tests; the arena then runs without the wl_shm pool proxy and
// hands out buffers with a nil WL.
type Arena struct {
	shm  *wl.Shm
	pool *wl.ShmPool // created with the file, resized on growth
	file *os.File    // the pool's only fd
	data []byte      // the whole pool mapped
	size int         // bytes the file, pool, and mapping agree on
	gen  int         // bumped every remap: outstanding Data windows re-point

	free    []slot // free slots sorted by offset, adjacent ones merged
	live    int    // sub-allocations handed out and not yet retired
	punches int
	resizes int // growths of the pool once created: wl_shm_pool.resize and a remap each
	// trims counts Trim calls; a slot freed at trims t is punched from
	// trims t+trimAge on.
	trims int
	// coldTakes counts the slots take handed out with pages not
	// resident, which it populated before the frame wrote them.
	coldTakes int
	// core is mincore's page vector, kept for the next take.
	core []byte
	// prefault is the worker populating the headroom the last growth
	// mapped, nil when none runs or its result was taken.
	prefault *prefault

	// lastFormat is the shm format the most recent wire buffer creation
	// advertised (buffer.Format); an inspection point for the format
	// pins - the create_buffer call must never drift to XRGB.
	lastFormat uint32

	closed bool
}

// arenas maps a session's wl_shm to its shared arena, so NewFile callers
// need no new plumbing: every buffer they request sub-allocates from the
// one pool their session owns.
var arenas = struct {
	sync.Mutex
	m map[*wl.Shm]*Arena
}{m: make(map[*wl.Shm]*Arena)}

// forShm returns the session's arena, creating it on first use.
func forShm(shm *wl.Shm) *Arena {
	arenas.Lock()
	defer arenas.Unlock()
	a, ok := arenas.m[shm]
	if !ok {
		a = NewArena(shm)
		arenas.m[shm] = a
	}
	return a
}

// CloseArenas tears down the arena bound to shm, if any: it destroys the
// pool proxy, unmaps, and closes the session's fd. Wire it to session
// close so a reconnecting client does not hold a dead pool.
func CloseArenas(shm *wl.Shm) {
	arenas.Lock()
	a, ok := arenas.m[shm]
	delete(arenas.m, shm)
	arenas.Unlock()
	if ok {
		_ = a.Close()
	}
}

// Reclaimable reports whether a session arena holds freed slots a
// TrimArenas would give back.
func Reclaimable() bool {
	arenas.Lock()
	defer arenas.Unlock()
	for _, a := range arenas.m {
		if a.reclaimable() {
			return true
		}
	}
	return false
}

// TrimArenas gives every session arena's slots freed trimAge calls ago
// back to the kernel. Call it only while no window resizes or animates:
// a slot punched mid-drag faults its pages in again on the next step.
func TrimArenas() {
	arenas.Lock()
	defer arenas.Unlock()
	for _, a := range arenas.m {
		a.Trim()
	}
}

// PurgeArenas gives every session arena's free pages back to the kernel
// now, however recently they were freed. Call it when a surface closed
// and no window resizes or animates: no drag is about to take them back.
func PurgeArenas() {
	arenas.Lock()
	defer arenas.Unlock()
	for _, a := range arenas.m {
		a.Purge()
	}
}

// NewArena returns an empty arena over shm.
func NewArena(shm *wl.Shm) *Arena {
	return &Arena{shm: shm}
}

// Acquire sub-allocates a bufW x bufH buffer from the pool, growing the
// pool when no free slot fits. A fresh buffer is fully stale: reused
// slots carry whatever the last buffer at that offset drew, and the full
// staleness is what forces the repaint that overwrites it.
func (a *Arena) Acquire(bufW, bufH, scale int) (*Buffer, error) {
	return a.AcquireExtent(Exact(Size{W: bufW, H: bufH}), scale)
}

// AcquireExtent is Acquire of a buffer holding ext: its wl_buffer and
// its pixels span the storage, its frames draw the content at the
// origin (Pool.Reshape gives it another content the storage holds).
func (a *Arena) AcquireExtent(ext Extent, scale int) (*Buffer, error) {
	c, st := ext.Content, ext.Storage
	if c.W <= 0 || c.H <= 0 || st.W < c.W || st.H < c.H {
		return nil, fmt.Errorf("buffer: invalid size %dx%d in %dx%d", c.W, c.H, st.W, st.H)
	}
	bufW, bufH := st.W, st.H
	if scale < 1 {
		return nil, fmt.Errorf("buffer: invalid scale %d", scale)
	}
	if a.closed {
		return nil, errors.New("buffer: arena closed")
	}
	stride := render.Stride(bufW)
	need := stride * bufH
	if need > math.MaxInt32 {
		return nil, fmt.Errorf("buffer: size %d exceeds the wayland int32 range", need)
	}

	page := unix.Getpagesize()
	s, err := a.take((need + page - 1) / page * page)
	if err != nil {
		return nil, err
	}
	a.lastFormat = Format
	var wlBuf *wl.Buffer
	if a.pool != nil {
		wlBuf, err = a.pool.CreateBuffer(intconv.Clamp[int32](s.offset), intconv.Clamp[int32](bufW), intconv.Clamp[int32](bufH), intconv.Clamp[int32](stride), a.lastFormat)
		if err != nil {
			a.put(s)
			return nil, fmt.Errorf("buffer: wl_shm_pool.create_buffer: %w", err)
		}
	}
	a.live++
	b := &Buffer{
		WL:    wlBuf,
		Data:  a.data[s.offset : s.offset+need],
		Width: c.W, Height: c.H, Storage: st, Stride: stride, Scale: scale,
		Stale: RegionOf(render.Rect{W: c.W, H: c.H}),
		arena: a,
		slot:  s,
		gen:   a.gen,
	}
	// The release event is what returns a dropped buffer's slot, so the
	// arena owns the wiring: once per buffer lifetime, here.
	if b.WL != nil {
		wlclient.BufferAddListener(b.WL, ReleaseHandler{B: b})
	}
	return b, nil
}

// take returns a free slot of at least need bytes: the tightest fit, so
// big freed slots stay available for big buffers. The found slot is split
// only when its remainder could hold another buffer of this size: a
// window resizing step by step takes back the slot its last buffer left
// whole, which still fits when the window grows again, instead of
// stranding a sliver beside the buffer it then holds. Growing is the
// fallback: the pool file truncates to twice its size, or to room for
// two buffers of need past it, so the first buffer of a new size fits
// beside the last one a resize keeps; the wl_shm_pool follows, and the
// mapping is redone - no fd is ever opened twice.
func (a *Arena) take(need int) (slot, error) {
	best := -1
	for i, s := range a.free {
		if s.bytes < need {
			continue
		}
		if best < 0 || s.bytes < a.free[best].bytes {
			best = i
		}
	}
	if best >= 0 {
		a.joinPrefault(a.prefault != nil && a.prefault.covers(a.free[best]))
		s := a.free[best]
		a.free = append(a.free[:best], a.free[best+1:]...)
		if s.bytes >= 2*need {
			a.put(slot{offset: s.offset + need, bytes: s.bytes - need, resident: s.resident, freedAt: s.freedAt})
			s.bytes = need
		}
		a.populate(s)
		s.resident = false
		return s, nil
	}

	grow := max(2*a.size, a.size+2*need)
	if limit := math.MaxInt32 &^ (unix.Getpagesize() - 1); grow > limit {
		grow = max(limit, a.size+need)
	}
	oldSize := a.size
	if err := a.ensure(grow); err != nil {
		return slot{}, err
	}
	s := slot{offset: oldSize, bytes: need}
	a.populate(s)
	// The new space beyond the allocation stays in the free list; the
	// geometric headroom is only useful if it is reachable. A worker
	// populates it meanwhile.
	headroom := slot{offset: s.offset + need, bytes: a.size - s.offset - need}
	a.put(headroom)
	a.startPrefault(headroom)
	return s, nil
}

// populate makes the pages of a slot that are not resident resident
// before the frame writes them: one madvise rather than a page fault per
// page.
func (a *Arena) populate(s slot) {
	if a.resident(s) {
		return
	}
	a.coldTakes++
	if err := unix.Madvise(a.data[s.offset:s.offset+s.bytes], unix.MADV_POPULATE_WRITE); err != nil {
		logutil.L().Warn("buffer: populate a pool slot; its pages fault in as the frame writes them", slog.Int("offset", s.offset), slog.Int("bytes", s.bytes), slog.Any("err", err))
	}
}

func (a *Arena) resident(s slot) bool {
	page := unix.Getpagesize()
	pages := (s.bytes + page - 1) / page
	a.core = slices.Grow(a.core[:0], pages)[:pages]
	_, _, errno := unix.Syscall(unix.SYS_MINCORE, uintptr(unsafe.Pointer(&a.data[s.offset])), uintptr(s.bytes), uintptr(unsafe.Pointer(&a.core[0]))) //nolint:gosec // the kernel fills the page vector of a range of the mapping during the call
	if errno != 0 {
		logutil.L().Warn("buffer: mincore a pool slot; it is populated", slog.Int("offset", s.offset), slog.Int("bytes", s.bytes), slog.Any("err", errno))
		return false
	}
	return !slices.ContainsFunc(a.core, func(c byte) bool { return c&1 == 0 })
}

// prefault is one worker populating a range of the mapping.
type prefault struct {
	s    slot
	done chan struct{}
	err  error
}

func (a *Arena) startPrefault(s slot) {
	if s.bytes <= 0 {
		return
	}
	p := &prefault{s: s, done: make(chan struct{})}
	pages := a.data[s.offset : s.offset+s.bytes]
	go func() {
		defer close(p.done)
		p.err = unix.Madvise(pages, unix.MADV_POPULATE_WRITE)
	}()
	a.prefault = p
}

func (p *prefault) covers(s slot) bool {
	return s.offset < p.s.offset+p.s.bytes && p.s.offset < s.offset+s.bytes
}

// joinPrefault takes the prefault worker's result once it is done, or,
// with wait, once it finishes: the free slots within the range it
// populated are resident from then on, freed now for Trim's age.
func (a *Arena) joinPrefault(wait bool) {
	p := a.prefault
	if p == nil {
		return
	}
	if wait {
		<-p.done
	} else {
		select {
		case <-p.done:
		default:
			return
		}
	}
	a.prefault = nil
	if p.err != nil {
		logutil.L().Warn("buffer: populate the pool's new headroom; its pages fault in as frames write them", slog.Int("offset", p.s.offset), slog.Int("bytes", p.s.bytes), slog.Any("err", p.err))
		return
	}
	for i := range a.free {
		f := &a.free[i]
		if f.offset >= p.s.offset && f.offset+f.bytes <= p.s.offset+p.s.bytes {
			f.resident, f.freedAt = true, a.trims
		}
	}
}

// ensure grows the pool to size bytes: truncate the file, follow with
// wl_shm_pool.resize, then move the mapping. The compositor keeps its
// own mapping of the file, so the client-side remap never disturbs a
// buffer it is still reading.
func (a *Arena) ensure(size int) error {
	if size <= a.size {
		return nil
	}
	wireSize, err := intconv.Exact[int32](size)
	if err != nil {
		return fmt.Errorf("buffer: pool size %d exceeds the wayland int32 range: %w", size, err)
	}
	if a.file == nil {
		fd, err := unix.MemfdCreate("lys-ui-shm", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
		if err != nil {
			return fmt.Errorf("buffer: memfd: %w", err)
		}
		a.file = os.NewFile(uintptr(fd), "lys-ui-shm")
		if err := a.file.Truncate(int64(size)); err != nil {
			return fmt.Errorf("buffer: size the memfd to %d bytes: %w", size, err)
		}
	} else if err := a.file.Truncate(int64(size)); err != nil {
		return fmt.Errorf("buffer: truncate: %w", err)
	} else {
		a.resizes++
	}
	if a.shm != nil {
		if a.pool == nil {
			pool, err := a.shm.CreatePool(a.file.Fd(), wireSize)
			if err != nil {
				return fmt.Errorf("buffer: wl_shm.create_pool: %w", err)
			}
			a.pool = pool
		} else if err := a.pool.Resize(wireSize); err != nil {
			return fmt.Errorf("buffer: wl_shm_pool.resize: %w", err)
		}
	}
	if err := a.remap(size); err != nil {
		return err
	}
	a.size = size
	return nil
}

// remap maps size bytes of the file: the first time with mmap, after
// that by moving the mapping with mremap, which keeps the pages already
// resident instead of faulting them in again. It waits out a prefault
// still populating the old mapping.
func (a *Arena) remap(size int) error {
	if a.data == nil {
		data, err := unix.Mmap(int(a.file.Fd()), 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
		if err != nil {
			return fmt.Errorf("buffer: mmap %d bytes: %w", size, err)
		}
		a.data = data
		return nil
	}
	a.joinPrefault(true)
	data, err := unix.Mremap(a.data, size, unix.MREMAP_MAYMOVE)
	if err != nil {
		return fmt.Errorf("buffer: mremap %d to %d bytes: %w", len(a.data), size, err)
	}
	a.data = data
	a.gen++
	return nil
}

// put returns a slot to the free list, keeping it sorted by offset and
// merging adjacent slots so fragmentation cannot accumulate.
func (a *Arena) put(s slot) {
	if s.bytes <= 0 {
		return
	}
	i := 0
	for i < len(a.free) && a.free[i].offset < s.offset {
		i++
	}
	a.free = append(a.free, slot{})
	copy(a.free[i+1:], a.free[i:])
	a.free[i] = s
	// Merge left, then right, while the neighbors touch.
	if i > 0 && a.free[i-1].offset+a.free[i-1].bytes == s.offset {
		a.free[i-1].bytes += a.free[i].bytes
		a.free[i-1].resident = a.free[i-1].resident || a.free[i].resident
		a.free[i-1].freedAt = max(a.free[i-1].freedAt, a.free[i].freedAt)
		a.free = append(a.free[:i], a.free[i+1:]...)
		i--
	}
	if i+1 < len(a.free) && a.free[i].offset+a.free[i].bytes == a.free[i+1].offset {
		a.free[i].bytes += a.free[i+1].bytes
		a.free[i].resident = a.free[i].resident || a.free[i+1].resident
		a.free[i].freedAt = max(a.free[i].freedAt, a.free[i+1].freedAt)
		a.free = append(a.free[:i+1], a.free[i+2:]...)
	}
}

func (a *Arena) reclaimable() bool {
	return slices.ContainsFunc(a.free, func(s slot) bool { return s.resident })
}

// trimAge is how many Trims a freed slot stays resident through: a slot
// a window may take back within an interval keeps its pages.
const trimAge = 2

// Trim gives the pages of every slot freed trimAge Trims ago back to the
// kernel. A resize frees and retakes slots each step, so retire leaves
// that to this idle-paced call: one fallocate per free range, however
// many buffers came and went.
func (a *Arena) Trim() {
	a.trims++
	a.joinPrefault(false)
	a.punchFree(trimAge)
}

// Purge gives the pages of every free slot back to the kernel, the
// headroom a growth's worker is still populating included.
func (a *Arena) Purge() {
	a.joinPrefault(true)
	a.punchFree(0)
}

func (a *Arena) punchFree(age int) {
	for i := range a.free {
		s := &a.free[i]
		if !s.resident || a.trims-s.freedAt < age {
			continue
		}
		s.resident = false
		if err := a.punch(*s); err != nil {
			logutil.L().Warn("buffer: freed slot stays resident", slog.Int("offset", s.offset), slog.Int("bytes", s.bytes), slog.Any("err", err))
		}
	}
}

func (a *Arena) punch(s slot) error {
	if a.file == nil {
		return nil
	}
	page := unix.Getpagesize()
	start := (s.offset + page - 1) / page * page
	end := (s.offset + s.bytes) / page * page
	if s.offset+s.bytes >= a.size {
		end = (a.size + page - 1) / page * page
	}
	if end <= start {
		return nil
	}
	a.punches++
	if err := unix.Fallocate(int(a.file.Fd()), unix.FALLOC_FL_PUNCH_HOLE|unix.FALLOC_FL_KEEP_SIZE, int64(start), int64(end-start)); err != nil {
		return fmt.Errorf("buffer: punch pool bytes [%d, %d): %w", start, end, err)
	}
	return nil
}

// retire returns a buffer's slot to the free list, its pages resident
// until the next Trim. Called when the compositor released a freed
// buffer (Buffer.Release) or when its owner dropped it while already
// free.
func (a *Arena) retire(b *Buffer) {
	if a == nil || a.closed {
		b.arena = nil
		return
	}
	if b.WL != nil {
		_ = b.WL.Destroy()
		b.WL = nil
	}
	s := b.slot
	s.resident, s.freedAt = true, a.trims
	a.put(s)
	a.live--
	b.arena = nil
}

// abandon gives up a slot whose wl_buffer was destroyed while the
// compositor still held it: no release will ever land, so the slot must
// not be reused; the space stays reserved until the arena closes. Only
// the retired-overflow cap takes this path, so the loss is bounded by
// the pool capacity.
func (a *Arena) abandon(b *Buffer) {
	if a == nil || a.closed {
		b.arena = nil
		return
	}
	a.live--
	b.arena = nil
}

// Live reports how many sub-allocations are handed out and not yet
// retired. Zero means every slot is back in the free list.
func (a *Arena) Live() int { return a.live }

// Size reports the pool's current byte size: the high-water mark of the
// session's buffer demand.
func (a *Arena) Size() int { return a.size }

// Resizes counts the times the pool grew once created, each a
// wl_shm_pool.resize, a truncate and a remap.
func (a *Arena) Resizes() int { return a.resizes }

// Close destroys the pool proxy, unmaps, and closes the fd. Buffers
// still referencing the arena are detached; their slots are gone with
// the mapping.
func (a *Arena) Close() error {
	a.closed = true
	a.joinPrefault(true)
	var err error
	if a.pool != nil {
		err = a.pool.Destroy()
		a.pool = nil
	}
	if a.data != nil {
		if uerr := unix.Munmap(a.data); err == nil {
			err = uerr
		}
		a.data = nil
	}
	if a.file != nil {
		if cerr := a.file.Close(); err == nil {
			err = cerr
		}
		a.file = nil
	}
	a.free = nil
	a.size = 0
	a.live = 0
	return err
}

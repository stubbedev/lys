package capture

import (
	"errors"
	"fmt"
	"os"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/intconv"
	wlos "github.com/stubbedev/lys/lib/third_party/wayland/os"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/third_party/wayland/wlclient"
)

// shmBuffer is one memfd-backed wl_buffer the compositor copies a
// frame into: the file, the client's mapping of it, and the buffer
// object carved from a single-buffer pool.
type shmBuffer struct {
	wl     *wl.Buffer
	file   *os.File
	mapped *memory.Mapping
	width  int
	height int
	stride int
	format Format

	wlWidth, wlHeight int32
}

// newShmBuffer allocates a width x height buffer of stride-byte rows.
// The pool is sized stride*height, not width*4*height: compositors pad
// strides, and a pool sized to the unpadded width is too small for the
// wl_buffer created with the padded stride (a protocol error).
func newShmBuffer(shm *wl.Shm, width, height, stride int, format Format) (*shmBuffer, error) {
	if shm == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnsupported, wlclient.ShmInterface)
	}
	if width <= 0 || height <= 0 || stride < width*max(format.BytesPerPixel(), 1) {
		return nil, fmt.Errorf("capture: bad buffer geometry %dx%d stride %d", width, height, stride)
	}
	size := stride * height
	wire, err := int32s(width, height, stride, size)
	if err != nil {
		return nil, fmt.Errorf("capture: %dx%d stride %d buffer: %w", width, height, stride, err)
	}
	file, err := wlos.CreateAnonymousFile(int64(size))
	if err != nil {
		return nil, fmt.Errorf("capture: memfd: %w", err)
	}
	mapped, err := memory.NewMapping(file.Fd(), 0, size)
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("capture: mmap: %w", err)
	}
	b := &shmBuffer{file: file, mapped: mapped, width: width, height: height, stride: stride, format: format, wlWidth: wire[0], wlHeight: wire[1]}
	pool, err := shm.CreatePool(file.Fd(), wire[3])
	if err != nil {
		b.unmap()
		return nil, fmt.Errorf("capture: wl_shm.create_pool: %w", err)
	}
	buf, err := pool.CreateBuffer(0, wire[0], wire[1], wire[2], uint32(format))
	// The buffer keeps the pool's memory alive compositor-side; the
	// pool object itself is not needed past this point.
	_ = pool.Destroy()
	if err != nil {
		b.unmap()
		return nil, fmt.Errorf("capture: wl_shm_pool.create_buffer: %w", err)
	}
	b.wl = buf
	return b, nil
}

// matches reports whether the buffer can take a frame of this
// geometry and format.
func (b *shmBuffer) matches(width, height, stride int, format Format) bool {
	return b.width == width && b.height == height && b.stride == stride && b.format == format
}

// frame copies the buffer's pixels into a Frame.
func (b *shmBuffer) frame() *Frame {
	dst := make([]byte, b.stride*b.height)
	b.readInto(dst, false)
	return &Frame{Width: b.width, Height: b.height, Stride: b.stride, Format: b.format, Data: dst}
}

// readInto copies the buffer's pixels into dst top-down, undoing
// bottom-up rows when yInvert, returning the bytes copied.
func (b *shmBuffer) readInto(dst []byte, yInvert bool) int {
	if b.mapped == nil {
		return 0
	}
	data := b.mapped.Bytes()
	if !yInvert {
		return copy(dst, data)
	}
	n := 0
	for row := range min(b.height, len(dst)/b.stride) {
		src := data[(b.height-1-row)*b.stride:]
		n += copy(dst[row*b.stride:(row+1)*b.stride], src[:b.stride])
	}
	return n
}

// readRects copies the rects of b's top-down rows, clipped to its size,
// into dst at the same place, returning the bytes copied.
func (b *shmBuffer) readRects(dst []byte, rects []Rect) int {
	if b.mapped == nil {
		return 0
	}
	data := b.mapped.Bytes()
	bpp := b.format.BytesPerPixel()
	n := 0
	for _, r := range rects {
		x0, y0 := max(r.X, 0), max(r.Y, 0)
		x1, y1 := min(r.X+r.Width, b.width), min(r.Y+r.Height, b.height)
		for y := y0; y < y1; y++ {
			row := y * b.stride
			n += copy(dst[row+x0*bpp:row+x1*bpp], data[row+x0*bpp:row+x1*bpp])
		}
	}
	return n
}

// release destroys the wl_buffer and drops the client mapping.
func (b *shmBuffer) release() {
	if b.wl != nil {
		_ = b.wl.Destroy()
		b.wl = nil
	}
	b.unmap()
}

func (b *shmBuffer) unmap() {
	if b.mapped != nil {
		_ = b.mapped.Close()
		b.mapped = nil
	}
	if b.file != nil {
		_ = b.file.Close()
		b.file = nil
	}
}

// errNoBuffer reports a copy the compositor advertised no usable
// buffer for.
var errNoBuffer = errors.New("capture: the compositor advertised no shm buffer for the frame")

func int32s(vs ...int) ([]int32, error) {
	out := make([]int32, len(vs))
	for i, v := range vs {
		var err error
		if out[i], err = intconv.Exact[int32](v); err != nil {
			return nil, err
		}
	}
	return out, nil
}

package capture

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
)

// Format is a wl_shm pixel format code (the wl_shm.format enum: DRM
// fourcc values, except the two legacy codes for ARGB8888 and
// XRGB8888).
type Format uint32

// The formats a Frame converts to an image: the packed 32-bit formats
// (8-bit channels, and the 2:10:10:10 variants 10-bit outputs hand
// out) and the 24-bit ones GPU renderers offer; all little endian.
const (
	FormatARGB8888    Format = wl.ShmFormatArgb8888
	FormatXRGB8888    Format = wl.ShmFormatXrgb8888
	FormatABGR8888    Format = wl.ShmFormatAbgr8888
	FormatXBGR8888    Format = wl.ShmFormatXbgr8888
	FormatARGB2101010 Format = wl.ShmFormatArgb2101010
	FormatXRGB2101010 Format = wl.ShmFormatXrgb2101010
	FormatABGR2101010 Format = wl.ShmFormatAbgr2101010
	FormatXBGR2101010 Format = wl.ShmFormatXbgr2101010
	FormatRGB888      Format = wl.ShmFormatRgb888
	FormatBGR888      Format = wl.ShmFormatBgr888
)

// FormatFromFourcc maps a DRM format (a dmabuf's) to the wl_shm
// format code of the same memory layout.
func FormatFromFourcc(drm fourcc.Format) Format {
	switch drm {
	case fourcc.ARGB8888:
		return FormatARGB8888
	case fourcc.XRGB8888:
		return FormatXRGB8888
	}
	return Format(drm)
}

// Fourcc is the DRM format of the format, the inverse of
// FormatFromFourcc.
func (f Format) Fourcc() fourcc.Format {
	switch f {
	case FormatARGB8888:
		return fourcc.ARGB8888
	case FormatXRGB8888:
		return fourcc.XRGB8888
	}
	return fourcc.Format(f)
}

// packing is how a format's channels sit in a pixel.
type packing uint8

const (
	packed8 packing = iota + 1
	packed10
	packed24
)

func (p packing) bytes() int { return [...]int{packed8: 4, packed10: 4, packed24: 3}[p] }

// channelOrder is where red sits: the high channel bits (ARGB, XRGB,
// RGB888), or the low ones (ABGR, XBGR, BGR888).
type channelOrder uint8

const (
	redHigh channelOrder = iota
	redLow
)

// redByte is the byte offset of red in a packed 8-bit pixel; blue sits at
// 2 minus it.
func (o channelOrder) redByte() int { return [...]int{redHigh: 2, redLow: 0}[o] }

// layout is what a supported format is: its packing, where red sits, and
// whether its top bits carry alpha rather than padding.
type layout struct {
	packing packing
	order   channelOrder
	alpha   bool
}

func (f Format) layout() (layout, bool) {
	switch f {
	case FormatARGB8888:
		return layout{packed8, redHigh, true}, true
	case FormatXRGB8888:
		return layout{packed8, redHigh, false}, true
	case FormatABGR8888:
		return layout{packed8, redLow, true}, true
	case FormatXBGR8888:
		return layout{packed8, redLow, false}, true
	case FormatARGB2101010:
		return layout{packed10, redHigh, true}, true
	case FormatXRGB2101010:
		return layout{packed10, redHigh, false}, true
	case FormatABGR2101010:
		return layout{packed10, redLow, true}, true
	case FormatXBGR2101010:
		return layout{packed10, redLow, false}, true
	case FormatRGB888:
		return layout{packed24, redHigh, false}, true
	case FormatBGR888:
		return layout{packed24, redLow, false}, true
	}
	return layout{}, false
}

// BytesPerPixel is the pixel size of a supported format, 0 for the
// rest.
func (f Format) BytesPerPixel() int {
	l, ok := f.layout()
	if !ok {
		return 0
	}
	return l.packing.bytes()
}

// Supported reports whether Frame.Image can convert the format.
func (f Format) Supported() bool {
	_, ok := f.layout()
	return ok
}

// hasAlpha reports whether the format's top bits carry alpha rather
// than padding.
func (f Format) hasAlpha() bool {
	l, _ := f.layout()
	return l.alpha
}

func (f Format) String() string {
	s := binary.LittleEndian.AppendUint32(nil, uint32(f.Fourcc()))
	for _, c := range s {
		if c < 0x20 || c > 0x7e {
			return fmt.Sprintf("format(%#x)", uint32(f))
		}
	}
	return string(s)
}

// ErrFormat reports a frame in a pixel format Image cannot convert.
var ErrFormat = errors.New("capture: unsupported pixel format")

// Transform is a wl_output.transform value: how the compositor rotates
// (counter-clockwise, in 90 degree steps) and flips buffer contents
// when presenting them.
type Transform uint32

// The eight wl_output transforms.
const (
	TransformNormal     Transform = wl.OutputTransformNormal
	Transform90         Transform = wl.OutputTransform90
	Transform180        Transform = wl.OutputTransform180
	Transform270        Transform = wl.OutputTransform270
	TransformFlipped    Transform = wl.OutputTransformFlipped
	TransformFlipped90  Transform = wl.OutputTransformFlipped90
	TransformFlipped180 Transform = wl.OutputTransformFlipped180
	TransformFlipped270 Transform = wl.OutputTransformFlipped270
)

// SwapsAxes reports whether the transform exchanges width and height
// (the 90 and 270 degree variants).
func (t Transform) SwapsAxes() bool {
	switch t {
	case Transform90, Transform270, TransformFlipped90, TransformFlipped270:
		return true
	}
	return false
}

// Rect is a damaged region in buffer pixels.
type Rect struct {
	X, Y, Width, Height int
}

// Rectangle is r as an image.Rectangle.
func (r Rect) Rectangle() image.Rectangle {
	return image.Rect(r.X, r.Y, r.X+r.Width, r.Y+r.Height)
}

// Frame is one captured image, copied out of the shared memory buffer
// the compositor wrote: Height rows of Stride bytes in Format.
type Frame struct {
	Width, Height int
	Stride        int
	Format        Format
	Data          []byte
	// YInvert is set when the rows arrive bottom-up (the screencopy
	// y_invert flag); Image flips them back.
	YInvert bool
	// Transform is the buffer transform the compositor reported for
	// the frame (ext-image-copy-capture) or TransformNormal.
	Transform Transform
	// Damage lists the regions that changed since the previous frame
	// of the same source, when the compositor reported any; empty
	// means treat the whole frame as damaged.
	Damage []Rect
}

// Image converts the frame to a new RGBA image in presentation row
// order (YInvert undone; the Transform is left to the caller, who knows
// whether it wants buffer or presentation orientation). Formats
// without alpha convert fully opaque; alpha formats are premultiplied
// already, which is what image.RGBA stores.
func (f *Frame) Image() (*image.RGBA, error) {
	if err := f.check(); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, f.Width, f.Height))
	f.convert(img)
	return img, nil
}

// ImageInto converts the frame into dst as Image does, for a caller
// that owns the pixels' memory (reused across frames, or off the Go
// heap). dst must be exactly the frame's size; its stride and origin
// are its own.
func (f *Frame) ImageInto(dst *image.RGBA) error {
	if err := f.check(); err != nil {
		return err
	}
	if dst.Rect.Dx() != f.Width || dst.Rect.Dy() != f.Height {
		return fmt.Errorf("capture: converting a %dx%d frame into a %dx%d image", f.Width, f.Height, dst.Rect.Dx(), dst.Rect.Dy())
	}
	f.convert(dst)
	return nil
}

// convert writes a checked frame's pixels into dst, which is its size.
func (f *Frame) convert(dst *image.RGBA) {
	l, _ := f.Format.layout()
	row := f.Width * l.packing.bytes()
	for y := range f.Height {
		srcY := y
		if f.YInvert {
			srcY = f.Height - 1 - y
		}
		src := f.Data[srcY*f.Stride : srcY*f.Stride+row]
		at := dst.PixOffset(dst.Rect.Min.X, dst.Rect.Min.Y+y)
		l.convertRow(dst.Pix[at:at+f.Width*4], src)
	}
}

// check reports a frame whose format or geometry its data cannot hold.
func (f *Frame) check() error {
	bpp := f.Format.BytesPerPixel()
	if bpp == 0 {
		return fmt.Errorf("%w: %s", ErrFormat, f.Format)
	}
	row := f.Width * bpp
	if f.Width <= 0 || f.Height <= 0 || f.Stride < row || len(f.Data) < f.Stride*(f.Height-1)+row {
		return fmt.Errorf("capture: frame %dx%d stride %d does not fit %d bytes", f.Width, f.Height, f.Stride, len(f.Data))
	}
	return nil
}

// convertRow unpacks one row of the layout's pixels into RGBA bytes,
// opaque where the layout has no alpha.
func (l layout) convertRow(dst, src []byte) {
	var opaque uint32
	if !l.alpha {
		opaque = 0xff << 24
	}
	//exhaustive:enforce
	switch l.packing {
	case packed24:
		convertRow24(dst, src, l.order)
	case packed10:
		convertRow10(dst, src, l.order, opaque)
	case packed8:
		convertRow8(dst, src, l.order, opaque)
	}
}

func convertRow8(dst, src []byte, order channelOrder, opaque uint32) {
	n := min(len(src), len(dst)) &^ 3
	src, dst = src[:n], dst[:n]
	if order == redLow {
		if opaque == 0 {
			copy(dst, src)
			return
		}
		for i := 0; i < n; i += 4 {
			binary.LittleEndian.PutUint32(dst[i:i+4], binary.LittleEndian.Uint32(src[i:i+4])|opaque)
		}
		return
	}
	opaque2 := uint64(opaque)<<32 | uint64(opaque)
	i := 0
	for ; i+16 <= n; i += 16 {
		s, d := src[i:i+16], dst[i:i+16]
		binary.LittleEndian.PutUint64(d[:8], swapRB(binary.LittleEndian.Uint64(s[:8]))|opaque2)
		binary.LittleEndian.PutUint64(d[8:], swapRB(binary.LittleEndian.Uint64(s[8:]))|opaque2)
	}
	if i+8 <= n {
		binary.LittleEndian.PutUint64(dst[i:i+8], swapRB(binary.LittleEndian.Uint64(src[i:i+8]))|opaque2)
		i += 8
	}
	if i < n {
		binary.LittleEndian.PutUint32(dst[i:n], intconv.Must[uint32](swapRB(uint64(binary.LittleEndian.Uint32(src[i:n]))))|opaque)
	}
}

func convertRow10(dst, src []byte, order channelOrder, opaque uint32) {
	redShift, blueShift := 20, 0
	if order == redLow {
		redShift, blueShift = 0, 20
	}
	n := min(len(src), len(dst)) &^ 3
	for i := 0; i < n; i += 4 {
		px := binary.LittleEndian.Uint32(src[i : i+4])
		binary.LittleEndian.PutUint32(dst[i:i+4], rgba(ten(px>>redShift), ten(px>>10), ten(px>>blueShift), two(px>>30))|opaque)
	}
}

func swapRB(px uint64) uint64 {
	const rb, ga = 0x000000ff_000000ff, 0xff00ff00_ff00ff00
	return px>>16&rb | px&ga | px&rb<<16
}

func rgba(r, g, b, a uint8) uint32 {
	return uint32(r) | uint32(g)<<8 | uint32(b)<<16 | uint32(a)<<24
}

// convertRow24 unpacks one row of 24-bit little-endian pixels into
// opaque RGBA bytes: RGB888 ([23:0] R:G:B) sits in memory as B, G, R;
// BGR888 as R, G, B.
func convertRow24(dst, src []byte, order channelOrder) {
	swap := order == redHigh
	for len(src) >= 12 && len(dst) >= 16 {
		w0, w1, w2 := binary.LittleEndian.Uint32(src), binary.LittleEndian.Uint32(src[4:]), binary.LittleEndian.Uint32(src[8:])
		lo := uint64(w0&0xffffff) | uint64(w0>>24|w1<<8&0xffff00)<<32
		hi := uint64(w1>>16|w2<<16&0xff0000) | uint64(w2>>8)<<32
		if swap {
			lo, hi = swapRB(lo), swapRB(hi)
		}
		binary.LittleEndian.PutUint64(dst, lo|opaquePair)
		binary.LittleEndian.PutUint64(dst[8:], hi|opaquePair)
		src, dst = src[12:], dst[16:]
	}
	for len(src) >= 3 && len(dst) >= 4 {
		if swap {
			dst[0], dst[1], dst[2] = src[2], src[1], src[0]
		} else {
			dst[0], dst[1], dst[2] = src[0], src[1], src[2]
		}
		dst[3] = 0xff
		src, dst = src[3:], dst[4:]
	}
}

const opaquePair = 0xff000000_ff000000

// ten narrows a 10-bit channel (the low bits of v) to 8 bits.
func ten(v uint32) uint8 { return uint8((v & 0x3ff) >> 2) }

// two widens a 2-bit alpha channel to 8 bits.
func two(v uint32) uint8 { return uint8((v & 0x3) * 0x55) }

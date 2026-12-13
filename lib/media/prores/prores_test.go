package prores_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"math/rand/v2"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/media/prores"
	"github.com/stubbedev/lys/lib/media/prores/prorestest"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// picture is a w x h frame of a gradient and texture: smooth tones and
// noise of a few codes over them, chroma of its own pattern, and alpha
// of a ramp and runs.
func picture(w, h int, chroma prores.Chroma, scan prores.Scan, alpha prores.Alpha, seed uint64) prorestest.Picture {
	rng := rand.New(rand.NewPCG(seed, 3))
	cw := w
	if chroma == prores.Chroma422 {
		cw = (w + 1) / 2
	}
	p := prorestest.Picture{
		Width: w, Height: h, Chroma: chroma, Scan: scan, Alpha: alpha, Matrix: 1,
		Y: make([]uint16, w*h), Cb: make([]uint16, cw*h), Cr: make([]uint16, cw*h),
	}
	for y := range h {
		for x := range w {
			v := 64 + 876*float64(x+y)/float64(w+h) + 40*math.Sin(float64(x)/3)*math.Cos(float64(y)/5) + float64(rng.IntN(9)) - 4
			p.Y[y*w+x] = uint16(max(4, min(1019, v)))
		}
		for x := range cw {
			p.Cb[y*cw+x] = uint16(512 + 300*math.Sin(float64(x+2*y)/7))
			p.Cr[y*cw+x] = uint16(512 + 300*math.Cos(float64(3*x-y)/9))
		}
	}
	if alpha == prores.NoAlpha {
		return p
	}
	full := 255
	if alpha == prores.Alpha16 {
		full = 65535
	}
	p.A = make([]uint16, w*h)
	for y := range h {
		for x := range w {
			switch {
			case x < w/3:
				p.A[y*w+x] = uint16(full)
			case x < 2*w/3:
				p.A[y*w+x] = uint16((x*37 + y*11) % (full + 1))
			default:
				p.A[y*w+x] = uint16(full * (y % 3) / 2)
			}
		}
	}
	return p
}

type observed struct {
	mu     sync.Mutex
	levels map[prorestest.Block][64]int32
}

func decodeObserved(t *testing.T, frame []byte) (*prores.Frame, map[prorestest.Block][64]int32) {
	t.Helper()
	d := prores.NewDecoder()
	o := observed{levels: map[prorestest.Block][64]int32{}}
	prores.Observe(d, func(p prores.Plane, bottom bool, x, y int, levels *[64]int32) {
		o.mu.Lock()
		defer o.mu.Unlock()
		o.levels[prorestest.Block{Plane: int(p), Bottom: bottom, X: x, Y: y}] = *levels
	})
	f, err := d.Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	return f, o.levels
}

var hqLuma = [64]uint8{
	4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 5, 4, 4, 4, 4, 4, 4, 5, 5,
	4, 4, 4, 4, 4, 5, 5, 6, 4, 4, 4, 4, 5, 5, 6, 7, 4, 4, 4, 4, 5, 6, 7, 7, 4, 4, 4, 5, 6, 7, 7, 8,
}

var proxyLuma = [64]uint8{
	4, 7, 9, 11, 13, 14, 15, 63, 7, 7, 11, 12, 14, 15, 63, 63, 9, 11, 13, 14, 15, 63, 63, 63, 11, 11, 13, 14, 63, 63, 63, 63,
	11, 13, 14, 63, 63, 63, 63, 63, 13, 14, 63, 63, 63, 63, 63, 63, 13, 63, 63, 63, 63, 63, 63, 63, 63, 63, 63, 63, 63, 63, 63, 63,
}

// codings are frames of every kind RDD 36 has: the 4:2:2 profiles at
// their quantizers and matrices, 4:4:4 with no alpha and with 8 and
// 16-bit alpha, both field orders, a frame of no whole macroblocks, and
// slices of every width.
var codings = []struct {
	name    string
	picture prorestest.Picture
	options prorestest.Options
}{
	{"422 proxy", picture(64, 32, prores.Chroma422, prores.Progressive, prores.NoAlpha, 1), prorestest.Options{QScale: 8, Luma: &proxyLuma, SliceLog2: 3}},
	{"422 LT", picture(64, 32, prores.Chroma422, prores.Progressive, prores.NoAlpha, 2), prorestest.Options{QScale: 4, SliceLog2: 2}},
	{"422 standard", picture(48, 48, prores.Chroma422, prores.Progressive, prores.NoAlpha, 3), prorestest.Options{QScale: 2, SliceLog2: 1}},
	{"422 HQ", picture(64, 32, prores.Chroma422, prores.Progressive, prores.NoAlpha, 4), prorestest.Options{QScale: 1, Luma: &hqLuma, Chroma: &hqLuma, SliceLog2: 3}},
	{"4444", picture(48, 32, prores.Chroma444, prores.Progressive, prores.NoAlpha, 5), prorestest.Options{QScale: 2, SliceLog2: 2}},
	{"4444 alpha 8", picture(48, 32, prores.Chroma444, prores.Progressive, prores.Alpha8, 6), prorestest.Options{QScale: 2, SliceLog2: 2}},
	{"4444 XQ alpha 16", picture(64, 32, prores.Chroma444, prores.Progressive, prores.Alpha16, 7), prorestest.Options{QScale: 1, SliceLog2: 3}},
	{"top field first", picture(64, 64, prores.Chroma422, prores.TopFieldFirst, prores.NoAlpha, 8), prorestest.Options{QScale: 2, SliceLog2: 2}},
	{"bottom field first, alpha", picture(48, 62, prores.Chroma444, prores.BottomFieldFirst, prores.Alpha8, 9), prorestest.Options{QScale: 2, SliceLog2: 1}},
	{"70x38, single macroblock slices", picture(70, 38, prores.Chroma422, prores.Progressive, prores.NoAlpha, 10), prorestest.Options{QScale: 3, SliceLog2: 0}},
	{"quantizer past 128", picture(32, 16, prores.Chroma422, prores.Progressive, prores.NoAlpha, 11), prorestest.Options{QScale: 128, SliceLog2: 1}},
}

// expected is a block's samples as RDD 36 reconstructs them from its
// levels: dequantized, through the float64 inverse DCT, rounded, offset
// to mid-scale and clipped to 4 to 1019.
func expected(levels [64]int32, matrix *[64]uint8, qscale int) (out [64]float64) {
	var coef [64]float64
	for i, l := range levels {
		coef[i] = float64(l) * float64(int(matrix[i])*qscale) / 4
	}
	for i, v := range prorestest.IDCT(coef) {
		out[i] = min(max(math.Round(v)+512, 4), 1019)
	}
	return out
}

func flat() (m [64]uint8) {
	for i := range m {
		m[i] = 4
	}
	return m
}

// Every kind of frame decodes its levels exactly as they were coded,
// block by block, and its samples within a code of the float64
// reconstruction the standard defines, above 60 dB; alpha decodes
// exactly, scaled to 10 bits.
func TestDecodesEveryKindOfFrame(t *testing.T) {
	for _, c := range codings {
		t.Run(c.name, func(t *testing.T) {
			frame, coded, err := prorestest.Encode(c.picture, c.options)
			if err != nil {
				t.Fatal(err)
			}
			f, got := decodeObserved(t, frame)
			if len(got) != len(coded) {
				t.Fatalf("%d blocks decoded, %d coded", len(got), len(coded))
			}
			for b, want := range coded {
				if got[b] != want {
					t.Fatalf("block %+v: levels %v, want %v", b, got[b], want)
				}
			}
			if f.Width != c.picture.Width || f.Height != c.picture.Height || f.Chroma != c.picture.Chroma || f.Scan != c.picture.Scan || f.Alpha != c.picture.Alpha || f.Matrix != 1 {
				t.Fatalf("frame %dx%d %v %v %v matrix %d", f.Width, f.Height, f.Chroma, f.Scan, f.Alpha, f.Matrix)
			}
			luma, chroma := flat(), flat()
			if c.options.Luma != nil {
				luma, chroma = *c.options.Luma, *c.options.Luma
			}
			if c.options.Chroma != nil {
				chroma = *c.options.Chroma
			}
			var se float64
			n, worst := 0, 0.0
			for b, levels := range coded {
				matrix, plane, stride := &luma, f.Y, f.Stride
				if b.Plane > 0 {
					matrix, stride = &chroma, f.ChromaStride
					plane = f.Cb
					if b.Plane == 2 {
						plane = f.Cr
					}
				}
				want := expected(levels, matrix, c.options.QScale)
				for y := range 8 {
					row := b.Y + y
					if f.Scan != prores.Progressive {
						row = 2 * row
						if b.Bottom {
							row++
						}
					}
					for x := range 8 {
						d := float64(plane[row*stride+b.X+x]) - want[y*8+x]
						se += d * d
						worst = max(worst, math.Abs(d))
						n++
					}
				}
			}
			if psnr := 10 * math.Log10(1023*1023/max(se/float64(n), 1e-12)); worst > 1 || psnr < 60 {
				t.Errorf("samples off the reconstruction by up to %v, at %.1f dB", worst, psnr)
			}
			if c.picture.Alpha == prores.NoAlpha {
				if f.A != nil {
					t.Error("a frame without alpha has an alpha plane")
				}
				return
			}
			for y := range f.Height {
				for x := range f.Width {
					a := int(c.picture.A[y*f.Width+x])
					want := a<<2 | a>>6
					if c.picture.Alpha == prores.Alpha16 {
						want = a >> 6
					}
					if got := int(f.A[y*f.Stride+x]); got != want {
						t.Fatalf("alpha at %d,%d is %d, want %d", x, y, got, want)
					}
				}
			}
		})
	}
}

// A frame coded at the finest quantizer decodes close to its source.
func TestAFineFrameDecodesCloseToItsSource(t *testing.T) {
	p := picture(64, 48, prores.Chroma422, prores.Progressive, prores.NoAlpha, 20)
	frame, _, err := prorestest.Encode(p, prorestest.Options{QScale: 1, SliceLog2: 3})
	if err != nil {
		t.Fatal(err)
	}
	f, err := prores.NewDecoder().Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	var se float64
	for y := range p.Height {
		for x := range p.Width {
			d := float64(f.Y[y*f.Stride+x]) - float64(p.Y[y*p.Width+x])
			se += d * d
		}
	}
	if psnr := 10 * math.Log10(1023*1023*float64(p.Width*p.Height)/se); psnr < 50 {
		t.Errorf("luma at %.1f dB of its source, want 50 at least", psnr)
	}
}

// A decoder reused for frames of other sizes and kinds decodes each as
// a decoder of its own does.
func TestADecoderDecodesFramesOfEverySize(t *testing.T) {
	d := prores.NewDecoder()
	for _, i := range []int{6, 0, 9, 3} {
		c := codings[i]
		frame, _, err := prorestest.Encode(c.picture, c.options)
		if err != nil {
			t.Fatal(err)
		}
		reused, err := d.Decode(frame)
		if err != nil {
			t.Fatal(err)
		}
		fresh, err := prores.NewDecoder().Decode(frame)
		if err != nil {
			t.Fatal(err)
		}
		if reused.Width != fresh.Width || !equalRows(reused.Y, fresh.Y, fresh.Stride, fresh.Width, fresh.Height) || !equalRows(reused.Cr, fresh.Cr, fresh.ChromaStride, fresh.ChromaWidth(), fresh.Height) {
			t.Errorf("%s: a reused decoder decodes otherwise", c.name)
		}
	}
}

func equalRows(a, b []uint16, stride, w, h int) bool {
	for y := range h {
		for x := range w {
			if a[y*stride+x] != b[y*stride+x] {
				return false
			}
		}
	}
	return true
}

// A frame cut short, not in its container, of a header that lies about
// its size, of another bitstream version, of no or too many pixels, of
// an unknown alpha type or interlace mode, of a zero quantizer, whose
// slice table or slices run past it, of slices of more than one
// macroblock's height, or whose levels run past their plane, fails with
// ErrInvalidFrame.
func TestDamagedFramesFail(t *testing.T) {
	c := codings[5]
	frame, _, err := prorestest.Encode(c.picture, c.options)
	if err != nil {
		t.Fatal(err)
	}
	patched := func(at int, v ...byte) []byte {
		b := bytes.Clone(frame)
		copy(b[at:], v)
		return b
	}
	hdr := 8
	hdrSize := int(binary.BigEndian.Uint16(frame[hdr:]))
	pic := hdr + hdrSize
	firstSlice := pic + 8 + 2*int(binary.BigEndian.Uint16(frame[pic+5:]))
	hq, _, err := prorestest.Encode(codings[3].picture, codings[3].options)
	if err != nil {
		t.Fatal(err)
	}
	zeroQuant := bytes.Clone(hq)
	zeroQuant[hdr+20+9] = 0
	zeros := bytes.Clone(frame)
	clear(zeros[firstSlice+8:])
	for name, b := range map[string][]byte{
		"empty":                       nil,
		"cut in its header":           frame[:20],
		"cut in its slices":           frame[:len(frame)-40],
		"not icpf":                    patched(4, 'i', 'c', 'p', 'g'),
		"a container past its bytes":  patched(0, 0, 1, 0, 0),
		"a header past the frame":     patched(hdr, 0xff, 0xff),
		"a header of 4 bytes":         patched(hdr, 0, 4),
		"version 2":                   patched(hdr+2, 0, 2),
		"width 0":                     patched(hdr+8, 0, 0),
		"width past the bound":        patched(hdr+8, 0x20, 1),
		"8K of 50 bytes":              patched(hdr+8, 0x20, 0, 0x10, 0xe0)[:pic+50],
		"alpha type 3":                patched(hdr+17, 3),
		"interlace mode 3":            patched(hdr+12, frame[hdr+12]|0x0c),
		"a zero quantizer":            zeroQuant,
		"a picture past the frame":    patched(pic+1, 0x7f, 0xff, 0xff, 0xff),
		"slices two macroblocks high": patched(pic+7, frame[pic+7]|1),
		"slices of 16 macroblocks":    patched(pic+7, 4<<4),
		"a slice past the picture":    patched(pic+8, 0xff, 0xff),
		"a slice header past it":      patched(firstSlice, 0xf8),
		"plane sizes past the slice":  patched(firstSlice+2, 0xff, 0xff),
		"levels past their plane":     zeros,
	} {
		if _, err := prores.NewDecoder().Decode(b); !errors.Is(err, prores.ErrInvalidFrame) {
			t.Errorf("%s: %v, want ErrInvalidFrame", name, err)
		}
	}
}

// A frame that claims a large size in few bytes fails before its planes
// are allocated.
func TestALargeFrameOfFewBytesAllocatesNothing(t *testing.T) {
	frame, _, err := prorestest.Encode(codings[0].picture, codings[0].options)
	if err != nil {
		t.Fatal(err)
	}
	copy(frame[8+8:], []byte{0x20, 0, 0x10, 0xe0})
	a := testbuild.Allocated(func() { _, err = prores.NewDecoder().Decode(frame) })
	if !errors.Is(err, prores.ErrInvalidFrame) || a.Bytes > 1<<16 {
		t.Errorf("an 8K frame of %d bytes: %v after %d bytes allocated", len(frame), err, a.Bytes)
	}
}

func FuzzDecode(f *testing.F) {
	for _, i := range []int{0, 5, 6, 8} {
		c := codings[i]
		frame, _, err := prorestest.Encode(c.picture, c.options)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(frame)
	}
	f.Fuzz(func(t *testing.T, frame []byte) {
		fr, err := prores.NewDecoder().Decode(frame)
		if err != nil {
			if !errors.Is(err, prores.ErrInvalidFrame) {
				t.Fatalf("%v, want ErrInvalidFrame", err)
			}
			return
		}
		if fr.Width*fr.Height > prores.MaxPixels || len(fr.Y) < fr.Stride*fr.Height {
			t.Fatalf("a %dx%d frame of %d samples", fr.Width, fr.Height, len(fr.Y))
		}
	})
}

func BenchmarkDecode(b *testing.B) {
	p := picture(1920, 1080, prores.Chroma422, prores.Progressive, prores.NoAlpha, 30)
	frame, _, err := prorestest.Encode(p, prorestest.Options{QScale: 1, Luma: &hqLuma, SliceLog2: 3})
	if err != nil {
		b.Fatal(err)
	}
	d := prores.NewDecoder()
	b.SetBytes(int64(len(frame)))
	for b.Loop() {
		if _, err := d.Decode(frame); err != nil {
			b.Fatal(err)
		}
	}
}

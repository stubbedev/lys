package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/ui/anim"
)

func movBox(typ string, payload []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(payload)))
	return append(append(b, typ...), payload...)
}

func movU32(v ...uint32) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint32(b, x)
	}
	return b
}

func rawRGBFrame(w, h int, pixel func(x, y int) color.RGBA) []byte {
	b := make([]byte, 0, w*h*3+h%2)
	for y := range h {
		for x := range w {
			p := pixel(x, y)
			b = append(b, p.R, p.G, p.B)
		}
		if len(b)%2 != 0 {
			b = append(b, 0)
		}
	}
	return b
}

// A QuickTime track's matrix rotates CPU-decoded frames clockwise, and
// pasp stretches them to their display aspect; the frame size is the
// displayed size.
func TestQuickTimeMatrixAndPaspTransformFrames(t *testing.T) {
	frame := rawRGBFrame(2, 2, func(x, y int) color.RGBA {
		return color.RGBA{uint8(10 + x*50), uint8(20 + y*80), 30, 255}
	})
	const w, h = 2, 2
	matrices := map[int][9]uint32{
		0:   {0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000},
		90:  {0, 0x10000, 0, 0xffff0000, 0, 0, 0, 0, 0x40000000},
		180: {0xffff0000, 0, 0, 0, 0xffff0000, 0, 0, 0, 0x40000000},
		270: {0, 0xffff0000, 0, 0x10000, 0, 0, 0, 0, 0x40000000},
	}
	for deg, m := range matrices {
		v := demuxtest.Video{Codec: "raw ", Width: w, Height: h, Depth: 24, Matrix: m, Frames: [][]byte{frame}, Duration: 1, Timescale: 25}
		src := openMOV(t, "rot.mov", v)
		info := src.Info()
		if info.Width != w || info.Height != h || info.Rotation != deg {
			t.Fatalf("rotation %d: info %+v, want %dx%d", deg, info, w, h)
		}
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		if _, err := framesOf(t, src).ReadFrame(dst); err != nil {
			t.Fatal(err)
		}
		want := map[int][2][2]color.RGBA{
			0:   {{{10, 20, 30, 255}, {60, 20, 30, 255}}, {{10, 100, 30, 255}, {60, 100, 30, 255}}},
			90:  {{{10, 100, 30, 255}, {10, 20, 30, 255}}, {{60, 100, 30, 255}, {60, 20, 30, 255}}},
			180: {{{60, 100, 30, 255}, {10, 100, 30, 255}}, {{60, 20, 30, 255}, {10, 20, 30, 255}}},
			270: {{{60, 20, 30, 255}, {60, 100, 30, 255}}, {{10, 20, 30, 255}, {10, 100, 30, 255}}},
		}[deg]
		for y := range h {
			for x := range w {
				if got := dst.RGBAAt(x, y); got != want[y][x] {
					t.Errorf("rotation %d pixel %d,%d is %v, want %v", deg, x, y, got, want[y][x])
				}
			}
		}
	}

	wide := rawRGBFrame(2, 1, func(x, _ int) color.RGBA {
		return color.RGBA{uint8(20 + x*100), 40, 60, 255}
	})
	pasp := movBox("pasp", movU32(2, 1))
	v := demuxtest.Video{Codec: "raw ", Width: 2, Height: 1, Depth: 24, Frames: [][]byte{wide}, Duration: 1, Timescale: 25, Extensions: pasp}
	src := openMOV(t, "wide.mov", v)
	info := src.Info()
	if info.Width != 4 || info.Height != 1 || info.AspectX != 4 || info.AspectY != 1 {
		t.Fatalf("pasp 2:1 on 2x1 gives info %+v, want 4x1 at 4:1", info)
	}
	dst := image.NewRGBA(image.Rect(0, 0, 4, 1))
	if _, err := framesOf(t, src).ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	for x, want := range []uint8{20, 20, 120, 120} {
		if got := dst.RGBAAt(x, 0); got.R != want || got.G != 40 || got.B != 60 {
			t.Errorf("stretched pixel %d is %v, want red %d", x, got, want)
		}
	}
	rotated := v
	rotated.Matrix = matrices[90]
	src = openMOV(t, "wide-rot.mov", rotated)
	if info := src.Info(); info.Width != 1 || info.Height != 4 {
		t.Errorf("2:1 pasp with 90 degree rotation gives %dx%d, want 1x4", info.Width, info.Height)
	}

	tooWide := demuxtest.Video{Codec: "raw ", Width: 4, Height: 4, Depth: 24, Frames: [][]byte{rawRGBFrame(4, 4, func(int, int) color.RGBA { return color.RGBA{} })}, Duration: 1, Timescale: 25, Extensions: movBox("pasp", movU32(65535, 1))}
	if src, err := OpenFile(writeSound(t, "huge-aspect.mov", demuxtest.MOV(tooWide), nil)); !errors.Is(err, errors.ErrUnsupported) {
		if err == nil {
			_ = src.Close()
		}
		t.Errorf("a 65535:1 aspect on 4x4: %v, want ErrUnsupported", err)
	}
}

// A QuickTime colr box's full-range flag and matrix reach CPU decoding.
func TestQuickTimeColrFullRangeAndMatrixDecode(t *testing.T) {
	nclx := append([]byte("nclx"), binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, 1), 1), 1)...)
	nclx = append(nclx, 0x80)
	frame := []byte{128, 235, 128, 235}
	plain := demuxtest.Video{Codec: "2vuy", Width: 2, Height: 1, Depth: 24, Frames: [][]byte{frame}, Duration: 1, Timescale: 25}
	src := openMOV(t, "limited.mov", plain)
	dst := image.NewRGBA(image.Rect(0, 0, 2, 1))
	if _, err := framesOf(t, src).ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	if got := dst.RGBAAt(0, 0); !near(got.R, 255) {
		t.Errorf("limited 2vuy white is %v, want 255", got)
	}
	full := plain
	full.Extensions = movBox("colr", nclx)
	src = openMOV(t, "full.mov", full)
	if info := src.Info(); !info.FullRange || info.ColorPrimaries != 1 || info.MatrixCoefficients != 1 {
		t.Errorf("colr info %+v, want nclx 1/1/1 full range", info)
	}
	if _, err := framesOf(t, src).ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	if got := dst.RGBAAt(0, 0); !near(got.R, 235) || !near(got.G, 235) || !near(got.B, 235) {
		t.Errorf("full-range 2vuy with luma 235 is %v, want near 235", got)
	}
}

func TestQuickTimeColrSignallingOnStream(t *testing.T) {
	frame := []byte{0, 0, 0}
	v := demuxtest.Video{Codec: "raw ", Width: 1, Height: 1, Depth: 24, Frames: [][]byte{frame}, Duration: 1, Timescale: 25}
	nclx := append([]byte("nclx"), binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, 9), 16), 9)...)
	nclx = append(nclx, 0x80)
	v.Extensions = movBox("colr", nclx)
	src, err := OpenFile(writeSound(t, "hdr.mov", demuxtest.MOV(v), nil))
	if err != nil {
		t.Fatal(err)
	}
	s := newStream(anim.NewClock(time.Now), src, "test", noAudio)
	defer s.Close()
	p, tr, m, full := s.Color()
	if p != 9 || tr != 16 || m != 9 || !full {
		t.Errorf("stream colour %d/%d/%d full %v, want 9/16/9 full", p, tr, m, full)
	}
}

// A malformed short colr box is malformed.
func TestMalformedQuickTimeColrBoxes(t *testing.T) {
	for name, ext := range map[string][]byte{
		"empty":      movBox("colr", nil),
		"short nclc": movBox("colr", append([]byte("nclc"), 1, 2)),
		"short nclx": movBox("colr", append([]byte("nclx"), 1, 2, 3, 4, 5, 6)),
	} {
		v := demuxtest.Video{Codec: "raw ", Width: 1, Height: 1, Depth: 24, Frames: [][]byte{{0, 0, 0}}, Duration: 1, Timescale: 25, Extensions: ext}
		data := demuxtest.MOV(v)
		if _, err := demux.Open(bytes.NewReader(data), int64(len(data)), name+".mov"); !errors.Is(err, demux.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
}

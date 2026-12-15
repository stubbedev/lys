package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	stdpng "image/png"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// pngFrame is a w x h opaque PNG of a colour per pixel.
func pngFrame(t *testing.T, w, h int, pixel func(x, y int) color.RGBA) ([]byte, *image.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, pixel(x, y))
		}
	}
	var b bytes.Buffer
	if err := stdpng.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes(), img
}

// rleFrame encodes an uncompressed run per line as an Apple Animation
// chunk of depth bits per pixel, header zero, the pixels in QuickTime's
// pixel order (RGB or ARGB).
func rleFrame(depth, w, h int, pixels func(x, y int) [4]byte) []byte {
	bpp := depth / 8
	body := make([]byte, 0, 8+h*(2+w*bpp))
	body = append(body, 0, 0, 0, 0, 0, 0)
	for y := range h {
		body = append(body, 1, byte(w))
		for x := range w {
			p := pixels(x, y)
			switch depth {
			case 16:
				v := uint16(p[0]>>3)<<10 | uint16(p[1]>>3)<<5 | uint16(p[2]>>3)
				body = binary.BigEndian.AppendUint16(body, v)
			case 24:
				body = append(body, p[0], p[1], p[2])
			case 32:
				body = append(body, p[3], p[0], p[1], p[2])
			}
		}
		body = append(body, 0xff) // end of line
	}
	binary.BigEndian.PutUint32(body, uint32(len(body)))
	return body
}

func openMOV(t *testing.T, name string, v demuxtest.Video) Source {
	t.Helper()
	return openSoundAt(t, writeSound(t, name, demuxtest.MOV(v), nil))
}

// A QuickTime PNG video decodes in Go, a seekable FrameSource whose
// frames are image/png's pictures, and a damaged PNG fails with
// ErrInvalidFrame.
func TestAQuickTimePNGFilePlaysOnTheCPU(t *testing.T) {
	var frames [][]byte
	var want []*image.RGBA
	for i := range 3 {
		f, img := pngFrame(t, 12, 8, func(x, y int) color.RGBA {
			return color.RGBA{uint8(40 + i*60), uint8(x * 20), uint8(y * 30), 255}
		})
		frames, want = append(frames, f), append(want, img)
	}
	src := openMOV(t, "clip.mov", demuxtest.Video{Codec: "png ", Width: 12, Height: 8, Frames: frames, Duration: 1, Timescale: 25})
	if _, ok := decoding(src).(TextureSource); ok {
		t.Fatal("PNG decodes on the GPU")
	}
	fs := framesOf(t, src)
	dst := image.NewRGBA(image.Rect(0, 0, 12, 8))
	for i := range frames {
		pts, err := fs.ReadFrame(dst)
		if err != nil || pts != time.Duration(i)*40*time.Millisecond || !slices.Equal(dst.Pix, want[i].Pix) {
			t.Errorf("frame %d at %v: %v, as image/png decodes it %v", i, pts, err, slices.Equal(dst.Pix, want[i].Pix))
		}
	}
	if _, err := fs.ReadFrame(dst); !errors.Is(err, io.EOF) {
		t.Errorf("past the last frame: %v, want io.EOF", err)
	}
	if err := decoding(src).(Seeker).Seek(85 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if pts, err := fs.ReadFrame(dst); err != nil || pts != 80*time.Millisecond {
		t.Errorf("after a seek to 85ms the frame at %v: %v", pts, err)
	}

	cut := demuxtest.Video{Codec: "png ", Width: 12, Height: 8, Frames: [][]byte{frames[0], frames[1][:len(frames[1])/2]}, Duration: 1, Timescale: 25}
	broken := framesOf(t, openMOV(t, "cut.mov", cut))
	if _, err := broken.ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	if _, err := broken.ReadFrame(dst); !errors.Is(err, ErrInvalidFrame) {
		t.Errorf("a cut PNG frame: %v, want ErrInvalidFrame", err)
	}

	other := demuxtest.Video{Codec: "png ", Width: 16, Height: 8, Frames: frames[:1], Duration: 1, Timescale: 25}
	if _, err := framesOf(t, openMOV(t, "wrongsize.mov", other)).ReadFrame(image.NewRGBA(image.Rect(0, 0, 16, 8))); !errors.Is(err, ErrInvalidFrame) {
		t.Errorf("a 12x8 PNG in a 16x8 track: %v, want ErrInvalidFrame", err)
	}

	huge := demuxtest.Video{Codec: "png ", Width: 9000, Height: 8, Frames: frames[:1], Duration: 1, Timescale: 25}
	if src, err := OpenFile(writeSound(t, "huge.mov", demuxtest.MOV(huge), nil)); !errors.Is(err, errors.ErrUnsupported) {
		if err == nil {
			_ = src.Close()
		}
		t.Errorf("a 9000x8 PNG track: %v, want ErrUnsupported", err)
	}
}

// Apple Animation frames decode at 16, 24 and 32 bits per pixel, with
// alpha premultiplied, a short chunk repeating the previous picture, and
// a cut or out-of-bounds frame failing with ErrInvalidFrame.
func TestAQuickTimeAnimationFilePlaysOnTheCPU(t *testing.T) {
	const w, h = 4, 2
	for _, depth := range []int{16, 24, 32} {
		frames := [][]byte{
			rleFrame(depth, w, h, func(x, y int) [4]byte {
				return [4]byte{uint8(20 + x*50), uint8(10 + y*100), 0xC0, 0xff}
			}),
			{0, 0, 0, 0}, // NOP: repeat the first frame
			rleFrame(depth, w, h, func(x, y int) [4]byte {
				a := byte(0xff)
				if x == 0 {
					a = 0x80
				}
				return [4]byte{uint8(60 + y*80), 0x80, uint8(30 + x*40), a}
			}),
		}
		src := openMOV(t, "anim.mov", demuxtest.Video{Codec: "rle ", Width: w, Height: h, Depth: depth, Frames: frames, Duration: 1, Timescale: 25})
		if _, ok := decoding(src).(TextureSource); ok {
			t.Fatalf("depth %d: Animation decodes on the GPU", depth)
		}
		fs := framesOf(t, src)
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range 3 {
			if _, err := fs.ReadFrame(dst); err != nil {
				t.Fatalf("depth %d frame %d: %v", depth, i, err)
			}
			frame := i
			if i == 1 {
				frame = 0
			}
			pixels := func(x, y int) [4]byte {
				if frame == 0 {
					return [4]byte{uint8(20 + x*50), uint8(10 + y*100), 0xC0, 0xff}
				}
				a := byte(0xff)
				if x == 0 {
					a = 0x80
				}
				return [4]byte{uint8(60 + y*80), 0x80, uint8(30 + x*40), a}
			}
			for y := range h {
				for x := range w {
					p := pixels(x, y)
					wantR, wantG, wantB, wantA := p[0], p[1], p[2], p[3]
					switch depth {
					case 16:
						wantR, wantG, wantB = p[0]&0xf8|p[0]>>5, p[1]&0xf8|p[1]>>5, p[2]&0xf8|p[2]>>5
						wantA = 0xff
					case 24:
						wantA = 0xff
					case 32:
						wantR = uint8((uint32(p[0])*uint32(p[3]) + 127) / 255)
						wantG = uint8((uint32(p[1])*uint32(p[3]) + 127) / 255)
						wantB = uint8((uint32(p[2])*uint32(p[3]) + 127) / 255)
					}
					got := dst.RGBAAt(x, y)
					if !near(got.R, wantR) || !near(got.G, wantG) || !near(got.B, wantB) || got.A != wantA {
						t.Errorf("depth %d frame %d pixel %d,%d is %v, want %d,%d,%d,%d", depth, i, x, y, got, wantR, wantG, wantB, wantA)
					}
				}
			}
		}
	}

	for name, frame := range map[string][]byte{
		"cut":      {0, 0, 0, 12, 0, 0, 1, 5},
		"past row": rleFrame(24, w, h, func(int, int) [4]byte { return [4]byte{} })[:8],
		"size":     {0, 0, 0xff, 0xff, 0, 0, 1, 1},
	} {
		v := demuxtest.Video{Codec: "rle ", Width: w, Height: h, Depth: 24, Frames: [][]byte{frame}, Duration: 1, Timescale: 25}
		fs := framesOf(t, openMOV(t, name+".mov", v))
		if _, err := fs.ReadFrame(image.NewRGBA(image.Rect(0, 0, w, h))); !errors.Is(err, ErrInvalidFrame) {
			t.Errorf("%s: %v, want ErrInvalidFrame", name, err)
		}
	}
	for _, depth := range []int{8, 20, 33} {
		v := demuxtest.Video{Codec: "rle ", Width: w, Height: h, Depth: depth, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25}
		src, err := OpenFile(writeSound(t, "depth.mov", demuxtest.MOV(v), nil))
		if err == nil {
			_ = src.Close()
		}
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("Animation depth %d: %v, want ErrUnsupported", depth, err)
		}
	}
}

// Uncompressed QuickTime video decodes from its sample entry's layout:
// packed RGB/ARGB with even scanlines, UYVY 2vuy video-range 4:2:2,
// component yuv2 wide-range 4:2:2 and packed 10-bit v210 padded to 128
// bytes a line.
func TestUncompressedQuickTimeVideoDecodes(t *testing.T) {
	// raw 24-bit packed RGB, an odd width padded to an even scanline.
	raw24 := []byte{
		10, 20, 30, 40, 50, 60, 70, 80, 90, 0,
		110, 120, 130, 140, 150, 160, 170, 180, 190, 0,
	}
	fs := framesOf(t, openMOV(t, "raw24.mov", demuxtest.Video{Codec: "raw ", Width: 3, Height: 2, Depth: 24, Frames: [][]byte{raw24}, Duration: 1, Timescale: 25}))
	dst := image.NewRGBA(image.Rect(0, 0, 3, 2))
	if _, err := fs.ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	for y := range 2 {
		for x := range 3 {
			o := y*10 + x*3
			got := dst.RGBAAt(x, y)
			want := color.RGBA{raw24[o], raw24[o+1], raw24[o+2], 255}
			if got != want {
				t.Errorf("raw24 pixel %d,%d is %v, want %v", x, y, got, want)
			}
		}
	}

	// raw 32-bit ARGB, alpha premultiplied.
	raw32 := []byte{0x80, 200, 100, 50, 0xff, 1, 2, 3}
	fs = framesOf(t, openMOV(t, "raw32.mov", demuxtest.Video{Codec: "raw ", Width: 2, Height: 1, Depth: 32, Frames: [][]byte{raw32}, Duration: 1, Timescale: 25}))
	dst = image.NewRGBA(image.Rect(0, 0, 2, 1))
	if _, err := fs.ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	if got := dst.RGBAAt(0, 0); got != (color.RGBA{uint8((200*128 + 127) / 255), uint8((100*128 + 127) / 255), uint8((50*128 + 127) / 255), 128}) {
		t.Errorf("raw32 ARGB pixel is %v", got)
	}

	// raw 16-bit RGB555, high bit unused.
	fs = framesOf(t, openMOV(t, "raw16.mov", demuxtest.Video{Codec: "raw ", Width: 1, Height: 1, Depth: 16, Frames: [][]byte{{0x7c, 0x1f}}, Duration: 1, Timescale: 25}))
	dst = image.NewRGBA(image.Rect(0, 0, 1, 1))
	if _, err := fs.ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	if got := dst.RGBAAt(0, 0); got != (color.RGBA{expand5(31), expand5(0), expand5(31), 255}) {
		t.Errorf("raw16 RGB555 pixel is %v", got)
	}

	// 2vuy: UYVY, video range, white and red.
	white := []byte{128, 235, 128, 235}
	fs = framesOf(t, openMOV(t, "2vuy.mov", demuxtest.Video{Codec: "2vuy", Width: 2, Height: 1, Frames: [][]byte{white, white}, Duration: 1, Timescale: 25}))
	dst = image.NewRGBA(image.Rect(0, 0, 2, 1))
	if _, err := fs.ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	for x := range 2 {
		if got := dst.RGBAAt(x, 0); !near(got.R, 255) || !near(got.G, 255) || !near(got.B, 255) || got.A != 255 {
			t.Errorf("2vuy white pixel %d is %v", x, got)
		}
	}
	red := []byte{90, 81, 240, 81}
	fs = framesOf(t, openMOV(t, "2vuyred.mov", demuxtest.Video{Codec: "2vuy", Width: 2, Height: 1, Frames: [][]byte{red}, Duration: 1, Timescale: 25}))
	if _, err := fs.ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	if got := dst.RGBAAt(0, 0); !near(got.R, 255) || !near(got.G, 0) || !near(got.B, 0) {
		t.Errorf("2vuy red pixel is %v", got)
	}

	// yuv2: Y0 Cb Y1 Cr, wide range with two's complement chroma.
	fs = framesOf(t, openMOV(t, "yuv2.mov", demuxtest.Video{Codec: "yuv2", Width: 2, Height: 1, Frames: [][]byte{{255, 0, 0, 0}, {255, 0, 0, 0}}, Duration: 1, Timescale: 25}))
	if _, err := fs.ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	for x := range 2 {
		if got := dst.RGBAAt(x, 0); !near(got.R, 255) || !near(got.G, 255) || !near(got.B, 255) {
			t.Errorf("yuv2 white pixel %d is %v", x, got)
		}
	}
	fs = framesOf(t, openMOV(t, "yuv2red.mov", demuxtest.Video{Codec: "yuv2", Width: 2, Height: 1, Frames: [][]byte{{76, 0xd5, 76, 0x7f}}, Duration: 1, Timescale: 25}))
	if _, err := fs.ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	if got := dst.RGBAAt(0, 0); !near(got.R, 255) || !near(got.G, 0) || !near(got.B, 0) {
		t.Errorf("yuv2 red pixel is %v", got)
	}

	// v210: six luma values in order, each pair sharing its chroma, in
	// a 128-byte padded line.
	ys := [6]uint32{64, 200, 400, 600, 800, 940}
	line := make([]byte, 128)
	w0 := uint32(512) | ys[0]<<10 | uint32(512)<<20
	w1 := ys[1] | uint32(512)<<10 | ys[2]<<20
	w2 := uint32(512) | ys[3]<<10 | uint32(512)<<20
	w3 := ys[4] | uint32(512)<<10 | ys[5]<<20
	for i, word := range []uint32{w0, w1, w2, w3} {
		binary.LittleEndian.PutUint32(line[4*i:], word)
	}
	fs = framesOf(t, openMOV(t, "v210.mov", demuxtest.Video{Codec: "v210", Width: 6, Height: 1, Frames: [][]byte{line}, Duration: 1, Timescale: 25}))
	dst = image.NewRGBA(image.Rect(0, 0, 6, 1))
	if _, err := fs.ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	for x := range 6 {
		got := dst.RGBAAt(x, 0)
		if got.R != got.G || got.G != got.B {
			t.Errorf("v210 neutral pixel %d is %v, want grey", x, got)
		}
		if x > 0 && got.R <= dst.RGBAAt(x-1, 0).R {
			t.Errorf("v210 luma order broke at %d: %v after %v", x, got, dst.RGBAAt(x-1, 0))
		}
	}
	if got := dst.RGBAAt(0, 0); got.R != 0 {
		t.Errorf("v210 10-bit black is %v, want 0", got)
	}
	if got := dst.RGBAAt(5, 0); got.R != 255 {
		t.Errorf("v210 10-bit white is %v, want 255", got)
	}

	// Truncated uncompressed frames fail as invalid frames.
	for name, c := range map[string]struct {
		codec string
		width int
		frame []byte
	}{
		"raw":  {"raw ", 3, raw24[:5]},
		"2vuy": {"2vuy", 2, []byte{128, 235}},
		"yuv2": {"yuv2", 2, []byte{255, 0}},
		"v210": {"v210", 6, line[:8]},
	} {
		v := demuxtest.Video{Codec: c.codec, Width: c.width, Height: 1, Depth: 24, Frames: [][]byte{c.frame}, Duration: 1, Timescale: 25}
		fs := framesOf(t, openMOV(t, name+"cut.mov", v))
		if _, err := fs.ReadFrame(image.NewRGBA(image.Rect(0, 0, c.width, 1))); !errors.Is(err, ErrInvalidFrame) {
			t.Errorf("cut %s frame: %v, want ErrInvalidFrame", name, err)
		}
	}
	// Unsupported raw depths and odd 4:2:2 widths fail to open.
	for name, v := range map[string]demuxtest.Video{
		"raw8":  {Codec: "raw ", Width: 2, Height: 1, Depth: 8, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25},
		"2vuy3": {Codec: "2vuy", Width: 3, Height: 1, Depth: 24, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25},
		"v2103": {Codec: "v210", Width: 3, Height: 1, Depth: 24, Frames: [][]byte{{0}}, Duration: 1, Timescale: 25},
	} {
		src, err := OpenFile(writeSound(t, name+".mov", demuxtest.MOV(v), nil))
		if err == nil {
			_ = src.Close()
		}
		if err == nil {
			t.Errorf("%s opened", name)
		}
	}

	// They are all FrameSources that seek, never TextureSources.
	for _, v := range []demuxtest.Video{
		{Codec: "raw ", Width: 2, Height: 1, Depth: 24, Frames: [][]byte{make([]byte, 8)}, Duration: 1, Timescale: 25},
		{Codec: "v210", Width: 2, Height: 1, Depth: 24, Frames: [][]byte{make([]byte, 128)}, Duration: 1, Timescale: 25},
	} {
		src := openMOV(t, v.Codec+"seek.mov", v)
		if _, ok := decoding(src).(FrameSource); !ok {
			t.Errorf("%s is not a FrameSource", v.Codec)
		}
		if _, ok := decoding(src).(Seeker); !ok {
			t.Errorf("%s does not seek", v.Codec)
		}
		if _, ok := decoding(src).(TextureSource); ok {
			t.Errorf("%s decodes on the GPU", v.Codec)
		}
	}
}

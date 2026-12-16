package preview

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

// rleMOVFrame is one Apple Animation frame of w x h 24-bit pixels, each
// scanline a repeat of one colour.
func rleMOVFrame(w, h int, rgb [3]byte) []byte {
	body := make([]byte, 0, 6+h*6)
	body = append(body, 0, 0, 0, 0, 0, 0)
	for range h {
		body = append(body, 1, byte(-int8(w)), rgb[0], rgb[1], rgb[2], 0xff)
	}
	binary.BigEndian.PutUint32(body, uint32(len(body)))
	return body
}

// A QuickTime PNG, Animation or uncompressed video MOV shows in Quick
// Look as a video decoded on the CPU, seekable and playing.
func TestAQuickTimePNGRLEAndUncompressedVideoPlays(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	const w, ht = 32, 16
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, w, ht))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	v210Line := ((w + 47) / 48) * 128
	for _, c := range []struct {
		name   string
		codec  string
		depth  int
		frames [][]byte
	}{
		{"png.mov", "png ", 0, [][]byte{pngBuf.Bytes(), pngBuf.Bytes()}},
		{"rle.mov", "rle ", 24, [][]byte{rleMOVFrame(w, ht, [3]byte{10, 20, 30}), rleMOVFrame(w, ht, [3]byte{40, 50, 60})}},
		{"raw.mov", "raw ", 24, [][]byte{make([]byte, w*3*ht), make([]byte, w*3*ht)}},
		{"2vuy.mov", "2vuy", 24, [][]byte{make([]byte, w*2*ht)}},
		{"yuv2.mov", "yuv2", 24, [][]byte{make([]byte, w*2*ht)}},
		{"v210.mov", "v210", 24, [][]byte{make([]byte, v210Line*ht)}},
	} {
		clip := demuxtest.MOV(demuxtest.Video{Codec: c.codec, Width: w, Height: ht, Depth: c.depth, Frames: c.frames, Duration: 1, Timescale: 25})
		showIn(t, h, v, c.name, clip)
		stream := v.Stream()
		if v.Renderer() != Video || stream == nil {
			t.Errorf("%s shows as %v", c.name, v.Renderer())
			continue
		}
		if sw, sh := stream.Size(); sw != w || sh != ht || stream.DecodesOnGPU() || !stream.Seekable() || stream.Err() != nil {
			t.Errorf("%s plays at %dx%d, on the GPU %v, seekable %v: %v", c.name, sw, sh, stream.DecodesOnGPU(), stream.Seekable(), stream.Err())
		}
		v.Close()
	}
}

// A QuickTime MOV's track rotation and display aspect decide the size
// Quick Look fits and the stream shows at.
func TestQuickTimeRotatedClipSizesToDisplay(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	const w, ht = 32, 16
	raw := make([]byte, w*3*ht)
	clip := demuxtest.MOV(demuxtest.Video{
		Codec: "raw ", Width: w, Height: ht, Depth: 24, Frames: [][]byte{raw}, Duration: 1, Timescale: 25,
		Matrix: [9]uint32{0, 0x10000, 0, 0xffff0000, 0, 0, 0, 0, 0x40000000},
	})
	showIn(t, h, v, "rotated.mov", clip)
	stream := v.Stream()
	if stream == nil {
		t.Fatal("the rotated MOV shows no stream")
	}
	if sw, sh := stream.Size(); sw != ht || sh != w {
		t.Errorf("the rotated stream is %dx%d, want %dx%d", sw, sh, ht, w)
	}
	if sw, sh := stream.DisplaySize(); sw != ht || sh != w {
		t.Errorf("the rotated stream displays at %dx%d, want %dx%d", sw, sh, ht, w)
	}
	v.Close()
}

// A QuickTime MOV holding sound in any uncompressed or IMA ADPCM sound
// sample entry QuickTime writes plays with sound in Quick Look.
func TestQuickTimeSoundEntriesAllPlay(t *testing.T) {
	const rate = demuxtest.ToneRate
	cases := []struct {
		entry    string
		version  int
		flags    uint32
		little   bool
		coding   lpcm.Format
		channels int
	}{
		{"sowt", 0, 0, false, lpcm.S16LE, 1},
		{"twos", 0, 0, false, lpcm.S16BE, 1},
		{"raw ", 0, 0, false, lpcm.U8, 1},
		{"in24", 0, 0, false, lpcm.S24BE, 1},
		{"in24", 0, 0, true, lpcm.S24LE, 1},
		{"in32", 0, 0, false, lpcm.S32BE, 1},
		{"in32", 0, 0, true, lpcm.S32LE, 1},
		{"fl32", 1, 0, false, lpcm.F32BE, 1},
		{"fl32", 1, 0, true, lpcm.F32LE, 1},
		{"fl64", 1, 0, false, lpcm.F64BE, 1},
		{"fl64", 1, 0, true, lpcm.F64LE, 1},
		{"ulaw", 0, 0, false, lpcm.ULaw, 1},
		{"alaw", 0, 0, false, lpcm.ALaw, 1},
		{"lpcm", 2, 4, false, lpcm.S16LE, 2},
		{"lpcm", 2, 4 | 2, false, lpcm.S16BE, 1},
		{"lpcm", 2, 1, false, lpcm.F32LE, 1},
		{"lpcm", 2, 0, false, lpcm.U8, 1},
		{"ima4", 0, 0, false, lpcm.IMA4, 1},
	}
	tone := demuxtest.Tone()
	frame := make([]byte, 2*3*2)
	for _, c := range cases {
		t.Run(c.entry, func(t *testing.T) {
			h := newHarness(t)
			v := h.view(nil)
			samples := make([]float64, 64*c.channels)
			for i := range samples {
				samples[i] = tone[i%len(tone)]
			}
			clip := demuxtest.MOV(
				demuxtest.Video{Codec: "raw ", Width: 2, Height: 2, Depth: 24, Frames: [][]byte{frame}, Duration: 1, Timescale: 25},
				demuxtest.Audio{Entry: c.entry, Coding: c.coding, Rate: rate, Channels: c.channels, Samples: samples, Version: c.version, Flags: c.flags, LittleEndian: c.little},
			)
			showIn(t, h, v, c.entry+".mov", clip)
			stream := v.Stream()
			if v.Renderer() != Video || stream == nil || !stream.HasAudio() {
				t.Errorf("%s shows as %v with stream %v, want playable video with sound", c.entry, v.Renderer(), stream)
			}
			v.Close()
		})
	}
}

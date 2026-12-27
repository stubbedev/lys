package vp6

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/vp6/vp6head"
	"github.com/stubbedev/lys/lib/media/yuv"
	"github.com/stubbedev/lys/lib/testbuild"
)

// streams cover the format between them. Their digests are of the pictures
// TestDecodesMadeUpStreamsAsFFmpegDoes finds to be ffmpeg's too.
var streams = []stream{
	{name: "VP6.0 simple", seed: 1, columns: 5, rows: 4, frames: 40, version: vp6head.VP60, profile: vp6head.Simple, separate: true, updates: 8, reach: 60, calm: 100, digest: "af5bfa34e055592c3058eeb482f1d44f64b1b411125e667e08b9f5e2bb92e9e3"},
	{name: "VP6.1 simple Huffman", seed: 2, columns: 6, rows: 5, frames: 40, version: vp6head.VP61, profile: vp6head.Simple, separate: true, huffman: true, updates: 30, reach: 60, calm: 128, digest: "4785651f7877bf0ff78216b5213db3d5d4ba45e86184c6b8d6f678ebe9c3dcab"},
	{name: "VP6.0 advanced", seed: 3, columns: 6, rows: 5, frames: 40, version: vp6head.VP60, profile: vp6head.Advanced, deblock: true, updates: 4, reach: 40, calm: 80, digest: "c7531a1c86278df3457e5d7b7f0b7736c5de7148f76933ee07bed2f61d7dad58"},
	{name: "VP6.1 advanced", seed: 4, columns: 7, rows: 3, frames: 40, version: vp6head.VP61, profile: vp6head.Advanced, separate: true, deblock: true, updates: 40, reach: 127, calm: 128, digest: "e6ad5f13c7ce3c40a9570fd9cf7d673cbc9e31f76cae4b32514f2c67f36a0b2f"},
	{name: "VP6.2 simple", seed: 5, columns: 3, rows: 6, frames: 40, version: vp6head.VP62, profile: vp6head.Simple, separate: true, updates: 16, reach: 90, calm: 90, digest: "e4f085667a21761abdb7052a9f0f0a99351d351eb9c97e47456c623af9d40161"},
	{name: "VP6.2 advanced", seed: 6, columns: 8, rows: 6, frames: 100, version: vp6head.VP62, profile: vp6head.Advanced, deblock: true, updates: 10, reach: 40, calm: 100, digest: "74d0f08c8ed512156d33e09942b96419f82e0fe2e08d677f767e8c3c419c1dee"},
	{name: "VP6.2 advanced unfiltered", seed: 7, columns: 8, rows: 6, frames: 100, version: vp6head.VP62, profile: vp6head.Advanced, updates: 0, reach: 30, calm: 60, digest: "1c46bdd919e3c89cb90481386b944fc4955d8bcb71973a7ae943a353651f3c56"},
	{name: "VP6.2 advanced Huffman", seed: 8, columns: 8, rows: 6, frames: 60, version: vp6head.VP62, profile: vp6head.Advanced, separate: true, huffman: true, deblock: true, updates: 12, reach: 60, calm: 120, digest: "40e0b19d8cd2c49f4bc30d0616288b858f816940b43ed86098211a8d7fb62ad0"},
	{name: "VP6.2 still blocks Huffman", seed: 9, columns: 12, rows: 9, frames: 20, version: vp6head.VP62, profile: vp6head.Advanced, separate: true, huffman: true, deblock: true, updates: 0, reach: 20, calm: 250, digest: "14f85e4e5f3778fd06d4a8d48a6987aa811cd3b2c6e0001b88b2720236828c6a"},
	{name: "one macroblock, far vectors", seed: 10, columns: 1, rows: 1, frames: 60, version: vp6head.VP62, profile: vp6head.Advanced, deblock: true, updates: 60, reach: 500, calm: 20, digest: "ed43b00f35f42163955eeb9130cd4d0cac243b8ce291ee7fe437274694016b11"},
}

func decodeOne(t testing.TB, d *Decoder, packet []byte) *yuv.Picture {
	t.Helper()
	pictures, err := d.Decode(packet, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pictures) != 1 {
		t.Fatalf("%d pictures", len(pictures))
	}
	return pictures[0]
}

func appendPlanes(dst []byte, p *yuv.Picture) []byte {
	for _, plane := range []struct {
		pix                   []uint8
		stride, width, height int
	}{
		{p.Y, p.StrideY, p.Width, p.Height},
		{p.Cb, p.StrideC, p.Width >> p.ChromaX, p.Height >> p.ChromaY},
		{p.Cr, p.StrideC, p.Width >> p.ChromaX, p.Height >> p.ChromaY},
	} {
		for y := range plane.height {
			dst = append(dst, plane.pix[y*plane.stride:][:plane.width]...)
		}
	}
	return dst
}

// decodeAll is the pictures of packets.
func decodeAll(t testing.TB, flavour vp6head.Flavour, packets [][]byte) [][]byte {
	t.Helper()
	d := NewDecoder(flavour)
	pictures := make([][]byte, len(packets))
	for n, p := range packets {
		pictures[n] = appendPlanes(nil, decodeOne(t, d, p))
	}
	return pictures
}

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestDecodesMadeUpStreamsExactly(t *testing.T) {
	for _, s := range streams {
		t.Run(s.name, func(t *testing.T) {
			pictures := decodeAll(t, vp6head.Flash, s.packets())
			if got := fmt.Sprintf("%x", sha256.Sum256(bytes.Join(pictures, nil))); got != s.digest {
				t.Errorf("%d pictures of digest %s, want %s", len(pictures), got, s.digest)
			}
		})
	}
}

// mirrored is planes of a width x height picture with its rows the other
// way up.
func mirrored(planes []byte, width, height int) []byte {
	var out []byte
	for _, size := range [][2]int{{width, height}, {width / 2, height / 2}, {width / 2, height / 2}} {
		for y := size[1] - 1; y >= 0; y-- {
			out = append(out, planes[y*size[0]:][:size[0]]...)
		}
		planes = planes[size[0]*size[1]:]
	}
	return out
}

func TestBottomUpIsFlashMirrored(t *testing.T) {
	s := streams[5]
	packets := s.packets()
	flash, bottomUp := decodeAll(t, vp6head.Flash, packets), decodeAll(t, vp6head.BottomUp, packets)
	for n := range packets {
		if !bytes.Equal(bottomUp[n], mirrored(flash[n], s.columns*macroblockSize, s.rows*macroblockSize)) {
			t.Fatalf("picture %d is not the mirrored one", n)
		}
	}
}

// withAlpha is packets as VP6A, each its own alpha.
func withAlpha(packets [][]byte) [][]byte {
	out := make([][]byte, len(packets))
	for n, p := range packets {
		out[n] = append([]byte{byte(len(p) >> 16), byte(len(p) >> 8), byte(len(p))}, p...)
		out[n] = append(out[n], p...)
	}
	return out
}

func TestFlashAlphaIsItsColour(t *testing.T) {
	packets := streams[0].packets()
	want, got := decodeAll(t, vp6head.Flash, packets), decodeAll(t, vp6head.FlashAlpha, withAlpha(packets))
	for n := range packets {
		if !bytes.Equal(got[n], want[n]) {
			t.Fatalf("picture %d differs from the one without alpha", n)
		}
	}
}

func TestPicturesCarryTheirSizeAndTime(t *testing.T) {
	s := streams[1]
	d := NewDecoder(vp6head.Flash)
	pictures, err := d.Decode(s.packets()[0], 7*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	p := pictures[0]
	if p.Width != 96 || p.Height != 80 || p.ChromaX != 1 || p.ChromaY != 1 || p.PTS != 7*time.Second {
		t.Errorf("a picture of %dx%d, chroma shifts %d and %d, at %v", p.Width, p.Height, p.ChromaX, p.ChromaY, p.PTS)
	}
	if held := d.Flush(); len(held) != 0 {
		t.Errorf("%d pictures held back", len(held))
	}
}

func TestDecodingStartsAtAKeyframe(t *testing.T) {
	s := streams[5]
	packets := s.packets()
	want := decodeAll(t, vp6head.Flash, packets)
	d := NewDecoder(vp6head.Flash)
	decodeOne(t, d, packets[0])
	d.Reset()
	started := false
	for n, p := range packets[1:] {
		n++
		started = started || vp6head.Flash.IsKeyframeStart(p)
		pictures, err := d.Decode(p, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !started {
			if len(pictures) != 0 {
				t.Fatalf("packet %d before the keyframe: %d pictures", n, len(pictures))
			}
			continue
		}
		if !bytes.Equal(appendPlanes(nil, pictures[0]), want[n]) {
			t.Fatalf("picture %d differs from the one of the whole stream", n)
		}
	}
	if !started {
		t.Fatal("a stream of one keyframe")
	}
}

func TestAnEmptyPacketRepeatsThePicture(t *testing.T) {
	d := NewDecoder(vp6head.FlashAlpha)
	if pictures, err := d.Decode(nil, 0); err != nil || len(pictures) != 0 {
		t.Fatalf("before any picture: %d pictures, %v", len(pictures), err)
	}
	packets := withAlpha(streams[0].packets()[:2])
	want := appendPlanes(nil, decodeOne(t, d, packets[0]))
	if !bytes.Equal(appendPlanes(nil, decodeOne(t, d, nil)), want) {
		t.Error("an empty packet changes the picture")
	}
	decodeOne(t, d, packets[1])
}

// A damaged packet fails and leaves the next to decode as if it had not
// been there.
func TestInvalidPacketsLeaveTheDecoderAsItWas(t *testing.T) {
	for _, s := range streams {
		t.Run(s.name, func(t *testing.T) {
			packets := s.packets()
			want := decodeAll(t, vp6head.Flash, packets)
			d := NewDecoder(vp6head.Flash)
			for n, p := range packets {
				if n > 0 {
					for _, size := range []int{1, len(p) / 4, len(p) / 2} {
						if pictures, err := d.Decode(p[:size], 0); !errors.Is(err, ErrInvalidFrame) || pictures != nil {
							t.Fatalf("packet %d cut to %d of %d bytes: %d pictures, %v", n, size, len(p), len(pictures), err)
						}
					}
				}
				if !bytes.Equal(appendPlanes(nil, decodeOne(t, d, p)), want[n]) {
					t.Fatalf("picture %d differs after damaged packets", n)
				}
			}
		})
	}
}

func TestAKeyframeChangesTheSize(t *testing.T) {
	small, large := streams[2], streams[7]
	a, b := small.packets(), large.packets()
	d := NewDecoder(vp6head.Flash)
	decodeOne(t, d, a[0])
	want := decodeAll(t, vp6head.Flash, b[:3])
	for n, p := range b[:3] {
		if !bytes.Equal(appendPlanes(nil, decodeOne(t, d, p)), want[n]) {
			t.Fatalf("picture %d of the second size differs from the one of its own stream", n)
		}
	}
	if _, err := d.Decode(a[0][:20], 0); !errors.Is(err, ErrInvalidFrame) {
		t.Errorf("a cut keyframe of the first size: %v", err)
	}
	if pictures, err := d.Decode(b[1], 0); err != nil || len(pictures) != 0 {
		t.Errorf("an inter frame after it: %d pictures, %v", len(pictures), err)
	}
	decodeOne(t, d, a[0])
}

func TestHuffmanCodesNeedTheirOwnPartition(t *testing.T) {
	w := newBoolWriter()
	w.number(0, 2+1+1+4)
	w.flag(true)
	packet := append([]byte{0, byte(vp6head.VP62)<<3 | byte(vp6head.Advanced)<<1, 1, 1, 1, 1}, w.bytes()...)
	if _, err := NewDecoder(vp6head.Flash).Decode(packet, 0); !errors.Is(err, ErrInvalidFrame) {
		t.Errorf("Huffman codes in the only partition: %v", err)
	}
}

// ffmpeg takes a size of zero for the shortest bound, and the
// specification for none.
func TestReadsWhatChoosesTheBicubicFilter(t *testing.T) {
	for _, c := range []struct {
		version                vp6head.Version
		size, variance         int32
		longest, varianceBound int32
	}{
		{vp6head.VP62, 0, 5, 256, 5},
		{vp6head.VP62, 1, 0, 4, 0},
		{vp6head.VP62, 3, 31, 16, 31},
		{vp6head.VP62, 7, 1, 256, 1},
		{vp6head.VP61, 3, 2, 16, 64},
		{vp6head.VP60, 0, 31, 256, 992},
	} {
		w := newBoolWriter()
		w.flag(true)
		w.number(c.variance, 5)
		w.number(c.size, 3)
		w.number(9, 4)
		r := newBoolReader(w.bytes())
		p := predictor{taps: 16}
		p.readFilter(&r, c.version)
		if p.interpolation != chosen || p.longest != c.longest || p.variance != c.varianceBound || (p.taps == 9) != (c.version == vp6head.VP62) {
			t.Errorf("version %d, size %d, variance %d: %+v", c.version, c.size, c.variance, p)
		}
	}
}

func TestFramesAllocateNothingAfterTheFirst(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for _, s := range streams {
		packets := s.packets()
		d := NewDecoder(vp6head.Flash)
		n := testbuild.AllocsPerRun(4, func() {
			for _, p := range packets {
				if _, err := d.Decode(p, 0); err != nil {
					t.Error(err)
				}
			}
		})
		if n != 0 {
			t.Errorf("%s: %v allocations for %d frames", s.name, n, len(packets))
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, s := range streams {
		packets := s.packets()
		f.Add(uint8(vp6head.Flash), packets[0], packets[1])
	}
	alpha := withAlpha(streams[0].packets()[:2])
	f.Add(uint8(vp6head.FlashAlpha), alpha[0], alpha[1])
	f.Fuzz(func(t *testing.T, flavour uint8, first, second []byte) {
		d := NewDecoder(vp6head.Flavour(flavour % 3))
		for _, p := range [][]byte{first, second, nil, second, first} {
			if key, err := d.flavour.KeyframeStart(p); err == nil && key.Width*key.Height > 1<<16 {
				return
			}
			pictures, err := d.Decode(p, 0)
			if err != nil {
				if !errors.Is(err, ErrInvalidFrame) || pictures != nil {
					t.Fatalf("%d pictures, %v", len(pictures), err)
				}
				continue
			}
			for _, picture := range pictures {
				if got, want := len(appendPlanes(nil, picture)), picture.Width*picture.Height*3/2; got != want {
					t.Fatalf("%d bytes of a %dx%d picture", got, picture.Width, picture.Height)
				}
			}
		}
	})
}

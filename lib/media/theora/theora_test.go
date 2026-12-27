package theora_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/theora"
	"github.com/stubbedev/lys/lib/media/yuv"
	"github.com/stubbedev/lys/lib/testbuild"
)

// picture is a decoded picture, repeat set when its packet was empty,
// which ffmpeg outputs nothing for.
type picture struct {
	*yuv.Picture
	repeat bool
}

func (p picture) appendPlanes(dst []byte) []byte {
	crop := func(pix []uint8, stride, w, h int) {
		for y := range h {
			dst = append(dst, pix[y*stride:y*stride+w]...)
		}
	}
	crop(p.Y, p.StrideY, p.Width, p.Height)
	w, h := (p.Width+1<<p.ChromaX-1)>>p.ChromaX, (p.Height+1<<p.ChromaY-1)>>p.ChromaY
	crop(p.Cb, p.StrideC, w, h)
	crop(p.Cr, p.StrideC, w, h)
	return dst
}

func firstDifference(a, b []byte) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

func open(t testing.TB, data []byte) (*demux.File, *theora.Decoder) {
	t.Helper()
	f, err := demux.Open(bytes.NewReader(data), int64(len(data)), "test.ogv")
	if err != nil {
		t.Fatal(err)
	}
	track := f.Tracks()[0]
	if track.Codec != demux.Theora {
		t.Fatalf("track %+v, want Theora", track)
	}
	id, comment, setup, err := demux.XiphHeaders(track.Config)
	if err != nil {
		t.Fatal(err)
	}
	d, err := theora.NewDecoder(id, comment, setup)
	if err != nil {
		t.Fatal(err)
	}
	return f, d
}

// decode calls each with every picture of the Ogg file data.
func decode(t testing.TB, data []byte, each func(picture)) {
	t.Helper()
	f, d := open(t, data)
	for n := 0; ; n++ {
		p, err := f.ReadPacket()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		pictures, err := d.Decode(p.Data, p.PTS)
		if err != nil {
			t.Fatalf("packet %d: %v", n, err)
		}
		if len(pictures) != 1 || pictures[0].PTS != p.PTS {
			t.Fatalf("packet %d at %v: %d pictures", n, p.PTS, len(pictures))
		}
		each(picture{pictures[0], len(p.Data) == 0})
	}
}

var fixtures = []struct {
	name             string
	digest           string
	chromaX, chromaY int
}{
	{"420.ogv", "08ba9eb12c29090870cbe0bc5e437a37f431712a986fd692856cff5f2a3f32f1", 1, 1},
	{"422.ogv", "3855dfc2a25ecf41a7ad58a62632166eb68e7a8ea13f26e301da3560ce662207", 1, 0},
	{"444.ogv", "d927eb06559efe87fb5a0c4bdb79acde7c72f7131de705c5180fc3d1cefb8700", 0, 0},
}

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	return readFile(t, filepath.Join("testdata", name))
}

func readFile(t testing.TB, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDecodesFixturesExactly(t *testing.T) {
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			var raw, before []byte
			n := 0
			decode(t, fixture(t, f.name), func(p picture) {
				if p.Width != 70 || p.Height != 42 || p.ChromaX != f.chromaX || p.ChromaY != f.chromaY {
					t.Fatalf("picture %d: %dx%d, chroma shifts %d, %d", n, p.Width, p.Height, p.ChromaX, p.ChromaY)
				}
				planes := p.appendPlanes(nil)
				if p.repeat {
					if !bytes.Equal(planes, before) {
						t.Errorf("picture %d of an empty packet is not the one before", n)
					}
				} else {
					raw = append(raw, planes...)
				}
				before = planes
				n++
			})
			if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != f.digest || n != 10 {
				t.Errorf("%d pictures of digest %s, want 10 of %s", n, got, f.digest)
			}
		})
	}
}

// packets are a file's packets and what each decodes to in order.
func packets(t testing.TB, data []byte) (d *theora.Decoder, coded, decoded [][]byte) {
	t.Helper()
	f, d := open(t, data)
	for {
		p, err := f.ReadPacket()
		if errors.Is(err, io.EOF) {
			d.Reset()
			return d, coded, decoded
		}
		if err != nil {
			t.Fatal(err)
		}
		pictures, err := d.Decode(p.Data, p.PTS)
		if err != nil {
			t.Fatal(err)
		}
		coded = append(coded, bytes.Clone(p.Data))
		decoded = append(decoded, picture{Picture: pictures[0]}.appendPlanes(nil))
	}
}

const secondKeyframe = 6

func TestDecodingStartsAtAKeyframe(t *testing.T) {
	d, coded, decoded := packets(t, fixture(t, "444.ogv"))
	for n, p := range coded[1:] {
		pictures, err := d.Decode(p, 0)
		if n++; n < secondKeyframe {
			if len(pictures) != 0 || err != nil {
				t.Errorf("packet %d before the keyframe: %d pictures, %v", n, len(pictures), err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if got := (picture{Picture: pictures[0]}).appendPlanes(nil); !bytes.Equal(got, decoded[n]) {
			t.Errorf("packet %d decodes differently from the second keyframe on", n)
		}
	}
	if held := d.Flush(); len(held) != 0 {
		t.Errorf("%d pictures held back", len(held))
	}
}

// An invalid packet fails and leaves the next to decode as if it had not
// been there.
func TestInvalidPacketsLeaveTheDecoderAsItWas(t *testing.T) {
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			d, coded, decoded := packets(t, fixture(t, f.name))
			for n, p := range coded {
				if n > 0 && len(p) > 0 {
					for _, size := range []int{1, len(p) / 3, len(p) / 2, len(p) - 4} {
						if pictures, err := d.Decode(p[:size], 0); !errors.Is(err, theora.ErrInvalidFrame) || pictures != nil {
							t.Fatalf("packet %d cut to %d of %d bytes: %d pictures, %v", n, size, len(p), len(pictures), err)
						}
					}
				}
				pictures, err := d.Decode(p, 0)
				if err != nil {
					t.Fatal(err)
				}
				if got := (picture{Picture: pictures[0]}).appendPlanes(nil); !bytes.Equal(got, decoded[n]) {
					t.Fatalf("packet %d decodes differently after an invalid one", n)
				}
			}
		})
	}
}

func TestDecodingAllocatesNothing(t *testing.T) {
	d, coded, _ := packets(t, fixture(t, "420.ogv"))
	if n := testbuild.AllocsPerRun(10, func() {
		for _, p := range coded {
			if _, err := d.Decode(p, 0); err != nil {
				t.Fatal(err)
			}
		}
	}); n != 0 {
		t.Errorf("%v allocations in %d packets", n, len(coded))
	}
}

func FuzzDecode(f *testing.F) {
	for _, x := range fixtures {
		_, coded, _ := packets(f, fixture(f, x.name))
		f.Add(coded[1], uint16(9), byte(0x10))
		f.Add(coded[secondKeyframe], uint16(40), byte(0x81))
	}
	d, coded, _ := packets(f, fixture(f, "420.ogv"))
	f.Fuzz(func(t *testing.T, packet []byte, at uint16, flip byte) {
		d.Reset()
		if _, err := d.Decode(coded[0], 0); err != nil {
			t.Fatal(err)
		}
		packet = bytes.Clone(packet)
		if len(packet) > 0 {
			packet[int(at)%len(packet)] ^= flip
		}
		pictures, err := d.Decode(packet, 0)
		if err != nil && !errors.Is(err, theora.ErrInvalidFrame) || err == nil && len(pictures) != 1 {
			t.Fatalf("%d pictures, %v", len(pictures), err)
		}
	})
}

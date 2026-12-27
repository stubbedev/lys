package screenvideo_test

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/screenvideo"
	"github.com/stubbedev/lys/lib/media/screenvideo/screenhead"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// The codec IDs of FLV, which tell the versions apart.
const (
	version1 = 3
	version2 = 6
)

func newDecoder(version byte) *screenvideo.Decoder {
	if version == version1 {
		return screenvideo.NewDecoder()
	}
	return screenvideo.NewDecoder2()
}

type packet struct {
	key  bool
	data []byte
}

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// packetsOf is the video packets of the FLV file data.
func packetsOf(t testing.TB, data []byte) []packet {
	t.Helper()
	f, err := demux.Open(bytes.NewReader(data), int64(len(data)), "test.flv")
	if err != nil {
		t.Fatal(err)
	}
	for _, track := range f.Tracks() {
		if track.Kind == demux.Video {
			if err := f.Select(track.Index); err != nil {
				t.Fatal(err)
			}
		}
	}
	var packets []packet
	for {
		p, err := f.ReadPacket()
		if errors.Is(err, io.EOF) {
			return packets
		}
		if err != nil {
			t.Fatal(err)
		}
		packets = append(packets, packet{key: p.Key, data: bytes.Clone(p.Data)})
	}
}

// decode is the pictures of packets, one after another.
func decode(t testing.TB, version byte, packets []packet) []byte {
	t.Helper()
	d := newDecoder(version)
	var pictures []byte
	for i, p := range packets {
		if err := d.Decode(p.data, p.key); err != nil {
			t.Fatalf("packet %d: %v", i, err)
		}
		pictures = append(pictures, d.Picture().Pix...)
	}
	return pictures
}

var fixtures = []struct {
	name    string
	version byte
	digest  string
}{
	{"v1.flv", version1, "ee30e87996f442a8411710ee5afd74aedf5441a29eaee1f1ce18b75b62e02a42"},
	{"v2.flv", version2, "a11762330e098f2cdaaffa1976d78de1a64746fb03ee877726717cdcc76febac"},
}

func TestDecodesFixtures(t *testing.T) {
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			pictures := decode(t, f.version, packetsOf(t, fixture(t, f.name)))
			if got := fmt.Sprintf("%x", sha256.Sum256(pictures)); got != f.digest {
				t.Errorf("%d bytes of pictures with digest %s, want %s", len(pictures), got, f.digest)
			}
		})
	}
}

func TestAllocatesNothingAfterTheFirstPacket(t *testing.T) {
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			packets, d := packetsOf(t, fixture(t, f.name)), newDecoder(f.version)
			if got := testbuild.AllocsPerRun(5, func() {
				for i, p := range packets {
					if err := d.Decode(p.data, p.key); err != nil {
						t.Fatalf("packet %d: %v", i, err)
					}
				}
			}); got != 0 {
				t.Errorf("%v allocations in %d packets", got, len(packets))
			}
		})
	}
}

// The handmade streams are of one block, of side x side pixels, whose rows
// come from the images a to d and h, one in the hybrid colours.
const (
	side     = 16
	rowBytes = side * 3
)

type image struct{ coded, bgr []byte }

var images = func() map[byte]image {
	random := rand.New(rand.NewPCG(1, 2))
	m := map[byte]image{}
	for _, name := range []byte("abcd") {
		b := make([]byte, side*rowBytes)
		for i := range b {
			b[i] = byte(random.IntN(12) * 23)
		}
		m[name] = image{b, b}
	}
	var h image
	for i := range side * side {
		c := random.IntN(1 << 15)
		if i%3 > 0 {
			grey := byte(i % 6)
			h.coded = append(h.coded, grey)
			h.bgr = append(h.bgr, grey*0x33, grey*0x33, grey*0x33)
			continue
		}
		h.coded = append(h.coded, 0x80|byte(c>>8), byte(c))
		for _, five := range []int{c & 31, c >> 5 & 31, c >> 10 & 31} {
			h.bgr = append(h.bgr, byte(five<<3|five>>2))
		}
	}
	m['h'] = h
	return m
}()

// rows is n rows of the 24-bit image name from first on, the bottom one 0.
func rows(name byte, first, n int) []byte {
	return images[name].bgr[first*rowBytes:][:n*rowBytes]
}

func head(width, height, block int) []byte {
	b := binary.BigEndian.AppendUint16(nil, uint16((block/16-1)<<12|width))
	return binary.BigEndian.AppendUint16(b, uint16((block/16-1)<<12|height))
}

func deflated(b []byte) []byte {
	var out bytes.Buffer
	w := zlib.NewWriter(&out)
	if _, err := w.Write(b); err != nil {
		panic(err)
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	return out.Bytes()
}

// primed is what a zlib stream of primer goes on with for b.
func primed(primer, b []byte) []byte {
	var out bytes.Buffer
	w, err := flate.NewWriterDict(&out, flate.BestCompression, primer)
	if err == nil {
		_, err = w.Write(b)
	}
	if err == nil {
		err = w.Close()
	}
	if err != nil {
		panic(err)
	}
	return out.Bytes()
}

func sized(parts ...[]byte) []byte {
	b := bytes.Join(parts, nil)
	return append(binary.BigEndian.AppendUint16(nil, uint16(len(b))), b...)
}

const (
	byKeyframe = 1
	byBlock    = 2
	someRows   = 4
	hybrid     = 0x10
)

func block2(form byte, parts ...[]byte) []byte {
	return sized(append([][]byte{{form}}, parts...)...)
}

func whole(name byte) []byte { return block2(0, deflated(images[name].coded)) }

func some(name byte, first, n int) []byte {
	return block2(someRows, []byte{byte(first), byte(n)}, deflated(rows(name, first, n)))
}

// one is a packet of version 2 of one block, or two images of one.
func one(key bool, flags byte, parts ...[]byte) packet {
	return packet{key, append(append(head(side, side, 16), flags), bytes.Join(parts, nil)...)}
}

const unchanged = "\x00\x00"

// streams are handmade ones of version 2, and which image each row of the
// pictures they decode to is from, bottom first.
var streams = []struct {
	name    string
	packets []packet
	want    []string
	// beyondFFmpeg is set for what FFmpeg has no support for.
	beyondFFmpeg bool
}{
	{
		name:    "unchanged keeps the last picture",
		packets: []packet{one(true, 0, whole('a')), one(false, 0, whole('b')), one(false, 0, []byte(unchanged))},
		want:    []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb", "bbbbbbbbbbbbbbbb"},
	},
	{
		name:    "rows lie on the keyframe",
		packets: []packet{one(true, 0, whole('a')), one(false, 0, whole('b')), one(false, 0, some('c', 3, 2)), one(false, 0, some('d', 0, 1)), one(false, 0, some('c', 15, 1))},
		want:    []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb", "aaaccaaaaaaaaaaa", "daaaaaaaaaaaaaaa", "aaaaaaaaaaaaaaac"},
	},
	{
		name:    "no rows",
		packets: []packet{one(true, 0, whole('a')), one(false, 0, block2(someRows, []byte{16, 0}))},
		want:    []string{"aaaaaaaaaaaaaaaa", "aaaaaaaaaaaaaaaa"},
	},
	{
		name:    "all rows",
		packets: []packet{one(true, 0, whole('a')), one(false, 0, some('b', 0, 16))},
		want:    []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"},
	},
	{
		name:    "a keyframe of an unchanged block",
		packets: []packet{one(true, 0, whole('a')), one(false, 0, whole('b')), one(true, 0, []byte(unchanged)), one(false, 0, some('c', 2, 3))},
		want:    []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb", "bbbbbbbbbbbbbbbb", "bbcccbbbbbbbbbbb"},
	},
	{
		name:    "a keyframe of rows",
		packets: []packet{one(true, 0, whole('a')), one(false, 0, whole('b')), one(true, 0, some('c', 2, 3)), one(false, 0, some('d', 8, 3))},
		want:    []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb", "aacccaaaaaaaaaaa", "aacccaaadddaaaaa"},
	},
	{
		name: "primed by the keyframe, not the last block",
		packets: []packet{
			one(true, 0, whole('a')), one(false, 0, whole('b')), one(false, 0, block2(byKeyframe, primed(rows('a', 0, 16), rows('c', 0, 16)))),
			one(false, 0, block2(byKeyframe|someRows, []byte{4, 5}, primed(rows('a', 0, 16), rows('d', 4, 5)))),
		},
		want: []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb", "cccccccccccccccc", "aaaadddddaaaaaaa"},
	},
	{
		name: "hybrid colours",
		packets: []packet{
			one(true, 0, block2(hybrid, deflated(images['h'].coded))), one(false, 0, block2(byKeyframe, primed(images['h'].coded, rows('a', 0, 16)))),
			one(false, 0, block2(byKeyframe|hybrid, primed(images['h'].coded, images['h'].coded))),
		},
		want: []string{"hhhhhhhhhhhhhhhh", "aaaaaaaaaaaaaaaa", "hhhhhhhhhhhhhhhh"},
	},
	{
		name: "a keyframe primed by the one before",
		packets: []packet{
			one(true, 0, whole('a')), one(true, 0, block2(byKeyframe, primed(rows('a', 0, 16), rows('b', 0, 16)))),
			one(false, 0, block2(byKeyframe, primed(rows('b', 0, 16), rows('c', 0, 16)))),
		},
		want:         []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb", "cccccccccccccccc"},
		beyondFFmpeg: true,
	},
	{
		name: "primed by the last a block was sent",
		packets: []packet{
			one(true, 0, whole('a')), one(false, 0, whole('b')), one(false, 0, block2(byBlock, []byte{0, 0}, primed(rows('b', 0, 16), rows('c', 0, 16)))),
			one(false, 0, some('d', 1, 2)), one(false, 0, block2(byBlock, []byte{0, 0}, primed(rows('d', 1, 2), rows('b', 0, 16)))),
		},
		want:         []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb", "cccccccccccccccc", "addaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"},
		beyondFFmpeg: true,
	},
	{
		name:         "a second image on a keyframe",
		packets:      []packet{one(true, 2, whole('a'), some('c', 0, 2)), one(false, 0, some('d', 5, 1)), one(false, 2, whole('b'), []byte(unchanged))},
		want:         []string{"ccaaaaaaaaaaaaaa", "aaaaadaaaaaaaaaa", "bbbbbbbbbbbbbbbb"},
		beyondFFmpeg: true,
	},
}

func picture(from string) []byte {
	var pix []byte
	for y := len(from) - 1; y >= 0; y-- {
		row := rows(from[y], y, 1)
		for x := range side {
			pix = append(pix, row[3*x+2], row[3*x+1], row[3*x], 0xff)
		}
	}
	return pix
}

func TestVersion2(t *testing.T) {
	for _, s := range streams {
		t.Run(s.name, func(t *testing.T) {
			d := screenvideo.NewDecoder2()
			for i, p := range s.packets {
				if err := d.Decode(p.data, p.key); err != nil {
					t.Fatalf("packet %d: %v", i, err)
				}
				if !bytes.Equal(d.Picture().Pix, picture(s.want[i])) {
					t.Fatalf("packet %d does not decode to %s", i, s.want[i])
				}
			}
		})
	}
}

// A palette lasts until the next one, across keyframes.
func TestPalette(t *testing.T) {
	palette := make([]byte, 128*3)
	for i := range 128 {
		palette[3*i], palette[3*i+1], palette[3*i+2] = byte(i), byte(2*i), byte(255-i)
	}
	indices := make([]byte, side*side)
	for i := range indices {
		indices[i] = byte(i % 128)
	}
	block := block2(hybrid, deflated(indices))
	d := screenvideo.NewDecoder2()
	for i, p := range []packet{one(true, 1, sized(deflated(palette)), block), one(false, 0, block), one(true, 0, block)} {
		if err := d.Decode(p.data, p.key); err != nil {
			t.Fatal(err)
		}
		if got, want := d.Picture().RGBAAt(5, side-1), [4]byte{250, 10, 5, 255}; [4]byte{got.R, got.G, got.B, got.A} != want {
			t.Errorf("packet %d: entry 5 is %v, want %v", i, got, want)
		}
	}
}

// Each block of a grid with partial ones is primed by the one before it.
func TestPrimedByAnotherBlock(t *testing.T) {
	const width, height = 40, 20
	b := append(head(width, height, 16), 0)
	last := []byte(nil)
	for i, size := range []int{256, 256, 128, 64, 64, 32} {
		data := bytes.Repeat([]byte{byte(i + 1), byte(i + 2), byte(i + 3)}, size)
		if i == 0 {
			b = append(b, block2(0, deflated(data))...)
		} else {
			b = append(b, block2(byBlock, []byte{byte((i - 1) % 3), byte((i - 1) / 3)}, primed(last, data))...)
		}
		last = data
	}
	d := screenvideo.NewDecoder2()
	if err := d.Decode(b, true); err != nil {
		t.Fatal(err)
	}
	for y := range height {
		for x := range width {
			i := uint8(x/16 + (height-1-y)/16*3)
			if c := d.Picture().RGBAAt(x, y); c.B != i+1 || c.G != i+2 || c.R != i+3 {
				t.Fatalf("pixel %d,%d is %v, want that of block %d", x, y, c, i)
			}
		}
	}
}

func TestSizeChangesAtAKeyframe(t *testing.T) {
	for _, version := range []byte{version1, version2} {
		d := newDecoder(version)
		for _, size := range [][2]int{{16, 16}, {5, 33}, {300, 20}, {16, 16}} {
			b := head(size[0], size[1], 32)
			if version == version2 {
				b = append(b, 0)
			}
			for y := 0; y < size[1]; y += 32 {
				for x := 0; x < size[0]; x += 32 {
					n := min(32, size[0]-x) * min(32, size[1]-y)
					data := deflated(bytes.Repeat([]byte{1, 2, 3}, n))
					if version == version2 {
						b = append(b, block2(0, data)...)
					} else {
						b = append(b, sized(data)...)
					}
				}
			}
			if err := d.Decode(b, false); !errors.Is(err, screenhead.ErrInvalid) {
				t.Errorf("version %d: an inter frame of %v: %v", version, size, err)
			}
			if err := d.Decode(b, true); err != nil {
				t.Fatalf("version %d: a keyframe of %v: %v", version, size, err)
			}
			if want := bytes.Repeat([]byte{3, 2, 1, 255}, size[0]*size[1]); !bytes.Equal(d.Picture().Pix, want) {
				t.Errorf("version %d: wrong picture of %v", version, size)
			}
		}
	}
}

func TestRefusesDamage(t *testing.T) {
	sound := deflated(rows('a', 0, 16))
	flipped := bytes.Clone(sound)
	flipped[len(flipped)-1] ^= 1
	bomb := deflated(make([]byte, 1<<24))
	keyframe := one(true, 0, whole('a'))
	version1Of := func(block []byte) packet { return packet{true, append(head(side, side, 16), block...)} }
	for _, c := range []struct {
		name    string
		version byte
		packets []packet
		want    string
	}{
		{"nothing", version1, []packet{{true, nil}}, "4-byte head"},
		{"no blocks", version1, []packet{version1Of(nil)}, "block 0,0: malformed Screen Video packet: the packet ends"},
		{"block cut short", version1, []packet{version1Of(sized(sound)[:40])}, "38 left"},
		{"wrong checksum", version1, []packet{version1Of(sized(flipped))}, "checksum"},
		{"stream cut short", version1, []packet{version1Of(sized(sound[:len(sound)-2]))}, "cut short"},
		{"no zlib stream", version1, []packet{version1Of(sized([]byte("not zlib")))}, "no zlib stream"},
		{"too few pixels", version1, []packet{version1Of(sized(deflated(rows('a', 0, 15))))}, "720 bytes, not 768"},
		{"bomb", version1, []packet{version1Of(sized(bomb))}, "more than the block holds"},
		{"inter frame first", version1, []packet{{false, version1Of(sized(sound)).data}}, "no keyframe before"},
		{"no flags", version2, []packet{{true, head(side, side, 16)}}, "no flags"},
		{"no palette", version2, []packet{one(true, 1)}, "palette"},
		{"short palette", version2, []packet{one(true, 1, sized(deflated(make([]byte, 9))))}, "palette: malformed Screen Video packet: inflates to 9"},
		{"colour depth 1", version2, []packet{one(true, 0, block2(0x08, sound))}, "colour depth 1"},
		{"format alone", version2, []packet{one(true, 0, block2(0))}, "0 bytes that are no zlib"},
		{"rows with no keyframe", version2, []packet{one(true, 0, some('a', 1, 1))}, "no keyframe for the others"},
		{"rows past the block", version2, []packet{keyframe, one(false, 0, block2(someRows, []byte{14, 4}, sound))}, "rows 14 to 18 of 16"},
		{"no rows named", version2, []packet{keyframe, one(false, 0, block2(someRows, []byte{1}))}, "where its rows belong"},
		{"primed with no keyframe", version2, []packet{one(true, 0, block2(byKeyframe, sound))}, "not sent"},
		{"primed by no block", version2, []packet{keyframe, one(false, 0, block2(byBlock, []byte{0, 1}, sound))}, "block 0,1 of 1x1"},
		{"primed by a block not named", version2, []packet{keyframe, one(false, 0, block2(byBlock, []byte{0}))}, "primed by belongs"},
		{"primed by two", version2, []packet{keyframe, one(false, 0, block2(byBlock|byKeyframe, sound))}, "both"},
		{"colours cut short", version2, []packet{one(true, 0, block2(hybrid, deflated(make([]byte, 255))))}, "colours end in row 15"},
		{"half a colour", version2, []packet{one(true, 0, block2(hybrid, deflated(append(make([]byte, 255), 0x80))))}, "colours end in row 15"},
		{"colours to spare", version2, []packet{one(true, 0, block2(hybrid, deflated(make([]byte, 257))))}, "1 bytes past"},
		{"second image missing", version2, []packet{one(true, 2, whole('a'))}, "second image"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, last := newDecoder(c.version), len(c.packets)-1
			for _, p := range c.packets[:last] {
				if err := d.Decode(p.data, p.key); err != nil {
					t.Fatal(err)
				}
			}
			err := d.Decode(c.packets[last].data, c.packets[last].key)
			if !errors.Is(err, screenhead.ErrInvalid) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v, want one of %q", err, c.want)
			}
		})
	}
}

func TestAFailedKeyframeFailsTheInterFramesAfterIt(t *testing.T) {
	d := screenvideo.NewDecoder2()
	good, inter := one(true, 0, whole('a')), one(false, 0, []byte(unchanged))
	for i, step := range []struct {
		packet
		fails bool
	}{{packet: good}, {packet: inter}, {packet: one(true, 0), fails: true}, {packet: inter, fails: true}, {packet: good}, {packet: inter}} {
		if err := d.Decode(step.data, step.key); (err != nil) != step.fails {
			t.Errorf("packet %d: %v, fails %v", i, err, step.fails)
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, x := range fixtures {
		packets := packetsOf(f, fixture(f, x.name))
		f.Add(x.version == version2, packets[0].data, packets[1].data)
	}
	for _, s := range streams {
		f.Add(true, s.packets[0].data, s.packets[1].data)
	}
	f.Fuzz(func(t *testing.T, second bool, key, inter []byte) {
		if h, err := screenhead.Parse(key); err == nil && h.Width*h.Height > 1<<18 {
			t.Skip("a picture that takes longer than it tells")
		}
		d := screenvideo.NewDecoder()
		if second {
			d = screenvideo.NewDecoder2()
		}
		for _, p := range []packet{{true, key}, {false, inter}, {true, inter}, {false, key}} {
			if err := d.Decode(p.data, p.key); err != nil && !errors.Is(err, screenhead.ErrInvalid) {
				t.Fatalf("an error of no kind: %v", err)
			}
		}
	})
}

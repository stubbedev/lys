package demux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/internal/ogg"
)

// ffprobeRounding is what its microseconds leave out of a time.
const ffprobeRounding = 2 * time.Microsecond

var theoraCases = []struct {
	name, file string
	args       []string
	sound      Codec
}{
	{"Vorbis", "a.ogv", []string{"-c:v", "libtheora", "-g", "12", "-c:a", "libvorbis"}, Vorbis},
	{"Opus, small pages", "b.ogv", []string{"-c:v", "libtheora", "-g", "7", "-c:a", "libopus", "-page_duration", "50000"}, Opus},
	{"FLAC, large pages", "c.ogv", []string{"-c:v", "libtheora", "-g", "3", "-c:a", "flac", "-page_duration", "5000000"}, FLAC},
	{"29.97 frames a second", "d.ogv", []string{"-c:v", "libtheora", "-g", "5", "-r", "30000/1001", "-c:a", "libvorbis"}, Vorbis},
}

func TestOggTheoraPacketsMatchFFprobe(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	for _, c := range theoraCases {
		t.Run(c.name, func(t *testing.T) {
			path := ffmpegFile(t, dir, c.file, false, c.args...)
			want := ffprobePackets(t, path)
			f, err := OpenFile(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			tr := f.Tracks()
			if f.Format() != Ogg || len(tr) != 2 || tr[0].Codec != Theora || tr[1].Codec != c.sound {
				t.Fatalf("%v tracks %+v", f.Format(), tr)
			}
			got := map[int][]probed{}
			for {
				p, err := f.ReadPacket()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				got[p.Track] = append(got[p.Track], probed{pts: p.PTS, size: len(p.Data), key: p.Key, crc: crc32.ChecksumIEEE(p.Data)})
			}
			for s := range tr {
				if len(got[s]) != len(want[s]) {
					t.Fatalf("track %d: %d packets, ffprobe %d", s, len(got[s]), len(want[s]))
				}
				for i, g := range got[s] {
					w := want[s][i]
					if d := g.pts - w.pts; s == 0 && (d.Abs() > ffprobeRounding || g.key != w.key) || g.size != w.size || g.crc != w.crc {
						t.Errorf("track %d packet %d: %+v, ffprobe %+v", s, i, g, w)
					}
				}
			}
			checkSeeks(t, f, want[0])
		})
	}
}

// theoraStream is the Theora stream of testdata/theora-opus.ogv: 20
// frames at 25 a second, a keyframe every five.
const (
	theoraFrames   = 20
	theoraKeyframe = 5
	theoraFrame    = 40 * time.Millisecond
)

func theoraFixture(t *testing.T) []byte { return audioFixture(t, "theora-opus.ogv") }

func checkTheoraPackets(t *testing.T, f *File, first int) {
	t.Helper()
	n := first
	for _, p := range readPackets(t, f) {
		if p.Track != 0 {
			continue
		}
		key := n%theoraKeyframe == 0
		if p.PTS != time.Duration(n)*theoraFrame || p.Duration != theoraFrame || p.Key != key || key && len(p.Data) == 0 {
			t.Errorf("frame %d: %d bytes at %v for %v, key %v", n, len(p.Data), p.PTS, p.Duration, p.Key)
		}
		n++
	}
	if n != theoraFrames {
		t.Errorf("the frames end at %d, want %d", n, theoraFrames)
	}
}

func TestOggTheoraTrack(t *testing.T) {
	f := openBytes(t, theoraFixture(t), "theora-opus.ogv")
	tr := f.Tracks()
	if len(tr) != 2 || tr[1].Codec != Opus {
		t.Fatalf("tracks %+v", tr)
	}
	v := tr[0]
	if v.Kind != Video || v.Codec != Theora || v.CodecName != "theora" || v.Width != 64 || v.Height != 48 || v.AspectX != 16 || v.AspectY != 9 || v.Duration != theoraFrames*theoraFrame {
		t.Errorf("video track %+v", v)
	}
	id, comment, setup, err := XiphHeaders(v.Config)
	if err != nil || id[0] != 0x80 || comment[0] != 0x81 || setup[0] != 0x82 {
		t.Errorf("headers %.7q, %.7q, %.7q, %v", id, comment, setup, err)
	}
	if f.Tags().Title != "Clip" {
		t.Errorf("title %q", f.Tags().Title)
	}
	checkTheoraPackets(t, f, 0)
}

func TestOggTheoraSeeksToTheKeyframeBefore(t *testing.T) {
	f := openBytes(t, theoraFixture(t), "theora-opus.ogv")
	for _, c := range []struct {
		at   time.Duration
		want int
	}{
		{0, 0},
		{theoraFrame, 0},
		{5*theoraFrame - 1, 0},
		{5 * theoraFrame, 5},
		{14 * theoraFrame, 10},
		{time.Hour, 15},
		{-time.Second, 0},
	} {
		if err := f.Seek(c.at); err != nil {
			t.Fatal(err)
		}
		checkTheoraPackets(t, f, c.want)
		if err := f.Seek(c.at); err != nil {
			t.Fatal(err)
		}
		landed, sound := time.Duration(c.want)*theoraFrame, false
		for _, p := range readPackets(t, f) {
			if p.Track == 1 {
				if early := landed - p.PTS; !sound && early < 0 {
					t.Errorf("seek to %v: the sound starts at %v, after the keyframe at %v", c.at, p.PTS, landed)
				}
				sound = true
			}
		}
		if !sound {
			t.Errorf("seek to %v: no sound", c.at)
		}
	}
}

// eachOggPage calls fn with every page of data and writes its checksum
// again.
func eachOggPage(data []byte, fn func(page []byte)) {
	for len(data) > 0 {
		segments := int(data[26])
		size := ogg.HeaderSize + segments
		for _, l := range data[ogg.HeaderSize:size] {
			size += int(l)
		}
		page := data[:size]
		fn(page)
		binary.LittleEndian.PutUint32(page[22:], ogg.Checksum(page))
		data = data[size:]
	}
}

// Bitstream 3.2.0 marks a page by its last frame's index rather than the
// frames up to its end.
func TestOggTheoraRevisionZeroGranulePositions(t *testing.T) {
	const shiftOf, revision = 40, ogg.HeaderSize + 1 + 9
	data := theoraFixture(t)
	serial := binary.LittleEndian.Uint32(data[14:])
	header := data[ogg.HeaderSize+1:]
	shift := (binary.BigEndian.Uint16(header[shiftOf:]) >> 5) & 31
	eachOggPage(data, func(page []byte) {
		if page[5]&ogg.BOS != 0 && binary.LittleEndian.Uint32(page[14:]) == serial {
			page[revision] = 0
		}
		if g := binary.LittleEndian.Uint64(page[6:]); binary.LittleEndian.Uint32(page[14:]) == serial && g != 0 && g != math.MaxUint64 {
			binary.LittleEndian.PutUint64(page[6:], g-1<<shift)
		}
	})
	f := openBytes(t, data, "revision 0")
	checkTheoraPackets(t, f, 0)
	if err := f.Seek(7 * theoraFrame); err != nil {
		t.Fatal(err)
	}
	checkTheoraPackets(t, f, 5)
}

func oggPageOf(serial uint32, flags byte, packet string) []byte {
	page := make([]byte, ogg.HeaderSize, ogg.HeaderSize+1+len(packet))
	copy(page, oggMagic)
	page[5], page[26] = flags, 1
	binary.LittleEndian.PutUint32(page[14:], serial)
	page = append(append(page, byte(len(packet))), packet...)
	binary.LittleEndian.PutUint32(page[22:], ogg.Checksum(page))
	return page
}

func TestOggSkeletonIsPassedOver(t *testing.T) {
	const serial = 0x5ce1e705
	data := theoraFixture(t)
	begin := 0
	for begin < len(data) && data[begin+5]&ogg.BOS != 0 {
		begin += ogg.HeaderSize + 1 + int(data[begin+ogg.HeaderSize])
	}
	data = slices.Concat(oggPageOf(serial, ogg.BOS, "fishead\x00"), data[:begin],
		oggPageOf(serial, 0, "fisbone\x00"), oggPageOf(serial, ogg.EOS, ""), data[begin:])
	f := openBytes(t, data, "skeleton")
	tr := f.Tracks()
	if len(tr) != 3 || tr[0].Kind != Other || tr[0].CodecName != "Ogg Skeleton" || tr[1].Codec != Theora || tr[2].Codec != Opus {
		t.Fatalf("tracks %+v", tr)
	}
	if err := f.Seek(12 * theoraFrame); err != nil {
		t.Fatal(err)
	}
	for i, p := range readPackets(t, f) {
		if p.Track == 0 {
			t.Fatalf("packet %d is Skeleton's", i)
		}
		if p.Track == 1 && p.PTS < 10*theoraFrame {
			t.Fatalf("packet %d at %v, before the keyframe", i, p.PTS)
		}
	}
}

func TestOggTheoraMalformedHeadersAreMalformed(t *testing.T) {
	const at = ogg.HeaderSize + 1
	for _, c := range []struct {
		name    string
		at      int
		v       byte
		comment bool
	}{
		{"version 4", at + 7, 4, false},
		{"no picture width", at + 16, 0, false},
		{"a second header that is no comment", 0, 0x83, true},
	} {
		data := theoraFixture(t)
		serial := binary.LittleEndian.Uint32(data[14:])
		done := false
		eachOggPage(data, func(page []byte) {
			if done || binary.LittleEndian.Uint32(page[14:]) != serial || c.comment == (page[5]&ogg.BOS != 0) {
				return
			}
			where := c.at
			if c.comment {
				where = ogg.HeaderSize + int(page[26])
			}
			page[where], done = c.v, true
		})
		if _, err := Open(bytes.NewReader(data), int64(len(data)), c.name); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", c.name, err)
		}
	}
	data := theoraFixture(t)
	for _, n := range []int{60, 500, 3000} {
		if _, err := Open(bytes.NewReader(data[:n]), int64(n), "cut"); !errors.Is(err, ErrMalformed) {
			t.Errorf("a file cut to %d bytes: %v, want ErrMalformed", n, err)
		}
	}
}

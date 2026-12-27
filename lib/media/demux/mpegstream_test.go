package demux

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/internal/nal"
	"github.com/stubbedev/lys/lib/testbuild"
)

func openMPEG(b []byte) (*File, error) { return Open(bytes.NewReader(b), int64(len(b)), "stream") }

func mustOpenMPEG(t testing.TB, b []byte) *File {
	t.Helper()
	f, err := openMPEG(b)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func trackPackets(all []Packet, track int) []Packet {
	return slices.DeleteFunc(slices.Clone(all), func(p Packet) bool { return p.Track != track })
}

// near reports two times that differ by no more than the rounding to
// ticks of 90 kHz the multiplexes and ffprobe do.
func near(a, b time.Duration) bool { return max(a-b, b-a) <= 50*time.Microsecond }

// stream90 is what a fixture's track has: its packets and keyframes, the
// time of the first presented and the end, and the CRC of the payloads.
type stream90 struct {
	track         Track
	packets, keys int
	first, end    time.Duration
	crc           uint32
}

const (
	ms = time.Millisecond
	us = time.Microsecond
)

// The fixtures are a second of 64x48 video and of 48 kHz mono sound;
// testdata/SOURCE.txt says how they were made, and TestMPEGMatchesFFprobe
// that their packets are the ones ffprobe reads.
var mpegFixtures = []struct {
	file   string
	is     func(*source) bool
	tracks []stream90
}{
	{"h264-aac.ts", isTS, []stream90{
		{Track{Kind: Video, Codec: H264, CodecName: "stream type 0x1b", Width: 64, Height: 48, AspectX: 4, AspectY: 3}, 10, 2, 21333 * us, 1021333 * us, 0x9aa237eb},
		{Track{Kind: Audio, Codec: AAC, CodecName: "stream type 0x0f", SampleRate: 48000, Channels: 1}, 48, 48, 0, 1024 * ms, 0xaa88ad99},
	}},
	{"hevc-ac3.ts", isTS, []stream90{
		{Track{Kind: Video, Codec: H265, CodecName: "stream type 0x24", Width: 64, Height: 48, AspectX: 4, AspectY: 3}, 10, 2, 5333 * us, 1005333 * us, 0x997e02cd},
		{Track{Kind: Audio, Codec: AC3, CodecName: "stream type 0x81", SampleRate: 48000, Channels: 1}, 32, 32, 0, 1024 * ms, 0xb94566ae},
	}},
	{"open-gop.m2ts", isTS, []stream90{
		{Track{Kind: Video, Codec: H264, CodecName: "stream type 0x1b", Width: 64, Height: 48, AspectX: 4, AspectY: 3}, 10, 2, 0, time.Second, 0x86e4cae3},
	}},
	{"mpeg4-eac3.ts", isTS, []stream90{
		{Track{Kind: Video, Codec: MPEG4, CodecName: "stream type 0x10", Width: 64, Height: 48, AspectX: 4, AspectY: 3}, 25, 4, 5333 * us, 1005333 * us, 0xcb903da5},
		{Track{Kind: Audio, Codec: EAC3, CodecName: "stream type 0x87", SampleRate: 48000, Channels: 1}, 32, 32, 0, 1024 * ms, 0x4fa145f9},
	}},
	{"mpeg2-ac3.vob", isPS, []stream90{
		{Track{Kind: Video, Codec: MPEG2, CodecName: "MPEG-2 video", Width: 64, Height: 48, AspectX: 4, AspectY: 3}, 25, 4, 5333 * us, 1005333 * us, 0x7adfe531},
		{Track{Kind: Audio, Codec: AC3, CodecName: "DVD substream 0x80", SampleRate: 48000, Channels: 1}, 32, 32, 0, 1024 * ms, 0xb94566ae},
	}},
	{"mpeg1-mp2.mpg", isPS, []stream90{
		{Track{Kind: Video, Codec: MPEG2, CodecName: "MPEG-1 video", Width: 64, Height: 48, AspectX: 4, AspectY: 3}, 25, 4, 10022 * us, 1010022 * us, 0x1fd98ebf},
		{Track{Kind: Audio, Codec: MP2, CodecName: "MPEG-1 Layer II", SampleRate: 48000, Channels: 1}, 42, 42, 0, 1008 * ms, 0x651bbc9d},
	}},
	{"mpeg2.m2v", isPS, []stream90{
		{Track{Kind: Video, Codec: MPEG2, CodecName: "MPEG-2 video", Width: 64, Height: 48, AspectX: 16, AspectY: 9, ColorPrimaries: 2, TransferCharacteristics: 2, MatrixCoefficients: 6}, 25, 4, 0, time.Second, 0x34d63ff5},
	}},
	{"tone.aac", isADTS, []stream90{
		{Track{Kind: Audio, Codec: AAC, CodecName: "ADTS", SampleRate: 48000, Channels: 1}, 48, 48, 0, 1024 * ms, 0x1219df23},
	}},
}

func TestReadsMPEGStreams(t *testing.T) {
	for _, c := range mpegFixtures {
		t.Run(c.file, func(t *testing.T) {
			f := mustOpenMPEG(t, audioFixture(t, c.file))
			tracks := f.Tracks()
			if len(tracks) != len(c.tracks) {
				t.Fatalf("tracks %+v", tracks)
			}
			all := readPackets(t, f)
			end := time.Duration(0)
			for i, want := range c.tracks {
				got := tracks[i]
				if d := got.Duration; !near(d, want.end) {
					t.Errorf("track %d is %v long, want %v", i, d, want.end)
				}
				end = max(end, got.Duration)
				config := got.Config
				got.Config, got.Duration, want.track.Index = nil, 0, i
				if !tracksEqual(got, want.track) {
					t.Errorf("track %d is %+v, want %+v", i, got, want.track)
				}
				if needs := got.Codec == H264 || got.Codec == H265 || got.Codec == AAC || got.Codec == MPEG4; needs == (config == nil) {
					t.Errorf("track %d has a Config of %d bytes", i, len(config))
				}
				packets, keys, first := trackPackets(all, i), 0, time.Hour
				crc := crc32.NewIEEE()
				for _, p := range packets {
					if p.Key {
						keys++
					}
					first = min(first, p.PTS)
					_, _ = crc.Write(p.Data)
				}
				if len(packets) != want.packets || keys != want.keys || !near(first, want.first) || crc.Sum32() != want.crc {
					t.Errorf("track %d has %d packets, %d of them keyframes, from %v, CRC %#x; want %d, %d, %v, %#x", i, len(packets), keys, first, crc.Sum32(), want.packets, want.keys, want.first, want.crc)
				}
				if !packets[0].Key {
					t.Errorf("track %d starts at no keyframe", i)
				}
				checkTiled(t, packets)
			}
			if f.Duration() != end {
				t.Errorf("the file is %v long, its longest track %v", f.Duration(), end)
			}
		})
	}
}

func tracksEqual(a, b Track) bool {
	return bytes.Equal(a.Config, b.Config) && fmt.Sprintf("%+v", a) == fmt.Sprintf("%+v", b)
}

// checkTiled checks that packets, in display order, each end where the
// next starts: also those whose timestamps the multiplex left out.
func checkTiled(t *testing.T, packets []Packet) {
	t.Helper()
	shown := slices.Clone(packets)
	slices.SortStableFunc(shown, func(a, b Packet) int { return int(a.PTS - b.PTS) })
	for i, p := range shown[1:] {
		if before := shown[i]; before.Duration > 0 && !near(before.PTS+before.Duration, p.PTS) {
			t.Errorf("track %d: a packet ends at %v, the next starts at %v", p.Track, before.PTS+before.Duration, p.PTS)
		}
	}
}

// checkMPEGSeeks seeks all over the file and compares what follows with
// the packets all read from its start: the seek track's from the last
// keyframe presented by the target on, the others' from its time on.
func checkMPEGSeeks(t *testing.T, f *File, all []Packet, step time.Duration) {
	t.Helper()
	main := 0
	for i, tr := range f.Tracks() {
		if tr.Kind == Video {
			main = i
			break
		}
	}
	for target := f.Duration() + step; target >= -step; target -= step {
		key := -1
		for i, p := range all {
			if p.Track == main && p.Key && (key < 0 || p.PTS <= target && p.PTS >= all[key].PTS) {
				key = i
			}
		}
		if err := f.Seek(target); err != nil {
			t.Fatal(err)
		}
		rest := readPackets(t, f)
		for i := range f.Tracks() {
			got, want := trackPackets(rest, i), trackPackets(all[key:], i)
			if i != main {
				from := all[key].PTS
				if target < all[key].PTS {
					from = 0
				}
				want = slices.DeleteFunc(trackPackets(all, i), func(p Packet) bool { return p.PTS < from+50*us })
				got = slices.DeleteFunc(got, func(p Packet) bool { return p.PTS < from+50*us })
			}
			if len(got) != len(want) {
				t.Fatalf("seek to %v: %d packets of track %d, want %d from %v on", target, len(got), i, len(want), all[key].PTS)
			}
			for k := range got {
				if !near(got[k].PTS, want[k].PTS) || got[k].Key != want[k].Key || !bytes.Equal(got[k].Data, want[k].Data) {
					t.Fatalf("seek to %v: packet %d of track %d is at %v (key %v), want %v (%v)", target, k, i, got[k].PTS, got[k].Key, want[k].PTS, want[k].Key)
				}
			}
		}
	}
}

func TestMPEGSeeks(t *testing.T) {
	for _, c := range mpegFixtures {
		t.Run(c.file, func(t *testing.T) {
			f := mustOpenMPEG(t, audioFixture(t, c.file))
			checkMPEGSeeks(t, f, readPackets(t, f), 73*ms)
		})
	}
}

// Every file of the package's testdata is taken by its own container
// alone, and no container of MPEG streams by Open's others.
func TestMPEGSniffersAreStrict(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "*.*"))
	if err != nil {
		t.Fatal(err)
	}
	sniffers := []struct {
		name string
		is   func(*source) bool
	}{{"isTS", isTS}, {"isPS", isPS}, {"isADTS", isADTS}}
	inputs := map[string][]byte{
		"empty": {}, "a byte": {0x47}, "zeros": make([]byte, 4096), "ones": bytes.Repeat([]byte{0xff}, 4096),
		"sync bytes": bytes.Repeat([]byte{tsSync}, 188*3), "a sequence header": {0, 0, 1, 0xb3, 4, 0, 0x30, 0x13, 0xff, 0xff, 0xe0, 0},
		"MPEG-4 video": {0, 0, 1, 0xb0, 1, 0, 0, 1, 0xb5, 9, 0, 0, 1, 0},
		"H.264":        {0, 0, 0, 1, 0x67, 0x64, 0, 10, 0, 0, 0, 1, 0x68, 0xeb, 0, 0, 0, 1, 0x65, 1},
	}
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		inputs[filepath.Base(path)] = b
	}
	for name, b := range inputs {
		src := &source{r: bytes.NewReader(b), size: int64(len(b))}
		var is func(*source) bool
		for _, c := range mpegFixtures {
			if c.file == name {
				is = c.is
			}
		}
		for _, s := range sniffers {
			want := is != nil && fmt.Sprintf("%p", is) == fmt.Sprintf("%p", s.is)
			if got := s.is(src); got != want {
				t.Errorf("%s of %s is %v", s.name, name, got)
			}
		}
		if is != nil && isMP3(src) {
			t.Errorf("isMP3 takes %s", name)
		}
	}
}

// drainMPEG reads b as far as it goes: it may fail, with the package's
// sentinels, and may not panic, hang or hand out packets without end.
func drainMPEG(t *testing.T, b []byte) {
	t.Helper()
	check := func(err error) {
		if !errors.Is(err, ErrMalformed) && !errors.Is(err, ErrUnknownFormat) {
			t.Fatalf("failed with %v", err)
		}
	}
	f, err := openMPEG(b)
	if err != nil {
		check(err)
		return
	}
	for _, target := range []time.Duration{-1, f.Duration() / 2, f.Duration()} {
		if target >= 0 {
			if err := f.Seek(target); err != nil {
				check(err)
				continue
			}
		}
		for range len(b) + 1 {
			if _, err = f.ReadPacket(); err != nil {
				break
			}
		}
		if err == nil {
			t.Fatalf("more packets than the file's %d bytes", len(b))
		}
	}
}

func TestDamagedMPEGStreams(t *testing.T) {
	for _, c := range mpegFixtures {
		t.Run(c.file, func(t *testing.T) {
			b := audioFixture(t, c.file)
			for n := 0; n < len(b); n += 1 + len(b)/60 {
				drainMPEG(t, b[:n])
				drainMPEG(t, b[n:])
			}
			random := rand.New(rand.NewPCG(1239, 1))
			for range 150 {
				d := bytes.Clone(b)
				for range 1 + random.IntN(40) {
					d[random.IntN(len(d))] = byte(random.Uint32())
				}
				at := random.IntN(len(d))
				drainMPEG(t, slices.Delete(d, at, min(at+random.IntN(400), len(d))))
			}
		})
	}
}

// ffprobeStream reads path's packets of each stream as ffprobePackets
// does, those without a timestamp at noTime.
func ffprobeStream(t *testing.T, path string) map[int][]probed {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-of", "csv=p=0", "-show_data_hash", "CRC32",
		"-show_entries", "packet=stream_index,pts_time,size,flags,data_hash", path).Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", path, err)
	}
	got := map[int][]probed{}
	for line := range strings.Lines(string(out)) {
		f := strings.Split(strings.TrimSpace(line), ",")
		if len(f) < 5 {
			continue
		}
		stream, err := strconv.Atoi(f[0])
		if err != nil {
			t.Fatal(err)
		}
		p := probed{pts: noTime, key: strings.HasPrefix(f[3], "K")}
		if f[1] != "N/A" {
			secs, err := strconv.ParseFloat(f[1], 64)
			if err != nil {
				t.Fatal(err)
			}
			p.pts = time.Duration(secs * float64(time.Second))
		}
		crc, err := strconv.ParseUint(strings.TrimPrefix(f[4], "CRC32:"), 16, 32)
		if err != nil {
			t.Fatal(err)
		}
		p.crc = uint32(crc)
		got[stream] = append(got[stream], p)
	}
	return got
}

const noTime = -time.Hour

// checkFFprobe compares the packets of path with ffprobe's: their times
// from the first of the file, their keyframes, and their payloads where
// a packet has the bytes of the stream. stamps is false for a bare
// stream, whose times ffprobe makes up from the headers.
func checkFFprobe(t *testing.T, path string, f *File, all []Packet, stamps bool) {
	t.Helper()
	want := ffprobeStream(t, path)
	start := time.Duration(1<<63 - 1)
	for _, s := range want {
		for _, p := range s {
			if p.pts != noTime {
				start = min(start, p.pts)
			}
		}
	}
	for i, tr := range f.Tracks() {
		got, want := trackPackets(all, i), want[i]
		if len(got) != len(want) {
			t.Fatalf("track %d: %d packets, ffprobe %d", i, len(got), len(want))
		}
		verbatim := tr.Codec != H264 && tr.Codec != H265 && tr.Codec != AAC && tr.Codec != PCM && tr.Codec != Unknown
		for k, g := range got {
			w := want[k]
			if stamps && w.pts != noTime && !near(g.PTS, w.pts-start) || g.Key != w.key || verbatim && crc32.ChecksumIEEE(g.Data) != w.crc {
				t.Errorf("track %d packet %d at %v (key %v), ffprobe at %v (%v)", i, k, g.PTS, g.Key, w.pts-start, w.key)
			}
		}
	}
}

// remuxed are path's packets as ffmpeg writes them into an MP4 file,
// which has H.264, H.265 and AAC in the form this package gives them.
func remuxed(t *testing.T, path string) *File {
	t.Helper()
	out := filepath.Join(t.TempDir(), "remuxed.mp4")
	if b, err := exec.Command("ffmpeg", "-v", "error", "-y", "-i", path, "-map", "0", "-c", "copy", "-strict", "-2", out).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, b)
	}
	f, err := OpenFile(out)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// withoutDelimiters are a packet's NAL units without the access unit
// delimiters and parameter sets, which muxers keep or not.
func withoutDelimiters(t *testing.T, c Codec, b []byte) []byte {
	t.Helper()
	var out []byte
	for len(b) >= nal.LengthSize {
		n := nal.LengthSize + (int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3]))
		if n > len(b) || n == nal.LengthSize {
			t.Fatalf("a NAL unit of %d bytes in %d", n-nal.LengthSize, len(b))
		}
		header := b[nal.LengthSize]
		if kind := header >> 1 & 0x3f; c == H265 && (kind < 32 || kind > 35) {
			out = append(out, b[:n]...)
		}
		if kind := header & 0x1f; c == H264 && (kind < 7 || kind > 9) {
			out = append(out, b[:n]...)
		}
		b = b[n:]
	}
	if len(b) != 0 {
		t.Fatalf("%d bytes after the last NAL unit", len(b))
	}
	return out
}

func checkRemuxed(t *testing.T, path string, f *File, all []Packet) {
	t.Helper()
	m := remuxed(t, path)
	want := readPackets(t, m)
	for i, tr := range f.Tracks() {
		if tr.Codec != H264 && tr.Codec != H265 && tr.Codec != AAC {
			continue
		}
		got, want := trackPackets(all, i), trackPackets(want, i)
		if len(got) != len(want) {
			t.Fatalf("track %d: %d packets, %d in the MP4 file", i, len(got), len(want))
		}
		if tr.Codec == AAC && !bytes.HasPrefix(m.Tracks()[i].Config, tr.Config) {
			t.Errorf("AAC config % x, % x in the MP4 file", tr.Config, m.Tracks()[i].Config)
		}
		if tr.Codec == H264 && !bytes.Equal(tr.Config, m.Tracks()[i].Config) {
			t.Errorf("avcC % x, % x in the MP4 file", tr.Config, m.Tracks()[i].Config)
		}
		for k := range got {
			a, b := got[k].Data, want[k].Data
			if tr.Codec != AAC {
				a, b = withoutDelimiters(t, tr.Codec, a), withoutDelimiters(t, tr.Codec, b)
			}
			if !bytes.Equal(a, b) {
				t.Errorf("track %d packet %d has %d bytes that are not the MP4 file's %d", i, k, len(a), len(b))
			}
		}
	}
}

func TestMPEGMatchesFFprobe(t *testing.T) {
	requireFFmpeg(t)
	check := func(t *testing.T, path string) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f := mustOpenMPEG(t, b)
		all := readPackets(t, f)
		ext := filepath.Ext(path)
		checkFFprobe(t, path, f, all, ext != ".m2v")
		if ext == ".ts" || ext == ".m2ts" || ext == ".aac" {
			checkRemuxed(t, path, f, all)
		}
		checkMPEGSeeks(t, f, all, 271*ms)
	}
	for _, c := range mpegFixtures {
		t.Run(c.file, func(t *testing.T) { check(t, filepath.Join("testdata", c.file)) })
	}
	dir := t.TempDir()
	for _, c := range []struct {
		name string
		args []string
	}{
		{"b-pyramid.ts", []string{"-c:v", "libx264", "-bf", "4", "-g", "20", "-c:a", "aac"}},
		{"wraps.ts", []string{"-c:v", "libx264", "-bf", "2", "-g", "12", "-c:a", "aac", "-output_ts_offset", "95442"}},
		{"interlaced.ts", []string{"-c:v", "libx264", "-flags", "+ildct+ilme", "-bf", "2", "-g", "12", "-c:a", "mp2"}},
		{"slices.ts", []string{"-c:v", "libx264", "-x264-params", "slices=4", "-g", "12", "-c:a", "libmp3lame"}},
		{"hevc.m2ts", []string{"-c:v", "libx265", "-x265-params", "log-level=none:keyint=20", "-c:a", "ac3", "-mpegts_m2ts_mode", "1"}},
		{"mpeg2.ts", []string{"-c:v", "mpeg2video", "-bf", "2", "-g", "12", "-b:v", "3M", "-c:a", "mp2"}},
		{"h264.vob", []string{"-c:v", "libx264", "-bf", "2", "-g", "12", "-c:a", "ac3", "-ar", "48000", "-f", "vob"}},
		{"svcd.mpg", []string{"-c:v", "mpeg2video", "-bf", "2", "-g", "12", "-b:v", "1M", "-c:a", "mp2", "-f", "svcd"}},
		{"vcd.mpg", []string{"-c:v", "mpeg1video", "-bf", "2", "-g", "12", "-b:v", "1M", "-c:a", "mp2", "-f", "vcd"}},
	} {
		t.Run(c.name, func(t *testing.T) { check(t, ffmpegFile(t, dir, c.name, false, c.args...)) })
	}
}

// Recordings joined end to end, whose timestamps start again, read as
// one: each frame follows the one before it, and seeks find them.
func TestJoinedRecordings(t *testing.T) {
	for _, file := range []string{"h264-aac.ts", "mpeg2-ac3.vob", "mpeg4-eac3.ts"} {
		t.Run(file, func(t *testing.T) {
			b := audioFixture(t, file)
			one := mustOpenMPEG(t, b)
			joined := mustOpenMPEG(t, slices.Concat(b, b, b))
			if d := joined.Duration(); d < 3*one.Duration()-300*ms || d > 3*one.Duration()+300*ms {
				t.Errorf("three recordings of %v are %v long", one.Duration(), d)
			}
			all := readPackets(t, joined)
			last := time.Duration(0)
			for _, p := range trackPackets(all, 0) {
				if d := p.PTS - last; d < -400*ms || d > 400*ms {
					t.Fatalf("a picture at %v follows one at %v", p.PTS, last)
				}
				last = p.PTS
			}
			if last < 2700*ms {
				t.Errorf("the last picture is at %v", last)
			}
			checkMPEGSeeks(t, joined, all, 190*ms)
		})
	}
}

// Reading a stream takes no allocation a packet once its buffers have
// grown: only the errors that say where the file ends.
func TestMPEGReadingDoesNotAllocate(t *testing.T) {
	const ends = 8
	for _, file := range []string{"h264-aac.ts", "hevc-ac3.ts", "mpeg4-eac3.ts", "mpeg2-ac3.vob", "mpeg1-mp2.mpg"} {
		f := mustOpenMPEG(t, audioFixture(t, file))
		read := func() {
			if err := f.Seek(0); err != nil {
				t.Fatal(err)
			}
			for {
				if _, err := f.ReadPacket(); err != nil {
					if !errors.Is(err, io.EOF) {
						t.Fatal(err)
					}
					return
				}
			}
		}
		read()
		if n := testbuild.AllocsPerRun(20, read); n > ends {
			t.Errorf("%s: %v allocations a reading", file, n)
		}
	}
}

func FuzzMPEGStreams(f *testing.F) {
	for _, c := range mpegFixtures {
		b, err := os.ReadFile(filepath.Join("testdata", c.file))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Fuzz(drainMPEG)
}

// The LPCM of discs has the samples ffmpeg decodes, in its order of
// channels.
func TestDiscLPCMMatchesFFmpeg(t *testing.T) {
	requireFFmpeg(t)
	for _, c := range []struct {
		file, codec, layout, sample, plain string
	}{
		{"mono.m2ts", "pcm_bluray", "mono", "s16", "s16be"},
		{"stereo.m2ts", "pcm_bluray", "stereo", "s32", "s24be"},
		{"surround.m2ts", "pcm_bluray", "3.0", "s16", "s16be"},
		{"5.1.m2ts", "pcm_bluray", "5.1(side)", "s16", "s16be"},
		{"7.1.m2ts", "pcm_bluray", "7.1", "s32", "s24be"},
		{"stereo.vob", "pcm_dvd", "stereo", "s16", "s16be"},
		{"stereo24.vob", "pcm_dvd", "stereo", "s32", "s24be"},
	} {
		t.Run(c.file, func(t *testing.T) {
			dir := t.TempDir()
			path, plain := filepath.Join(dir, c.file), filepath.Join(dir, "plain")
			run := func(args ...string) {
				if b, err := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("ffmpeg: %v: %s", err, b)
				}
			}
			encode := []string{"-f", "lavfi", "-i", "anoisesrc=r=48000:d=0.5:seed=1239", "-f", "lavfi", "-i", "aevalsrc=" + strings.TrimSuffix(strings.Repeat("random(0)-0.5|", 8), "|") + ":s=48000:d=0.5:c=7.1"}
			source := "1:a"
			if c.layout == "mono" {
				source = "0:a"
			}
			encode = append(encode, "-map", source, "-c:a", c.codec, "-channel_layout", c.layout, "-sample_fmt", c.sample)
			if filepath.Ext(path) == ".m2ts" {
				encode = append(encode, "-mpegts_m2ts_mode", "1")
			}
			run(append(encode, path)...)
			run("-i", path, "-f", c.plain, plain)
			want, err := os.ReadFile(plain)
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var got []byte
			for _, p := range readPackets(t, mustOpenMPEG(t, b)) {
				got = append(got, p.Data...)
			}
			if len(got) == 0 || !bytes.Equal(got, want) {
				t.Errorf("%d bytes of samples, ffmpeg's %d differ", len(got), len(want))
			}
		})
	}
}

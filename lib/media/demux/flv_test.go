package demux_test

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
	"github.com/stubbedev/lys/lib/testbuild"
)

const msec = time.Millisecond

func openFLVOrASF(t testing.TB, b []byte) *demux.File {
	t.Helper()
	f, err := demux.Open(bytes.NewReader(b), int64(len(b)), t.Name())
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The fixtures FFmpeg made read as ffprobe reads them: their tracks, their
// tags and every packet.
func TestReadsTheFLVAndASFFixtures(t *testing.T) {
	for _, c := range []struct {
		file         string
		video, sound demux.Track
		tags         demux.Tags
		counts       [2]int
		sums         [2]uint32
	}{
		{
			"flv-spark-mp3.flv",
			demux.Track{Codec: demux.H263, CodecName: "FLV1"},
			demux.Track{Codec: demux.MP3, CodecName: ".mp3"},
			demux.Tags{Title: "Clip", Artist: "Someone"},
			[2]int{10, 41},
			[2]uint32{0x762adb13, 0x7fe7fb1f},
		},
		{
			"flv-h264-aac.flv",
			demux.Track{Codec: demux.H264, CodecName: "avc1"},
			demux.Track{Codec: demux.AAC, CodecName: "mp4a"},
			demux.Tags{},
			[2]int{10, 23},
			[2]uint32{0x0e6fb327, 0x45afe13e},
		},
		{
			"asf-wmv2-wma2.wmv",
			demux.Track{Codec: demux.MSMPEG4, CodecName: "WMV2"},
			demux.Track{Codec: demux.WMA2, CodecName: "Windows Media Audio 2"},
			demux.Tags{Title: "Clip", Artist: "Someone"},
			[2]int{10, 22},
			[2]uint32{0x4f46ce33, 0x404fbd83},
		},
		{
			"asf-h264-mp3.asf",
			demux.Track{Codec: demux.H264, CodecName: "H264"},
			demux.Track{Codec: demux.MP3, CodecName: "WAVE format 0x0055"},
			demux.Tags{},
			[2]int{10, 41},
			[2]uint32{0x0e6fb327, 0x7fe7fb1f},
		},
	} {
		t.Run(c.file, func(t *testing.T) {
			f := openFLVOrASF(t, fixture(t, c.file))
			if f.Tags() != c.tags {
				t.Errorf("tags %+v, want %+v", f.Tags(), c.tags)
			}
			if d := f.Duration(); d < 950*msec || d > 1250*msec {
				t.Errorf("the file lasts %v", d)
			}
			kind := func(track int) int {
				if f.Tracks()[track].Kind == demux.Video {
					return 0
				}
				return 1
			}
			for _, tr := range f.Tracks() {
				want := [2]demux.Track{c.video, c.sound}[kind(tr.Index)]
				if tr.Codec != want.Codec || tr.CodecName != want.CodecName {
					t.Errorf("track %+v, want %v named %q", tr, want.Codec, want.CodecName)
				}
				if tr.Kind == demux.Video && (tr.Width != 64 || tr.Height != 48) || tr.Kind == demux.Audio && (tr.SampleRate != 22050 || tr.Channels != 1) {
					t.Errorf("track %+v", tr)
				}
			}
			var counts [2]int
			var sums [2]uint32
			for _, p := range packets(t, f) {
				k := kind(p.Track)
				counts[k]++
				sums[k] = crc32.Update(sums[k], crc32.IEEETable, p.Data)
			}
			if counts != c.counts || sums != c.sums {
				t.Errorf("packets %v of %#x, want %v of %#x", counts, sums, c.counts, c.sums)
			}
		})
	}
}

// flvVideo and flvSound are plain tags: H.263 whose first byte marks a
// keyframe, and 8-bit PCM at 11025 Hz.
func flvVideo(at time.Duration, key bool, body string) demuxtest.FLVTag {
	first := byte(0x22)
	if key {
		first = 0x12
	}
	return demuxtest.FLVTag{Type: demuxtest.FLVVideo, Time: at, Data: append([]byte{first}, body...)}
}

func flvSound(at time.Duration, body string) demuxtest.FLVTag {
	return demuxtest.FLVTag{Type: demuxtest.FLVAudio, Time: at, Data: append([]byte{0x04}, body...)}
}

type wantPacket struct {
	track int
	pts   time.Duration
	key   bool
	data  string
}

func checkPackets(t *testing.T, f *demux.File, want []wantPacket) {
	t.Helper()
	var got []wantPacket
	for _, p := range packets(t, f) {
		got = append(got, wantPacket{p.Track, p.PTS, p.Key, string(p.Data)})
	}
	if !slices.Equal(got, want) {
		t.Errorf("packets\n%+v, want\n%+v", got, want)
	}
}

// aSpark is a Spark picture header of version 1 and 320x240.
const aSpark = "\x00\x00\x84\x02\x80\x00\x00"

// aVP6 is the head of a VP62 keyframe of the advanced profile and 320x240,
// with some of its partition.
const aVP6 = "\x00\x46\x0f\x14\x0f\x14data"

// Each codec a tag names, by number or by an Enhanced RTMP FourCC, is a
// track of it, its sequence header the configuration and no packet.
func TestFLVCodecs(t *testing.T) {
	video, sound := byte(demuxtest.FLVVideo), byte(demuxtest.FLVAudio)
	flac := "\x10\x00\x10\x00\x00\x00\x00\x00\x00\x00\x0a\xc4\x42\xf0\x00\x00\x00\x00" + string(make([]byte, 16))
	opus := "OpusHead\x01\x02\x38\x01\x80\xbb\x00\x00\x00\x00\x00"
	ac3 := "\x0b\x77\x00\x00\x00\x40\x40\x00rest"
	for _, c := range []struct {
		name string
		typ  byte
		tags []string
		want demux.Track
		data string
	}{
		{"Spark", video, []string{"\x12" + aSpark}, demux.Track{Codec: demux.H263, CodecName: "FLV1", Width: 320, Height: 240}, aSpark},
		{"screen video", video, []string{"\x13\x31\x40\x30\xf0s"}, demux.Track{Codec: demux.ScreenVideo, CodecName: "Flash Screen Video", Width: 320, Height: 240}, "\x31\x40\x30\xf0s"},
		{"screen video 2", video, []string{"\x16\x31\x40\x30\xf0s"}, demux.Track{Codec: demux.ScreenVideo2, CodecName: "Flash Screen Video 2", Width: 320, Height: 240}, "\x31\x40\x30\xf0s"},
		{"screen video of a damaged head", video, []string{"\x13s"}, demux.Track{Codec: demux.ScreenVideo, CodecName: "Flash Screen Video"}, "s"},
		{"VP6 cropped", video, []string{"\x14\x3a" + aVP6}, demux.Track{Codec: demux.VP6, CodecName: "VP6F", Width: 317, Height: 230}, aVP6},
		{"VP6 with alpha", video, []string{"\x15\x00\x00\x00\x0a" + aVP6 + "alpha"}, demux.Track{Codec: demux.VP6, CodecName: "VP6A", Width: 320, Height: 240}, "\x00\x00\x0a" + aVP6 + "alpha"},
		{"VP6 of a damaged head", video, []string{"\x14\xffs"}, demux.Track{Codec: demux.VP6, CodecName: "VP6F"}, "s"},
		{"HEVC by the number of common use", video, []string{"\x1c\x00\x00\x00\x00conf", "\x1c\x01\x00\x00\x00s"}, demux.Track{Codec: demux.H265, CodecName: "hvc1", Config: []byte("conf")}, "s"},
		{"VP8", video, []string{"\x91vp08\x10\x00\x00\x9d\x01\x2a\x40\x01\xf0\x00"}, demux.Track{Codec: demux.VP8, CodecName: "vp08", Width: 320, Height: 240}, "\x10\x00\x00\x9d\x01\x2a\x40\x01\xf0\x00"},
		{"VVC", video, []string{"\x90vvc1conf", "\x93vvc1s"}, demux.Track{CodecName: "vvc1", Config: []byte("conf")}, "s"},
		{"AVC by FourCC", video, []string{"\x90avc1conf", "\x91avc1\x00\x00\x00s"}, demux.Track{Codec: demux.H264, CodecName: "avc1", Config: []byte("conf")}, "s"},
		{"PCM of 8 bits", sound, []string{"\x05s"}, demux.Track{Codec: demux.PCM, CodecName: "PCM", SampleRate: 11025, Channels: 2, Sample: lpcm.U8}, "s"},
		{"PCM of 16 bits", sound, []string{"\x3es."}, demux.Track{Codec: demux.PCM, CodecName: "PCM", SampleRate: 44100, Channels: 1, Sample: lpcm.S16LE}, "s."},
		{"ADPCM", sound, []string{"\x1as"}, demux.Track{CodecName: "Flash ADPCM", SampleRate: 22050, Channels: 1}, "s"},
		{"A-law", sound, []string{"\x72s"}, demux.Track{Codec: demux.PCM, CodecName: "G.711 A-law", SampleRate: 8000, Channels: 1, Sample: lpcm.ALaw}, "s"},
		{"mu-law", sound, []string{"\x83s"}, demux.Track{Codec: demux.PCM, CodecName: "G.711 mu-law", SampleRate: 8000, Channels: 2, Sample: lpcm.ULaw}, "s"},
		{"Nellymoser", sound, []string{"\x6es"}, demux.Track{Codec: demux.Nellymoser, CodecName: "Nellymoser Asao", SampleRate: 44100, Channels: 1}, "s"},
		{"Nellymoser at 8 kHz", sound, []string{"\x52s"}, demux.Track{Codec: demux.Nellymoser, CodecName: "Nellymoser Asao", SampleRate: 8000, Channels: 1}, "s"},
		{"Nellymoser at 16 kHz", sound, []string{"\x42s"}, demux.Track{Codec: demux.Nellymoser, CodecName: "Nellymoser Asao", SampleRate: 16000, Channels: 1}, "s"},
		{"Speex", sound, []string{"\xb2s"}, demux.Track{Codec: demux.Speex, CodecName: "Speex", SampleRate: 16000, Channels: 1}, "s"},
		{"MP3 at 8 kHz", sound, []string{"\xe2s"}, demux.Track{Codec: demux.MP3, CodecName: ".mp3", SampleRate: 8000, Channels: 1}, "s"},
		{"AAC", sound, []string{"\xaf\x00\x12\x10", "\xaf\x01s"}, demux.Track{Codec: demux.AAC, CodecName: "mp4a", SampleRate: 44100, Channels: 2, Config: []byte("\x12\x10")}, "s"},
		{"AAC of a rate of its own", sound, []string{"\xaf\x00\x17\x80\x07\xd0\x08", "\xaf\x01s"}, demux.Track{Codec: demux.AAC, CodecName: "mp4a", SampleRate: 4000, Channels: 1, Config: []byte("\x17\x80\x07\xd0\x08")}, "s"},
		{"AAC by FourCC", sound, []string{"\x90mp4a\x12\x38", "\x91mp4as"}, demux.Track{Codec: demux.AAC, CodecName: "mp4a", SampleRate: 44100, Channels: 8, Config: []byte("\x12\x38")}, "s"},
		{"Opus", sound, []string{"\x90Opus" + opus, "\x91Opuss"}, demux.Track{Codec: demux.Opus, CodecName: "Opus", SampleRate: 48000, Channels: 2, SeekPreRoll: 80 * msec, Config: []byte(opus)}, "s"},
		{"FLAC", sound, []string{"\x90fLaCfLaC\x80\x00\x00\x22" + flac, "\x91fLaCs"}, demux.Track{Codec: demux.FLAC, CodecName: "fLaC", SampleRate: 44100, Channels: 2, Config: []byte(flac)}, "s"},
		{"FLAC with a bare STREAMINFO", sound, []string{"\x90fLaC" + flac, "\x91fLaCs"}, demux.Track{Codec: demux.FLAC, CodecName: "fLaC", SampleRate: 44100, Channels: 2, Config: []byte(flac)}, "s"},
		{"AC-3", sound, []string{"\x91ac-3" + ac3}, demux.Track{Codec: demux.AC3, CodecName: "ac-3", SampleRate: 48000, Channels: 2}, ac3},
	} {
		t.Run(c.name, func(t *testing.T) {
			var tags []demuxtest.FLVTag
			for _, data := range c.tags {
				tags = append(tags, demuxtest.FLVTag{Type: c.typ, Data: []byte(data)})
			}
			f := openFLVOrASF(t, demuxtest.FLV(0, tags))
			c.want.Kind = demux.Video
			if c.typ == sound {
				c.want.Kind = demux.Audio
			}
			if tr := f.Tracks(); len(tr) != 1 || fmt.Sprintf("%+v", tr[0]) != fmt.Sprintf("%+v", c.want) {
				t.Errorf("tracks\n%+v, want\n%+v", tr, c.want)
			}
			checkPackets(t, f, []wantPacket{{0, 0, true, c.data}})
		})
	}
}

// Times past 24 bits of milliseconds go on in the extension byte, and count
// from the file's first packet, whatever its script data's time is.
func TestFLVTimesCountFromTheFirstPacket(t *testing.T) {
	const start = 5 * time.Hour
	f := openFLVOrASF(t, demuxtest.FLV(5, []demuxtest.FLVTag{
		{Type: demuxtest.FLVScript, Data: demuxtest.FLVMetaData()},
		flvVideo(start+20*msec, true, "a"), flvSound(start, "b"), flvVideo(start+60*msec, false, "c"),
	}))
	checkPackets(t, f, []wantPacket{{0, 20 * msec, true, "a"}, {1, 0, true, "b"}, {0, 60 * msec, false, "c"}})
	if f.Duration() != 60*msec {
		t.Errorf("the file lasts %v", f.Duration())
	}
}

// The tracks are the tags', not the ones the header announces; tags of no
// packet, a command or an end of sequence, are passed over.
func TestFLVTracksAreItsTags(t *testing.T) {
	tag := func(typ byte, data string) demuxtest.FLVTag { return demuxtest.FLVTag{Type: typ, Data: []byte(data)} }
	f := openFLVOrASF(t, demuxtest.FLV(1, []demuxtest.FLVTag{
		flvSound(0, "a"), tag(demuxtest.FLVAudio, ""), tag(demuxtest.FLVVideo, "\x52\x00"), tag(demuxtest.FLVVideo, "\x17\x02\x00\x00\x00"), flvSound(10*msec, "b"),
	}))
	if tr := f.Tracks(); len(tr) != 1 || tr[0].Kind != demux.Audio {
		t.Errorf("tracks %+v", tr)
	}
	checkPackets(t, f, []wantPacket{{0, 0, true, "a"}, {0, 10 * msec, true, "b"}})
}

// AVC's composition offsets are signed and part of the time; so are the
// nanoseconds of an Enhanced RTMP modifier.
func TestFLVCompositionOffsets(t *testing.T) {
	video := func(at time.Duration, data string) demuxtest.FLVTag {
		return demuxtest.FLVTag{Type: demuxtest.FLVVideo, Time: at, Data: []byte(data)}
	}
	f := openFLVOrASF(t, demuxtest.FLV(1, []demuxtest.FLVTag{
		video(0, "\x17\x00\x00\x00\x00conf"),
		video(0, "\x17\x01\x00\x00\x50a"),
		video(40*msec, "\x27\x01\xff\xff\xecb"),
	}))
	checkPackets(t, f, []wantPacket{{0, 80 * msec, true, "a"}, {0, 20 * msec, false, "b"}})
	f = openFLVOrASF(t, demuxtest.FLV(1, []demuxtest.FLVTag{
		video(0, "\x90hvc1conf"),
		video(0, "\x97\x02\x07\xa1\x20\x01hvc1\x00\x00\x50a"),
		video(40*msec, "\xa3hvc1b"),
	}))
	checkPackets(t, f, []wantPacket{{0, 80*msec + 500*time.Microsecond, true, "a"}, {0, 40 * msec, false, "b"}})
}

// A tag of Enhanced RTMP may hold packets of several tracks, of one codec
// or each of its own.
func TestFLVMultitrack(t *testing.T) {
	tag := func(typ byte, data string) demuxtest.FLVTag { return demuxtest.FLVTag{Type: typ, Data: []byte(data)} }
	f := openFLVOrASF(t, demuxtest.FLV(5, []demuxtest.FLVTag{
		tag(demuxtest.FLVAudio, "\x95\x11ac-3\x00\x00\x00\x01a\x01\x00\x00\x02bc"),
		tag(demuxtest.FLVVideo, "\x96\x21vp08\x00\x00\x00\x01dvp09\x02\x00\x00\x01e"),
		tag(demuxtest.FLVAudio, "\x95\x01ac-3\x01f"),
	}))
	var names []string
	for _, tr := range f.Tracks() {
		names = append(names, tr.CodecName)
	}
	if want := []string{"ac-3", "ac-3", "vp08", "vp09"}; !slices.Equal(names, want) {
		t.Errorf("tracks %q, want %q", names, want)
	}
	checkPackets(t, f, []wantPacket{{0, 0, true, "a"}, {1, 0, true, "bc"}, {2, 0, true, "d"}, {3, 0, true, "e"}, {1, 0, true, "f"}})
}

// The metadata gives the length, the tags, and the frame size where the
// video does not.
func TestFLVMetadata(t *testing.T) {
	meta := demuxtest.FLVMetaData(
		demuxtest.FLVProperty{Name: "duration", Value: 12.5}, demuxtest.FLVProperty{Name: "stereo", Value: true},
		demuxtest.FLVProperty{Name: "width", Value: 640.0}, demuxtest.FLVProperty{Name: "Height", Value: 360.0},
		demuxtest.FLVProperty{Name: "title", Value: "Clip"}, demuxtest.FLVProperty{Name: "creator", Value: "Someone"}, demuxtest.FLVProperty{Name: "album", Value: "Clips"},
	)
	f := openFLVOrASF(t, demuxtest.FLV(1, []demuxtest.FLVTag{{Type: demuxtest.FLVScript, Data: meta}, flvVideo(0, true, "not a header")}))
	if want := (demux.Tags{Title: "Clip", Artist: "Someone", Album: "Clips"}); f.Tags() != want || f.Duration() != 12500*msec {
		t.Errorf("%+v over %v", f.Tags(), f.Duration())
	}
	if tr := f.Tracks()[0]; tr.Width != 640 || tr.Height != 360 {
		t.Errorf("a frame of %dx%d", tr.Width, tr.Height)
	}
}

// countingReader counts the bytes read through it.
type countingReader struct {
	r    io.ReaderAt
	read int64
}

func (c *countingReader) ReadAt(b []byte, off int64) (int, error) {
	n, err := c.r.ReadAt(b, off)
	c.read += int64(n)
	return n, err
}

// flvKeyframes is a film of 200 frames of 20 kB, one in ten a keyframe, and
// where each keyframe's tag lies; index makes the metadata of those.
func flvKeyframes(index func(places []float64) []float64) []byte {
	var tags []demuxtest.FLVTag
	for i := range 200 {
		tags = append(tags, flvVideo(time.Duration(i)*40*msec, i%10 == 0, fmt.Sprintf("%-20000d", i)))
	}
	if index == nil {
		return demuxtest.FLV(1, tags)
	}
	build := func(places []float64) []byte {
		meta := demuxtest.FLVMetaData(demuxtest.FLVProperty{Name: "keyframes", Value: []demuxtest.FLVProperty{
			{Name: "filepositions", Value: index(places)}, {Name: "times", Value: make([]float64, len(places))},
		}})
		return demuxtest.FLV(1, append([]demuxtest.FLVTag{{Type: demuxtest.FLVScript, Data: meta}}, tags...))
	}
	places := make([]float64, 20)
	at := len(build(places)) - 200*(20000+16)
	for i := range places {
		places[i] = float64(at + i*10*(20000+16))
	}
	return build(places)
}

// A seek lands on the last keyframe at or before its time, by the
// metadata's index, without one, or past one that leads elsewhere; neither
// way reads the file whole.
func TestFLVSeeks(t *testing.T) {
	for _, c := range []struct {
		name  string
		index func([]float64) []float64
		most  int64
	}{
		{"by its index", func(p []float64) []float64 { return p }, 1 << 20},
		{"by an index of every other keyframe", func(p []float64) []float64 {
			var half []float64
			for i := 0; i < len(p); i += 2 {
				half = append(half, p[i])
			}
			return half
		}, 1 << 20},
		{"by a scan", nil, 1 << 20},
		{"with an index of other places", func(p []float64) []float64 {
			q := slices.Clone(p)
			for i := range q {
				q[i] += 7
			}
			return q
		}, 1 << 20},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := flvKeyframes(c.index)
			r := &countingReader{r: bytes.NewReader(b)}
			f, err := demux.Open(r, int64(len(b)), t.Name())
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range []struct {
				at   time.Duration
				want int
			}{{4 * time.Second, 100}, {4399 * msec, 100}, {4400 * msec, 110}, {0, 0}, {-msec, 0}, {time.Hour, 190}} {
				if err := f.Seek(s.at); err != nil {
					t.Fatal(err)
				}
				p, err := f.ReadPacket()
				if err != nil || !p.Key || p.PTS != time.Duration(s.want)*40*msec || string(bytes.TrimSpace(p.Data)) != strconv.Itoa(s.want) {
					t.Errorf("a seek to %v landed at %v: %v", s.at, p.PTS, err)
				}
			}
			if r.read > c.most+int64(len(b))/8 {
				t.Errorf("%d bytes read of %d", r.read, len(b))
			}
		})
	}
}

// A seek starts the other tracks at the keyframe's time, less what their
// decoder needs to settle, though their tags lie before the keyframe's.
func TestFLVSeekKeepsTheSoundBeforeTheKeyframe(t *testing.T) {
	opus := func(at time.Duration, data string) demuxtest.FLVTag {
		return demuxtest.FLVTag{Type: demuxtest.FLVAudio, Time: at, Data: []byte(data)}
	}
	tags := []demuxtest.FLVTag{opus(0, "\x90OpusOpusHead\x01\x02\x38\x01\x80\xbb\x00\x00\x00\x00\x00")}
	for i := range 20 {
		tags = append(tags, opus(time.Duration(i)*20*msec, "\x91Opus"+strconv.Itoa(i)))
	}
	tags = append(tags, flvVideo(0, true, "a"), flvVideo(200*msec, true, "b"), flvVideo(240*msec, false, "c"))
	f := openFLVOrASF(t, demuxtest.FLV(5, tags))
	if err := f.Seek(230 * msec); err != nil {
		t.Fatal(err)
	}
	want := []wantPacket{}
	for i := 6; i < 20; i++ {
		want = append(want, wantPacket{0, time.Duration(i) * 20 * msec, true, strconv.Itoa(i)})
	}
	checkPackets(t, f, append(want, wantPacket{1, 200 * msec, true, "b"}, wantPacket{1, 240 * msec, false, "c"}))
}

// A recording that broke off in a tag ends before it; one whose last tag
// has no size after it still says how long it is.
func TestFLVCutShort(t *testing.T) {
	b := demuxtest.FLV(1, []demuxtest.FLVTag{flvVideo(0, true, "a"), flvVideo(40*msec, false, "b"), flvVideo(80*msec, false, "last")})
	for _, c := range []struct {
		cut  int
		last time.Duration
		n    int
	}{{0, 80 * msec, 3}, {4, 80 * msec, 3}, {5, 40 * msec, 2}, {19, 40 * msec, 2}, {23, 40 * msec, 2}} {
		f := openFLVOrASF(t, b[:len(b)-c.cut])
		if got := packets(t, f); len(got) != c.n || f.Duration() != c.last {
			t.Errorf("%d bytes short: %d packets over %v, want %d over %v", c.cut, len(got), f.Duration(), c.n, c.last)
		}
	}
}

// What cannot be read says so: damage is ErrMalformed, and what no reader
// supports wraps errors.ErrUnsupported.
func TestFLVRefuses(t *testing.T) {
	tag := func(typ byte, data string) demuxtest.FLVTag { return demuxtest.FLVTag{Type: typ, Data: []byte(data)} }
	deep := []byte{}
	for range 100 {
		deep = append(deep, 10, 0, 0, 0, 1)
	}
	first := flvVideo(0, true, "a")
	for _, c := range []struct {
		name string
		tags []demuxtest.FLVTag
		want error
	}{
		{"no tags", nil, demux.ErrMalformed},
		{"only script data", []demuxtest.FLVTag{tag(demuxtest.FLVScript, string(demuxtest.FLVMetaData()))}, demux.ErrMalformed},
		{"a tag of another type", []demuxtest.FLVTag{tag(7, "x")}, demux.ErrMalformed},
		{"a tag of reserved bits", []demuxtest.FLVTag{first, tag(0x89, "x")}, demux.ErrMalformed},
		{"an encrypted tag", []demuxtest.FLVTag{tag(0x29, "\x12x")}, errors.ErrUnsupported},
		{"an AVC tag without its header", []demuxtest.FLVTag{tag(demuxtest.FLVVideo, "\x17\x01")}, demux.ErrMalformed},
		{"an AVC packet of another type", []demuxtest.FLVTag{tag(demuxtest.FLVVideo, "\x17\x09\x00\x00\x00a")}, demux.ErrMalformed},
		{"an AAC packet of another type", []demuxtest.FLVTag{tag(demuxtest.FLVAudio, "\xaf\x05a")}, demux.ErrMalformed},
		{"a FourCC cut short", []demuxtest.FLVTag{tag(demuxtest.FLVVideo, "\x90hv")}, demux.ErrMalformed},
		{"a track past its tag", []demuxtest.FLVTag{tag(demuxtest.FLVAudio, "\x95\x11ac-3\x00\x00\x00\x09a")}, demux.ErrMalformed},
		{"a modifier past its tag", []demuxtest.FLVTag{tag(demuxtest.FLVVideo, "\x97\xff\xff\xff")}, demux.ErrMalformed},
		{"an empty AudioSpecificConfig", []demuxtest.FLVTag{tag(demuxtest.FLVAudio, "\xaf\x00\x12")}, demux.ErrMalformed},
		{"a short Opus header", []demuxtest.FLVTag{tag(demuxtest.FLVAudio, "\x90OpusOpusHead")}, demux.ErrMalformed},
		{"script data without an end to its nesting", []demuxtest.FLVTag{tag(demuxtest.FLVScript, "\x02\x00\x0aonMetaData"+string(deep)), first}, demux.ErrMalformed},
		{"script data of a huge array", []demuxtest.FLVTag{tag(demuxtest.FLVScript, "\x02\x00\x0aonMetaData\x0a\xff\xff\xff\xff\x05"), first}, demux.ErrMalformed},
		{"a video that turns to another codec", []demuxtest.FLVTag{first, tag(demuxtest.FLVVideo, "\x14\x00b")}, errors.ErrUnsupported},
		{"a VP6 tag without its crop", []demuxtest.FLVTag{tag(demuxtest.FLVVideo, "\x14")}, demux.ErrMalformed},
		{"a configuration that changes", []demuxtest.FLVTag{tag(demuxtest.FLVAudio, "\xaf\x00\x12\x10"), tag(demuxtest.FLVAudio, "\xaf\x01a"), tag(demuxtest.FLVAudio, "\xaf\x00\x12\x08")}, errors.ErrUnsupported},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := demuxtest.FLV(5, c.tags)
			f, err := demux.Open(bytes.NewReader(b), int64(len(b)), t.Name())
			for err == nil {
				_, err = f.ReadPacket()
			}
			if !errors.Is(err, c.want) {
				t.Errorf("%v, want %v", err, c.want)
			}
		})
	}
}

// A sequence header sent again, as a streamer does at each keyframe, is no
// change, and neither is a FLAC header whose lengths are filled in.
func TestFLVRepeatsItsConfiguration(t *testing.T) {
	tag := func(data string) demuxtest.FLVTag {
		return demuxtest.FLVTag{Type: demuxtest.FLVAudio, Data: []byte(data)}
	}
	f := openFLVOrASF(t, demuxtest.FLV(4, []demuxtest.FLVTag{tag("\xaf\x00\x12\x10"), tag("\xaf\x01a"), tag("\xaf\x00\x12\x10"), tag("\xaf\x01b")}))
	checkPackets(t, f, []wantPacket{{0, 0, true, "a"}, {0, 0, true, "b"}})
	flac := func(samples byte) string {
		return "\x10\x00\x10\x00\x00\x00\x00\x00\x00\x00\x0a\xc4\x42\xf0\x00\x00\x00" + string(samples) + string(make([]byte, 16))
	}
	f = openFLVOrASF(t, demuxtest.FLV(4, []demuxtest.FLVTag{tag("\x90fLaC" + flac(0)), tag("\x91fLaCa"), tag("\x90fLaC" + flac(9))}))
	checkPackets(t, f, []wantPacket{{0, 0, true, "a"}})
}

func TestTheFirstBytesTellFLVAndASF(t *testing.T) {
	flv, asf := fixture(t, "flv-h264-aac.flv"), fixture(t, "asf-h264-mp3.asf")
	for name, c := range map[string]struct {
		b    []byte
		want demux.Format
	}{"FLV": {flv, demux.FLV}, "ASF": {asf, demux.ASF}} {
		if f, err := demux.Open(bytes.NewReader(c.b), int64(len(c.b)), name); err != nil || f.Format() != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, b := range []string{"FLV\x01\x05\x01 of a reserved flag", "FLVs are films.", string(asf[:15]) + "\x00"} {
		if _, err := demux.Open(strings.NewReader(b), int64(len(b)), "x"); !errors.Is(err, demux.ErrUnknownFormat) {
			t.Errorf("%q: %v, want ErrUnknownFormat", b, err)
		}
	}
}

// Reading a file's packets allocates nothing once its buffers are as large
// as the largest.
func TestFLVAndASFReadWithoutAllocating(t *testing.T) {
	for _, name := range []string{"flv-spark-mp3.flv", "flv-h264-aac.flv", "asf-wmv2-wma2.wmv", "asf-h264-mp3.asf"} {
		f := openFLVOrASF(t, fixture(t, name))
		read := func() {
			if err := f.Seek(0); err != nil {
				t.Fatal(err)
			}
			for range 10 {
				if _, err := f.ReadPacket(); err != nil {
					t.Fatal(err)
				}
			}
		}
		read()
		seeks := testbuild.AllocsPerRun(10, func() { _ = f.Seek(0) })
		if n := testbuild.AllocsPerRun(10, read); n > seeks {
			t.Errorf("%s: %v allocations for ten packets", name, n-seeks)
		}
	}
}

func fuzzFLVOrASF(f *testing.F) {
	f.Fuzz(func(t *testing.T, b []byte) {
		file, err := demux.Open(bytes.NewReader(b), int64(len(b)), "fuzz")
		if err != nil {
			return
		}
		read := func() {
			for range 100 {
				if _, err := file.ReadPacket(); err != nil {
					return
				}
			}
		}
		read()
		for _, at := range []time.Duration{500 * msec, 0, time.Hour} {
			if file.Seek(at) == nil {
				read()
			}
		}
	})
}

func FuzzOpenFLV(f *testing.F) {
	for _, name := range []string{"flv-spark-mp3.flv", "flv-h264-aac.flv"} {
		b := fixture(f, name)
		f.Add(b)
		f.Add(b[:len(b)*2/3])
	}
	f.Add(demuxtest.FLV(5, []demuxtest.FLVTag{
		{Type: demuxtest.FLVAudio, Data: []byte("\x95\x11ac-3\x00\x00\x00\x01a\x01\x00\x00\x02bc")},
		{Type: demuxtest.FLVVideo, Data: []byte("\x97\x02\x07\xa1\x20\x01hvc1\x00\x00\x50a")},
	}))
	fuzzFLVOrASF(f)
}

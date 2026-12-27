package demux_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
	"github.com/stubbedev/lys/lib/mediatype"
)

var (
	asfWMV3 = demuxtest.ASFStream{Number: 2, FourCC: "WMV3", Width: 320, Height: 240, Extra: []byte("\x4f\xf9\x0a\x01")}
	asfWMA2 = demuxtest.ASFStream{Number: 1, Wave: 0x161, Rate: 44100, Channels: 2, BlockAlign: 100, Extra: []byte("extra")}
)

// asfFilm is two seconds of frames of sizes of all kinds at 25 a second,
// one in ten a key, with sound every 100 ms.
func asfFilm() []demuxtest.ASFObject {
	var objects []demuxtest.ASFObject
	for i := range 50 {
		at := time.Duration(i) * 40 * msec
		if at%(100*msec) < 40*msec {
			objects = append(objects, demuxtest.ASFObject{Stream: 1, Time: at, Key: true, Data: fmt.Appendf(nil, "%-100d", i)})
		}
		objects = append(objects, demuxtest.ASFObject{Stream: 2, Time: at, Key: i%10 == 0, Data: fmt.Appendf(nil, "%-*d", 20+i*i, i)})
	}
	return objects
}

// asfVideo is the frames of asfFilm alone.
func asfVideo() []demuxtest.ASFObject {
	return slices.DeleteFunc(asfFilm(), func(o demuxtest.ASFObject) bool { return o.Stream != asfWMV3.Number })
}

// asfData is where the packets of the ASF file b start.
func asfData(b []byte) int {
	const fixed = 50
	return bytes.Index(b, demuxtest.ASFGUID("75B22636-668E-11CF-A6D9-00AA0062CE6C")) + fixed
}

// asfPackets is objects as packets: those of stream 1 of track sound, those
// of 2 of the other.
func asfPackets(objects []demuxtest.ASFObject, sound int) []wantPacket {
	want := make([]wantPacket, len(objects))
	for i, o := range objects {
		track := sound
		if o.Stream == 2 {
			track = 1 - sound
		}
		want[i] = wantPacket{track, o.Time, o.Key, string(o.Data)}
	}
	return want
}

// A recording of a stream offered at several bitrates lists them all: the
// ones that were sent come first, and the rest stay listed.
func TestASFStreamsThatWereSentComeFirst(t *testing.T) {
	other := asfWMV3
	other.Number, other.Width, other.Height = 3, 160, 120
	f := openFLVOrASF(t, demuxtest.ASF([]demuxtest.ASFStream{other, asfWMV3, asfWMA2}, asfFilm(), demuxtest.ASFOptions{PacketSize: 700}))
	var widths []int
	for i, tr := range f.Tracks() {
		if tr.Index != i {
			t.Errorf("track %d has index %d", i, tr.Index)
		}
		widths = append(widths, tr.Width)
	}
	if !slices.Equal(widths, []int{320, 0, 160}) {
		t.Errorf("tracks of widths %v", widths)
	}
	checkPackets(t, f, asfPackets(asfFilm(), 1))
}

// Objects in several payloads and packets, several in one packet or many in
// one payload come back whole at their times, less the preroll or from a
// broadcast's start, and a seek lands on the last key object before its
// time, with or without an index.
func TestReadsASF(t *testing.T) {
	nested := asfWMV3
	nested.Nested = true
	objects := asfFilm()
	for _, c := range []struct {
		name    string
		streams []demuxtest.ASFStream
		sound   int
		o       demuxtest.ASFOptions
	}{
		{"in small packets", []demuxtest.ASFStream{asfWMA2, asfWMV3}, 0, demuxtest.ASFOptions{PacketSize: 300, Preroll: 3100 * msec}},
		{"in large packets", []demuxtest.ASFStream{asfWMV3, asfWMA2}, 1, demuxtest.ASFOptions{PacketSize: 8000, Preroll: 5 * time.Second}},
		{"with an index", []demuxtest.ASFStream{asfWMA2, asfWMV3}, 0, demuxtest.ASFOptions{PacketSize: 500, Preroll: time.Second, Index: 500 * msec}},
		{"in compressed payloads", []demuxtest.ASFStream{asfWMA2, asfWMV3}, 0, demuxtest.ASFOptions{PacketSize: 1000, Compressed: true}},
		{"broadcast", []demuxtest.ASFStream{asfWMA2, asfWMV3}, 0, demuxtest.ASFOptions{PacketSize: 700, Preroll: time.Second, Offset: 3 * time.Hour, Broadcast: true}},
		{"with nested stream properties", []demuxtest.ASFStream{asfWMA2, nested}, 0, demuxtest.ASFOptions{PacketSize: 700}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := openFLVOrASF(t, demuxtest.ASF(c.streams, objects, c.o))
			want := asfPackets(objects, c.sound)
			checkPackets(t, f, want)
			if d := f.Duration(); d != 1960*msec {
				t.Errorf("the file lasts %v", d)
			}
			video := f.Tracks()[1-c.sound]
			if video.Codec != demux.VC1 || video.CodecName != "WMV3" || video.Width != 320 || video.Height != 240 || string(video.Config) != "\x4f\xf9\x0a\x01" {
				t.Errorf("video %+v", video)
			}
			if sound := f.Tracks()[c.sound]; sound.CodecName != "Windows Media Audio 2" || sound.SampleRate != 44100 || sound.Channels != 2 || string(sound.Config) != "extra" {
				t.Errorf("sound %+v", sound)
			}
			for _, s := range []struct {
				at  time.Duration
				key int
			}{{1300 * msec, 30}, {400 * msec, 10}, {399 * msec, 0}, {0, 0}, {-time.Second, 0}, {time.Hour, 40}, {1599 * msec, 30}, {1600 * msec, 40}} {
				if err := f.Seek(s.at); err != nil {
					t.Fatal(err)
				}
				from := time.Duration(s.key) * 40 * msec
				var rest []wantPacket
				for _, p := range want {
					if p.pts >= from {
						rest = append(rest, p)
					}
				}
				checkPackets(t, f, rest)
			}
		})
	}
}

// An index that leads elsewhere, past the file's packets or nowhere before
// the time does not mislead a seek.
func TestASFSeeksPastABrokenIndex(t *testing.T) {
	b := demuxtest.ASF([]demuxtest.ASFStream{asfWMV3}, asfFilm(), demuxtest.ASFOptions{PacketSize: 500, Index: 500 * msec})
	entries := b[len(b)-4*6:]
	for i := range 4 {
		binary.LittleEndian.PutUint32(entries[i*6:], []uint32{0xffffffff, 40, 60, 1 << 20}[i])
	}
	f := openFLVOrASF(t, b)
	for i := range 4 {
		at := time.Duration(i)*500*msec + 10*msec
		if err := f.Seek(at); err != nil {
			t.Fatal(err)
		}
		if p, err := f.ReadPacket(); err != nil || !p.Key || p.PTS != at.Truncate(400*msec) {
			t.Errorf("a seek to %v landed at %v: %v", at, p.PTS, err)
		}
	}
}

// An object that misses a packet is passed over, the ones around it not.
func TestASFLosesOnlyTheObjectsOfALostPacket(t *testing.T) {
	const size, lost = 300, 1
	objects := []demuxtest.ASFObject{
		{Stream: 2, Key: true, Data: []byte("first")},
		{Stream: 2, Time: 40 * msec, Data: bytes.Repeat([]byte("x"), 900)},
		{Stream: 2, Time: 80 * msec, Data: []byte("last")},
	}
	b := demuxtest.ASF([]demuxtest.ASFStream{asfWMV3}, objects, demuxtest.ASFOptions{PacketSize: size, Broadcast: true})
	n := asfData(b)
	b = append(b[:n+lost*size:n+lost*size], b[n+(lost+1)*size:]...)
	checkPackets(t, openFLVOrASF(t, b), []wantPacket{{0, 0, true, "first"}, {0, 80 * msec, false, "last"}})
}

func asfSpreadFile(tag uint16) (b, sound []byte) {
	s := demuxtest.ASFStream{Number: 1, Wave: tag, Rate: 8000, Channels: 1, BlockAlign: 32, Spread: 4, SpreadPacket: 160}
	sound = make([]byte, 4*4*160)
	for i := range sound {
		sound[i] = byte(i*7 + i>>8)
	}
	var objects []demuxtest.ASFObject
	for i := range 4 {
		objects = append(objects, demuxtest.ASFObject{Stream: 1, Time: time.Duration(i) * 80 * msec, Key: true, Data: sound[i*640 : (i+1)*640]})
	}
	return demuxtest.ASF([]demuxtest.ASFStream{s}, objects, demuxtest.ASFOptions{PacketSize: 400}), sound
}

// Sound spread over several packets comes back in its own order, the order
// FFmpeg puts it in.
func TestASFSpreadSound(t *testing.T) {
	b, sound := asfSpreadFile(0x161)
	var got []byte
	for _, p := range packets(t, openFLVOrASF(t, b)) {
		got = append(got, p.Data...)
	}
	if !bytes.Equal(got, sound) {
		t.Error("the sound is not in its order")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	path := filepath.Join(t.TempDir(), "spread.wma")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(ffmpeg, "-nostdin", "-v", "error", "-i", path, "-map", "0", "-c", "copy", "-f", "data", "-")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	theirs, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v: %s", err, stderr.Bytes())
	}
	if !bytes.Equal(theirs, got) {
		t.Error("FFmpeg reads the sound in another order")
	}
}

// Every codec an ASF file names is a track a decoder reads or one named for
// people.
func TestASFCodecs(t *testing.T) {
	const heaac = "\x00\x00\x29\x00\x00\x00\x00\x00\x00\x00\x00\x00"
	video := func(fourcc, extra string) demuxtest.ASFStream {
		return demuxtest.ASFStream{Number: 1, FourCC: fourcc, Width: 32, Height: 16, Extra: []byte(extra)}
	}
	sound := func(tag uint16, align int, extra string) demuxtest.ASFStream {
		return demuxtest.ASFStream{Number: 1, Wave: tag, Rate: 48000, Channels: 2, BlockAlign: align, Extra: []byte(extra)}
	}
	for _, c := range []struct {
		s      demuxtest.ASFStream
		codec  demux.Codec
		name   string
		config string
	}{
		{video("WVC1", "\x29\x00\x00\x01\x0f\xc0\x00\x00\x01\x0e\x12"), demux.VC1, "WVC1", "\x00\x00\x01\x0f\xc0\x00\x00\x01\x0e\x12"},
		{video("wmv3", "conf"), demux.VC1, "WMV3", "conf"},
		{video("WMVA", ""), demux.Unknown, "Windows Media Video 9 Advanced Profile, beta", ""},
		{video("WMV1", ""), demux.MSMPEG4, "WMV1", ""},
		{video("WMV2", "conf"), demux.MSMPEG4, "WMV2", "conf"},
		{video("MP43", ""), demux.MSMPEG4, "MP43", ""},
		{video("MP42", ""), demux.MSMPEG4, "MP42", ""},
		{video("MPG4", ""), demux.MSMPEG4, "MPG4", ""},
		{video("WVP2", ""), demux.Unknown, "Windows Media Video Image", ""},
		{video("MSS2", ""), demux.Unknown, "Windows Media Screen", ""},
		{video("MP4S", "\x00\x00\x01conf"), demux.MPEG4, "MP4S", "\x00\x00\x01conf"},
		{video("XVID", "junk"), demux.MPEG4, "XVID", ""},
		{video("M4S2", ""), demux.MPEG4, "M4S2", ""},
		{video("mp4v", ""), demux.MPEG4, "mp4v", ""},
		{video("H264", "\x01conf"), demux.H264, "H264", "\x01conf"},
		{video("MJPG", ""), demux.MJPEG, "MJPG", ""},
		{video("dvsd", ""), demux.DV, "dvsd", ""},
		{video("Q\x00\x01!", ""), demux.Unknown, `ASF "Q\x00\x01!"`, ""},
		{sound(0x0001, 4, ""), demux.PCM, "WAVE format 0x0001", ""},
		{sound(0x0050, 1, ""), demux.MP2, "WAVE format 0x0050", ""},
		{sound(0x0055, 1, "conf"), demux.MP3, "WAVE format 0x0055", "conf"},
		{sound(0x2000, 1, ""), demux.AC3, "WAVE format 0x2000", ""},
		{sound(0x00ff, 4, "\x11\x90"), demux.AAC, "WAVE format 0x00ff", "\x11\x90"},
		{sound(0x1610, 4, heaac+"\x11\x90"), demux.AAC, "WAVE format 0x1610", "\x11\x90"},
		{sound(0x1610, 4, "\x01"+heaac[1:]+"\x11\x90"), demux.Unknown, "AAC in a stream of its own framing", "\x01" + heaac[1:] + "\x11\x90"},
		{sound(0x0160, 4, "conf"), demux.WMA1, "Windows Media Audio 1", "conf"},
		{sound(0x0162, 4, ""), demux.WMAPro, "Windows Media Audio Pro", ""},
		{sound(0x0163, 4, ""), demux.WMALossless, "Windows Media Audio Lossless", ""},
		{sound(0x000a, 4, ""), demux.WMAVoice, "Windows Media Audio Voice", ""},
		{sound(0x0042, 4, ""), demux.Unknown, "WAVE format 0x0042", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := openFLVOrASF(t, demuxtest.ASF([]demuxtest.ASFStream{c.s}, []demuxtest.ASFObject{{Stream: 1, Key: true, Data: []byte("data")}}, demuxtest.ASFOptions{PacketSize: 200}))
			tr := f.Tracks()[0]
			if tr.Codec != c.codec || tr.CodecName != c.name || string(tr.Config) != c.config {
				t.Errorf("track %+v", tr)
			}
			if tr.Kind == demux.Video && (tr.Width != 32 || tr.Height != 16) || tr.Kind == demux.Audio && (tr.SampleRate != 48000 || tr.Channels != 2) {
				t.Errorf("track %+v", tr)
			}
			if wma := tr.Codec >= demux.WMA1 && tr.Codec <= demux.WMAVoice; wma != (tr.Wave.BlockAlign == c.s.BlockAlign && wma) {
				t.Errorf("framing %+v", tr.Wave)
			}
			if (tr.Sample == lpcm.S16LE) != (tr.Codec == demux.PCM) {
				t.Errorf("samples %v", tr.Sample)
			}
			checkPackets(t, f, []wantPacket{{0, 0, true, "data"}})
		})
	}
}

// The content description, the attributes and their pictures are the file's
// tags and cover, the pixel shape the video's aspect.
func TestASFMetadata(t *testing.T) {
	number := func(n uint32) []byte { return binary.LittleEndian.AppendUint32(nil, n) }
	attributes := demuxtest.ASFAttributes(
		demuxtest.ASFAttribute{Name: "WM/AlbumTitle", Value: demuxtest.ASFText("Clips")},
		demuxtest.ASFAttribute{Name: "Title", Value: demuxtest.ASFText("another")},
		demuxtest.ASFAttribute{Name: "WM/Picture", Type: 1, Value: demuxtest.ASFPicture(4, mediatype.PNG, []byte("back"))},
		demuxtest.ASFAttribute{Name: "WM/Picture", Type: 1, Value: demuxtest.ASFPicture(3, "-->", []byte("http://example.com"))},
		demuxtest.ASFAttribute{Name: "WM/Picture", Type: 1, Value: demuxtest.ASFPicture(3, mediatype.PNG, []byte("front"))},
		demuxtest.ASFAttribute{Name: "AspectRatioX", Type: 3, Value: number(4)},
		demuxtest.ASFAttribute{Name: "AspectRatioY", Type: 3, Value: number(3)},
	)
	f := openFLVOrASF(t, demuxtest.ASF([]demuxtest.ASFStream{asfWMV3}, asfFilm(), demuxtest.ASFOptions{PacketSize: 500, Title: "Clip", Author: "Søren", Objects: [][]byte{attributes}}))
	if want := (demux.Tags{Title: "Clip", Artist: "Søren", Album: "Clips"}); f.Tags() != want || string(f.Cover()) != "front" {
		t.Errorf("%+v with the cover %q", f.Tags(), f.Cover())
	}
	if tr := f.Tracks()[0]; tr.AspectX != 16 || tr.AspectY != 9 {
		t.Errorf("aspect %d:%d", tr.AspectX, tr.AspectY)
	}
	id3 := demuxtest.ASFAttributes(demuxtest.ASFAttribute{Name: "ID3", Type: 1, Value: demuxtest.ID3v2(demux.Tags{Title: "From ID3"})})
	f = openFLVOrASF(t, demuxtest.ASF([]demuxtest.ASFStream{asfWMV3}, asfFilm(), demuxtest.ASFOptions{PacketSize: 500, Objects: [][]byte{id3}}))
	if f.Tags().Title != "From ID3" {
		t.Errorf("%+v", f.Tags())
	}
}

// A protected file is refused as unsupported, and a damaged one as
// malformed.
func TestASFRefuses(t *testing.T) {
	file := func(o demuxtest.ASFOptions, streams ...demuxtest.ASFStream) []byte {
		o.PacketSize = 500
		return demuxtest.ASF(streams, asfVideo(), o)
	}
	whole := file(demuxtest.ASFOptions{}, asfWMV3)
	data := asfData(whole)
	changed := func(at int, with string) []byte {
		b := bytes.Clone(whole)
		copy(b[at:], with)
		return b
	}
	properties := bytes.Index(whole, demuxtest.ASFGUID("8CABDCA1-A947-11CF-8EE4-00C00C205365"))
	narrow := asfWMV3
	narrow.Width = 0
	silent := asfWMA2
	silent.Rate = 0
	for _, c := range []struct {
		name string
		b    []byte
		want error
	}{
		{"protected", file(demuxtest.ASFOptions{Objects: [][]byte{demuxtest.ASFHeaderObject(demuxtest.ASFContentEncryption, make([]byte, 16))}}, asfWMV3), errors.ErrUnsupported},
		{"no streams", file(demuxtest.ASFOptions{}), demux.ErrMalformed},
		{"a video without a width", file(demuxtest.ASFOptions{}, narrow), demux.ErrMalformed},
		{"sound without a rate", file(demuxtest.ASFOptions{}, silent), demux.ErrMalformed},
		{"attributes cut short", file(demuxtest.ASFOptions{Objects: [][]byte{demuxtest.ASFHeaderObject(demuxtest.ASFExtendedContent, []byte{9, 0})}}, asfWMV3), demux.ErrMalformed},
		{"a picture cut short", file(demuxtest.ASFOptions{Objects: [][]byte{demuxtest.ASFAttributes(demuxtest.ASFAttribute{Name: "WM/Picture", Type: 1, Value: []byte{3, 255, 255, 255, 255}})}}, asfWMV3), demux.ErrMalformed},
		{"a header past the file", changed(16, "\xff\xff\xff\xff\xff\xff\xff\xff"), demux.ErrMalformed},
		{"an object past the header", changed(30+16, "\xff\xff"), demux.ErrMalformed},
		{"packets of several sizes", changed(properties+24+68, "\x01"), demux.ErrMalformed},
		{"no data object", changed(data-50, "\x00"), demux.ErrMalformed},
		{"a packet of a reserved correction", changed(data, "\xe2"), demux.ErrMalformed},
		{"a packet of too much padding", changed(data+5, "\xff\xff"), demux.ErrMalformed},
		{"payloads without their lengths", changed(data+13, "\x01"), demux.ErrMalformed},
		{"replicated data of an odd size", changed(data+14+6, "\x03"), demux.ErrMalformed},
		{"a payload past its object", changed(data+14+7, "\x01"), demux.ErrMalformed},
		{"an object past every bound", changed(data+14+7, "\xff\xff\xff\xff"), demux.ErrMalformed},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := demux.Open(bytes.NewReader(c.b), int64(len(c.b)), t.Name())
			for err == nil {
				_, err = f.ReadPacket()
			}
			if !errors.Is(err, c.want) {
				t.Errorf("%v, want %v", err, c.want)
			}
		})
	}
	if _, err := demux.Open(bytes.NewReader(file(demuxtest.ASFOptions{Objects: [][]byte{demuxtest.ASFHeaderObject(demuxtest.ASFContentEncryption, make([]byte, 16))}}, asfWMV3)), int64(len(whole)), "a.wmv"); err == nil || !strings.Contains(err.Error(), "DRM") {
		t.Errorf("%v does not say the file is protected", err)
	}
}

// A file cut anywhere past its header reads up to the last whole packet.
func TestASFCutShort(t *testing.T) {
	const size = 500
	b := demuxtest.ASF([]demuxtest.ASFStream{asfWMV3}, asfFilm(), demuxtest.ASFOptions{PacketSize: size})
	whole := packets(t, openFLVOrASF(t, b))
	last := 0
	for n := asfData(b) + size; n <= len(b); n += 137 {
		got := packets(t, openFLVOrASF(t, b[:n]))
		if len(got) < last || len(got) > len(whole) {
			t.Fatalf("%d packets of %d bytes, %d of fewer", len(got), n, last)
		}
		last = len(got)
	}
	if last == 0 {
		t.Error("no packets")
	}
}

func FuzzOpenASF(f *testing.F) {
	for _, name := range []string{"asf-wmv2-wma2.wmv", "asf-h264-mp3.asf"} {
		b := fixture(f, name)
		f.Add(b)
		f.Add(b[:len(b)*2/3])
	}
	spread, _ := asfSpreadFile(0x161)
	f.Add(spread)
	f.Add(demuxtest.ASF([]demuxtest.ASFStream{asfWMA2, asfWMV3}, asfFilm()[:12], demuxtest.ASFOptions{PacketSize: 400, Compressed: true, Index: 100 * msec}))
	fuzzFLVOrASF(f)
}

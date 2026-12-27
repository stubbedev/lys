package demux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"os"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/dv"
	"github.com/stubbedev/lys/lib/media/dv/dvtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

const (
	dv25Sequences = 10
	dv25Bytes     = 120000
	dvSamples     = 1600
	dvLeast       = 1580
)

func dvPicture(t *testing.T, p *image.YCbCr, o dvtest.Options) []byte {
	t.Helper()
	frame, err := dvtest.Encode(p, o)
	if err != nil {
		t.Fatal(err)
	}
	return frame
}

// dv25 is a 16:9 frame of 525 lines whose sound, unless rate is 0, holds
// level throughout.
func dv25(t *testing.T, rate int, level int16) []byte {
	t.Helper()
	frame := dvPicture(t, image.NewYCbCr(image.Rect(0, 0, 720, 480), image.YCbCrSubsampleRatio411), dvtest.Options{Display: dvtest.Display16x9})
	if rate != 0 {
		dvtest.AddSound(frame, dv25Sequences, dvtest.Sound{Rate: rate, Least: dvLeast, Codes: levelled(level)})
	}
	return frame
}

func levelled(level int16) []int16 {
	codes := make([]int16, 2*dvSamples)
	for i := range codes {
		codes[i] = level
	}
	return codes
}

func rawDVSource(data []byte) *source {
	return &source{r: bytes.NewReader(data), size: int64(len(data))}
}

func openRawDVBytes(t *testing.T, data []byte) *rawDVFile {
	t.Helper()
	src := rawDVSource(data)
	if !isRawDV(src) {
		t.Fatal("not taken for raw DV")
	}
	f, err := openRawDV(src)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func rawDVPackets(t *testing.T, f *rawDVFile, selected ...bool) []Packet {
	t.Helper()
	var packets []Packet
	for {
		p, err := f.next(selected, nil)
		if errors.Is(err, io.EOF) {
			return packets
		}
		if err != nil {
			t.Fatal(err)
		}
		packets = append(packets, p)
	}
}

func TestRawDV(t *testing.T) {
	frames := [][]byte{dv25(t, 48000, 1), dv25(t, 0, 0), dv25(t, 48000, 3), dv25(t, 32000, 4)}
	data := append(bytes.Join(frames, nil), frames[0][:dv25Bytes-1]...)
	f := openRawDVBytes(t, data)
	const length = 133466666
	if len(f.tracks()) != 2 || f.duration() != length {
		t.Fatalf("%d tracks for %v", len(f.tracks()), f.duration())
	}
	if v := f.tracks()[0]; v.Kind != Video || v.Codec != DV || v.Width != 720 || v.Height != 480 || v.AspectX != 16 || v.AspectY != 9 || v.Duration != length {
		t.Errorf("video track %+v", v)
	}
	if a := f.tracks()[1]; a.Index != 1 || a.Kind != Audio || a.Codec != PCM || a.Sample != lpcm.S16LE || a.SampleRate != 48000 || a.Channels != 2 || a.Duration != length {
		t.Errorf("sound track %+v", a)
	}
	packets := rawDVPackets(t, f, true, true)
	if len(packets) != 2*len(frames) {
		t.Fatalf("%d packets, want %d", len(packets), 2*len(frames))
	}
	for i, p := range packets {
		n := i / 2
		if at := time.Duration(int64(n) * 1001 * int64(time.Second) / 30000); p.Track != i%2 || p.PTS != at || !p.Key {
			t.Errorf("packet %d: track %d at %v, key %v, want track %d at %v", i, p.Track, p.PTS, p.Key, i%2, at)
		}
		if p.Track == 0 {
			if !bytes.Equal(p.Data, frames[n]) {
				t.Errorf("frame %d is not the file's", n)
			}
			continue
		}
		level, samples := []int16{1, 0, 3, 0}[n], []int{1600, 1602, 1600, 1602}[n]
		if want, _ := binary.Append(nil, binary.LittleEndian, levelled(level)); len(p.Data) != 4*samples || !bytes.HasPrefix(append(p.Data, make([]byte, 8)...), want) {
			t.Errorf("the sound of frame %d is %d bytes from %x, want %d of level %d", n, len(p.Data), p.Data[:4], 4*samples, level)
		}
	}
}

func TestRawDVSoundThatStartsLate(t *testing.T) {
	f := openRawDVBytes(t, bytes.Join([][]byte{dv25(t, 0, 0), dv25(t, 48000, 5)}, nil))
	packets := rawDVPackets(t, f, false, true)
	if len(packets) != 2 || packets[0].Track != 1 || packets[0].Data[0] != 0 || packets[1].Data[0] != 5 {
		t.Errorf("%d packets of the sound", len(packets))
	}
	if silent := openRawDVBytes(t, dv25(t, 0, 0)); len(silent.tracks()) != 1 {
		t.Errorf("a file without sound has %d tracks", len(silent.tracks()))
	}
}

func TestRawDVSeek(t *testing.T) {
	const frames = 5
	f := openRawDVBytes(t, bytes.Repeat(dv25(t, 48000, 1), frames))
	for _, c := range []struct {
		at   time.Duration
		want int64
	}{
		{0, 0},
		{-time.Second, 0},
		{f.time(1) - 1, 0},
		{f.time(1), 1},
		{f.time(2), 2},
		{f.time(3) + time.Millisecond, 3},
		{time.Hour, frames - 1},
		{1<<63 - 1, frames - 1},
	} {
		if err := f.seek(0, c.at, nil); err != nil {
			t.Fatal(err)
		}
		packets := rawDVPackets(t, f, true, true)
		if len(packets) != int(2*(frames-c.want)) || packets[0].Track != 0 || packets[0].PTS != f.time(c.want) {
			t.Errorf("seek to %v: %d packets from %v, want frame %d", c.at, len(packets), packets[0].PTS, c.want)
		}
	}
}

// A 720-line DIF frame of four channels is one packet of two video
// frames, and its four pairs of sound a track each.
func TestRawDVOf720Lines(t *testing.T) {
	p := image.NewYCbCr(image.Rect(0, 0, 960, 720), image.YCbCrSubsampleRatio422)
	frame := append(dvPicture(t, p, dvtest.Options{}), dvPicture(t, p, dvtest.Options{SecondFrame: true})...)
	for c := range 4 {
		dvtest.AddSound(frame, dv25Sequences, dvtest.Sound{Channel: c, Rate: 48000, Least: dvLeast, Codes: levelled(int16(c + 1))})
	}
	f := openRawDVBytes(t, bytes.Repeat(frame, 2))
	packets := rawDVPackets(t, f, true, true, true, true, true)
	if len(f.tracks()) != 5 || len(packets) != 10 || f.duration() != 66733333 {
		t.Fatalf("%d tracks, %d packets for %v", len(f.tracks()), len(packets), f.duration())
	}
	if both, err := dv.AppendVideoFrames(nil, packets[0].Data); err != nil || len(both) != 2 {
		t.Errorf("a packet of %d video frames, %v", len(both), err)
	}
	for i, p := range packets {
		if p.Track != i%5 || p.Track > 0 && int(p.Data[0]) != p.Track {
			t.Errorf("packet %d: track %d, level %d", i, p.Track, p.Data[0])
		}
	}
}

func TestRawDVMalformed(t *testing.T) {
	frame := dv25(t, 48000, 1)
	for _, n := range []int{0, 12, dv.LeadBytes - 1} {
		if isRawDV(rawDVSource(frame[:n])) {
			t.Errorf("%d bytes taken for raw DV", n)
		}
	}
	if isRawDV(rawDVSource(make([]byte, dv25Bytes))) {
		t.Error("zeros taken for raw DV")
	}
	for _, n := range []int{dv.LeadBytes, dv25Bytes - 1} {
		if _, err := openRawDV(rawDVSource(frame[:n])); !errors.Is(err, ErrMalformed) {
			t.Errorf("a file of %d bytes: %v, want ErrMalformed", n, err)
		}
	}
	damaged := bytes.Repeat(frame, 3)
	clear(damaged[dv25Bytes : 2*dv25Bytes])
	if packets := rawDVPackets(t, openRawDVBytes(t, damaged), true, true); len(packets) != 6 || packets[3].Data[0] != 0 {
		t.Errorf("%d packets of a file with a cleared frame, want 6, the sound of it silent", len(packets))
	}
}

func TestRawDVMatchesFFprobe(t *testing.T) {
	requireFFmpeg(t)
	for _, c := range []struct{ name, size, rate, pixFmt string }{
		{"DV25 525", "720x480", "30000/1001", "yuv411p"},
		{"DV25 625", "720x576", "25", "yuv420p"},
		{"DVCPRO50 625", "720x576", "25", "yuv422p"},
		{"DVCPRO HD 1080-50i", "1440x1080", "25", "yuv422p"},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := ffmpegFile(t, t.TempDir(), "v.dv", false, "-t", "0.3", "-s", c.size, "-r", c.rate,
				"-pix_fmt", c.pixFmt, "-c:v", "dvvideo", "-ac", "2", "-ar", "48000")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want := ffprobePackets(t, path)
			f := openRawDVBytes(t, data)
			got := map[int]int{}
			for _, p := range rawDVPackets(t, f, true, true, true, true, true) {
				n := got[p.Track]
				got[p.Track]++
				if n >= len(want[p.Track]) {
					continue
				}
				w := want[p.Track][n]
				if d := p.PTS - w.pts; d.Abs() > time.Millisecond || len(p.Data) != w.size || p.Key != w.key {
					t.Errorf("track %d packet %d: %d bytes at %v, ffprobe %d at %v", p.Track, n, len(p.Data), p.PTS, w.size, w.pts)
				}
			}
			for track := range f.tracks() {
				if got[track] == 0 || got[track] != len(want[track]) {
					t.Errorf("track %d: %d packets, ffprobe %d", track, got[track], len(want[track]))
				}
			}
		})
	}
}

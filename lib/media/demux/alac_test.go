package demux_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/alac/alactest"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// alacStream is 2.5 packets of 4096 frames of a 96 kHz stereo stream,
// a rate past what an MP4 sample entry holds, its packets of distinct
// sizes.
func alacStream(t testing.TB) demuxtest.Packets {
	t.Helper()
	s := alactest.Stream{FrameLength: 4096, BitDepth: 24, Channels: 2, SampleRate: 96000}
	p := demuxtest.Packets{Cookie: alactest.Cookie(s), Rate: s.SampleRate, Channels: s.Channels, FramesPerPacket: s.FrameLength, Frames: 2*4096 + 2048, Tags: testTags}
	for i, n := range []int{4096, 4096, 2048} {
		samples := make([]int32, 2*n)
		for j := range samples {
			samples[j] = int32((j*(i+1)*7919)%4000 - 2000)
		}
		packet, err := alactest.Encode(s, alactest.Coding{Verbatim: i == 1, Order: 4, Coefs: []int16{1200, -300, 80, -10}, DenShift: 9, PBFactor: 4}, samples)
		if err != nil {
			t.Fatal(err)
		}
		p.Packets = append(p.Packets, packet)
	}
	return p
}

// An Apple Lossless stream in an M4A or CAF file is an ALAC track of
// its magic cookie, the rate and channels the cookie gives, lasting its
// frames, whose packets are the stream's keyframes at their frames'
// times, and which seeks to the packet holding the frame.
func TestReadsALAC(t *testing.T) {
	p := alacStream(t)
	packetTime := time.Duration(4096) * time.Second / 96000
	for name, data := range map[string][]byte{"M4A": demuxtest.ALACM4A(p), "CAF": demuxtest.ALACCAF(p)} {
		f := open(t, data, name)
		tr := f.Tracks()
		if len(tr) != 1 || tr[0].Kind != demux.Audio || tr[0].Codec != demux.ALAC || tr[0].CodecName != "alac" || tr[0].SampleRate != 96000 || tr[0].Channels != 2 || !bytes.Equal(tr[0].Config, p.Cookie) {
			t.Fatalf("%s: tracks %+v", name, tr)
		}
		if want := time.Duration(p.Frames) * time.Second / 96000; tr[0].Duration != want {
			t.Errorf("%s: duration %v, want %v", name, tr[0].Duration, want)
		}
		if f.Tags() != testTags {
			t.Errorf("%s: tags %+v", name, f.Tags())
		}
		all := packets(t, f)
		if len(all) != len(p.Packets) {
			t.Fatalf("%s: %d packets, want %d", name, len(all), len(p.Packets))
		}
		for i, got := range all {
			if want := time.Duration(i*4096) * time.Second / 96000; !bytes.Equal(got.Data, p.Packets[i]) || got.PTS != want || !got.Key {
				t.Errorf("%s: packet %d of %d bytes at %v (key %v), want the %d coded at %v", name, i, len(got.Data), got.PTS, got.Key, len(p.Packets[i]), want)
			}
		}
		at, err := f.Seek(packetTime + time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		next, err := f.ReadPacket()
		if err != nil || at != packetTime || next.PTS != packetTime || !bytes.Equal(next.Data, p.Packets[1]) {
			t.Errorf("%s: a seek into the second packet landed at %v on a packet at %v: %v", name, at, next.PTS, err)
		}
	}
}

// A CAF file's magic cookie after the frma and alac atoms Apple's
// older encoders put before it opens as well.
func TestACAFCookieInAtomsOpens(t *testing.T) {
	p := alacStream(t)
	p.Cookie = slices.Concat([]byte{0, 0, 0, 12, 'f', 'r', 'm', 'a', 'a', 'l', 'a', 'c', 0, 0, 0, 36, 'a', 'l', 'a', 'c', 0, 0, 0, 0}, p.Cookie)
	if tr := open(t, demuxtest.ALACCAF(p), "atoms").Tracks()[0]; tr.Codec != demux.ALAC || tr.SampleRate != 96000 || !bytes.Equal(tr.Config, p.Cookie) {
		t.Errorf("track %+v", tr)
	}
}

// A file of Apple Lossless whose magic cookie is cut short or asks for
// what no stream holds, a CAF file without its cookie or packet table,
// whose table counts more packets than it sizes, sizes a packet in more
// bytes than a size takes, places packets past its data chunk or counts
// more frames than its packets hold, fails with ErrMalformed.
func TestBrokenALACFails(t *testing.T) {
	p := alacStream(t)
	caf := demuxtest.ALACCAF(p)
	at := func(b []byte, id string) int { return bytes.Index(b, []byte(id)) + 12 }
	patched := func(b []byte, off int, v ...byte) []byte {
		b = bytes.Clone(b)
		copy(b[off:], v)
		return b
	}
	short := p
	short.Cookie = p.Cookie[:20]
	nineChannels := p
	nineChannels.Cookie = patched(p.Cookie, 9, 9)
	pakt := at(caf, "pakt")
	for name, b := range map[string][]byte{
		"an M4A cookie cut short":           demuxtest.ALACM4A(short),
		"an M4A cookie of nine channels":    demuxtest.ALACM4A(nineChannels),
		"a CAF cookie cut short":            demuxtest.ALACCAF(short),
		"a CAF file without its cookie":     patched(caf, at(caf, "kuki")-12, 'j', 'u', 'n', 'k'),
		"a CAF file without its table":      patched(caf, pakt-12, 'j', 'u', 'n', 'k'),
		"a table of more packets than held": patched(caf, pakt, 0, 0, 0, 0, 0, 0, 1, 0),
		"a size of five bytes":              patched(caf, pakt+24, 0xff, 0xff, 0xff, 0xff, 0x7f),
		"a packet past the data":            patched(caf, pakt+24, 0x8f, 0xff, 0x7f),
		"more frames than the packets hold": patched(caf, pakt+8, 0, 0, 0, 0, 0, 1, 0, 0),
		"negative priming":                  patched(caf, pakt+16, 0xff, 0xff, 0xff, 0xff),
	} {
		if _, err := demux.Open(bytes.NewReader(b), int64(len(b)), name); !errors.Is(err, demux.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
}

func FuzzOpenALAC(f *testing.F) {
	p := alacStream(f)
	p.Tags = testTags
	for _, b := range [][]byte{demuxtest.ALACCAF(p), demuxtest.ALACM4A(p)} {
		f.Add(b)
		f.Add(b[:len(b)*2/3])
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		file, err := demux.Open(bytes.NewReader(b), int64(len(b)), "fuzz")
		if err != nil {
			return
		}
		for range 100 {
			if _, err := file.ReadPacket(); err != nil {
				break
			}
		}
		if _, err := file.Seek(50 * time.Millisecond); err != nil {
			return
		}
		_, _ = file.ReadPacket()
	})
}

// An M4A file of packets all of a size, its stsz box giving that one
// size, reads every packet.
func TestAnMP4TrackOfOneSampleSizeReadsEverySample(t *testing.T) {
	s := alactest.Stream{FrameLength: 1024, BitDepth: 16, Channels: 1, SampleRate: 8000}
	p := demuxtest.Packets{Cookie: alactest.Cookie(s), Rate: s.SampleRate, Channels: 1, FramesPerPacket: s.FrameLength, Frames: 3 * 1024}
	for i := range 3 {
		samples := make([]int32, 1024)
		for j := range samples {
			samples[j] = int32((i + 1) * j % 300)
		}
		packet, err := alactest.Encode(s, alactest.Coding{Verbatim: true}, samples)
		if err != nil {
			t.Fatal(err)
		}
		p.Packets = append(p.Packets, packet)
	}
	f := open(t, demuxtest.ALACM4A(p), "fixed")
	got := packets(t, f)
	if len(got) != 3 {
		t.Fatalf("%d packets, want 3", len(got))
	}
	for i, g := range got {
		if !bytes.Equal(g.Data, p.Packets[i]) {
			t.Errorf("packet %d differs", i)
		}
	}
}

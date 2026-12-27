package demux_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/internal/nal"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

func ps(streams ...demuxtest.MPEGStream) []byte {
	return demuxtest.PS(streams, demuxtest.PSOptions{})
}

// substream is data as a DVD's private stream 1 carries it, a frame
// starting first bytes into it.
func substream(id byte, first int, data []byte) []byte {
	return append([]byte{id, 1, 0, byte(first + 1)}, data...)
}

func TestDVDSubstreams(t *testing.T) {
	ac3, eac3 := ac3Frame(1), eac3Frame(0, 0, 1)
	for _, c := range []struct {
		name    string
		id      byte
		data    []byte
		track   demux.Track
		packets int
	}{
		{"AC-3", 0x80, append(bytes.Clone(ac3), ac3...), demux.Track{Codec: demux.AC3, CodecName: "DVD substream 0x80", SampleRate: 48000, Channels: 1}, 4},
		{"E-AC-3", 0xc1, append(bytes.Clone(eac3), eac3...), demux.Track{Codec: demux.EAC3, CodecName: "DVD substream 0xc1", SampleRate: 48000, Channels: 2}, 4},
		{"DTS", 0x89, []byte{1, 2, 3}, demux.Track{CodecName: "DTS"}, 2},
		{"TrueHD", 0xb0, []byte{1, 2, 3}, demux.Track{CodecName: "TrueHD"}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			picture := sound(0, otherID, at(0, substream(0x20, 0, []byte("subpicture"))))
			f := openMPEG(t, ps(picture, sound(0, otherID, at(0, substream(c.id, 0, c.data)), at(5760, substream(c.id, 0, c.data)))))
			tracks := f.Tracks()
			if len(tracks) != 1 {
				t.Fatalf("tracks %+v", tracks)
			}
			tr := tracks[0]
			if tr.Kind != demux.Audio || tr.Codec != c.track.Codec || tr.CodecName != c.track.CodecName || tr.SampleRate != c.track.SampleRate || tr.Channels != c.track.Channels {
				t.Errorf("track %+v, want %+v", tr, c.track)
			}
			if got := packetsOf(t, f, 0); len(got) != c.packets || got[len(got)/2].PTS != 64*time.Millisecond {
				t.Errorf("%d packets at %v, want %d", len(got), times(got), c.packets)
			}
		})
	}
}

// DVD LPCM of 20 and 24 bits comes in groups of two samples a channel,
// their upper sixteen bits first; a packet may start in a group's
// middle, which its header points past.
func TestDVDLPCM(t *testing.T) {
	const samples = 8
	for _, c := range []struct {
		name     string
		depth    byte
		channels int
		sample   lpcm.Format
		group    []byte
		plain    []byte
	}{
		{"16 bits stereo", 0, 2, lpcm.S16BE, []byte{0x11, 0x12, 0x21, 0x22, 0x31, 0x32, 0x41, 0x42}, []byte{0x11, 0x12, 0x21, 0x22, 0x31, 0x32, 0x41, 0x42}},
		{"20 bits stereo", 1, 2, lpcm.S24BE, []byte{0x11, 0x12, 0x21, 0x22, 0x31, 0x32, 0x41, 0x42, 0x12, 0x34}, []byte{0x11, 0x12, 0x10, 0x21, 0x22, 0x20, 0x31, 0x32, 0x30, 0x41, 0x42, 0x40}},
		{"24 bits stereo", 2, 2, lpcm.S24BE, []byte{0x11, 0x12, 0x21, 0x22, 0x31, 0x32, 0x41, 0x42, 0x13, 0x23, 0x33, 0x43}, []byte{0x11, 0x12, 0x13, 0x21, 0x22, 0x23, 0x31, 0x32, 0x33, 0x41, 0x42, 0x43}},
		{"24 bits mono", 2, 1, lpcm.S24BE, []byte{0x11, 0x12, 0x21, 0x22, 0x13, 0x23}, []byte{0x11, 0x12, 0x13, 0x21, 0x22, 0x23}},
	} {
		t.Run(c.name, func(t *testing.T) {
			format := []byte{0, c.depth<<6 | byte(c.channels-1), 0x80}
			body := bytes.Repeat(c.group, samples/2)
			half := len(c.group) + 2
			// The pointer counts from its own second byte: the three of the
			// format are before the samples.
			first := at(0, substream(0xa0, 3, append(bytes.Clone(format), body[:half]...)))
			second := at(270, substream(0xa0, 3+len(c.group)-2, append(bytes.Clone(format), body[half:]...)))
			f := openMPEG(t, ps(sound(0, otherID, first, second)))
			tr := f.Tracks()[0]
			if tr.Codec != demux.PCM || tr.Sample != c.sample || tr.Channels != c.channels || tr.SampleRate != 48000 {
				t.Errorf("track %+v", tr)
			}
			var got []byte
			for _, p := range packetsOf(t, f, 0) {
				got = append(got, p.Data...)
			}
			if want := bytes.Repeat(c.plain, samples/2); !bytes.Equal(got, want) {
				t.Errorf("samples % x, want % x", got, want)
			}
		})
	}
}

func TestDamagedProgramStreams(t *testing.T) {
	const n = 30
	good := ps(mp2Stream(9000, n))
	pack := (len(good) - 4) / n
	if (len(good)-4)%n != 0 {
		t.Fatalf("%d bytes for %d packs", len(good), n)
	}
	twelfth := 12 * pack
	for _, c := range []struct {
		name   string
		damage func([]byte) []byte
		want   []int
	}{
		{"whole", func(b []byte) []byte { return b }, upTo(n)},
		{"zeros between packs", func(b []byte) []byte { return slices.Insert(b, twelfth, make([]byte, 300)...) }, upTo(n)},
		{"bytes between packs", func(b []byte) []byte { return slices.Insert(b, twelfth, bytes.Repeat([]byte{0, 0, 1, 9}, 100)...) }, upTo(n)},
		// The length of the packet it was of runs over the next pack.
		{"half a pack lost", func(b []byte) []byte { return slices.Delete(b, twelfth+40, twelfth+pack) }, upTo(n, 13)},
		{"a pack lost", func(b []byte) []byte { return slices.Delete(b, twelfth, twelfth+pack) }, upTo(n, 12)},
		{"an end code in the middle", func(b []byte) []byte { return slices.Insert(b, twelfth, 0, 0, 1, 0xb9) }, upTo(n)},
		{"cut short", func(b []byte) []byte { return b[:20*pack+60] }, upTo(20)},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := packetsOf(t, openMPEG(t, c.damage(bytes.Clone(good))), 0)
			if !slices.Equal(marksOf(got, 5), c.want) {
				t.Fatalf("frames %v, want %v", marksOf(got, 5), c.want)
			}
			for i, p := range got {
				if want := time.Duration(c.want[i]) * mp2Time; p.PTS != want {
					t.Errorf("frame %d is at %v, want %v", c.want[i], p.PTS, want)
				}
			}
		})
	}
}

// Without a map a program stream's video and sound are told by their
// bytes; with one, by their stream types.
func TestProgramStreamCodecs(t *testing.T) {
	sps, pps := interlacedH264()
	h264 := nal.AnnexB(sps, pps, h264Field(0x65, 0, 0, false), h264Field(0x61, 0, 1, true))
	adts := adtsFrame([]byte{1, 2, 3}, 2, 1, false)
	for _, c := range []struct {
		name  string
		kind  byte
		id    byte
		data  []byte
		codec demux.Codec
	}{
		{"H.264", typeH264, videoID, h264, demux.H264},
		{"MPEG-2 video", typeMPEG2, videoID, append(mpeg2Headers(false), mpeg2Picture(1, 0, wholeFrame, false)...), demux.MPEG2},
		{"ADTS", typeAAC, soundID, slices.Concat(adts, adts, adts), demux.AAC},
		{"Layer II", typeMP2, soundID, slices.Concat(mp2Frame(0), mp2Frame(1), mp2Frame(2)), demux.MP2},
	} {
		for _, o := range []demuxtest.PSOptions{{}, {Map: true}, {MPEG1: true}} {
			s := demuxtest.MPEGStream{Type: c.kind, ID: c.id, Packets: []demuxtest.PES{at(0, c.data), at(9000, c.data)}}
			f := openMPEG(t, demuxtest.PS([]demuxtest.MPEGStream{s}, o))
			if tr := f.Tracks(); len(tr) != 1 || tr[0].Codec != c.codec {
				t.Errorf("%s with %+v: tracks %+v", c.name, o, tr)
			}
		}
	}
	noise := bytes.Repeat([]byte{1, 2, 3, 4}, 100)
	f, err := openStream(ps(sound(0, videoID, at(0, noise)), mp2Stream(0, 4)))
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range f.Tracks() {
		if tr.Kind == demux.Video && tr.Codec != demux.Unknown {
			t.Errorf("noise is %+v", tr)
		}
	}
	if _, err := openStream(ps(sound(0, 0xbe, at(0, noise), at(0, noise), at(0, noise)))); !errors.Is(err, demux.ErrMalformed) {
		t.Errorf("a program stream of padding alone: %v", err)
	}
}

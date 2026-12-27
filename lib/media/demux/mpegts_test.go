package demux_test

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

const (
	tsPacket = 188
	// mp2Ticks is a frame of mp2Frame in ticks of 90 kHz.
	mp2Ticks = 2160
	mp2Time  = 24 * time.Millisecond
)

// mp2Frame is a mono 48 kHz Layer II frame of 32 kbit/s marked with n.
func mp2Frame(n int) []byte {
	b := make([]byte, 96)
	copy(b, []byte{0xff, 0xfd, 0x14, 0xc0, 0, byte(n)})
	return b
}

// ac3Frame is a mono 48 kHz AC-3 frame of 32 kbit/s marked with n.
func ac3Frame(n int) []byte {
	b := make([]byte, 128)
	copy(b, []byte{0x0b, 0x77, 0, 0, 0, 8 << 3, 1 << 5, byte(n)})
	return b
}

// eac3Frame is a stereo 48 kHz E-AC-3 frame of six blocks: an
// independent substream (kind 0) or one that depends on it (1).
func eac3Frame(kind, substream, n int) []byte {
	b := make([]byte, 64)
	copy(b, []byte{0x0b, 0x77, byte(kind<<6 | substream<<3), 64/2 - 1, 3<<4 | 2<<1, 16 << 3, byte(n)})
	return b
}

func sound(kind, id byte, packets ...demuxtest.PES) demuxtest.MPEGStream {
	return demuxtest.MPEGStream{Type: kind, ID: id, Packets: packets}
}

// mp2Stream is n frames of sound from the timestamp from on, one a PES
// packet.
func mp2Stream(from int64, n int) demuxtest.MPEGStream {
	s := sound(typeMP2, soundID)
	for i := range n {
		s.Packets = append(s.Packets, at(from+int64(i)*mp2Ticks, mp2Frame(i)))
	}
	return s
}

func ts(streams ...demuxtest.MPEGStream) []byte {
	return demuxtest.TS(streams, demuxtest.TSOptions{})
}

// marks are the marks of packets of mp2Frame and ac3Frame.
func marksOf(packets []demux.Packet, at int) []int {
	out := make([]int, len(packets))
	for i, p := range packets {
		out[i] = int(p.Data[at])
	}
	return out
}

func upTo(n int, without ...int) []int {
	var out []int
	for i := range n {
		if !slices.Contains(without, i) {
			out = append(out, i)
		}
	}
	return out
}

func TestTimestampsWrap(t *testing.T) {
	for name, from := range map[string]int64{
		"at zero":            0,
		"far from zero":      900000,
		"wrap between":       1<<33 - 5*mp2Ticks,
		"wrap in the middle": 1<<33 - 100,
	} {
		t.Run(name, func(t *testing.T) {
			f := openMPEG(t, ts(mp2Stream(from, 40)))
			if d := f.Duration(); d != 40*mp2Time {
				t.Errorf("%v long, want %v", d, 40*mp2Time)
			}
			for target := 39; target >= 0; target -= 3 {
				if err := f.Seek(time.Duration(target) * mp2Time); err != nil {
					t.Fatal(err)
				}
				got := packetsOf(t, f, 0)
				if len(got) != 40-target || got[0].PTS != time.Duration(target)*mp2Time || int(got[0].Data[5]) != target {
					t.Fatalf("seek to frame %d reads %d packets from %v", target, len(got), got[0].PTS)
				}
			}
		})
	}
}

// Frames that share a PES packet, or start in one and end in the next,
// take their times from the last timestamp and what came since.
func TestSoundFramesAcrossPackets(t *testing.T) {
	var b []byte
	for i := range 20 {
		b = append(b, mp2Frame(i)...)
	}
	var packets []demuxtest.PES
	for off := 0; off < len(b); off += 250 {
		p := unstamped(b[off:min(off+250, len(b))])
		if frame := (off + 95) / 96; off%1000 == 0 {
			p.PTS = 5000 + int64(frame)*mp2Ticks
		}
		packets = append(packets, p)
	}
	streams := []demuxtest.MPEGStream{sound(typeMP2, soundID, packets...)}
	for name, file := range map[string][]byte{
		"TS": ts(streams...), "PS": demuxtest.PS(streams, demuxtest.PSOptions{}), "MPEG-1 PS": demuxtest.PS(streams, demuxtest.PSOptions{MPEG1: true}),
	} {
		got := packetsOf(t, openMPEG(t, file), 0)
		if !slices.Equal(marksOf(got, 5), upTo(20)) {
			t.Fatalf("%s: frames %v", name, marksOf(got, 5))
		}
		for i, p := range got {
			if p.PTS != time.Duration(i)*mp2Time || p.Duration != mp2Time || !bytes.Equal(p.Data, mp2Frame(i)) {
				t.Errorf("%s: frame %d is at %v for %v", name, i, p.PTS, p.Duration)
			}
		}
	}
}

// packetsAt are the offsets of the transport packets of PID pid.
func packetsAt(b []byte, pid uint16) (offs []int) {
	for off := 0; off < len(b); off += tsPacket {
		if binary.BigEndian.Uint16(b[off+1:])&0x1fff == pid {
			offs = append(offs, off)
		}
	}
	return offs
}

func TestDamagedTransportStreams(t *testing.T) {
	const n = 30
	good := ts(mp2Stream(9000, n))
	at := packetsAt(good, 0x100)
	if len(at) != n {
		t.Fatalf("%d transport packets for %d frames", len(at), n)
	}
	twelfth := at[12]
	set := func(i int, bits byte) func([]byte) []byte {
		return func(b []byte) []byte {
			b[twelfth+i] |= bits
			return b
		}
	}
	null := append([]byte{0x47, 0x1f, 0xff, 0x10}, make([]byte, tsPacket-4)...)
	for _, c := range []struct {
		name   string
		damage func([]byte) []byte
		want   []int
	}{
		{"whole", func(b []byte) []byte { return b }, upTo(n)},
		{"a packet twice", func(b []byte) []byte { return slices.Insert(b, twelfth, b[twelfth:twelfth+tsPacket]...) }, upTo(n)},
		{"null packets", func(b []byte) []byte { return slices.Insert(b, twelfth, append(null, null...)...) }, upTo(n)},
		{"bytes between packets", func(b []byte) []byte { return slices.Insert(b, twelfth, bytes.Repeat([]byte{0x47, 1, 2}, 100)...) }, upTo(n)},
		// What is left takes the start of the packet after it along.
		{"half a packet lost", func(b []byte) []byte { return slices.Delete(b, twelfth+90, twelfth+tsPacket) }, upTo(n, 12, 13)},
		{"a packet lost", func(b []byte) []byte { return slices.Delete(b, twelfth, twelfth+tsPacket) }, upTo(n, 12)},
		{"a packet marked broken", set(1, 0x80), upTo(n, 12)},
		{"a packet scrambled", set(3, 0x80), upTo(n, 12)},
		// The tables are gone, and come again before the sixteenth frame.
		{"cut from the middle of a packet on", func(b []byte) []byte { return b[at[3]+50:] }, upTo(n, 0, 1, 2, 3)},
		{"cut short", func(b []byte) []byte { return b[:at[20]+100] }, upTo(20)},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := packetsOf(t, openMPEG(t, c.damage(bytes.Clone(good))), 0)
			if !slices.Equal(marksOf(got, 5), c.want) {
				t.Fatalf("frames %v, want %v", marksOf(got, 5), c.want)
			}
			for i, p := range got {
				if want := time.Duration(c.want[i]-c.want[0]) * mp2Time; p.PTS != want {
					t.Errorf("frame %d is at %v, want %v", c.want[i], p.PTS, want)
				}
			}
		})
	}
}

// split is a transport stream whose PES packets start in transport
// packets of n bytes of payload, so that their headers break over two.
func split(b []byte, pid uint16, n int) []byte {
	var out []byte
	count := byte(0)
	for off := 0; off < len(b); off += tsPacket {
		p := b[off : off+tsPacket]
		if binary.BigEndian.Uint16(p[1:])&0x1fff != pid {
			out = append(out, p...)
			continue
		}
		payload := p[4:]
		if p[3]&0x20 != 0 {
			payload = payload[1+payload[0]:]
		}
		for i, part := range [][]byte{payload[:n], payload[n:]} {
			start := byte(0)
			if i == 0 {
				start = p[1] & 0x40
			}
			out = append(out, 0x47, start|byte(pid>>8), byte(pid), 0x30|count)
			count = (count + 1) & 15
			pad := tsPacket - 5 - len(part)
			out = append(out, byte(pad))
			if pad > 0 {
				out = append(append(out, 0), bytes.Repeat([]byte{0xff}, pad-1)...)
			}
			out = append(out, part...)
		}
	}
	return out
}

func TestPESHeadersAcrossTransportPackets(t *testing.T) {
	good := ts(mp2Stream(9000, 10))
	for n := 1; n < 16; n++ {
		got := packetsOf(t, openMPEG(t, split(good, 0x100, n)), 0)
		if !slices.Equal(marksOf(got, 5), upTo(10)) || got[9].PTS != 9*mp2Time {
			t.Errorf("headers cut after %d bytes: frames %v", n, marksOf(got, 5))
		}
	}
}

// The tables may be longer than a transport packet and may list programs
// of no video or sound first.
func TestProgramTables(t *testing.T) {
	long := mp2Stream(0, 20)
	for range 3 {
		long.Descriptors = append(long.Descriptors, append([]byte{0x80, 200}, make([]byte, 200)...)...)
	}
	private := sound(0x06, otherID, at(0, []byte("data")))
	for name, o := range map[string]demuxtest.TSOptions{"one program": {}, "the last program": {Before: 3}, "a disc's": {Bluray: true, Before: 1}} {
		f := openMPEG(t, demuxtest.TS([]demuxtest.MPEGStream{private, long}, o))
		if tracks := f.Tracks(); len(tracks) != 2 || tracks[0].Kind != demux.Other || tracks[1].Codec != demux.MP2 {
			t.Fatalf("%s: tracks %+v", name, tracks)
		}
		if got := packetsOf(t, f, 1); !slices.Equal(marksOf(got, 5), upTo(20)) {
			t.Errorf("%s: frames %v", name, marksOf(got, 5))
		}
	}
}

// A recording that goes on with other PIDs keeps its tracks.
func TestStreamsMoveToOtherPIDs(t *testing.T) {
	ac3 := func(from int64) demuxtest.MPEGStream {
		s := sound(typeAC3, otherID)
		for i := range 20 {
			s.Packets = append(s.Packets, at(from+int64(i)*2880, ac3Frame(i)))
		}
		return s
	}
	b := append(ts(mp2Stream(0, 20), ac3(0)), ts(ac3(60000), mp2Stream(60000, 20))...)
	f := openMPEG(t, b)
	for i, mark := range []int{5, 7} {
		if err := f.Seek(0); err != nil {
			t.Fatal(err)
		}
		if got := marksOf(packetsOf(t, f, i), mark); !slices.Equal(got, append(upTo(20), upTo(20)...)) {
			t.Errorf("track %d reads frames %v", i, got)
		}
	}
}

func TestSoundInTransportStreams(t *testing.T) {
	stereo := eac3Frame(0, 0, 1)
	more := eac3Frame(1, 0, 2)
	aside := eac3Frame(0, 1, 3)
	mp3 := make([]byte, 96)
	copy(mp3, []byte{0xff, 0xfb, 0x14, 0xc0})
	for _, c := range []struct {
		name        string
		kind        byte
		descriptors []byte
		bluray      bool
		data        [][]byte
		track       demux.Track
		packets     [][]byte
	}{
		{"E-AC-3 with substreams", typeEAC3, nil, true, [][]byte{slices.Concat(stereo, more, aside), stereo, stereo}, demux.Track{Codec: demux.EAC3, SampleRate: 48000, Channels: 2}, [][]byte{slices.Concat(stereo, more, aside), stereo, stereo}},
		{"DVB AC-3", 0x06, []byte{0x6a, 1, 0}, false, [][]byte{ac3Frame(0), ac3Frame(1)}, demux.Track{Codec: demux.AC3, SampleRate: 48000, Channels: 1}, [][]byte{ac3Frame(0), ac3Frame(1)}},
		{"DVB E-AC-3", 0x06, []byte{0x7a, 1, 0}, false, [][]byte{stereo, stereo}, demux.Track{Codec: demux.EAC3, SampleRate: 48000, Channels: 2}, [][]byte{stereo, stereo}},
		{"Layer III", typeMP2, nil, false, [][]byte{mp3, mp3}, demux.Track{Codec: demux.MP3, SampleRate: 48000, Channels: 1}, [][]byte{mp3, mp3}},
		{"ADTS", typeAAC, nil, false, [][]byte{adtsFrame([]byte{1, 2, 3}, 2, 1, true), adtsFrame([]byte{4}, 2, 1, true)}, demux.Track{Codec: demux.AAC, SampleRate: 44100, Channels: 2, Config: []byte{0x12, 0x10}}, [][]byte{{1, 2, 3}, {4}}},
		{"LATM", 0x11, nil, false, [][]byte{{1}, {2}}, demux.Track{CodecName: "AAC in LATM"}, [][]byte{{1}, {2}}},
		{"DTS", typeDTS, nil, true, [][]byte{{1}, {2}}, demux.Track{CodecName: "DTS"}, [][]byte{{1}, {2}}},
		{"DVB DTS", 0x06, []byte{0x7b, 1, 0}, false, [][]byte{{1}, {2}}, demux.Track{CodecName: "DTS"}, [][]byte{{1}, {2}}},
		{"Opus", 0x06, []byte{5, 4, 'O', 'p', 'u', 's'}, false, [][]byte{{1}, {2}}, demux.Track{CodecName: "Opus in a transport stream"}, [][]byte{{1}, {2}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := sound(c.kind, otherID)
			s.Descriptors = c.descriptors
			for i, d := range c.data {
				s.Packets = append(s.Packets, at(int64(i)*2880, d))
			}
			f := openMPEG(t, demuxtest.TS([]demuxtest.MPEGStream{s}, demuxtest.TSOptions{Bluray: c.bluray}))
			tr := f.Tracks()[0]
			if tr.Kind != demux.Audio || tr.Codec != c.track.Codec || tr.SampleRate != c.track.SampleRate || tr.Channels != c.track.Channels || !bytes.Equal(tr.Config, c.track.Config) ||
				c.track.CodecName != "" && tr.CodecName != c.track.CodecName {
				t.Errorf("track %+v, want %+v", tr, c.track)
			}
			got := packetsOf(t, f, 0)
			if !slices.EqualFunc(got, c.packets, func(p demux.Packet, want []byte) bool { return bytes.Equal(p.Data, want) }) {
				t.Errorf("packets %+v", got)
			}
		})
	}
}

// numbered are samples of size bytes whose channels hold their number in
// order, one sample after another.
func numbered(order []byte, size, samples int) []byte {
	var out []byte
	for i := range samples {
		for _, c := range order {
			out = append(append(out, c), bytes.Repeat([]byte{byte(i)}, size-1)...)
		}
	}
	return out
}

// Blu-ray LPCM comes in the disc's channel order, with a silent channel
// after an odd number, and leaves in the order of the speakers.
func TestBlurayLPCM(t *testing.T) {
	const silent = 0xee
	for _, c := range []struct {
		name            string
		assignment      byte
		stored, ordered []byte
	}{
		{"mono", 1, []byte{0, silent}, []byte{0}},
		{"stereo", 3, []byte{0, 1}, []byte{0, 1}},
		{"3.0", 4, []byte{0, 1, 2, silent}, []byte{0, 1, 2}},
		// Left, right, centre, LFE and the two behind.
		{"5.1", 9, []byte{0, 1, 2, 4, 5, 3}, []byte{0, 1, 2, 3, 4, 5}},
		// Left, right, centre, LFE, the two behind, the two beside.
		{"7.1", 11, []byte{0, 1, 2, 6, 4, 5, 7, 3}, []byte{0, 1, 2, 3, 4, 5, 6, 7}},
	} {
		for _, depth := range []struct {
			code   byte
			size   int
			sample lpcm.Format
		}{{1, 2, lpcm.S16BE}, {2, 3, lpcm.S24BE}, {3, 3, lpcm.S24BE}} {
			const samples = 240
			body := numbered(c.stored, depth.size, samples)
			head := []byte{byte(len(body) >> 8), byte(len(body)), c.assignment<<4 | 1, depth.code << 6}
			s := sound(typeLPCM, otherID, at(0, head, body), at(450, head, body))
			f := openMPEG(t, demuxtest.TS([]demuxtest.MPEGStream{s}, demuxtest.TSOptions{Bluray: true}))
			if tr := f.Tracks()[0]; tr.Codec != demux.PCM || tr.Sample != depth.sample || tr.Channels != len(c.ordered) || tr.SampleRate != 48000 {
				t.Errorf("%s: track %+v", c.name, tr)
			}
			got := packetsOf(t, f, 0)
			if len(got) != 2 || !bytes.Equal(got[1].Data, numbered(c.ordered, depth.size, samples)) || got[1].PTS != 5*time.Millisecond || got[1].Duration != 5*time.Millisecond {
				t.Errorf("%s of %d bytes: %d packets", c.name, depth.size, len(got))
			}
		}
	}
}

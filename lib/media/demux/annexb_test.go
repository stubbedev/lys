package demux_test

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/internal/nal"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// The stream types the tests multiplex.
const (
	typeMPEG2 = 0x02
	typeMP2   = 0x03
	typeAAC   = 0x0f
	typeH264  = 0x1b
	typeLPCM  = 0x80
	typeAC3   = 0x81
	typeDTS   = 0x82
	typeEAC3  = 0x84
	typeVC1   = 0xea

	videoID = 0xe0
	soundID = 0xc0
	otherID = 0xbd
	// frame25 is a frame of 25 a second in ticks of 90 kHz.
	frame25 = 3600
)

func openStream(b []byte) (*demux.File, error) {
	return demux.Open(bytes.NewReader(b), int64(len(b)), "stream")
}

func openMPEG(t *testing.T, b []byte) *demux.File {
	t.Helper()
	f, err := openStream(b)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// packetsOf are the packets of a track read from where f is.
func packetsOf(t *testing.T, f *demux.File, track int) []demux.Packet {
	t.Helper()
	var out []demux.Packet
	for {
		p, err := f.ReadPacket()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		if p.Track == track {
			p.Data = bytes.Clone(p.Data)
			out = append(out, p)
		}
	}
}

func times(packets []demux.Packet) []time.Duration {
	out := make([]time.Duration, len(packets))
	for i, p := range packets {
		out[i] = p.PTS.Round(10 * time.Microsecond)
	}
	return out
}

func ms(v ...float64) []time.Duration {
	out := make([]time.Duration, len(v))
	for i, m := range v {
		out[i] = time.Duration(m * float64(time.Millisecond)).Round(10 * time.Microsecond)
	}
	return out
}

func video(kind byte, packets ...demuxtest.PES) demuxtest.MPEGStream {
	return demuxtest.MPEGStream{Type: kind, ID: videoID, Packets: packets}
}

// unstamped is b in a PES packet without timestamps.
func unstamped(b []byte) demuxtest.PES {
	return demuxtest.PES{Data: b, PTS: demuxtest.NoStamp, DTS: demuxtest.NoStamp}
}

func at(pts int64, b ...[]byte) demuxtest.PES {
	return demuxtest.PES{Data: slices.Concat(b...), PTS: pts, DTS: demuxtest.NoStamp}
}

// interlacedH264 is the SPS and PPS of a 64x64 stream of fields at 25
// frames a second, their order counted in four bits.
func interlacedH264() (sps, pps []byte) {
	var w nal.Writer
	w.U(8, 77)
	w.U(8, 0)
	w.U(8, 30)
	// The set's ID, frame_num in four bits, an order count in four.
	for _, v := range []uint32{0, 0, 0, 0, 1} {
		w.UE(v)
	}
	w.Flag(false)
	w.UE(3)
	w.UE(1)
	w.Flag(false)
	w.Flag(false)
	w.Flag(true)
	w.Flag(false)
	w.Flag(true)
	// The usability information: a 16:11 sample, BT.601 colours and the
	// field rate.
	w.Flag(true)
	w.U(8, 4)
	w.Flag(false)
	w.Flag(true)
	w.U(3, 5)
	w.Flag(true)
	w.Flag(true)
	w.U(8, 5)
	w.U(8, 6)
	w.U(8, 6)
	w.Flag(false)
	w.Flag(true)
	w.U(32, 1)
	w.U(32, 50)
	w.Flag(true)
	w.U(4, 0)
	w.Trailing()
	sps = w.Unit(0x67)
	w.Reset()
	w.UE(0)
	w.UE(0)
	w.U(2, 0)
	w.UE(0)
	w.UE(0)
	w.UE(0)
	w.U(3, 0)
	w.SE(0)
	w.SE(0)
	w.SE(0)
	w.U(3, 0)
	w.Trailing()
	return sps, w.Unit(0x68)
}

// h264Field is a slice of a field picture.
func h264Field(header byte, frame, order uint32, bottom bool) []byte {
	var w nal.Writer
	w.UE(0)
	w.UE(7)
	w.UE(0)
	w.U(4, frame)
	w.Flag(true)
	w.Flag(bottom)
	if header&31 == nal.H264NALIDR {
		w.UE(0)
	}
	w.U(4, order)
	w.U(32, 0x9abcdef1)
	w.U(32, 0x9abcdef1)
	w.Trailing()
	return w.Unit(header)
}

// The two fields of a frame are one packet, whatever delimits them, and
// the frames without timestamps present by their order counts, which
// wrap.
func TestH264FieldsAreOneFrame(t *testing.T) {
	sps, pps := interlacedH264()
	aud := []byte{9, 0xf0}
	var packets []demuxtest.PES
	var want [][]byte
	// Frames in decoding order by their place in display order.
	order := []uint32{0, 3, 1, 2, 6, 4, 5, 9, 7, 8, 12, 10, 11}
	for i, place := range order {
		header := byte(0x61)
		switch {
		case i == 0:
			header = 0x65
		case place%3 != 0:
			header = 0x01
		}
		top := h264Field(header, uint32(i)%16, 2*place%16, false)
		bottom := h264Field(header&^4, uint32(i)%16, (2*place+1)%16, true)
		first := nal.AnnexB(aud, top)
		if i == 0 {
			first = nal.AnnexB(aud, sps, pps, top)
		}
		p := unstamped(first)
		if i < 2 {
			p.PTS = 90000 + int64(place)*frame25
		}
		second := unstamped(nal.AnnexB(aud, bottom))
		if i < 2 {
			second.PTS = p.PTS + frame25/2
		}
		packets = append(packets, p, second)
		want = append(want, append(lengthPrefixed(top), lengthPrefixed(bottom)...))
	}
	want[0] = append(append(lengthPrefixed(sps), lengthPrefixed(pps)...), want[0]...)
	for name, b := range map[string][]byte{
		"TS": demuxtest.TS([]demuxtest.MPEGStream{video(typeH264, packets...)}, demuxtest.TSOptions{}),
		"PS": demuxtest.PS([]demuxtest.MPEGStream{video(typeH264, packets...)}, demuxtest.PSOptions{}),
	} {
		t.Run(name, func(t *testing.T) {
			f := openMPEG(t, b)
			tr := f.Tracks()[0]
			if tr.Codec != demux.H264 || tr.Width != 64 || tr.Height != 64 || tr.AspectX != 16 || tr.AspectY != 11 ||
				tr.ColorPrimaries != 5 || tr.TransferCharacteristics != 6 || tr.MatrixCoefficients != 6 || !tr.FullRange {
				t.Errorf("track %+v", tr)
			}
			got := packetsOf(t, f, 0)
			if len(got) != len(order) {
				t.Fatalf("%d packets for %d frames", len(got), len(order))
			}
			for i, p := range got {
				if d := time.Duration(order[i]) * 40 * time.Millisecond; p.PTS != d || p.Duration != 40*time.Millisecond || p.Key != (i == 0) {
					t.Errorf("frame %d is at %v for %v (key %v), want %v", i, p.PTS, p.Duration, p.Key, d)
				}
				if !bytes.Equal(p.Data, want[i]) {
					t.Errorf("frame %d is % x, want % x", i, p.Data, want[i])
				}
			}
		})
	}
}

func lengthPrefixed(unit []byte) []byte {
	return append([]byte{0, 0, byte(len(unit) >> 8), byte(len(unit))}, unit...)
}

// mpeg2Headers are a sequence header of 720x576 at 25 frames a second,
// 16:9, with its extension, and a GOP header.
func mpeg2Headers(progressive bool) []byte {
	b := []byte{0, 0, 1, 0xb3, 0x2d, 0x02, 0x40, 0x33, 0xff, 0xff, 0xe0, 0x18, 0, 0, 1, 0xb5, 0x14, 0x82, 0, 1, 0, 0}
	if progressive {
		b[17] |= 8
	}
	return append(b, 0, 0, 1, 0xb8, 0, 8, 0, 0)
}

// The structures of an MPEG-2 picture.
const (
	topField = 1 + iota
	bottomField
	wholeFrame
)

// mpeg2Picture is a coded picture: its type (1 is I), its temporal
// reference, its structure, and whether its first field repeats.
func mpeg2Picture(kind, reference, structure int, repeats bool) []byte {
	b := []byte{0, 0, 1, 0, byte(reference >> 2), byte(reference<<6 | kind<<3 | 7), 0xff, 0xf8, 0, 0, 1, 0xb5, 0x8f, 0xff, 0xf0 | byte(structure), 0x80, 0}
	if repeats {
		b[15] |= 2
	}
	return append(b, 0, 0, 1, 1, 0x12, 0x34, byte(reference), 0x56)
}

func TestMPEG2PicturesAndTheirTimes(t *testing.T) {
	const i, p, b = 1, 2, 3
	head := mpeg2Headers(false)
	for _, c := range []struct {
		name    string
		packets []demuxtest.PES
		times   []time.Duration
		length  []time.Duration
		keys    int
	}{
		{"two fields are one packet", []demuxtest.PES{
			at(9000, head, mpeg2Picture(i, 0, topField, false), mpeg2Picture(p, 0, bottomField, false)),
			at(9000+frame25, mpeg2Picture(p, 1, topField, false)), unstamped(mpeg2Picture(p, 1, bottomField, false)),
			at(9000+2*frame25, mpeg2Picture(b, 2, topField, false), mpeg2Picture(b, 2, bottomField, false)),
		}, ms(0, 40, 80), ms(40, 40, 40), 1},
		{"references time pictures across groups", []demuxtest.PES{
			at(9000, head, mpeg2Picture(i, 0, wholeFrame, false)),
			unstamped(slices.Concat(mpeg2Picture(p, 3, wholeFrame, false), mpeg2Picture(b, 1, wholeFrame, false), mpeg2Picture(b, 2, wholeFrame, false))),
			unstamped(slices.Concat(head, mpeg2Picture(i, 2, wholeFrame, false), mpeg2Picture(b, 0, wholeFrame, false), mpeg2Picture(b, 1, wholeFrame, false))),
		}, ms(0, 120, 40, 80, 240, 160, 200), ms(40, 40, 40, 40, 40, 40, 40), 2},
		{"a repeated field is half a frame", []demuxtest.PES{
			at(9000, head, mpeg2Picture(i, 0, wholeFrame, true)), at(9000+frame25*3/2, mpeg2Picture(p, 1, wholeFrame, false)),
		}, ms(0, 60), ms(60, 40), 1},
		{"a repeated frame is one or two", []demuxtest.PES{
			at(9000, mpeg2Headers(true), mpeg2Picture(i, 0, wholeFrame, true)),
		}, ms(0), ms(120), 1},
		{"an I picture without a sequence header is no keyframe", []demuxtest.PES{
			at(9000, head, mpeg2Picture(i, 0, wholeFrame, false)), at(9000+frame25, mpeg2Picture(i, 1, wholeFrame, false)),
		}, ms(0, 40), ms(40, 40), 1},
		{"pictures before the first keyframe are left out", []demuxtest.PES{
			at(9000, mpeg2Picture(p, 4, wholeFrame, false)), at(9000+frame25, head, mpeg2Picture(i, 0, wholeFrame, false)),
		}, ms(0), ms(40), 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			for name, file := range map[string][]byte{
				"TS":              demuxtest.TS([]demuxtest.MPEGStream{video(typeMPEG2, c.packets...)}, demuxtest.TSOptions{}),
				"PS":              demuxtest.PS([]demuxtest.MPEGStream{video(typeMPEG2, c.packets...)}, demuxtest.PSOptions{}),
				"MPEG-1 PS":       demuxtest.PS([]demuxtest.MPEGStream{video(typeMPEG2, c.packets...)}, demuxtest.PSOptions{MPEG1: true}),
				"PS with its map": demuxtest.PS([]demuxtest.MPEGStream{video(typeMPEG2, c.packets...)}, demuxtest.PSOptions{Map: true}),
			} {
				f := openMPEG(t, file)
				if tr := f.Tracks()[0]; tr.Codec != demux.MPEG2 || tr.Width != 720 || tr.Height != 576 || tr.AspectX != 16 || tr.AspectY != 9 {
					t.Errorf("%s: track %+v", name, tr)
				}
				got := packetsOf(t, f, 0)
				var lengths []time.Duration
				keys := 0
				for _, p := range got {
					lengths = append(lengths, p.Duration)
					if p.Key {
						keys++
					}
				}
				if !slices.Equal(times(got), c.times) || !slices.Equal(lengths, c.length) || keys != c.keys {
					t.Errorf("%s: pictures at %v for %v, %d keyframes; want %v, %v, %d", name, times(got), lengths, keys, c.times, c.length, c.keys)
				}
			}
		})
	}
}

// vc1Headers are the sequence header of a 320x240 stream at 24000/1001
// frames a second, its samples 5:4 and its colours BT.709, and an entry
// point header.
func vc1Headers() (sequence, entry []byte) {
	var w nal.Writer
	w.U(2, 3)
	w.U(3, 2)
	w.U(2, 1)
	w.U(9, 0)
	w.U(12, 159)
	w.U(12, 119)
	w.U(6, 2)
	w.Flag(true)
	w.U(28, 319<<14|239)
	w.Flag(true)
	w.U(4, 15)
	w.U(16, 4<<8|3)
	w.Flag(true)
	w.Flag(false)
	w.U(12, 1<<4|2)
	w.Flag(true)
	w.U(24, 0x010101)
	w.Flag(false)
	w.Trailing()
	sequence = w.Unit(0, 0, 1, 0x0f)
	w.Reset()
	w.U(16, 0x1100)
	w.Trailing()
	return sequence, w.Unit(0, 0, 1, 0x0e)
}

func TestVC1InTransportStreams(t *testing.T) {
	sequence, entry := vc1Headers()
	key := slices.Concat(sequence, entry, []byte{0, 0, 1, 0x0d, 0xc1, 2, 3})
	inter := []byte{0, 0, 1, 0x0d, 1, 2, 3}
	private := video(0x06, at(9000, key), at(9000+3754, inter), at(9000+7508, key))
	private.Descriptors = append([]byte{5, 4}, "VC-1"...)
	listed := private
	listed.Type, listed.Descriptors = typeVC1, nil
	for name, s := range map[string]demuxtest.MPEGStream{"stream type": listed, "registration": private} {
		t.Run(name, func(t *testing.T) {
			f := openMPEG(t, demuxtest.TS([]demuxtest.MPEGStream{s}, demuxtest.TSOptions{}))
			tr := f.Tracks()[0]
			if tr.Codec != demux.VC1 || tr.CodecName != "WVC1" || !bytes.Equal(tr.Config, append(bytes.Clone(sequence), entry...)) ||
				tr.Width != 320 || tr.Height != 240 || tr.AspectX != 5 || tr.AspectY != 3 || tr.ColorPrimaries != 1 || tr.TransferCharacteristics != 1 || tr.MatrixCoefficients != 1 {
				t.Errorf("track %+v", tr)
			}
			got := packetsOf(t, f, 0)
			if len(got) != 3 || !got[0].Key || got[1].Key || !got[2].Key || !bytes.Equal(got[0].Data, key) || !bytes.Equal(got[1].Data, inter) {
				t.Errorf("packets %+v", got)
			}
			if d := got[0].Duration.Round(time.Microsecond); d != 41708*time.Microsecond {
				t.Errorf("a frame lasts %v", d)
			}
		})
	}
}

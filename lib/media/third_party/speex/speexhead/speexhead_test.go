// SPDX-License-Identifier: BSD-3-Clause

package speexhead_test

import (
	"encoding/binary"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/media/third_party/speex/speexhead"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// field is a number of the header, by its offset.
type field struct {
	offset int
	value  int32
}

const (
	version      = 28
	sampleRate   = 36
	mode         = 40
	bitstream    = 44
	channels     = 48
	packetFrames = 64
	extraHeaders = 68
)

// header is that of a wideband stereo stream with some fields changed.
func header(changes ...field) []byte {
	b := make([]byte, speexhead.HeaderSize)
	copy(b, "Speex   1.2.1")
	for _, f := range append([]field{{version, 1}, {sampleRate, 16000}, {mode, 1}, {bitstream, 4}, {channels, 2}, {packetFrames, 3}}, changes...) {
		binary.LittleEndian.PutUint32(b[f.offset:], uint32(f.value))
	}
	return b
}

func TestParseHeader(t *testing.T) {
	stereo := speexhead.Header{Mode: speexhead.Wideband, SampleRate: 16000, Channels: 2, PacketFrames: 3}
	with := func(change func(h *speexhead.Header)) speexhead.Header {
		h := stereo
		change(&h)
		return h
	}
	for _, c := range []struct {
		name   string
		header []byte
		want   speexhead.Header
		err    error
	}{
		{"whole", header(), stereo, nil},
		{"with more after it", append(header(), 1, 2, 3), stereo, nil},
		{"without its number of frames", header(field{packetFrames, 0}), with(func(h *speexhead.Header) { h.PacketFrames = 1 }), nil},
		{"without channels", header(field{channels, 0}), with(func(h *speexhead.Header) { h.Channels = 1 }), nil},
		{"of too many channels", header(field{channels, 6}), stereo, nil},
		{"of another rate", header(field{sampleRate, 11025}), with(func(h *speexhead.Header) { h.SampleRate = 11025 }), nil},
		{"with extra headers", header(field{extraHeaders, 2}), with(func(h *speexhead.Header) { h.ExtraHeaders = 2 }), nil},
		{"empty", nil, speexhead.Header{}, speexhead.ErrInvalid},
		{"cut short", header()[:79], speexhead.Header{}, speexhead.ErrInvalid},
		{"of another codec", append([]byte("OpusHead"), header()[8:]...), speexhead.Header{}, speexhead.ErrInvalid},
		{"of no mode", header(field{mode, 3}), speexhead.Header{}, speexhead.ErrInvalid},
		{"of a negative mode", header(field{mode, -1}), speexhead.Header{}, speexhead.ErrInvalid},
		{"without a rate", header(field{sampleRate, 0}), speexhead.Header{}, speexhead.ErrInvalid},
		{"of huge packets", header(field{packetFrames, 1 << 20}), speexhead.Header{}, speexhead.ErrInvalid},
		{"of fewer than no extra headers", header(field{extraHeaders, -1}), speexhead.Header{}, speexhead.ErrInvalid},
		{"of a later version", header(field{version, 2}), speexhead.Header{}, errors.ErrUnsupported},
		{"of an earlier bitstream", header(field{bitstream, 3}), speexhead.Header{}, errors.ErrUnsupported},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := speexhead.ParseHeader(c.header)
			if got != c.want || !errors.Is(err, c.err) {
				t.Errorf("ParseHeader = %+v, %v; want %+v, %v", got, err, c.want, c.err)
			}
		})
	}
}

func TestPacketSamples(t *testing.T) {
	// A silent narrowband frame is five bits, and a wideband layer of silence
	// the four bits 1000.
	for _, c := range []struct {
		name   string
		header speexhead.Header
		packet []byte
		want   int
	}{
		{"no packet", speexhead.Flash(), nil, 0},
		{"a silent frame and a terminator", speexhead.Flash(), []byte{0b00000_011}, 320},
		{"two layers of silence", speexhead.Flash(), []byte{0b00000_100, 0b0_0111111}, 320},
		{"three frames without a header", speexhead.Flash(), []byte{0, 0}, 3 * 320},
		{"fewer than the header says", speexhead.Header{Mode: speexhead.Narrowband, PacketFrames: 4}, []byte{0, 0b00_01111_1}, 2 * 160},
		{"more than the header says", speexhead.Header{Mode: speexhead.UltraWideband, PacketFrames: 2}, make([]byte, 20), 2 * 640},
		{"a frame and one cut short", speexhead.Flash(), []byte{0b00000_000, 0b11_000000}, 320},
	} {
		if got := c.header.PacketSamples(c.packet); got != c.want {
			t.Errorf("%s: %d samples, want %d", c.name, got, c.want)
		}
	}
}

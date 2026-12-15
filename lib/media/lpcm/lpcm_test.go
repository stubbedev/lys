package lpcm

import (
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// Each coding decodes to the 16 most significant bits of its integers,
// floats scaled from full scale 1 and clipped, and G.711 as the
// standard's tables expand it.
func TestDecodesEveryCoding(t *testing.T) {
	for _, c := range []struct {
		format Format
		in     []byte
		want   []int16
	}{
		{U8, []byte{0x00, 0x80, 0xff, 0x81}, []int16{-32768, 0, 32512, 256}},
		{S8, []byte{0x80, 0x00, 0x7f, 0xff}, []int16{-32768, 0, 32512, -256}},
		{S16LE, []byte{0x34, 0x12, 0x00, 0x80}, []int16{0x1234, -32768}},
		{S16BE, []byte{0x12, 0x34, 0x7f, 0xff}, []int16{0x1234, 32767}},
		{S24LE, []byte{0xff, 0x34, 0x12, 0x00, 0x00, 0x80}, []int16{0x1234, -32768}},
		{S24BE, []byte{0x12, 0x34, 0xff, 0xff, 0xff, 0xff}, []int16{0x1234, -1}},
		{S32LE, []byte{0xff, 0xff, 0x34, 0x12}, []int16{0x1234}},
		{S32BE, []byte{0x80, 0x00, 0x00, 0x01}, []int16{-32768}},
		{F32LE, []byte{0x00, 0x00, 0x00, 0x3f, 0x00, 0x00, 0x80, 0xbf, 0x00, 0x00, 0x00, 0x40}, []int16{16384, -32768, 32767}},
		{F32BE, []byte{0xbe, 0x80, 0x00, 0x00, 0x7f, 0xc0, 0x00, 0x00}, []int16{-8192, 0}},
		{F64LE, []byte{0, 0, 0, 0, 0, 0, 0xe0, 0x3f, 0, 0, 0, 0, 0, 0, 0xf0, 0x7f}, []int16{16384, 32767}},
		{F64BE, []byte{0xc0, 0x24, 0, 0, 0, 0, 0, 0, 0x3f, 0x10, 0, 0, 0, 0, 0, 0}, []int16{-32768, 2}},
		{ULaw, []byte{0xff, 0x7f, 0x00, 0x80, 0xf0, 0x70}, []int16{0, 0, -32124, 32124, 120, -120}},
		{ALaw, []byte{0xd5, 0x55, 0xaa, 0x2a, 0xd4, 0x54}, []int16{8, -8, 32256, -32256, 24, -24}},
	} {
		t.Run(c.format.String(), func(t *testing.T) {
			d, err := NewDecoder(c.format, 1)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.Decode([]int16{7}, c.in)
			if err != nil {
				t.Fatal(err)
			}
			if want := append([]int16{7}, c.want...); !slices.Equal(got, want) {
				t.Errorf("decoded %v, want %v", got, want)
			}
		})
	}
}

// Every μ-law and A-law byte expands to a value of its sign, the
// magnitudes rising with the byte's code within each sign.
func TestG711ExpandsMonotonically(t *testing.T) {
	for _, c := range []struct {
		format   Format
		positive func(code byte) byte
	}{
		{ULaw, func(code byte) byte { return 0xff - code }},
		{ALaw, func(code byte) byte { return (0x80 | code) ^ 0x55 }},
	} {
		d, err := NewDecoder(c.format, 1)
		if err != nil {
			t.Fatal(err)
		}
		last := int16(-1)
		for code := range byte(0x80) {
			b := c.positive(code)
			out, err := d.Decode(nil, []byte{b, b ^ 0x80})
			if err != nil {
				t.Fatal(err)
			}
			if out[0] <= last || out[1] != -out[0] {
				t.Fatalf("%v code %d: %v after %d, want a rising magnitude and its negation", c.format, code, out, last)
			}
			last = out[0]
		}
	}
}

func TestStereoFramesInterleave(t *testing.T) {
	d, err := NewDecoder(S16LE, 2)
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Decode(nil, []byte{1, 0, 2, 0, 3, 0, 4, 0})
	if err != nil || !slices.Equal(got, []int16{1, 2, 3, 4}) || d.Channels() != 2 {
		t.Errorf("decoded %v, %v", got, err)
	}
}

// A packet that does not end on a frame decodes nothing and fails with
// ErrPartialFrame.
func TestAPartialFrameFails(t *testing.T) {
	d, err := NewDecoder(S24BE, 2)
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Decode([]int16{9}, make([]byte, 6*3+4))
	if !errors.Is(err, ErrPartialFrame) || !slices.Equal(got, []int16{9}) {
		t.Errorf("a packet of three frames and part of a fourth: %v, %v, want ErrPartialFrame and nothing decoded", got, err)
	}
}

func TestNewDecoderRejectsWhatItCannotDecode(t *testing.T) {
	for _, c := range []struct {
		format   Format
		channels int
	}{{0, 1}, {IMA4 + 1, 1}, {S16LE, 0}, {S16LE, -2}} {
		if _, err := NewDecoder(c.format, c.channels); err == nil {
			t.Errorf("a decoder of %v in %d channels", c.format, c.channels)
		}
	}
	if Format(0).Size() != 0 || Format(0).Valid() || Format(200).String() != "Format(200)" {
		t.Error("an invalid coding has a size, is valid or has a name")
	}
}

func ima4Block(hdr uint16, fill byte) []byte {
	b := make([]byte, 34)
	b[0], b[1] = byte(hdr>>8), byte(hdr)
	for i := range b[2:] {
		b[2+i] = fill
	}
	return b
}

// IMA4 decodes 34-byte blocks of a channel's initial predictor and
// step index and 64 nibbles low first to 64 samples, one block after
// another per channel, interleaved.
func TestIMA4DecodesPackets(t *testing.T) {
	packet := []byte{
		0x00, 0x00, 0x77, 0x77, 0x77, 0x77, 0x85, 0x00, 0x08, 0x88, 0x80, 0x00, 0x08, 0x88, 0x00, 0x88, 0x80,
		0x00, 0x08, 0x88, 0x00, 0x88, 0x00, 0x88, 0x00, 0x88, 0x00, 0x88, 0x00, 0x88, 0x00, 0x88, 0x00, 0x88,
	}
	want := []int16{
		11, 41, 104, 240, 533, 1164, 2521, 5431, 10004, 9396, 9949, 10452, 9995, 10410, 10032, 9689,
		10001, 9717, 9975, 10209, 9996, 10190, 10014, 9854, 9999, 10131, 10011, 9902, 10001, 9911, 9993, 10067,
		9999, 10060, 10004, 9953, 9999, 10041, 10003, 9969, 10000, 10028, 10002, 9979, 10000, 10019, 10002, 9986,
		10000, 10013, 10001, 9990, 10000, 10009, 10001, 9994, 10000, 10006, 10001, 9996, 10000, 10004, 10001, 9998,
	}
	d, err := NewDecoder(IMA4, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Decode([]int16{7}, packet)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, append([]int16{7}, want...)) {
		t.Errorf("decoded %v, want %v", got, append([]int16{7}, want...))
	}
}

// IMA4 carries a channel's predictor and step index across packets,
// keeping the exact predictor when the header names the same step
// index and its truncated predictor is near.
func TestIMA4CarriesStateAcrossPackets(t *testing.T) {
	first := []byte{
		0x00, 0x00, 0x77, 0x77, 0x77, 0x77, 0x85, 0x00, 0x08, 0x88, 0x80, 0x00, 0x08, 0x88, 0x00, 0x88, 0x80,
		0x00, 0x08, 0x88, 0x00, 0x88, 0x00, 0x88, 0x00, 0x88, 0x00, 0x88, 0x00, 0x88, 0x00, 0x88, 0x00, 0x88,
	}
	second := []byte{
		0x27, 0x0d, 0x80, 0x80, 0x80, 0x00, 0x08, 0x08, 0x08, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	}
	d, err := NewDecoder(IMA4, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Decode(nil, first)
	if err != nil {
		t.Fatal(err)
	}
	if got[63] != 9998 {
		t.Fatalf("first packet ends at %d, want 9998", got[63])
	}
	got, err = d.Decode(got, second)
	if err != nil {
		t.Fatal(err)
	}
	if got[64] != 10001 {
		t.Errorf("second packet starts at %d, want 10001 from the predictor the first left", got[64])
	}
	d.Reset()
	got, err = d.Decode(nil, second)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 64 || got[0] != 9987 {
		t.Errorf("after Reset the second packet is %d samples starting at %d, want 64 starting at 9987", len(got), got[0])
	}
}

// A stereo IMA4 packet holds each channel's 34-byte block in turn
// and interleaves their samples.
func TestIMA4InterleavesChannels(t *testing.T) {
	d, err := NewDecoder(IMA4, 2)
	if err != nil {
		t.Fatal(err)
	}
	packet := append(ima4Block(0x1400, 0), ima4Block(0xec00, 0)...)
	got, err := d.Decode(nil, packet)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 128 {
		t.Fatalf("decoded %d samples, want 128", len(got))
	}
	for i := range 64 {
		if got[2*i] != 5120 || got[2*i+1] != -5120 {
			t.Fatalf("frame %d is %d, %d, want 5120, -5120", i, got[2*i], got[2*i+1])
		}
	}
}

// An IMA4 packet of part of a block or naming a step index past the
// table fails without decoding anything.
func TestIMA4RejectsBrokenPackets(t *testing.T) {
	for name, c := range map[string]struct {
		packet []byte
		want   error
	}{
		"partial block":  {ima4Block(0, 0)[:33], ErrPartialFrame},
		"bad step index": {ima4Block(89, 0), ErrInvalidPacket},
		"max step index": {ima4Block(0x007f, 0), ErrInvalidPacket},
	} {
		d, err := NewDecoder(IMA4, 1)
		if err != nil {
			t.Fatal(err)
		}
		got, err := d.Decode([]int16{9}, c.packet)
		if !errors.Is(err, c.want) || !slices.Equal(got, []int16{9}) {
			t.Errorf("%s: %v, %v, want %v and nothing decoded", name, got, err, c.want)
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(uint8(S24LE), uint8(2), []byte{1, 2, 3, 4, 5, 6})
	f.Add(uint8(F64BE), uint8(1), []byte{0x7f, 0xf8, 0, 0, 0, 0, 0, 1})
	f.Fuzz(func(t *testing.T, format, channels uint8, b []byte) {
		d, err := NewDecoder(Format(format), int(channels))
		if err != nil {
			return
		}
		out, err := d.Decode(nil, b)
		if err == nil && len(out)*Format(format).Size() != len(b) {
			t.Errorf("%d bytes of %v decoded to %d samples", len(b), Format(format), len(out))
		}
	})
}

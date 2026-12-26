package alac

import (
	"encoding/binary"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/media/alac/alactest"
	"github.com/stubbedev/lys/lib/media/internal/alacconfig"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// signal is n frames of channels at depth bits: a tone of each channel's
// own pitch at a quarter of full scale, noise of noiseBits bits over it,
// and from silenceFrom on, silence.
func signal(n, channels, depth int, noiseBits uint, silenceFrom int, seed uint64) []int32 {
	rng := rand.New(rand.NewPCG(seed, 1))
	full := math.Ldexp(1, depth-1)
	s := make([]int32, n*channels)
	for j := range n {
		for ch := range channels {
			if j >= silenceFrom {
				continue
			}
			v := 0.25 * full * math.Sin(2*math.Pi*float64(j)*float64(220+110*ch)/44100)
			if noiseBits > 0 {
				v += float64(int64(rng.Uint64()>>(64-noiseBits)) - 1<<(noiseBits-1))
			}
			s[j*channels+ch] = int32(max(-full, min(math.Round(v), full-1)))
		}
	}
	return s
}

func newDecoder(t testing.TB, s alactest.Stream) *Decoder {
	t.Helper()
	d, err := NewDecoder(alactest.Cookie(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func encode(t testing.TB, s alactest.Stream, c alactest.Coding, samples []int32) []byte {
	t.Helper()
	p, err := alactest.Encode(s, c, samples)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

var adaptive4 = alactest.Coding{Order: 4, Coefs: []int16{1200, -300, 80, -10}, DenShift: 9, PBFactor: 4}

// Every coding Apple's encoder writes decodes bit for bit at the
// stream's depth: escaped frames, compressed ones of each predictor
// order (none, the first-order shortcut, the adaptive orders the
// reference decoder unrolls and others), the first-order integration
// before the predictor, stereo mixing, bytes shifted out of 24 and
// 32-bit samples, residuals escaped from their Golomb code, runs of
// zeros up to and past the longest run, partial frames, fill and data
// stream elements, and every channel count.
func TestDecodesEveryCodingBitForBit(t *testing.T) {
	mono16 := alactest.Stream{FrameLength: 4096, BitDepth: 16, Channels: 1, SampleRate: 44100}
	stereo16 := alactest.Stream{FrameLength: 4096, BitDepth: 16, Channels: 2, SampleRate: 44100}
	stereo24 := alactest.Stream{FrameLength: 4096, BitDepth: 24, Channels: 2, SampleRate: 96000}
	for _, c := range []struct {
		name    string
		stream  alactest.Stream
		coding  alactest.Coding
		samples []int32
	}{
		{"escaped", mono16, alactest.Coding{Verbatim: true}, signal(4096, 1, 16, 8, 4096, 1)},
		{"order 0", mono16, alactest.Coding{DenShift: 9, PBFactor: 4}, signal(4096, 1, 16, 4, 4096, 2)},
		{"first order", mono16, alactest.Coding{Order: 31, DenShift: 9, PBFactor: 4}, signal(4096, 1, 16, 4, 4096, 3)},
		{"order 4", mono16, adaptive4, signal(4096, 1, 16, 4, 4096, 4)},
		{"order 8", mono16, alactest.Coding{Order: 8, Coefs: []int16{900, -200, 50, 10, -5, 3, -2, 1}, DenShift: 9, PBFactor: 4}, signal(4096, 1, 16, 4, 4096, 5)},
		{"order 12", mono16, alactest.Coding{Order: 12, Coefs: []int16{600, -100}, DenShift: 10, PBFactor: 2}, signal(4096, 1, 16, 4, 4096, 6)},
		{"integrated, order 4", mono16, alactest.Coding{Order: 4, Coefs: []int16{300, -50, 20, -5}, DenShift: 9, PBFactor: 4, FirstOrder: true}, signal(4096, 1, 16, 4, 4096, 7)},
		{"noise past the Golomb code", mono16, adaptive4, signal(4096, 1, 16, 16, 4096, 8)},
		{"runs of zeros", mono16, adaptive4, signal(4096, 1, 16, 2, 1000, 9)},
		{"the longest run", alactest.Stream{FrameLength: alacconfig.MaxFrameLength, BitDepth: 16, Channels: 1, SampleRate: 8000}, adaptive4, signal(alacconfig.MaxFrameLength, 1, 16, 2, 0, 10)},
		{"a partial frame", mono16, adaptive4, signal(1000, 1, 16, 4, 1000, 11)},
		{"fill and data", mono16, alactest.Coding{Order: 4, Coefs: []int16{1200, -300, 80, -10}, DenShift: 9, PBFactor: 4, Fill: 20, Data: 5}, signal(4096, 1, 16, 4, 4096, 12)},
		{"a pair unmixed", stereo16, adaptive4, signal(4096, 2, 16, 4, 4096, 13)},
		{"a pair mixed", stereo16, alactest.Coding{Order: 4, Coefs: []int16{1200, -300, 80, -10}, DenShift: 9, PBFactor: 4, MixBits: 2, MixRes: 3}, signal(4096, 2, 16, 4, 4096, 14)},
		{"a pair escaped", stereo16, alactest.Coding{Verbatim: true}, signal(4096, 2, 16, 4, 4096, 15)},
		{"20 bits", alactest.Stream{FrameLength: 4096, BitDepth: 20, Channels: 2, SampleRate: 48000}, alactest.Coding{Order: 4, Coefs: []int16{1200, -300, 80, -10}, DenShift: 9, PBFactor: 4, MixBits: 2, MixRes: 2}, signal(4096, 2, 20, 6, 4096, 16)},
		{"24 bits shifted, mixed", stereo24, alactest.Coding{Order: 8, Coefs: []int16{900, -200}, DenShift: 9, PBFactor: 4, MixBits: 2, MixRes: 2, ShiftBytes: 1}, signal(4096, 2, 24, 12, 4096, 17)},
		{"24 bits escaped", stereo24, alactest.Coding{Verbatim: true}, signal(4096, 2, 24, 12, 4096, 18)},
		{"32 bits shifted", alactest.Stream{FrameLength: 4096, BitDepth: 32, Channels: 1, SampleRate: 48000}, alactest.Coding{Order: 4, Coefs: []int16{1200, -300, 80, -10}, DenShift: 9, PBFactor: 4, ShiftBytes: 2}, signal(4096, 1, 32, 20, 4096, 19)},
		{"5.1", alactest.Stream{FrameLength: 4096, BitDepth: 16, Channels: 6, SampleRate: 48000}, alactest.Coding{Order: 4, Coefs: []int16{1200, -300, 80, -10}, DenShift: 9, PBFactor: 4, MixBits: 2, MixRes: 2}, signal(4096, 6, 16, 4, 4096, 20)},
		{"7.1", alactest.Stream{FrameLength: 4096, BitDepth: 24, Channels: 8, SampleRate: 48000}, alactest.Coding{Order: 4, Coefs: []int16{1200, -300, 80, -10}, DenShift: 9, PBFactor: 4, MixBits: 2, MixRes: 2, ShiftBytes: 1}, signal(4096, 8, 24, 10, 4096, 21)},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := newDecoder(t, c.stream)
			packet := encode(t, c.stream, c.coding, c.samples)
			n, err := d.decode(packet)
			if err != nil {
				t.Fatal(err)
			}
			got := d.out[:n*c.stream.Channels]
			if n != len(c.samples)/c.stream.Channels || !slices.Equal(got, c.samples) {
				i := firstDifference(got, c.samples)
				t.Fatalf("%d frames, sample %d of %d differs", n, i, len(c.samples))
			}
			pcm, err := d.Decode(nil, packet)
			if err != nil {
				t.Fatal(err)
			}
			for i, v := range c.samples {
				if want := int16(v >> (c.stream.BitDepth - 16)); pcm[i] != want {
					t.Fatalf("16-bit sample %d is %d, want %d", i, pcm[i], want)
				}
			}
		})
	}
}

// The longest run of zeros the coding holds, followed by more samples,
// ends with its bias reset: the zero after it is a value of its own and
// the samples after that decode as coded; and a value of 0xffff after a
// run, biased past the history's clamp, adapts the history unclamped,
// where one past 0xffff clamps it.
func TestTheCodingsEdgesDecodeBitForBit(t *testing.T) {
	order0 := alactest.Coding{DenShift: 9, PBFactor: 4}
	run := make([]int32, 1+maxZeroRun+3)
	run[len(run)-2], run[len(run)-1] = 300, -7
	clamp := []int32{0, 0, 0, 1 << 15, 9, -12, 0, 0, 1 << 15, 5, -3, 77, 0, 0, 0, 1 << 15, -1 << 15, 40}
	for _, c := range []struct {
		name    string
		stream  alactest.Stream
		samples []int32
	}{
		{"a run of 65535 and more", alactest.Stream{FrameLength: len(run), BitDepth: 16, Channels: 1, SampleRate: 8000}, run},
		{"the history's clamp", alactest.Stream{FrameLength: len(clamp), BitDepth: 24, Channels: 1, SampleRate: 8000}, clamp},
	} {
		d := newDecoder(t, c.stream)
		n, err := d.decode(encode(t, c.stream, order0, c.samples))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := d.out[:n]; !slices.Equal(got, c.samples) {
			i := firstDifference(got, c.samples)
			t.Errorf("%s: sample %d is %d, want %d", c.name, i, got[i], c.samples[i])
		}
	}
}

func firstDifference(a, b []int32) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

// bitString is the bytes of a string of '0' and '1', spaces ignored,
// padded with zeros to a whole byte.
func bitString(s string) []byte {
	s = strings.ReplaceAll(s, " ", "")
	b := make([]byte, (len(s)+7)/8)
	for i, c := range s {
		if c == '1' {
			b[i/8] |= 0x80 >> (i % 8)
		}
	}
	return b
}

// A packet assembled by hand, its residuals coded as Apple's ag_enc.c
// codes them step by step from the starting history of 10, decodes to
// the residuals 0, 1, -1 and 2 its predictor of order 0 passes through:
// k is 1 for each value, the runs of zeros between them empty, coded
// with k of 4, 2 and 2 as the history falls.
func TestAHandAssembledPacketDecodes(t *testing.T) {
	packet := bitString("000 0000 000000000000 1 00 0" +
		"00000000000000000000000000000100" +
		"00000000 00000000 0000 1001 100 00000" +
		"0 0000 10 00 0 00 1110" +
		"111")
	d := newDecoder(t, alactest.Stream{FrameLength: 4096, BitDepth: 16, Channels: 1, SampleRate: 44100})
	pcm, err := d.Decode(nil, packet)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int16{0, 1, -1, 2}; !slices.Equal(pcm, want) {
		t.Errorf("samples %v, want %v", pcm, want)
	}
}

// A packet cut short, of header bits set where none belong, of more
// channels than the stream, ending before its channels, holding a
// coupling element, a partial frame past the frame length, coefficients
// of no fractional bits, or more bytes shifted out than a sample holds,
// fails with ErrInvalidPacket.
func TestBrokenPacketsFail(t *testing.T) {
	mono := alactest.Stream{FrameLength: 4096, BitDepth: 16, Channels: 1, SampleRate: 44100}
	stereo := alactest.Stream{FrameLength: 4096, BitDepth: 16, Channels: 2, SampleRate: 44100}
	good := encode(t, mono, adaptive4, signal(4096, 1, 16, 4, 4096, 30))
	pair := encode(t, stereo, adaptive4, signal(4096, 2, 16, 4, 4096, 31))
	escaped := encode(t, mono, alactest.Coding{Verbatim: true}, signal(100, 1, 16, 4, 100, 32))
	partialHead := "000 0000 000000000000 1 00 0"
	for name, c := range map[string]struct {
		stream alactest.Stream
		packet []byte
	}{
		"cut in its residuals":       {mono, good[:len(good)/2]},
		"cut in its escaped samples": {mono, escaped[:len(escaped)-20]},
		"empty":                      {mono, nil},
		"unused header bits":         {mono, bitString("000 0000 000000010000 0 00 1")},
		"a pair in a mono stream":    {mono, pair},
		"its end after no channel":   {stereo, bitString("111")},
		"a coupling element":         {mono, bitString("010 0000")},
		"a program element":          {mono, bitString("101 0000")},
		"a frame past its length":    {mono, bitString(partialHead + "00000000000000000001000000000001")},
		"no fractional bits":         {mono, bitString(partialHead + "00000000000000000000000000000100" + "00000000 00000000 0000 0000 100 00001 0000000000000001")},
		"3 bytes shifted out":        {mono, bitString("000 0000 000000000000 0 11 0")},
		"a run past the frame":       {mono, bitString(partialHead + "00000000000000000000000000000010" + "00000000 00000000 0000 1001 100 00000" + "0 0111")},
	} {
		d := newDecoder(t, c.stream)
		if _, err := d.Decode(nil, c.packet); !errors.Is(err, ErrInvalidPacket) {
			t.Errorf("%s: %v, want ErrInvalidPacket", name, err)
		}
	}
}

// A magic cookie of 24 bytes, or after frma and alac atoms as a CAF
// file's kuki chunk holds it, opens a decoder of its rate and channels;
// one short of its config, of another compatible version, of a depth,
// channel count, frame length or Rice limit no stream has, or of no
// rate, fails with alacconfig.ErrInvalid.
func TestCookies(t *testing.T) {
	s := alactest.Stream{FrameLength: 4096, BitDepth: 24, Channels: 2, SampleRate: 96000}
	bare := alactest.Cookie(s)
	frma := append([]byte{0, 0, 0, 12, 'f', 'r', 'm', 'a', 'a', 'l', 'a', 'c'}, append([]byte{0, 0, 0, 36, 'a', 'l', 'a', 'c', 0, 0, 0, 0}, bare...)...)
	for name, cookie := range map[string][]byte{"bare": bare, "in atoms": frma, "with a layout after": append(bare, 0, 0, 0, 24, 'c', 'h', 'a', 'n')} {
		d, err := NewDecoder(cookie)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if d.SampleRate() != 96000 || d.Channels() != 2 {
			t.Errorf("%s: %d Hz, %d channels", name, d.SampleRate(), d.Channels())
		}
	}
	patched := func(at int, v ...byte) []byte {
		b := slices.Clone(bare)
		copy(b[at:], v)
		return b
	}
	for name, cookie := range map[string][]byte{
		"23 bytes":              bare[:23],
		"compatible version 1":  patched(4, 1),
		"18 bits":               patched(5, 18),
		"no channels":           patched(9, 0),
		"9 channels":            patched(9, 9),
		"frames of 0":           patched(0, 0, 0, 0, 0),
		"frames past the bound": patched(0, binary.BigEndian.AppendUint32(nil, alacconfig.MaxFrameLength+1)...),
		"a Rice limit of 0":     patched(8, 0),
		"no rate":               patched(20, 0, 0, 0, 0),
	} {
		if _, err := NewDecoder(cookie); !errors.Is(err, alacconfig.ErrInvalid) {
			t.Errorf("%s: %v, want alacconfig.ErrInvalid", name, err)
		}
	}
}

// Decoding a packet into room enough allocates nothing, and a decoder of
// the longest frames takes no more than its buffers.
func TestDecodingAllocatesNothing(t *testing.T) {
	if !testbuild.AllocBudgetsHold {
		t.Skip("allocation budgets do not hold in this build")
	}
	s := alactest.Stream{FrameLength: 4096, BitDepth: 24, Channels: 2, SampleRate: 48000}
	packet := encode(t, s, alactest.Coding{Order: 8, Coefs: []int16{900, -200}, DenShift: 9, PBFactor: 4, MixBits: 2, MixRes: 2, ShiftBytes: 1}, signal(4096, 2, 24, 12, 4096, 40))
	d := newDecoder(t, s)
	pcm := make([]int16, 0, 2*4096)
	if allocs := testbuild.AllocsPerRun(10, func() {
		var err error
		if pcm, err = d.Decode(pcm[:0], packet); err != nil {
			t.Fatal(err)
		}
	}); allocs != 0 {
		t.Errorf("%v allocations a packet, want none", allocs)
	}
	longest := alactest.Cookie(alactest.Stream{FrameLength: alacconfig.MaxFrameLength, BitDepth: 32, Channels: alacconfig.MaxChannels, SampleRate: 48000})
	a := testbuild.Allocated(func() {
		if _, err := NewDecoder(longest); err != nil {
			t.Fatal(err)
		}
	})
	if limit := uint64(alacconfig.MaxFrameLength * (4*(3+alacconfig.MaxChannels) + 2*2) * 5 / 4); a.Bytes > limit {
		t.Errorf("a decoder of the longest frames took %d bytes, past %d", a.Bytes, limit)
	}
}

func FuzzDecode(f *testing.F) {
	streams := []alactest.Stream{
		{FrameLength: 4096, BitDepth: 16, Channels: 1, SampleRate: 44100},
		{FrameLength: 4096, BitDepth: 24, Channels: 2, SampleRate: 96000},
	}
	f.Add(encode(f, streams[0], adaptive4, signal(4096, 1, 16, 4, 2000, 50)))
	f.Add(encode(f, streams[0], alactest.Coding{Verbatim: true, Fill: 3}, signal(64, 1, 16, 4, 64, 51)))
	f.Add(encode(f, streams[1], alactest.Coding{Order: 4, Coefs: []int16{1200, -300, 80, -10}, DenShift: 9, PBFactor: 4, MixBits: 2, MixRes: 2, ShiftBytes: 1, FirstOrder: true}, signal(500, 2, 24, 8, 500, 52)))
	f.Fuzz(func(t *testing.T, packet []byte) {
		for _, s := range streams {
			d := newDecoder(t, s)
			pcm, err := d.Decode(nil, packet)
			if err != nil {
				if !errors.Is(err, ErrInvalidPacket) {
					t.Fatalf("%v, want ErrInvalidPacket", err)
				}
				continue
			}
			if len(pcm)%s.Channels != 0 || len(pcm) > s.FrameLength*s.Channels {
				t.Fatalf("%d samples from a stream of %d channels, %d frames a packet", len(pcm), s.Channels, s.FrameLength)
			}
		}
	})
}

func BenchmarkDecode(b *testing.B) {
	s := alactest.Stream{FrameLength: 4096, BitDepth: 16, Channels: 2, SampleRate: 44100}
	packet := encode(b, s, alactest.Coding{Order: 8, Coefs: []int16{900, -200}, DenShift: 9, PBFactor: 4, MixBits: 2, MixRes: 2}, signal(4096, 2, 16, 6, 4096, 60))
	d := newDecoder(b, s)
	dst := make([]int16, 0, 2*4096)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := d.Decode(dst[:0], packet); err != nil {
			b.Fatal(err)
		}
	}
}

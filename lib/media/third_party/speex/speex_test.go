// SPDX-License-Identifier: BSD-3-Clause

package speex

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/media/internal/ogg"
	"github.com/stubbedev/lys/lib/media/third_party/speex/speexhead"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// stream is the packets of a stream and its header.
type stream struct {
	header  []byte
	packets [][]byte
	// first is the first page of sound of an Ogg file.
	first page
}

// page is what an Ogg page says of itself: its granule position, how many
// packets end in it and whether it is the last.
type page struct {
	granule int64
	packets int
	last    bool
}

// parseOgg reads the only stream of an Ogg file.
func parseOgg(b []byte) stream {
	var first page
	var packets [][]byte
	var packet []byte
	for len(b) > 0 {
		segments := int(b[ogg.HeaderSize-1])
		sizes := b[ogg.HeaderSize:][:segments]
		body := b[ogg.HeaderSize+segments:]
		before := len(packets)
		for _, size := range sizes {
			packet = append(packet, body[:size]...)
			body = body[size:]
			if size < 255 {
				packets, packet = append(packets, packet), nil
			}
		}
		if before == headerPackets {
			first = page{int64(binary.LittleEndian.Uint64(b[6:])), len(packets) - before, b[5]&ogg.EOS != 0}
		}
		b = body
	}
	return stream{packets[0], packets[headerPackets:], first}
}

// headerPackets is the header and the comments.
const headerPackets = 2

func (s stream) decoder(t testing.TB) *Decoder {
	t.Helper()
	d, err := NewDecoder(s.header)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func decodeAll(t testing.TB, d *Decoder, packets [][]byte) []int16 {
	t.Helper()
	var pcm []int16
	var err error
	for i, p := range packets {
		before := len(pcm)
		if pcm, err = d.Decode(pcm, p); err != nil {
			t.Fatalf("packet %d: %v", i, err)
		}
		if got, want := (len(pcm)-before)/d.Channels(), d.header.PacketSamples(p); got != want {
			t.Fatalf("packet %d gave %d samples, PacketSamples says %d", i, got, want)
		}
	}
	return pcm
}

// farthest is the most that got differs from want by, and where.
func farthest(got, want []int16) (most, at int) {
	for i, v := range want {
		if d := abs(int(got[i]) - int(v)); d > most {
			most, at = d, i
		}
	}
	return most, at
}

// fixtures are the streams whose samples are pinned: speexenc's in testdata and
// random ones, which are made anew.
func fixtures(t testing.TB) map[string]stream {
	t.Helper()
	names, err := filepath.Glob("testdata/*.spx")
	if err != nil || len(names) == 0 {
		t.Fatalf("no streams in testdata: %v", err)
	}
	streams := randomFixtures()
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		streams[strings.TrimSuffix(filepath.Base(name), ".spx")] = parseOgg(b)
	}
	return streams
}

func randomFixtures() map[string]stream {
	streams := map[string]stream{}
	for mode := speexhead.Narrowband; mode <= speexhead.UltraWideband; mode++ {
		for channels := 1; channels <= 2; channels++ {
			rng := rand.New(rand.NewPCG(uint64(mode), uint64(channels)))
			streams[fmt.Sprintf("random-%s-%d", mode, channels)] = randomStream(rng, mode, channels)
		}
	}
	return streams
}

// pinnedStride is how many samples apart those of a fixture that are pinned
// are, coprime with the length of a frame and its parts.
const pinnedStride = 13

func everyPinned(pcm []int16) (pinned []int16) {
	for i := 0; i < len(pcm); i += pinnedStride {
		pinned = append(pinned, pcm[i])
	}
	return pinned
}

func samplesOf(b []byte) []int16 {
	samples := make([]int16, len(b)/2)
	for i := range samples {
		samples[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return samples
}

// Streams of speexenc and of random frames decode to what libspeex decodes them
// to, on every architecture.
func TestFixturesAsLibspeex(t *testing.T) {
	for name, s := range fixtures(t) {
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join("testdata", name+".s16"))
			if err != nil {
				t.Fatal(err)
			}
			want := samplesOf(b)
			pcm := decodeAll(t, s.decoder(t), s.packets)
			got := everyPinned(pcm)
			if len(got) != len(want) {
				t.Fatalf("%d samples, %d of them pinned, want %d", len(pcm), len(got), len(want))
			}
			if most, at := farthest(got, want); most != 0 {
				t.Errorf("sample %d is %d, want %d", at*pinnedStride, got[at], want[at])
			}
		})
	}
}

// The fixtures have frames of every submode in every mode.
func TestFixturesHaveEverySubmode(t *testing.T) {
	var seen [speexhead.UltraWideband + 1][speexhead.UltraWideband + 1]uint
	for _, s := range fixtures(t) {
		h := s.decoder(t).header
		for _, p := range s.packets {
			frames := h.Frames(p)
			for f, err := frames.Next(); err == nil; f, err = frames.Next() {
				for band, l := range f.Layers {
					seen[h.Mode][band] |= 1 << l.Submode
				}
			}
		}
	}
	const narrow, high, ultra = 1<<9 - 1, 1<<5 - 1, 1<<2 - 1
	want := seen
	for mode := range want {
		want[mode] = [3]uint{narrow, 1, 1}
	}
	want[speexhead.Wideband][1], want[speexhead.UltraWideband][1] = high, high
	want[speexhead.UltraWideband][2] = ultra
	if seen != want {
		t.Errorf("submodes by mode and band: %b, want %b", seen, want)
	}
}

// writer packs bits from the most significant.
type writer struct {
	b    []byte
	bits int
}

func (w *writer) put(v uint64, bits int) {
	for i := bits - 1; i >= 0; i-- {
		if w.bits%8 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[w.bits/8] |= byte(v>>i&1) << (7 - w.bits%8)
		w.bits++
	}
}

func (w *writer) random(rng *rand.Rand, bits int) {
	for range bits {
		w.put(rng.Uint64()&1, 1)
	}
}

// terminate fills the last byte as an encoder does.
func (w *writer) terminate() []byte {
	if w.bits%8 != 0 {
		w.put(0, 1)
	}
	for w.bits%8 != 0 {
		w.put(1, 1)
	}
	return w.b
}

// narrowLengths and highLengths are the bits of a frame's layers past their
// submode, by submode.
var (
	narrowLengths = [...]int{0, 38, 114, 155, 215, 295, 359, 487, 74}
	highLengths   = [...]int{0, 32, 108, 188, 348}
)

func (w *writer) narrow(rng *rand.Rand, submode int) {
	w.put(uint64(submode), 5)
	w.random(rng, narrowLengths[submode])
}

func (w *writer) high(rng *rand.Rand, submode int) {
	w.put(uint64(8|submode), 4)
	w.random(rng, highLengths[submode])
}

func header(mode speexhead.Mode, channels, packetFrames int) []byte {
	b := make([]byte, speexhead.HeaderSize)
	copy(b, speexhead.Magic)
	for offset, v := range map[int]int{28: 1, 32: len(b), 36: 8000 << mode, 40: int(mode), 44: 4, 48: channels, 52: -1, 56: mode.FrameSamples(), 64: packetFrames} {
		binary.LittleEndian.PutUint32(b[offset:], uint32(v))
	}
	return b
}

// randomStream is frames of random submodes and parameters, with messages
// between them.
func randomStream(rng *rand.Rand, mode speexhead.Mode, channels int) stream {
	most := 1 + rng.IntN(4)
	s := stream{header: header(mode, channels, most)}
	for range 12 {
		var w writer
		for range 1 + rng.IntN(most) {
			switch rng.IntN(6) {
			case 0:
				w.put(14<<4|9, 9)
				w.random(rng, 8)
			case 1:
				id := rng.IntN(16)
				w.put(uint64(14<<4|id), 9)
				w.random(rng, []int{1, 1, 4, 4, 4, 4, 4, 4, 8, 8, 16, 16, 32, 32, 64, 64}[id])
			case 2:
				size := rng.IntN(16)
				w.put(uint64(13<<4|size), 9)
				w.random(rng, 5+8*size)
			}
			w.narrow(rng, rng.IntN(len(narrowLengths)))
			if mode >= speexhead.Wideband && rng.IntN(5) > 0 {
				w.high(rng, rng.IntN(len(highLengths)))
				if mode == speexhead.UltraWideband && rng.IntN(5) > 0 {
					w.high(rng, rng.IntN(2))
				}
			}
		}
		s.packets = append(s.packets, w.terminate())
	}
	return s
}

// A frame decodes from the bits it has, whatever they are, to sound.
func TestEverySubmodeDecodes(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))
	for mode := speexhead.Narrowband; mode <= speexhead.UltraWideband; mode++ {
		for submode := 1; submode < len(narrowLengths); submode++ {
			var w writer
			w.narrow(rng, submode)
			if mode >= speexhead.Wideband {
				w.high(rng, 1+submode%4)
			}
			if mode == speexhead.UltraWideband {
				w.high(rng, 1)
			}
			pcm := decodeAll(t, stream{header: header(mode, 1, 1)}.decoder(t), [][]byte{w.b, w.b})
			if len(pcm) != 2*mode.FrameSamples() || everySilent(pcm) {
				t.Errorf("two frames of %s submode %d gave %d samples, silent: %v", mode, submode, len(pcm), everySilent(pcm))
			}
		}
	}
}

func everySilent(pcm []int16) bool {
	for _, v := range pcm {
		if v != 0 {
			return false
		}
	}
	return true
}

// A packet that is damaged gives the frames before the damage, says what is
// wrong and leaves the decoder fit for the next.
func TestDamagedPackets(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 2))
	whole := func(w *writer) { w.narrow(rng, 3); w.high(rng, 1) }
	for _, c := range []struct {
		name   string
		write  func(w *writer)
		frames int
	}{
		{"a submode that does not exist", func(w *writer) { whole(w); w.put(9, 5); w.random(rng, 100) }, 1},
		{"a high submode that does not exist", func(w *writer) { whole(w); w.narrow(rng, 3); w.put(8|5, 4); w.random(rng, 100) }, 1},
		{"a frame cut short", func(w *writer) { whole(w); w.put(3, 5); w.random(rng, 100) }, 1},
		{"a high layer cut short", func(w *writer) { w.narrow(rng, 3); w.put(8|4, 4); w.random(rng, 100) }, 0},
		{"too many layers", func(w *writer) { whole(w); w.high(rng, 1); w.high(rng, 1); w.high(rng, 1); w.random(rng, 100) }, 1},
		{"too many frames", func(w *writer) { w.b = make([]byte, 1000) }, 256},
	} {
		t.Run(c.name, func(t *testing.T) {
			var w, good writer
			c.write(&w)
			d := NewFlashDecoder()
			pcm, err := d.Decode(nil, w.b)
			if !errors.Is(err, speexhead.ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
			frame := speexhead.FlashMode.FrameSamples()
			if len(pcm) != c.frames*frame {
				t.Errorf("%d samples, want %d frames", len(pcm), c.frames)
			}
			whole(&good)
			if pcm := decodeAll(t, d, [][]byte{good.terminate()}); len(pcm) != frame {
				t.Errorf("the packet after gave %d samples, want %d", len(pcm), frame)
			}
		})
	}
}

// A stream whose filters are unstable gives an error and not silence for ever.
func TestSoundThatGrowsWithoutBounds(t *testing.T) {
	unstable, err := hex.DecodeString("394e9185ece1797382e9f4fdedf9812c13144044d4b368148b40aecc3f503f790aa431c8b9262541566af11e5b" +
		"bfc82a17f5ae05277a0a080666d7053c7bcc352df2c5db1e3ea1464f0b686707c6a5f6ec2214142a19df830ecb")
	if err != nil {
		t.Fatal(err)
	}
	d := stream{header: header(speexhead.UltraWideband, 1, 1)}.decoder(t)
	for range 100 {
		if _, err = d.Decode(nil, unstable); err != nil {
			break
		}
	}
	if !errors.Is(err, speexhead.ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
	if pcm := decodeAll(t, d, [][]byte{unstable}); everySilent(pcm) {
		t.Error("the packet after is silent")
	}
}

// What is in a packet and is no frame gives no sound and no error.
func TestPacketsWithoutFrames(t *testing.T) {
	for name, packet := range map[string][]byte{
		"empty":                  nil,
		"a terminator":           {0x7f},
		"a message past the end": {14<<3 | 7, 0x80},
	} {
		t.Run(name, func(t *testing.T) {
			if pcm := decodeAll(t, NewFlashDecoder(), [][]byte{packet}); len(pcm) != 0 {
				t.Errorf("%d samples", len(pcm))
			}
		})
	}
}

// A narrowband decoder passes over the layers of wider bands.
func TestWiderLayersArePassedOver(t *testing.T) {
	seed := func() *rand.Rand { return rand.New(rand.NewPCG(3, 3)) }
	var plain, layered writer
	rng, wider := seed(), rand.New(rand.NewPCG(4, 4))
	for submode := 1; submode < len(narrowLengths); submode++ {
		plain.narrow(rng, submode)
	}
	rng = seed()
	for submode := 1; submode < len(narrowLengths); submode++ {
		layered.narrow(rng, submode)
		layered.high(wider, submode%5)
		layered.high(wider, submode%2)
	}
	s := stream{header: header(speexhead.Narrowband, 1, 20)}
	want := decodeAll(t, s.decoder(t), [][]byte{plain.terminate()})
	got := decodeAll(t, s.decoder(t), [][]byte{layered.terminate()})
	if len(got) != len(want) || len(want) != 8*160 {
		t.Fatalf("%d samples, want %d", len(got), len(want))
	}
	if most, at := farthest(got, want); most != 0 {
		t.Errorf("sample %d is %d, want %d", at, got[at], want[at])
	}
}

// The header's number of frames is the most a packet gives.
func TestFramesPastTheHeadersArePadding(t *testing.T) {
	d := stream{header: header(speexhead.Wideband, 1, 3)}.decoder(t)
	if pcm := decodeAll(t, d, [][]byte{make([]byte, 100)}); len(pcm) != 3*320 {
		t.Errorf("%d samples, want three frames", len(pcm))
	}
}

func TestResetForgets(t *testing.T) {
	for name, s := range fixtures(t) {
		d := s.decoder(t)
		want := decodeAll(t, d, s.packets)
		d.Reset()
		if most, at := farthest(decodeAll(t, d, s.packets), want); most != 0 {
			t.Errorf("%s: sample %d differs by %d after Reset", name, at, most)
		}
	}
}

func TestDecodingDoesNotAllocate(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for name, s := range fixtures(t) {
		d := s.decoder(t)
		pcm := decodeAll(t, d, s.packets)
		if allocs := testbuild.AllocsPerRun(5, func() {
			pcm = pcm[:0]
			for _, p := range s.packets {
				pcm, _ = d.Decode(pcm, p)
			}
		}); allocs != 0 {
			t.Errorf("%s: %v allocations for %d packets", name, allocs, len(s.packets))
		}
	}
}

func FuzzDecode(f *testing.F) {
	rng := rand.New(rand.NewPCG(5, 5))
	for mode := speexhead.Narrowband; mode <= speexhead.UltraWideband; mode++ {
		for _, p := range randomStream(rng, mode, 1).packets {
			f.Add(uint8(mode), p)
		}
	}
	f.Fuzz(func(t *testing.T, kind uint8, packet []byte) {
		mode := speexhead.Mode(kind % 3)
		s := stream{header: header(mode, 1+int(kind>>2&1), 1+int(kind>>3))}
		d := s.decoder(t)
		var err error
		for range 3 {
			var pcm []int16
			pcm, err = d.Decode(nil, packet)
			if err != nil && !errors.Is(err, speexhead.ErrInvalid) {
				t.Fatalf("err = %v", err)
			}
			if want := d.header.PacketSamples(packet) * d.Channels(); len(pcm) != want && err == nil {
				t.Fatalf("%d samples, want %d", len(pcm), want)
			}
		}
		for _, v := range d.out {
			if err == nil && math.IsNaN(float64(v)) {
				t.Fatal("the sound is not a number")
			}
		}
	})
}

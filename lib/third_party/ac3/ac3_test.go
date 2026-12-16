package ac3_test

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/ac3"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// fixturePackets is the 440 Hz stereo tone in entry, eight 1536-sample
// syncframes encoded at 48 kHz.
func fixturePackets(t *testing.T, entry string) [][]byte {
	t.Helper()
	packets := demuxtest.TonePackets(entry)
	if len(packets) != 8 {
		t.Fatalf("%s: %d fixture packets, want 8", entry, len(packets))
	}
	return packets
}

// An AC-3 and an E-AC-3 syncframe stream decode to 1536-sample stereo
// frames at 48 kHz carrying the 440 Hz tone: real, non-silent PCM, not
// the old silent fallback.
func TestDecodesToneToPCM(t *testing.T) {
	for _, entry := range []string{"ac-3", "ec-3"} {
		t.Run(entry, func(t *testing.T) {
			d, err := ac3.NewDecoder()
			if err != nil {
				t.Fatal(err)
			}
			var pcm []int16
			for i, p := range fixturePackets(t, entry) {
				before := len(pcm)
				if pcm, err = d.Decode(pcm, p); err != nil {
					t.Fatalf("packet %d: %v", i, err)
				}
				if got := len(pcm) - before; got != 1536*2 {
					t.Fatalf("packet %d: %d samples, want 1536 frames stereo", i, got)
				}
			}
			if d.SampleRate() != 48000 || d.Channels() != 2 {
				t.Errorf("format %d Hz %d channels, want 48 kHz stereo", d.SampleRate(), d.Channels())
			}
			// The tone follows the encoder's 256-sample delay and ends
			// before the final frame's padding.
			start, end := 1024*2, 10000*2
			seg := pcm[start:end]
			var sum float64
			maxv := int16(0)
			for _, v := range seg {
				x := float64(v)
				sum += x * x
				if v < 0 {
					v = -v
				}
				maxv = max(maxv, v)
			}
			rms := math.Sqrt(sum / float64(len(seg)))
			if rms < 1000 || maxv < 2000 {
				t.Errorf("PCM RMS %.0f, peak %d, want the 440 Hz tone", rms, maxv)
			}
			crossings := 0
			for i := start + 1; i < end; i++ {
				if (pcm[i-1] < 0) != (pcm[i] < 0) {
					crossings++
				}
			}
			frames := (end - start) / 2
			freq := float64(crossings) / 2 * 48000 / float64(frames)
			if freq < 425 || freq > 455 {
				t.Errorf("tone at %.1f Hz, want 440 Hz", freq)
			}
		})
	}
}

// Reset returns the decoder to the start of the stream: the same packet
// decodes to the same PCM as a fresh decoder.
func TestResetRestartsTheStream(t *testing.T) {
	for _, entry := range []string{"ac-3", "ec-3"} {
		t.Run(entry, func(t *testing.T) {
			packet := fixturePackets(t, entry)[0]
			d, _ := ac3.NewDecoder()
			first, err := d.Decode(nil, packet)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := d.Decode(nil, packet); err != nil {
				t.Fatal(err)
			}
			d.Reset()
			again, err := d.Decode(nil, packet)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(first, again) {
				t.Error("after Reset the first packet decodes differently")
			}
			fresh, _ := ac3.NewDecoder()
			want, err := fresh.Decode(nil, packet)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(want, again) {
				t.Error("after Reset the packet differs from a fresh decoder")
			}
		})
	}
}

// Hostile and malformed packets fail with the defined errors and leave
// dst untouched, without panicking.
func TestMalformedPacketsFail(t *testing.T) {
	ac3p := slices.Clone(fixturePackets(t, "ac-3")[0])
	eac3p := slices.Clone(fixturePackets(t, "ec-3")[0])
	malformed := []struct {
		name  string
		entry string
		data  []byte
		want  error
	}{
		{"empty", "ac-3", nil, ac3.ErrInvalidPacket},
		{"short", "ac-3", []byte{0x0b, 0x77, 0}, ac3.ErrInvalidPacket},
		{"syncword", "ac-3", []byte{0x00, 0x77, 1, 2, 3, 4}, ac3.ErrInvalidPacket},
		{"reserved fscod", "ac-3", func() []byte { b := slices.Clone(ac3p); b[4] = 0xc0; return b }(), ac3.ErrInvalidPacket},
		{"bad frmsizecod", "ac-3", func() []byte { b := slices.Clone(ac3p); b[4] = b[4]&0xc0 | 38; return b }(), ac3.ErrInvalidPacket},
		{"base bsid 9", "ac-3", func() []byte { b := slices.Clone(ac3p); b[5] = b[5]&7 | 9<<3; return b }(), ac3.ErrInvalidPacket},
		{"truncated AC-3", "ac-3", ac3p[:len(ac3p)/2], ac3.ErrInvalidPacket},
		{"reserved strmtyp", "ec-3", func() []byte { b := slices.Clone(eac3p); b[2] |= 0xc0; return b }(), ac3.ErrInvalidPacket},
		{"E-AC-3 bsid 17", "ec-3", func() []byte { b := slices.Clone(eac3p); b[5] = b[5]&7 | 17<<3; return b }(), ac3.ErrInvalidPacket},
		{"dependent substream", "ec-3", func() []byte { b := slices.Clone(eac3p); b[2] = b[2]&0x3f | 1<<6; return b }(), ac3.ErrUnsupported},
		{"truncated E-AC-3", "ec-3", eac3p[:len(eac3p)/2], ac3.ErrInvalidPacket},
	}
	for _, c := range malformed {
		t.Run(c.name, func(t *testing.T) {
			d, _ := ac3.NewDecoder()
			dst := make([]int16, 3, 16)
			dst[0], dst[1], dst[2] = 1, 2, 3
			got, err := d.Decode(dst, c.data)
			if !errors.Is(err, c.want) {
				t.Errorf("%s: error %v, want %v", c.name, err, c.want)
			}
			if !slices.Equal(got, dst) {
				t.Errorf("%s: dst changed on error to %v", c.name, got)
			}
		})
	}
	for _, entry := range []string{"ac-3", "ec-3"} {
		packet := fixturePackets(t, entry)[0]
		for _, n := range []int{1, 2, 4, 5, 6, 20, len(packet) - 1} {
			d, _ := ac3.NewDecoder()
			if _, err := d.Decode(nil, packet[:n]); !errors.Is(err, ac3.ErrInvalidPacket) {
				t.Errorf("%s cut to %d bytes: %v, want ErrInvalidPacket", entry, n, err)
			}
		}
	}
}

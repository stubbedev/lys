package vc1_test

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/vc1"
	"github.com/stubbedev/lys/lib/media/yuv"
	"github.com/stubbedev/lys/lib/testbuild"
)

func fixture(t testing.TB, name string) stream {
	t.Helper()
	return readStream(t, filepath.Join("testdata", name))
}

func open(t testing.TB, s stream) *vc1.Decoder {
	t.Helper()
	d, err := vc1.NewDecoder(s.fourcc, s.config, s.width, s.height)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func times(dst []time.Duration, pics []*yuv.Picture) []time.Duration {
	for _, p := range pics {
		dst = append(dst, p.PTS/(40*time.Millisecond))
	}
	return dst
}

func TestPicturesComeInDisplayOrder(t *testing.T) {
	s := fixture(t, "main")
	d := open(t, s)
	var got []time.Duration
	for _, pkt := range s.packets {
		pics, err := d.Decode(pkt.data, pkt.pts)
		if err != nil {
			t.Fatal(err)
		}
		got = times(got, pics)
	}
	got = times(got, d.Flush())
	if want := []time.Duration{0, 2, 3, 1, 5, 4, 6, 7, 8, 10, 9}; !slices.Equal(got, want) {
		t.Errorf("packets %v, want %v", got, want)
	}
	if pics := d.Flush(); len(pics) != 0 {
		t.Errorf("%d more pictures of a second Flush", len(pics))
	}
}

func TestResetRestartsAtAnIPicture(t *testing.T) {
	s := fixture(t, "main")
	d := open(t, s)
	for _, pkt := range s.packets[:5] {
		if _, err := d.Decode(pkt.data, pkt.pts); err != nil {
			t.Fatal(err)
		}
	}
	d.Reset()
	if pics := d.Flush(); len(pics) != 0 {
		t.Errorf("%d pictures held through a Reset", len(pics))
	}
	var got []time.Duration
	for _, pkt := range s.packets[5:] {
		pics, err := d.Decode(pkt.data, pkt.pts)
		if err != nil {
			t.Fatal(err)
		}
		got = times(got, pics)
	}
	got = times(got, d.Flush())
	if want := []time.Duration{8, 10, 9}; !slices.Equal(got, want) {
		t.Errorf("packets %v, want %v", got, want)
	}
}

var frameCode = []byte{0, 0, 1, 0x0d}

// TestFraming decodes a stream as ASF holds it: the headers apart, a byte
// before them, and pictures without their start code.
func TestFraming(t *testing.T) {
	s := fixture(t, "advanced")
	at := bytes.Index(s.packets[0].data, frameCode)
	apart := stream{fourcc: s.fourcc, config: append([]byte{0x25}, s.packets[0].data[:at]...)}
	for i, pkt := range s.packets {
		b := pkt.data
		if i == 0 {
			b = b[at:]
		}
		if !bytes.HasPrefix(b, frameCode) {
			t.Fatalf("packet %d starts with % x", i, b[:4])
		}
		apart.packets = append(apart.packets, packet{b[len(frameCode):], pkt.pts})
	}
	want, got := decodeAll(t, s), decodeAll(t, apart)
	if len(want) == 0 || !slices.EqualFunc(got, want, bytes.Equal) {
		t.Errorf("%d pictures apart from start codes, not the %d with them", len(got), len(want))
	}
}

func decodeAll(t *testing.T, s stream) [][]byte {
	t.Helper()
	d := open(t, s)
	var all [][]byte
	take := func(pics []*yuv.Picture) {
		for _, p := range pics {
			all = append(all, pack(nil, p))
		}
	}
	for i, pkt := range s.packets {
		pics, err := d.Decode(pkt.data, pkt.pts)
		if err != nil {
			t.Fatalf("packet %d: %v", i, err)
		}
		take(pics)
	}
	take(d.Flush())
	return all
}

func TestConfigurationsRefused(t *testing.T) {
	unsupported, invalid := errors.ErrUnsupported, vc1.ErrInvalidFrame
	main := []byte{0x40, 1, 0, 1}
	if _, err := vc1.NewDecoder("WMV3", main, 64, 48); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name          string
		fourcc        string
		config        []byte
		width, height int
		want          error
	}{
		{"another FourCC", "WMV2", main, 64, 48, unsupported},
		{"no sequence header", "WMV3", nil, 64, 48, invalid},
		{"a short sequence header", "WMV3", main[:3], 64, 48, invalid},
		{"no size", "WMV3", main, 0, 48, invalid},
		{"a negative size", "WMV3", main, 64, -48, invalid},
		{"a picture too wide", "WMV3", main, vc1.MaxWidth + 1, 48, invalid},
		{"a picture of too many samples", "WMV3", main, vc1.MaxWidth, vc1.MaxHeight, invalid},
		{"the Complex profile", "WMV3", []byte{0x80, 1, 0, 1}, 64, 48, unsupported},
		{"a reserved profile", "WMV3", []byte{0x10, 1, 0, 1}, 64, 48, unsupported},
		{"X8 intra pictures", "WMV3", []byte{0x40, 0x05, 0, 1}, 64, 48, unsupported},
		{"the transform before the standard", "WMV3", []byte{0x40, 0, 0, 1}, 64, 48, unsupported},
		{"DQUANT 3", "WMV3", []byte{0x40, 1, 0x30, 1}, 64, 48, invalid},
		{"Advanced of 4:2:2", "WVC1", []byte{0, 0, 1, 0x0f, 0xcc, 0, 0, 0, 0, 0, 0}, 0, 0, unsupported},
		{"Advanced of a short header", "WVC1", []byte{0, 0, 1, 0x0f, 0xca, 0}, 0, 0, invalid},
		{"an entry point alone", "WVC1", []byte{0, 0, 1, 0x0e, 0xca, 0, 0, 0}, 0, 0, invalid},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, err := vc1.NewDecoder(c.fourcc, c.config, c.width, c.height)
			if !errors.Is(err, c.want) || d != nil {
				t.Errorf("%v, want %v", err, c.want)
			}
		})
	}
}

func TestPictureBeforeHeadersIsInvalid(t *testing.T) {
	d, err := vc1.NewDecoder("WVC1", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Decode(append(slices.Clone(frameCode), 0xc0, 0, 0), 0); !errors.Is(err, vc1.ErrInvalidFrame) {
		t.Errorf("%v, want %v", err, vc1.ErrInvalidFrame)
	}
}

func fixtures(t testing.TB) []string {
	t.Helper()
	bases := listed(t, "testdata")
	if len(bases) == 0 {
		t.Fatal("no streams in testdata")
	}
	return bases
}

func requireKnown(t *testing.T, err error) {
	t.Helper()
	if err != nil && !errors.Is(err, vc1.ErrInvalidFrame) && !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("an error of no kind: %v", err)
	}
}

// TestTruncatedPackets cuts every packet of every stream short and goes on
// with the next, whole.
func TestTruncatedPackets(t *testing.T) {
	for _, base := range fixtures(t) {
		s := readStream(t, base)
		refused := 0
		for quarter := range 4 {
			d := open(t, s)
			for i, pkt := range s.packets {
				if i > 0 {
					pkt.data = pkt.data[:len(pkt.data)*quarter/4]
				}
				_, err := d.Decode(pkt.data, pkt.pts)
				requireKnown(t, err)
				if err != nil {
					refused++
				}
			}
			d.Flush()
		}
		if refused == 0 {
			t.Errorf("%s: nothing refused", base)
		}
	}
}

func TestCorruptedPackets(t *testing.T) {
	rnd := rand.New(rand.NewPCG(421, 1))
	for _, base := range fixtures(t) {
		s := readStream(t, base)
		refused := 0
		for range 60 {
			d := open(t, s)
			for _, pkt := range s.packets {
				b := bytes.Clone(pkt.data)
				for range rnd.IntN(4) {
					b[rnd.IntN(len(b))] ^= 1 << rnd.IntN(8)
				}
				_, err := d.Decode(b, pkt.pts)
				requireKnown(t, err)
				if err != nil {
					refused++
				}
			}
			d.Flush()
		}
		if refused == 0 {
			t.Errorf("%s: nothing refused", base)
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, base := range fixtures(f) {
		s := readStream(f, base)
		advanced := s.fourcc == "WVC1"
		config := s.config
		if advanced {
			config = nil
		}
		f.Add(advanced, config, s.packets[0].data, s.packets[1].data, s.packets[2].data)
	}
	f.Fuzz(func(t *testing.T, advanced bool, config, first, second, third []byte) {
		fourcc := "WMV3"
		if advanced {
			fourcc = "WVC1"
		}
		d, err := vc1.NewDecoder(fourcc, config, 64, 48)
		requireKnown(t, err)
		if err != nil {
			return
		}
		for _, b := range [][]byte{first, second, third} {
			_, err := d.Decode(b, 0)
			requireKnown(t, err)
		}
		d.Flush()
	})
}

func TestDecodingAllocatesNothingOnceWarm(t *testing.T) {
	for _, base := range fixtures(t) {
		t.Run(filepath.Base(base), func(t *testing.T) {
			s := readStream(t, base)
			d := open(t, s)
			run := func() {
				for _, pkt := range s.packets {
					if _, err := d.Decode(pkt.data, pkt.pts); err != nil {
						t.Fatal(err)
					}
				}
			}
			run()
			run()
			if n := testbuild.AllocsPerRun(5, run); n > 0 {
				t.Errorf("%v allocations in %d pictures", n, len(s.packets))
			}
		})
	}
}

func BenchmarkDecode(b *testing.B) {
	for _, base := range fixtures(b) {
		b.Run(filepath.Base(base), func(b *testing.B) {
			s := readStream(b, base)
			d := open(b, s)
			for b.Loop() {
				for _, pkt := range s.packets {
					if _, err := d.Decode(pkt.data, pkt.pts); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

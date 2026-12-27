// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4_test

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/internal/msmpeg4head"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/msmpeg4"
	"github.com/stubbedev/lys/lib/testbuild"
)

func fixture(t testing.TB, name string) stream {
	t.Helper()
	return readStream(t, filepath.Join("testdata", name))
}

func TestConfigurationsRefused(t *testing.T) {
	unsupported, invalid := errors.ErrUnsupported, msmpeg4.ErrInvalidFrame
	config := []byte{0xc9, 0x90, 0xfc, 0x80}
	if _, err := msmpeg4.NewDecoder("wmv2", config, 64, 48); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name          string
		tag           string
		config        []byte
		width, height int
		want          error
	}{
		{"another FourCC", "WMV3", config, 64, 48, unsupported},
		{"no FourCC", "", nil, 64, 48, unsupported},
		{"WMV2 of no configuration", "WMV2", nil, 64, 48, invalid},
		{"WMV2 of a short configuration", "WMV2", config[:3], 64, 48, invalid},
		{"more slices than rows", "WMV2", []byte{0xc9, 0x90, 0xff, 0x80}, 64, 48, invalid},
		{"no size", "WMV1", nil, 0, 48, invalid},
		{"a negative size", "MP43", nil, 64, -48, invalid},
		{"a picture too wide", "MP42", nil, msmpeg4.MaxWidth + 1, 48, invalid},
		{"a picture too high", "MP42", nil, 64, msmpeg4.MaxHeight + 1, invalid},
		{"a picture of too many samples", "MPG4", nil, msmpeg4.MaxWidth, msmpeg4.MaxHeight, invalid},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, err := msmpeg4.NewDecoder(c.tag, c.config, c.width, c.height)
			if !errors.Is(err, c.want) || d != nil {
				t.Errorf("%v, want %v", err, c.want)
			}
		})
	}
}

func TestCodecOf(t *testing.T) {
	for codec, tags := range map[msmpeg4head.Codec][]string{
		msmpeg4head.MSMPEG4v1: {"MPG4", "MP41", "mpg4"},
		msmpeg4head.MSMPEG4v2: {"MP42", "DIV2", "div2"},
		msmpeg4head.MSMPEG4v3: {"MP43", "DIV3", "DIV4", "DIV5", "DIV6", "MPG3", "AP41", "COL0", "COL1", "DVX3", "Div3"},
		msmpeg4head.WMV1:      {"WMV1", "wmv1"},
		msmpeg4head.WMV2:      {"WMV2", "wmv2", "GXVE"},
	} {
		for _, tag := range tags {
			if got, ok := msmpeg4head.Of(tag); !ok || got != codec {
				t.Errorf("%s is %v, %t, want %v", tag, got, ok, codec)
			}
		}
	}
	for _, tag := range []string{"", "MP4", "MP44", "WMV3", "XVID", "DIVX", "DIV33"} {
		if got, ok := msmpeg4head.Of(tag); ok {
			t.Errorf("%q is %v, want none", tag, got)
		}
	}
}

// TestKeyframes starts decoding at every packet: those that are keyframes
// make a picture, and no others.
func TestKeyframes(t *testing.T) {
	for _, base := range fixtures(t) {
		s := readStream(t, base)
		codec, _ := msmpeg4head.Of(s.tag)
		d := open(t, s)
		for i, b := range s.packets {
			d.Reset()
			pics, err := d.Decode(b, 0)
			if err != nil {
				t.Fatalf("%s: packet %d: %v", base, i, err)
			}
			if got := codec.Keyframe(b); got != (len(pics) == 1) {
				t.Errorf("%s: packet %d a keyframe: %t, of %d pictures", base, i, got, len(pics))
			}
		}
	}
	for codec := msmpeg4head.MSMPEG4v1; codec <= msmpeg4head.WMV2; codec++ {
		if codec.Keyframe(nil) {
			t.Errorf("%v: an empty packet is a keyframe", codec)
		}
	}
}

// TestSkippedPacketsRepeat decodes an empty packet and one of version 8
// that skips every row, before a picture and after.
func TestSkippedPacketsRepeat(t *testing.T) {
	const quantAndRows = 0x96
	s := fixture(t, "wmv2-mspel")
	d := open(t, s)
	skipped := [][]byte{nil, {quantAndRows, 0xff, 0xff}}
	for _, b := range skipped {
		if pics, err := d.Decode(b, 0); err != nil || len(pics) != 0 {
			t.Errorf("% x before any picture: %d pictures, %v", b, len(pics), err)
		}
	}
	pics, err := d.Decode(s.packets[0], 0)
	if err != nil || len(pics) != 1 {
		t.Fatalf("%d pictures, %v", len(pics), err)
	}
	first := sumOf(pics[0])
	for _, b := range skipped {
		pics, err := d.Decode(b, time.Second)
		if err != nil || len(pics) != 1 {
			t.Fatalf("% x: %d pictures, %v", b, len(pics), err)
		}
		if pics[0].PTS != time.Second || sumOf(pics[0]) != first {
			t.Errorf("% x is not the last picture a second on", b)
		}
	}
	if pics := d.Flush(); len(pics) != 0 {
		t.Errorf("%d pictures held back", len(pics))
	}
}

// TestDamagedPacketsLeaveThePicture decodes on from the last whole picture.
func TestDamagedPacketsLeaveThePicture(t *testing.T) {
	for _, base := range fixtures(t) {
		s := readStream(t, base)
		d := open(t, s)
		pics, err := d.Decode(s.packets[0], 0)
		if err != nil {
			t.Fatal(err)
		}
		want := sumOf(pics[0])
		b := s.packets[1]
		if pics, err := d.Decode(b[:len(b)/2], 0); !errors.Is(err, msmpeg4.ErrInvalidFrame) || len(pics) != 0 {
			t.Errorf("%s: half a packet: %d pictures, %v", base, len(pics), err)
		}
		if pics, _ := d.Decode(nil, 0); len(pics) != 1 || sumOf(pics[0]) != want {
			t.Errorf("%s: the picture before half a packet is gone", base)
		}
	}
}

func requireKnown(t *testing.T, err error) {
	t.Helper()
	if err != nil && !errors.Is(err, msmpeg4.ErrInvalidFrame) {
		t.Fatalf("an error of no kind: %v", err)
	}
}

// TestTruncatedPackets cuts every packet of every stream short and goes on
// with the next.
func TestTruncatedPackets(t *testing.T) {
	for _, base := range fixtures(t) {
		s := readStream(t, base)
		refused := 0
		for eighth := range 8 {
			d := open(t, s)
			for i, b := range s.packets {
				if i > 0 {
					b = b[:len(b)*eighth/8]
				}
				_, err := d.Decode(b, 0)
				requireKnown(t, err)
				if err != nil {
					refused++
				}
			}
		}
		if refused == 0 {
			t.Errorf("%s: nothing refused", base)
		}
	}
}

func TestCorruptedPackets(t *testing.T) {
	rnd := rand.New(rand.NewPCG(8, 1))
	refused := 0
	for _, base := range fixtures(t) {
		s := readStream(t, base)
		for range 40 {
			d := open(t, s)
			for _, b := range s.packets {
				b = bytes.Clone(b)
				for range rnd.IntN(4) {
					b[rnd.IntN(len(b))] ^= 1 << rnd.IntN(8)
				}
				_, err := d.Decode(b, 0)
				requireKnown(t, err)
				if err != nil {
					refused++
				}
			}
		}
	}
	if refused == 0 {
		t.Error("nothing refused")
	}
}

func FuzzDecode(f *testing.F) {
	for _, base := range fixtures(f) {
		s := readStream(f, base)
		f.Add(s.tag, s.config, uint8(s.width), uint8(s.height), s.packets[0], s.packets[1], s.packets[2])
	}
	f.Fuzz(func(t *testing.T, tag string, config []byte, width, height uint8, first, second, third []byte) {
		d, err := msmpeg4.NewDecoder(tag, config, int(width), int(height))
		if err != nil {
			if !errors.Is(err, errors.ErrUnsupported) {
				requireKnown(t, err)
			}
			return
		}
		for _, b := range [][]byte{first, second, third} {
			_, err := d.Decode(b, 0)
			requireKnown(t, err)
		}
	})
}

func TestDecodingAllocatesNothingOnceWarm(t *testing.T) {
	for _, base := range fixtures(t) {
		t.Run(filepath.Base(base), func(t *testing.T) {
			s := readStream(t, base)
			d := open(t, s)
			packets := slices.Concat(s.packets, [][]byte{nil})
			run := func() {
				for _, b := range packets {
					if _, err := d.Decode(b, 0); err != nil {
						t.Fatal(err)
					}
				}
			}
			run()
			if n := testbuild.AllocsPerRun(5, run); n > 0 {
				t.Errorf("%v allocations in %d packets", n, len(packets))
			}
		})
	}
}

// BenchmarkDecode decodes the streams of testdata, and those of streamsEnv.
func BenchmarkDecode(b *testing.B) {
	for _, base := range slices.Concat(fixtures(b), more(b)) {
		b.Run(filepath.Base(base), func(b *testing.B) {
			s := readStream(b, base)
			d := open(b, s)
			for b.Loop() {
				for i, packet := range s.packets {
					if _, err := d.Decode(packet, 0); err != nil {
						b.Fatalf("packet %d: %v", i, err)
					}
				}
			}
			b.ReportMetric(float64(b.N*len(s.packets))/b.Elapsed().Seconds(), "pictures/s")
		})
	}
}

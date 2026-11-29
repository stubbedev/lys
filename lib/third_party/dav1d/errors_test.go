package dav1d

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/decode"
)

func readTestdata(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// obuSplit returns the offsets where each OBU of a low-overhead stream starts.
func obuStarts(data []byte) []int {
	var starts []int
	for i := 0; i < len(data); {
		starts = append(starts, i)
		j := i + 1
		if data[i]&4 != 0 {
			j++
		}
		n, k := 0, 0
		for {
			b := data[j]
			j++
			n |= int(b&0x7f) << (7 * k)
			k++
			if b&0x80 == 0 {
				break
			}
		}
		i = j + n
	}
	return starts
}

func TestEmptyInputFails(t *testing.T) {
	if _, err := DecodeStill(nil, Settings{}); err == nil {
		t.Fatal("DecodeStill(nil) succeeded")
	}
	if _, err := NewDecoder(Settings{}).Decode(nil); err == nil {
		t.Fatal("Decode(nil) succeeded")
	}
}

func TestStillDecodes(t *testing.T) {
	p, err := DecodeStill(readTestdata(t, "intra10.obu"), Settings{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Release()
	if p.Width != 160 || p.Height != 96 || p.BitDepth != 10 || p.Layout != I420 {
		t.Fatalf("got %dx%d %d-bit layout %d, want 160x96 10-bit 4:2:0", p.Width, p.Height, p.BitDepth, p.Layout)
	}
	if len(p.Planes[1]) != 80*48 || p.Stride[1] != 80 {
		t.Fatalf("chroma plane of %d samples, stride %d", len(p.Planes[1]), p.Stride[1])
	}
	p.Release()
	if p.Planes[0] != nil {
		t.Fatal("Release left the planes")
	}
}

func TestNoFrameIsAnError(t *testing.T) {
	data := readTestdata(t, "intra8.obu")
	starts := obuStarts(data)
	_, err := DecodeStill(data[:starts[2]], Settings{})
	if err == nil || !strings.Contains(err.Error(), "shows no frame") {
		t.Fatalf("headers without a frame: err = %v, want no frame shown", err)
	}
}

func TestTruncatedStreamFails(t *testing.T) {
	data := readTestdata(t, "intra8.obu")
	for _, n := range []int{len(data) - 1, len(data) - 100, len(data) / 2, 20, 3} {
		_, err := DecodeStill(data[:n], Settings{})
		if err == nil {
			t.Errorf("stream cut to %d of %d bytes decoded", n, len(data))
			continue
		}
		if !strings.HasPrefix(err.Error(), "dav1d: ") {
			t.Errorf("cut to %d bytes: error %q lacks the dav1d prefix", n, err)
		}
	}
}

func TestTruncatedTileFails(t *testing.T) {
	data := readTestdata(t, "intra8.obu")
	starts := obuStarts(data)
	frame := starts[len(starts)-1]
	cut := append([]byte(nil), data[:len(data)-len(data[frame:])/2]...)
	// The frame OBU's length field still claims the whole frame.
	_, err := DecodeStill(cut, Settings{})
	if !errors.Is(err, decode.ErrInvalidData) {
		t.Fatalf("frame OBU cut in half: err = %v, want invalid data", err)
	}
}

func TestReservedProfileFails(t *testing.T) {
	data := append([]byte(nil), readTestdata(t, "intra8.obu")...)
	starts := obuStarts(data)
	seq := starts[1]
	if (data[seq]>>3)&15 != 1 {
		t.Fatal("second OBU is no sequence header")
	}
	payload := seq + 2
	data[payload] |= 0xe0
	_, err := DecodeStill(data, Settings{})
	if !errors.Is(err, decode.ErrInvalidData) || !strings.Contains(err.Error(), "profile 7 is reserved") {
		t.Fatalf("profile 7: err = %v", err)
	}
}

func TestOperatingPointOutOfRangeFails(t *testing.T) {
	_, err := DecodeStill(readTestdata(t, "intra8.obu"), Settings{OperatingPoint: 3})
	if err == nil || !strings.Contains(err.Error(), "operating point 3") {
		t.Fatalf("operating point 3 of a one-point stream: err = %v", err)
	}
}

func TestFrameSizeLimit(t *testing.T) {
	data := readTestdata(t, "intra8.obu")
	_, err := DecodeStill(data, Settings{FrameSizeLimit: 160*96 - 1})
	if err == nil || !strings.Contains(err.Error(), "160x96 exceeds the limit of 15359 pixels") {
		t.Fatalf("limit below the frame: err = %v", err)
	}
	p, err := DecodeStill(data, Settings{FrameSizeLimit: 160 * 96})
	if err != nil {
		t.Fatalf("limit at the frame: %v", err)
	}
	p.Release()
}

func TestCorruptStreamsNeverPanic(t *testing.T) {
	if raceEnabled {
		t.Skip("decoding thousands of corrupt streams is too slow under the race detector")
	}
	for _, name := range []string{"intra8.obu", "screen8.obu", "inter8.obu", "tiles8.obu", "grain10.obu"} {
		data := readTestdata(t, name)
		for i := 0; i < len(data); i += 1 + len(data)/97 {
			for _, x := range []byte{0x01, 0x80, 0xff} {
				c := append([]byte(nil), data...)
				c[i] ^= x
				decodeNoPanic(t, c)
			}
		}
	}
}

// fuzzFrameSizeLimit keeps mutated frame sizes small enough that each input
// decodes in milliseconds.
const fuzzFrameSizeLimit = 512 * 512

func decodeNoPanic(t *testing.T, data []byte) {
	t.Helper()
	d := NewDecoder(Settings{FrameSizeLimit: fuzzFrameSizeLimit})
	for _, tu := range splitTUs(data) {
		p, err := d.Decode(tu)
		for ; p != nil && err == nil; p, err = d.Next() {
			p.Release()
		}
	}
}

// splitTUs is temporalUnits for streams that may be corrupt: it stops at
// the first OBU whose length runs past the data.
func splitTUs(data []byte) [][]byte {
	var units [][]byte
	start := 0
	for i := 0; i < len(data); {
		hdr := data[i]
		j := i + 1
		if hdr&4 != 0 {
			j++
		}
		if hdr&2 == 0 {
			break
		}
		n, k := 0, 0
		for j < len(data) && k < 8 {
			b := data[j]
			j++
			n |= int(b&0x7f) << (7 * k)
			k++
			if b&0x80 == 0 {
				break
			}
		}
		if (hdr>>3)&15 == 2 && i > start {
			units = append(units, data[start:i])
			start = i
		}
		if n < 0 || j+n > len(data) {
			break
		}
		i = j + n
	}
	return append(units, data[start:])
}

func TestAllLayersAndNext(t *testing.T) {
	path := filepath.Join("testdata", "aom", "av1-1-b8-22-svc-L2T1-2.ivf")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	units := ivfFrames(t, data)
	for _, all := range []bool{true, false} {
		d := NewDecoder(Settings{AllLayers: all})
		for i, tu := range units[:4] {
			var ids []uint8
			p, err := d.Decode(tu)
			for ; p != nil && err == nil; p, err = d.Next() {
				ids = append(ids, p.SpatialID)
				p.Release()
			}
			if err != nil {
				t.Fatalf("all layers %v, unit %d: %v", all, i, err)
			}
			want := []uint8{1}
			if all {
				want = []uint8{0, 1}
			}
			if string(ids) != string(want) {
				t.Fatalf("all layers %v, unit %d: spatial ids %v, want %v", all, i, ids, want)
			}
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, name := range []string{"intra8.obu", "screen8.obu", "superres8.obu", "grain8.obu", "lossless8.obu", "mono8.obu"} {
		f.Add(readTestdata(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		decodeNoPanic(t, data)
	})
}

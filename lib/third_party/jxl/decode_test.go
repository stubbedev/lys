package jxl

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

const goroutines = 4

// peak is the furthest a sample may lie from libjxl's.
const peak = 1e-4

// readPFM is the samples of a gzipped big-endian colour PFM, whose
// rows go from the bottom up, with its size.
func readPFM(t *testing.T, path string) (samples []float32, size image.Point) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(zr)
	var scale float64
	if _, err := fmt.Fscanf(r, "PF\n%d %d\n%g\n", &size.X, &size.Y, &scale); err != nil || scale <= 0 {
		t.Fatalf("%s: scale %v, %v", path, scale, err)
	}
	stride := 3 * size.X
	samples = make([]float32, stride*size.Y)
	for y := size.Y - 1; y >= 0; y-- {
		if err := binary.Read(r, binary.BigEndian, samples[y*stride:][:stride]); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	return samples, size
}

// hashOf names a decode bit by bit.
func hashOf(f *Float) string {
	h := sha256.New()
	fmt.Fprintf(h, "%d %d %d %d\n", f.Width, f.Height, f.Channels, len(f.Frames))
	for _, frame := range f.Frames {
		if err := binary.Write(h, binary.LittleEndian, frame); err != nil {
			panic(err)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func decodeFile(path string) (*Float, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DecodeFloat(bytes.NewReader(data), Options{Level: 10})
}

// onGoroutines runs f on several goroutines at once and waits for them.
func onGoroutines(f func()) {
	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(f)
	}
	wg.Wait()
}

// The streams decode as libjxl decodes them, from several goroutines
// that all find the tables unbuilt: this test is the package's first.
func TestStreamsDecodeAsLibjxlDecodesThem(t *testing.T) {
	names := []string{"dct_small", "xyb_p3"}
	got := make([][goroutines]*Float, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		for j := range goroutines {
			wg.Go(func() {
				f, err := decodeFile(filepath.Join("testdata", name+".jxl"))
				if err != nil {
					t.Errorf("%s: %v", name, err)
					return
				}
				got[i][j] = f
			})
		}
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	for i, name := range names {
		want, size := readPFM(t, filepath.Join("testdata", name+".pfm.gz"))
		for _, f := range got[i] {
			if f.Channels != 3 || image.Pt(f.Width, f.Height) != size {
				t.Fatalf("%s decodes to %dx%d of %d channels, want %v of 3", name, f.Width, f.Height, f.Channels, size)
			}
			for k, v := range f.Frames[0] {
				if d := math.Abs(float64(v) - float64(want[k])); !(d <= peak) {
					t.Fatalf("%s: sample %d is %v, want %v", name, k, v, want[k])
				}
			}
		}
	}
}

// Modular streams, whose samples are whole numbers, decode to the bits
// they decode to upstream.
func TestModularStreamsDecodeToTheSameBits(t *testing.T) {
	for name, want := range map[string]string{
		"tree_rct":     "fe151c2db1f62569923cc3431d2bf35541fc3123289bac661751177e6d368be2",
		"tree_squeeze": "b003681b3d7f54f407f436083124e03d1c936ea3353a89fc78a6971d7a386a87",
	} {
		f, err := decodeFile(filepath.Join("testdata", name+".jxl"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := hashOf(f); got != want {
			t.Errorf("%s decodes to %s, want %s", name, got, want)
		}
	}
}

func gradient(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = uint8(i/4%w + i/(4*w) + i%4*50)
	}
	return img
}

func TestALosslessPictureComesBackAsItWas(t *testing.T) {
	src := gradient(300, 270)
	onGoroutines(func() {
		var b bytes.Buffer
		if err := Encode(&b, src, EncodeOptions{Lossless: true}); err != nil {
			t.Error(err)
			return
		}
		got, err := Decode(&b)
		if err != nil {
			t.Error(err)
			return
		}
		if back, ok := got.(*image.NRGBA); !ok || !bytes.Equal(back.Pix, src.Pix) {
			t.Errorf("the picture comes back as another %T", got)
		}
	})
}

// A damaged file is the defined error, with the tables built or not.
func TestACutStreamIsRefused(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "dct_small.jxl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, 1, 16, len(data) / 2, len(data) - 1} {
		if img, err := Decode(io.LimitReader(bytes.NewReader(data), int64(n))); err == nil {
			t.Errorf("%d of %d bytes decode to %v", n, len(data), img.Bounds())
		}
	}
	if _, err := Decode(bytes.NewReader(data[:len(data)/2])); !errors.Is(err, ErrInvalid) {
		t.Errorf("half a stream is %v, want %v", err, ErrInvalid)
	}
}

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

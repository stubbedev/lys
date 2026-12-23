package png

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	stdpng "image/png"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/iotest"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func assertNothingHeld(t *testing.T, mem *memory.Shared) {
	t.Helper()
	if st := mem.Stats(); st.Live != 0 || st.Bytes != 0 {
		t.Fatalf("the allocator still holds %d allocations of %d bytes", st.Live, st.Bytes)
	}
}

// testdata are the files of image/png's testdata whose names match glob.
func testdata(t testing.TB, glob string) map[string][]byte {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", glob))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, path := range paths {
		if files[filepath.Base(path)], err = os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
	}
	return files
}

// stored is how a generated file stores its picture.
type stored struct {
	colorType, depth, channels int
}

// everyStored are the colour types and bit depths PNG has.
var everyStored = []stored{
	{ctGrayscale, 1, 1}, {ctGrayscale, 2, 1}, {ctGrayscale, 4, 1}, {ctGrayscale, 8, 1}, {ctGrayscale, 16, 1},
	{ctTrueColor, 8, 3}, {ctTrueColor, 16, 3},
	{ctPaletted, 1, 1}, {ctPaletted, 2, 1}, {ctPaletted, 4, 1}, {ctPaletted, 8, 1},
	{ctGrayscaleAlpha, 8, 2}, {ctGrayscaleAlpha, 16, 2},
	{ctTrueColorAlpha, 8, 4}, {ctTrueColorAlpha, 16, 4},
}

// generate is a w x h PNG stored as s: its rows random bytes under
// random filters, 0 and 255 common among them so that a transparent
// colour occurs; its palette of random length, so indices run past it;
// its data in several IDAT chunks.
func generate(r *rand.Rand, s stored, w, h int, interlaced, transparent bool) []byte {
	random := func(n int) []byte {
		b := make([]byte, n)
		for i := range b {
			switch r.IntN(4) {
			case 0:
				b[i] = 0xff
			case 1:
				b[i] = byte(r.IntN(256))
			}
		}
		return b
	}
	passes := []interlaceScan{{1, 1, 0, 0}}
	if interlaced {
		passes = interlacing
	}
	var data bytes.Buffer
	z := zlib.NewWriter(&data)
	for _, p := range passes {
		pw, ph := (w-p.xOffset+p.xFactor-1)/p.xFactor, (h-p.yOffset+p.yFactor-1)/p.yFactor
		if pw <= 0 || ph <= 0 {
			continue
		}
		for range ph {
			row := random(1 + (s.channels*s.depth*pw+7)/8)
			row[0] = byte(r.IntN(nFilter))
			if _, err := z.Write(row); err != nil {
				panic(err)
			}
		}
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	head := binary.BigEndian.AppendUint32(nil, uint32(w))
	head = binary.BigEndian.AppendUint32(head, uint32(h))
	head = append(head, byte(s.depth), byte(s.colorType), 0, 0, 0)
	if interlaced {
		head[12] = itAdam7
	}
	out := append([]byte(pngHeader), imagedecodetest.PNGChunk("IHDR", head)...)
	out = append(out, imagedecodetest.PNGChunk("tEXt", []byte("Comment\x00"+strings.Repeat("ancillary ", 200)))...)
	if s.colorType == ctPaletted {
		out = append(out, imagedecodetest.PNGChunk("PLTE", random(3*(1+r.IntN(1<<s.depth))))...)
	}
	if transparent {
		n := map[int]int{ctGrayscale: 2, ctTrueColor: 6, ctPaletted: 1 + r.IntN(1<<s.depth)}[s.colorType]
		trns := random(n)
		if s.colorType != ctPaletted && r.IntN(2) == 0 {
			clear(trns)
		}
		out = append(out, imagedecodetest.PNGChunk("tRNS", trns)...)
	}
	for data.Len() > 0 {
		out = append(out, imagedecodetest.PNGChunk("IDAT", data.Next(1+r.IntN(data.Len())))...)
	}
	return append(out, imagedecodetest.PNGChunk("IEND", nil)...)
}

// generated are PNGs of every colour type and depth, interlaced and not,
// with a transparent colour or palette alphas where the type takes one
// and without, in sizes that end a byte, a pass and a scaled block at
// every offset.
func generated() map[string][]byte {
	r := rand.New(rand.NewPCG(1, 2))
	files := map[string][]byte{}
	for _, s := range everyStored {
		for _, interlaced := range []bool{false, true} {
			for _, transparent := range []bool{false, true} {
				if transparent && s.colorType >= ctGrayscaleAlpha {
					continue
				}
				for _, size := range []image.Point{{1, 1}, {2, 7}, {5, 3}, {8, 8}, {9, 17}, {13, 1}, {31, 10}, {67, 41}} {
					name := fmt.Sprintf("type %d depth %d interlaced %v transparent %v %v", s.colorType, s.depth, interlaced, transparent, size)
					files[name] = generate(r, s, size.X, size.Y, interlaced, transparent)
				}
			}
		}
	}
	return files
}

// every is every file image/png decodes that the tests know of.
func every(t *testing.T) map[string][]byte {
	files := generated()
	for _, glob := range []string{"pngsuite/*.png", "gray-*.png", "bench*.png"} {
		found := testdata(t, glob)
		if len(found) == 0 {
			t.Fatalf("no file of testdata matches %s", glob)
		}
		for name, data := range found {
			files[name] = data
		}
	}
	return files
}

func TestDecodeMatchesTheStandardLibrary(t *testing.T) {
	for name, data := range every(t) {
		want, err := stdpng.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: image/png: %v", name, err)
		}
		var mem memory.Shared
		got, pix, err := Decode(bytes.NewReader(data), &mem)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: decoded %T %v, image/png decodes %T %v differently", name, got, got.Bounds(), want, want.Bounds())
		}
		if st := mem.Stats(); st.Live != 1 {
			t.Errorf("%s: after the decode the allocator holds %d allocations, want only the image", name, st.Live)
		}
		if err := offheap.Free(&mem, pix); err != nil {
			t.Fatal(err)
		}
		assertNothingHeld(t, &mem)
	}
}

// averaged is img scaled down by 1<<shift: the mean of each block's
// colours, 16 bits deep and premultiplied as color.Color gives them, over
// what of it lies inside, rounded half up to 8 bits.
func averaged(img image.Image, shift uint) image.Image {
	b := img.Bounds()
	size := image.Rect(0, 0, (b.Dx()+1<<shift-1)>>shift, (b.Dy()+1<<shift-1)>>shift)
	out := image.NewRGBA(size)
	for y := range size.Dy() {
		for x := range size.Dx() {
			block := image.Rect(x<<shift, y<<shift, (x+1)<<shift, (y+1)<<shift).Intersect(b)
			var sum [4]uint64
			for yy := block.Min.Y; yy < block.Max.Y; yy++ {
				for xx := block.Min.X; xx < block.Max.X; xx++ {
					r, g, b, a := img.At(xx, yy).RGBA()
					for c, v := range []uint32{r, g, b, a} {
						sum[c] += uint64(v)
					}
				}
			}
			whole := uint64(block.Dx()*block.Dy()) * 0x101
			for c, v := range sum {
				out.Pix[out.PixOffset(x, y)+c] = uint8((v + whole/2) / whole)
			}
		}
	}
	switch img.ColorModel() {
	case color.GrayModel, color.Gray16Model:
		gray := image.NewGray(size)
		for i := range gray.Pix {
			gray.Pix[i] = out.Pix[4*i]
		}
		return gray
	}
	return out
}

func TestDecodeScaledIsTheWholeDecodeAveraged(t *testing.T) {
	for name, data := range every(t) {
		whole, err := stdpng.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: image/png: %v", name, err)
		}
		for _, shift := range []uint{1, 2, 3, MaxShift} {
			var mem memory.Shared
			got, pix, err := DecodeScaled(bytes.NewReader(data), &mem, shift)
			if err != nil {
				t.Fatalf("%s at 1/%d: %v", name, 1<<shift, err)
			}
			if want := averaged(whole, shift); !reflect.DeepEqual(got, want) {
				t.Errorf("%s at 1/%d is a %T of %v unlike the whole decode averaged, a %T of %v", name, 1<<shift, got, got.Bounds(), want, want.Bounds())
			}
			if st := mem.Stats(); st.Live != 1 {
				t.Errorf("%s at 1/%d: the allocator holds %d allocations, want only the image", name, 1<<shift, st.Live)
			}
			if err := offheap.Free(&mem, pix); err != nil {
				t.Fatal(err)
			}
			assertNothingHeld(t, &mem)
		}
	}
}

func TestDecodeScaledRefusesAScalePastItsLargest(t *testing.T) {
	var mem memory.Shared
	img, pix, err := DecodeScaled(bytes.NewReader(imagedecodetest.PNG(image.NewGray(image.Rect(0, 0, 4, 4)))), &mem, MaxShift+1)
	if err == nil || img != nil || pix.Len() != 0 {
		t.Errorf("decoded %v past the largest scale-down, error %v", img, err)
	}
	assertNothingHeld(t, &mem)
}

// checkAsStandard decodes data whole and scaled, and fails the test
// where either fails otherwise than image/png does, or leaves memory
// held.
func checkAsStandard(t *testing.T, name string, data []byte, shifts ...uint) {
	t.Helper()
	want, stdErr := stdpng.Decode(bytes.NewReader(data))
	for _, shift := range append([]uint{0}, shifts...) {
		var mem memory.Shared
		img, pix, err := DecodeScaled(bytes.NewReader(data), &mem, shift)
		switch {
		case err != nil && (stdErr == nil || err.Error() != stdErr.Error()):
			t.Errorf("%s at 1/%d: error %v, image/png's %v", name, 1<<shift, err, stdErr)
		case err == nil && stdErr != nil:
			t.Errorf("%s at 1/%d decodes, where image/png fails: %v", name, 1<<shift, stdErr)
		case err != nil && (img != nil || pix.Len() != 0):
			t.Errorf("%s at 1/%d: a failed decode returned an image", name, 1<<shift)
		case err == nil && shift == 0 && !reflect.DeepEqual(img, want):
			t.Errorf("%s decodes other pixels than image/png", name)
		}
		if err := offheap.Free(&mem, pix); err != nil {
			t.Fatal(err)
		}
		assertNothingHeld(t, &mem)
	}
}

// A file cut short anywhere, one with any of its bytes damaged and one
// image/png's tests know to be invalid fail as image/png says, and hold
// nothing.
func TestDecodeFailsAsTheStandardLibraryAndHoldsNothing(t *testing.T) {
	refused := 0
	for name, data := range testdata(t, "invalid-*.png") {
		if _, err := stdpng.Decode(bytes.NewReader(data)); err != nil {
			refused++
		}
		checkAsStandard(t, name, data, 2)
	}
	if refused < 4 {
		t.Fatalf("image/png refuses only %d of its invalid files", refused)
	}
	r := rand.New(rand.NewPCG(3, 4))
	for _, s := range everyStored {
		for _, interlaced := range []bool{false, true} {
			data := generate(r, s, 11, 9, interlaced, false)
			name := fmt.Sprintf("type %d depth %d interlaced %v", s.colorType, s.depth, interlaced)
			for cut := range data {
				checkAsStandard(t, fmt.Sprintf("%s cut at %d", name, cut), data[:cut], 1)
				damaged := bytes.Clone(data)
				damaged[cut] ^= 1 << r.IntN(8)
				if largestSide(damaged) < 1<<10 {
					checkAsStandard(t, fmt.Sprintf("%s damaged at %d", name, cut), damaged, 1)
				}
			}
		}
	}
}

// largestSide is the longer side a PNG's header names, which image/png
// allocates for.
func largestSide(data []byte) int {
	if len(data) < 24 {
		return 0
	}
	return int(max(binary.BigEndian.Uint32(data[16:]), binary.BigEndian.Uint32(data[20:])))
}

// header is a PNG of a w x h header and the data of no picture.
func header(w, h uint32, depth, colorType byte) []byte {
	head := binary.BigEndian.AppendUint32(nil, w)
	head = binary.BigEndian.AppendUint32(head, h)
	head = append(head, depth, colorType, 0, 0, 0)
	return bytes.Join([][]byte{
		[]byte(pngHeader), imagedecodetest.PNGChunk("IHDR", head),
		imagedecodetest.PNGChunk("IDAT", []byte{0x78, 0x9c, 0x03, 0, 0, 0, 0, 1}), imagedecodetest.PNGChunk("IEND", nil),
	}, nil)
}

// Sides no image has are refused with image/png's error before any
// memory is reserved; sides past what the system maps are an error that
// names them, and hold nothing.
func TestDecodeRefusesSidesBeforeReservingMemory(t *testing.T) {
	for _, size := range [][2]uint32{{0, 5}, {5, 0}, {1 << 31, 5}, {5, 1<<32 - 1}, {1<<31 - 1, 1<<31 - 1}} {
		data := header(size[0], size[1], 8, ctTrueColorAlpha)
		_, want := stdpng.Decode(bytes.NewReader(data))
		if want == nil {
			t.Fatalf("image/png decodes a %v picture", size)
		}
		var mem memory.Shared
		if _, _, err := DecodeScaled(bytes.NewReader(data), &mem, 1); err == nil || err.Error() != want.Error() {
			t.Errorf("a %v picture: error %v, want %v", size, err, want)
		}
		if mapped := mem.Footprint().Mapped; mapped != 0 {
			t.Errorf("a %v picture reserved %d bytes", size, mapped)
		}
	}
	for _, shift := range []uint{0, 1} {
		var mem memory.Shared
		_, _, err := DecodeScaled(bytes.NewReader(header(1<<29, 1<<29, 8, ctTrueColorAlpha)), &mem, shift)
		if err == nil || !strings.Contains(err.Error(), "536870912x536870912") {
			t.Errorf("a picture past any address space at 1/%d: error %v, want one naming its size", 1<<shift, err)
		}
		assertNothingHeld(t, &mem)
	}
}

// A read that fails is the decode's error, at whatever byte it fails,
// even where the inflater meets it past the last row.
func TestDecodeReturnsTheReadersError(t *testing.T) {
	refused := errors.New("the disk is gone")
	data := generate(rand.New(rand.NewPCG(5, 6)), stored{ctTrueColor, 8, 3}, 20, 20, false, false)
	for n := range data {
		var mem memory.Shared
		_, _, err := Decode(io.MultiReader(bytes.NewReader(data[:n]), iotest.ErrReader(refused)), &mem)
		if !errors.Is(err, refused) {
			t.Fatalf("a read failing after %d of %d bytes: error %v, want the reader's", n, len(data), err)
		}
		assertNothingHeld(t, &mem)
	}
}

// Decodes at once share the inflaters kept between them, a failed
// decode's among them, and none reads another's.
func TestDecodesAtOnceKeepApart(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	var wg sync.WaitGroup
	for _, s := range everyStored {
		data := generate(r, s, 40, 30, false, false)
		want, err := stdpng.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			for range 20 {
				var mem memory.Shared
				if _, _, err := Decode(bytes.NewReader(data[:len(data)-30]), &mem); err == nil {
					t.Error("a file cut short decodes")
				}
				got, pix, err := Decode(bytes.NewReader(data), &mem)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Errorf("a decode among others gives other pixels, error %v", err)
				}
				if err := offheap.Free(&mem, pix); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
}

// The pixels of a picture and the rows it decodes through stay off the
// Go heap, whole and scaled, and a scaled decode reserves no more than a
// few rows besides its own pixels.
func TestDecodeKeepsAPictureOffTheHeap(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const w, h = 1024, 1024
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = uint8(i >> 8)
	}
	data := imagedecodetest.PNG(img)
	std := testbuild.Allocated(func() {
		if _, err := stdpng.Decode(bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
	}).Bytes
	if std < 4*w*h {
		t.Fatalf("image/png allocated only %d bytes, less than its pixels: the measurement is off", std)
	}
	for _, c := range []struct {
		shift  uint
		mapped int
	}{{0, 4*w*h + 64<<10}, {3, 4*w/8*h/8 + 64<<10}} {
		var mem memory.Shared
		var pix memory.Slice[byte]
		var most int
		got := testbuild.Allocated(func() {
			r := &peak{Reader: bytes.NewReader(data), mem: &mem}
			var err error
			if _, pix, err = DecodeScaled(r, &mem, c.shift); err != nil {
				t.Fatal(err)
			}
			most = r.most
		}).Bytes
		if got > 64<<10 {
			t.Errorf("the decode at 1/%d allocated %d bytes on the Go heap, want at most 64 KiB (image/png: %d)", 1<<c.shift, got, std)
		}
		if most > c.mapped {
			t.Errorf("the decode at 1/%d held up to %d bytes off the heap, want at most %d", 1<<c.shift, most, c.mapped)
		}
		if err := offheap.Free(&mem, pix); err != nil {
			t.Fatal(err)
		}
		assertNothingHeld(t, &mem)
	}
}

// peak reads a picture and notes the most bytes mem held at a read.
type peak struct {
	io.Reader
	mem  *memory.Shared
	most int
}

func (p *peak) Read(b []byte) (int, error) {
	p.most = max(p.most, p.mem.Stats().Bytes)
	return p.Reader.Read(b)
}

func FuzzDecode(f *testing.F) {
	r := rand.New(rand.NewPCG(9, 10))
	for _, s := range everyStored {
		f.Add(generate(r, s, 9, 5, false, s.colorType < ctGrayscaleAlpha), uint8(0))
		f.Add(generate(r, s, 9, 5, true, false), uint8(1))
	}
	for _, data := range testdata(f, "invalid-*.png") {
		f.Add(data, uint8(2))
	}
	f.Fuzz(func(t *testing.T, data []byte, shift uint8) {
		if largestSide(data) > 1<<10 {
			var mem memory.Shared
			_, pix, err := DecodeScaled(bytes.NewReader(data), &mem, uint(shift%(MaxShift+1)))
			if err != nil {
				assertNothingHeld(t, &mem)
			}
			if err := offheap.Free(&mem, pix); err != nil {
				t.Fatal(err)
			}
			return
		}
		checkAsStandard(t, "the file", data, uint(shift%(MaxShift+1)))
	})
}

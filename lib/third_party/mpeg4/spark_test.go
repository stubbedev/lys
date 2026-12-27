package mpeg4_test

import (
	"bytes"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/mpeg4"
)

// aviPackets are the packets of the AVI file at path, whose chunks are
// the encoder's as they are.
func aviPackets(t testing.TB, path string) [][]byte {
	t.Helper()
	f, err := demux.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var packets [][]byte
	for {
		p, err := f.ReadPacket()
		if errors.Is(err, io.EOF) {
			return packets
		}
		if err != nil {
			t.Fatal(err)
		}
		packets = append(packets, bytes.Clone(p.Data))
	}
}

// yuv is p's displayed picture, its planes back to back.
func yuv(p *mpeg4.Picture) []byte {
	var out []byte
	for _, plane := range []struct {
		pix          []uint8
		stride, w, h int
	}{{p.Y, p.StrideY, p.Width, p.Height}, {p.Cb, p.StrideC, (p.Width + 1) / 2, (p.Height + 1) / 2}, {p.Cr, p.StrideC, (p.Width + 1) / 2, (p.Height + 1) / 2}} {
		for y := range plane.h {
			out = append(out, plane.pix[y*plane.stride:][:plane.w]...)
		}
	}
	return out
}

// decodeOne decodes packet, which completes one picture.
func decodeOne(t testing.TB, d *mpeg4.Decoder, packet []byte) []byte {
	t.Helper()
	pics, err := d.Decode(packet)
	if err != nil {
		t.Fatal(err)
	}
	if len(pics) != 1 {
		t.Fatalf("%d pictures of one packet", len(pics))
	}
	return yuv(pics[0])
}

// Every picture of a Spark clip of a size of its own, coded with four
// vectors a macroblock and long coefficients, is the one FFmpeg decodes.
func TestSparkFixtureDecodes(t *testing.T) {
	want := []uint32{
		0xc6a95e1c, 0x0b16f145, 0x6ecd1e51, 0xc9ef3d72, 0x64865d9c,
		0xc2a57bc7, 0x657b5a9a, 0x4311fc3a, 0x9ecc8b08, 0x1fd2cb40,
	}
	packets := aviPackets(t, "testdata/spark.avi")
	if len(packets) != len(want) {
		t.Fatalf("%d packets, want %d", len(packets), len(want))
	}
	d := mpeg4.NewDecoder(mpeg4.SparkFourCC)
	for i, p := range packets {
		w, h, err := mpeg4.SparkSize(p)
		if err != nil || w != 70 || h != 50 {
			t.Errorf("packet %d names %dx%d: %v", i, w, h, err)
		}
		if got := crc32.ChecksumIEEE(decodeOne(t, d, p)); got != want[i] {
			t.Errorf("picture %d has CRC %#x, want %#x", i, got, want[i])
		}
	}
	if held := d.Flush(); len(held) != 0 {
		t.Errorf("%d pictures held back", len(held))
	}
}

// A Spark clip decodes as FFmpeg decodes it, but for the odd sample the
// two inverse transforms round apart, as they do for H.263.
func TestSparkMatchesFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	for _, c := range []struct {
		size string
		args []string
	}{
		{"176x144", nil},
		{"352x288", []string{"-qscale:v", "2", "-g", "300"}},
		{"320x240", []string{"-qscale:v", "31"}},
		{"160x120", []string{"-flags", "+mv4", "-mbd", "rd", "-trellis", "2"}},
		{"128x96", []string{"-qscale:v", "1", "-qmin", "1"}},
		{"500x20", []string{"-flags", "+mv4", "-mbd", "bits", "-me_range", "31"}},
		{"33x311", nil},
	} {
		t.Run(c.size, func(t *testing.T) {
			dir := t.TempDir()
			clip, raw := filepath.Join(dir, "clip.avi"), filepath.Join(dir, "clip.yuv")
			run(t, append(append([]string{"-f", "lavfi", "-i", "testsrc2=size=" + c.size + ":rate=25:duration=2", "-vf", "rotate=t:c=red,format=yuv420p", "-c:v", "flv"}, c.args...), clip)...)
			run(t, "-flags", "+bitexact", "-idct", "int", "-i", clip, "-fps_mode", "passthrough", "-pix_fmt", "yuv420p", "-f", "rawvideo", raw)
			want, err := os.ReadFile(raw)
			if err != nil {
				t.Fatal(err)
			}
			d := mpeg4.NewDecoder(mpeg4.SparkFourCC)
			packets := aviPackets(t, clip)
			if len(packets) != 50 {
				t.Fatalf("%d packets, want 50", len(packets))
			}
			for i, p := range packets {
				got := decodeOne(t, d, p)
				if len(want) < len(got) {
					t.Fatalf("FFmpeg decodes %d pictures of %d", i, len(packets))
				}
				off, most := differences(got, want[:len(got)])
				if off > 0.01 || most > 2 {
					t.Fatalf("picture %d differs from FFmpeg's by %.4f on average and %d at most", i, off, most)
				}
				want = want[len(got):]
			}
		})
	}
}

// differences are the mean and the largest difference of a's samples from
// b's.
func differences(a, b []byte) (mean float64, most int) {
	sum := 0
	for i, v := range a {
		d := max(int(v), int(b[i])) - min(int(v), int(b[i]))
		sum, most = sum+d, max(most, d)
	}
	return float64(sum) / float64(len(a)), most
}

func run(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %v: %v: %s", args, err, out)
	}
}

type bits []byte

func (b bits) at(i int) byte { return b[i/8] >> (7 - i%8) & 1 }

// put appends the n low bits of v to b, a bit a byte.
func put(b []byte, v uint32, n int) []byte {
	for i := n - 1; i >= 0; i-- {
		b = append(b, byte(v>>i&1))
	}
	return b
}

// pack is the bits of b, one a byte, eight a byte.
func pack(b []byte) []byte {
	out := make([]byte, (len(b)+7)/8)
	for i, v := range b {
		out[i/8] |= v << (7 - i%8)
	}
	return out
}

// sparkOf is the QCIF H.263 picture packet with a Spark header in place
// of its own, of version 0, whose macroblocks H.263 codes alike.
func sparkOf(packet []byte, picture uint32) []byte {
	const sizeQCIF = 3
	in := bits(packet)
	field := func(at, n int) (v uint32) {
		for i := range n {
			v = v<<1 | uint32(in.at(at+i))
		}
		return v
	}
	b := put(nil, 1, 17)
	b = put(b, 0, 5)
	b = put(b, field(22, 8), 8)
	b = put(b, sizeQCIF, 3)
	b = put(b, picture, 2)
	b = put(b, 1, 1)
	b = put(b, field(43, 5), 5)
	// One byte of extra information, which a decoder passes over.
	b = put(b, 1, 1)
	b = put(b, 0xa5, 8)
	b = put(b, 0, 1)
	for i := 50; i < 8*len(packet); i++ {
		b = append(b, in.at(i))
	}
	return pack(b)
}

const (
	intra = iota
	inter
	disposable
	reserved
)

// Spark's version 0 codes its macroblocks as H.263 does, and a disposable
// picture decodes as an inter picture that no later one refers to.
func TestSparkVersion0AndDisposablePictures(t *testing.T) {
	packets := aviPackets(t, "testdata/h263.avi")
	h263, spark := mpeg4.NewDecoder(""), mpeg4.NewDecoder(mpeg4.SparkFourCC)
	for i, p := range packets {
		want := decodeOne(t, h263, p)
		if i > 0 {
			if got := decodeOne(t, spark, sparkOf(p, disposable)); !bytes.Equal(got, want) {
				t.Errorf("disposable picture %d differs from H.263's", i)
			}
		}
		if got := decodeOne(t, spark, sparkOf(p, uint32(min(i, inter)))); !bytes.Equal(got, want) {
			t.Errorf("picture %d differs from H.263's", i)
		}
	}
}

func TestBrokenSparkFails(t *testing.T) {
	packets := aviPackets(t, "testdata/spark.avi")
	h263 := aviPackets(t, "testdata/h263.avi")
	header := func(version, size uint32, sides ...uint32) []byte {
		b := put(put(put(put(nil, 1, 17), version, 5), 0, 8), size, 3)
		for _, s := range sides {
			b = put(b, s, 16)
		}
		return pack(append(b, make([]byte, 80)...))
	}
	for name, c := range map[string]struct {
		packet []byte
		want   error
	}{
		"nothing":              {nil, mpeg4.ErrInvalid},
		"no start code":        {bytes.Repeat([]byte{0xff}, 40), mpeg4.ErrInvalid},
		"version 2":            {header(2, 3), mpeg4.ErrUnsupported},
		"the reserved size":    {header(0, 7), mpeg4.ErrInvalid},
		"a side of 0":          {header(1, 1, 0, 16), mpeg4.ErrInvalid},
		"65535x65535":          {header(1, 1, 65535, 65535), mpeg4.ErrUnsupported},
		"a quantizer of 0":     {header(0, 3), mpeg4.ErrInvalid},
		"the reserved picture": {sparkOf(h263[0], reserved), mpeg4.ErrInvalid},
		"a header alone":       {packets[0][:6], mpeg4.ErrInvalid},
		"half a picture":       {packets[0][:len(packets[0])/2], mpeg4.ErrInvalid},
		"no reference":         {packets[1], mpeg4.ErrInvalid},
	} {
		if pics, err := mpeg4.NewDecoder(mpeg4.SparkFourCC).Decode(c.packet); !errors.Is(err, c.want) || len(pics) != 0 {
			t.Errorf("%s: %d pictures and %v, want %v", name, len(pics), err, c.want)
		}
	}
	d := mpeg4.NewDecoder(mpeg4.SparkFourCC)
	decodeOne(t, d, packets[0])
	d.Reset()
	if _, err := d.Decode(packets[1]); !errors.Is(err, mpeg4.ErrInvalid) {
		t.Errorf("an inter picture after a reset: %v, want ErrInvalid", err)
	}
}

func TestSparkDecodesWithoutAllocating(t *testing.T) {
	packets := aviPackets(t, "testdata/spark.avi")
	d := mpeg4.NewDecoder(mpeg4.SparkFourCC)
	i := 0
	next := func() {
		if _, err := d.Decode(packets[i%len(packets)]); err != nil {
			t.Fatal(err)
		}
		i++
	}
	for range packets {
		next()
	}
	if allocs := testbuild.AllocsPerRun(2*len(packets), next); allocs != 0 {
		t.Errorf("%v allocations a picture", allocs)
	}
}

func FuzzSpark(f *testing.F) {
	for _, p := range aviPackets(f, "testdata/spark.avi")[:3] {
		f.Add(p)
	}
	intra := aviPackets(f, "testdata/spark.avi")[0]
	f.Fuzz(func(t *testing.T, packet []byte) {
		if w, h, err := mpeg4.SparkSize(packet); err != nil || w*h > 1<<16 {
			return
		}
		d := mpeg4.NewDecoder(mpeg4.SparkFourCC)
		if _, err := d.Decode(intra); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Decode(packet); err != nil && !errors.Is(err, mpeg4.ErrInvalid) && !errors.Is(err, mpeg4.ErrUnsupported) {
			t.Errorf("%v", err)
		}
	})
}

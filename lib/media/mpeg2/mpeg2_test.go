package mpeg2

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// rewriteVar, set, has the tests rewrite the synthetic fixtures.
const (
	rewriteVar      = "LYS_MPEG2_REWRITE"
	streamSuffix    = ".m2v"
	referenceSuffix = ".yuv.gz"
	fixtureDir      = "testdata"
	fixtureSeed     = 1
	// wantPSNR is how close each plane of each picture must come to
	// FFmpeg's decode, whose inverse DCT rounds otherwise.
	wantPSNR = 60
)

// encoded are the fixtures of FFmpeg's encoder, testdata/SOURCE.txt says
// how they were made, and what each is.
var encoded = []struct {
	name string
	want Sequence
}{
	{"mpeg1", Sequence{Width: 60, Height: 44, AspectX: 30000, AspectY: 22561, FrameRateNum: 25, FrameRateDen: 1, Progressive: true, MPEG1: true}},
	{"progressive", Sequence{Width: 60, Height: 44, AspectX: 4, AspectY: 3, FrameRateNum: 24000, FrameRateDen: 1001, Progressive: true}},
	{"interlaced", Sequence{Width: 64, Height: 64, AspectX: 16, AspectY: 9, FrameRateNum: 25, FrameRateDen: 1, ColorPrimaries: 1, TransferCharacteristics: 1, MatrixCoefficients: 1}},
	{"interlaced-422", Sequence{Width: 64, Height: 64, AspectX: 1, AspectY: 1, FrameRateNum: 30000, FrameRateDen: 1001}},
}

func stream(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtureDir, name+streamSuffix))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func reference(t testing.TB, name string) []byte {
	t.Helper()
	f, err := os.Open(filepath.Join(fixtureDir, name+referenceSuffix))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// ffmpegDecode is FFmpeg's decode of a stream, its planes one after the
// other, by its inverse DCT in floating point.
func ffmpegDecode(t testing.TB, es []byte) []byte {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg to compare with")
	}
	cmd := exec.Command(ffmpeg, "-v", "error", "-idct", "faani", "-f", "mpegvideo", "-i", "-", "-fps_mode", "passthrough", "-f", "rawvideo", "-")
	cmd.Stdin = bytes.NewReader(es)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, stderr.Bytes())
	}
	return out
}

func requireMatch(t *testing.T, got []shown, want []byte) {
	t.Helper()
	for i, p := range got {
		if len(want) < p.size() {
			t.Fatalf("%d pictures, the reference has %d", len(got), i)
		}
		if v := psnr(p, want); v < wantPSNR {
			t.Errorf("picture %d: PSNR %.1f dB against the reference, want %d", i, v, wantPSNR)
		}
		want = want[p.size():]
	}
	if len(want) > 0 {
		t.Errorf("%d pictures, the reference has %d bytes more", len(got), len(want))
	}
}

func fixtureNames() []string {
	var names []string
	for _, f := range encoded {
		names = append(names, f.name)
	}
	for _, s := range syntheticStreams() {
		names = append(names, s.name)
	}
	return names
}

func TestDecodeMatchesTheReference(t *testing.T) {
	for _, name := range fixtureNames() {
		t.Run(name, func(t *testing.T) {
			requireMatch(t, decodeAll(t, NewDecoder(), splitPackets(stream(t, name))), reference(t, name))
		})
	}
}

// The synthetic fixtures are what the writer writes, and use what they
// are there to test.
func TestTheSyntheticFixturesAreWhatTheWriterWrites(t *testing.T) {
	for _, s := range syntheticStreams() {
		t.Run(s.name, func(t *testing.T) {
			es, used := s.stream(fixtureSeed)
			for _, mode := range s.uses {
				if !slices.Contains(used, mode) {
					t.Errorf("no macroblock uses %q, only %q", mode, used)
				}
			}
			if os.Getenv(rewriteVar) != "" {
				rewrite(t, s.name, es)
			}
			if !bytes.Equal(es, stream(t, s.name)) {
				t.Errorf("the fixture is not what the writer writes; %s=1 rewrites it", rewriteVar)
			}
		})
	}
}

func rewrite(t *testing.T, name string, es []byte) {
	t.Helper()
	var z bytes.Buffer
	w, err := gzip.NewWriterLevel(&z, gzip.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(ffmpegDecode(t, es)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for suffix, b := range map[string][]byte{streamSuffix: es, referenceSuffix: z.Bytes()} {
		if err := os.WriteFile(filepath.Join(fixtureDir, name+suffix), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Streams of other seeds than the fixtures' decode as FFmpeg does too.
func TestRandomStreamsMatchFFmpeg(t *testing.T) {
	const seeds = 6
	for _, s := range syntheticStreams() {
		t.Run(s.name, func(t *testing.T) {
			for seed := range uint64(seeds) {
				es, _ := s.stream(fixtureSeed + 1 + seed)
				requireMatch(t, decodeAll(t, NewDecoder(), splitPackets(es)), ffmpegDecode(t, es))
			}
		})
	}
}

func TestParseSequence(t *testing.T) {
	for _, c := range encoded {
		if got, err := ParseSequence(stream(t, c.name)); err != nil || got != c.want {
			t.Errorf("%s: %+v, %v; want %+v", c.name, got, err, c.want)
		}
	}
	header := stream(t, "mpeg1")[:12]
	odd := bytes.Clone(header)
	odd[7] = 12<<4 | 9
	if got, err := ParseSequence(odd); err != nil || got.AspectX*44*10950 != got.AspectY*60*10000 || got.FrameRateNum != 0 {
		t.Errorf("MPEG-1 aspect code 12 and a reserved frame rate: %+v, %v", got, err)
	}
	extended := func(change func(b []byte)) []byte {
		b := bytes.Clone(stream(t, "progressive"))
		change(b[bytes.Index(b, []byte{0, 0, 1, extensionStart})+4:])
		return b
	}
	for _, c := range []struct {
		name string
		data []byte
		want error
	}{
		{"nothing", nil, ErrInvalidPacket},
		{"no sequence header", []byte{0, 0, 1, groupStart, 0, 0, 0, 0}, ErrInvalidPacket},
		{"no size", slices.Concat(header[:4], []byte{0, 0, 0}, header[7:]), ErrInvalidPacket},
		{"a header cut short", header[:9], ErrInvalidPacket},
		{"an extension cut short", slices.Concat(header, []byte{0, 0, 1, extensionStart, 0x14, 0x82}), ErrInvalidPacket},
		{"4:4:4", extended(func(b []byte) { b[1] |= chroma420<<1 | chroma422<<1 }), ErrUnsupported},
		{"a scalable stream", extended(func(b []byte) { b[0] = sequenceScalable << 4 }), ErrUnsupported},
	} {
		if _, err := ParseSequence(c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

// A picture's PTS is that of the packet it was coded in, so in display
// order they rise.
func TestPicturesComeOutInDisplayOrderWithTheirOwnPTS(t *testing.T) {
	var order []int
	for _, p := range decodeAll(t, NewDecoder(), splitPackets(stream(t, "frames-tff"))) {
		order = append(order, int(p.pts/frameTime))
	}
	if want := []int{1, 0, 2, 4, 5, 3}; !slices.Equal(order, want) {
		t.Errorf("pictures of packets %v, want %v", order, want)
	}
}

// packetsOf are the packets of a stream written by hand.
func packetsOf(write func(w *streamWriter)) [][]byte {
	w := newStreamWriter(fixtureSeed)
	write(w)
	return splitPackets(w.b)
}

var small = synthSequence{width: 32, height: 32, progressive: true}

func whole(coding codingType) synthPicture {
	return synthPicture{coding: coding, structure: frameStructure, framePred: true}
}

// display is which packets' pictures come out, in order.
func display(t *testing.T, d *Decoder, packets [][]byte) []int {
	t.Helper()
	order := []int{}
	for _, p := range decodeAll(t, d, packets) {
		order = append(order, int(p.pts/frameTime))
	}
	return order
}

func TestPicturesWithoutTheirReferencesAreDropped(t *testing.T) {
	s := small
	for _, c := range []struct {
		name  string
		write func(w *streamWriter)
		want  []int
	}{
		{"the leading B pictures of an open group", func(w *streamWriter) {
			w.sequence(s)
			w.group(false, false)
			w.picture(s, whole(codingI))
			w.picture(s, whole(codingB))
			w.picture(s, whole(codingP))
			w.picture(s, whole(codingB))
		}, []int{0, 3, 2}},
		{"none of a closed group", func(w *streamWriter) {
			w.sequence(s)
			w.group(true, false)
			w.picture(s, whole(codingI))
			b := whole(codingB)
			b.backwardOnly = true
			w.picture(s, b)
			w.picture(s, whole(codingP))
		}, []int{1, 0, 2}},
		{"the leading B pictures after a broken link", func(w *streamWriter) {
			w.sequence(s)
			w.picture(s, whole(codingI))
			w.group(false, true)
			w.picture(s, whole(codingI))
			w.picture(s, whole(codingB))
			w.picture(s, whole(codingP))
			w.picture(s, whole(codingB))
		}, []int{0, 1, 4, 3}},
		{"those of an open group after the first", func(w *streamWriter) {
			w.sequence(s)
			w.picture(s, whole(codingI))
			w.group(false, false)
			w.picture(s, whole(codingI))
			w.picture(s, whole(codingB))
		}, []int{0, 2, 1}},
		{"a P picture before the first I picture", func(w *streamWriter) {
			w.sequence(s)
			w.group(false, false)
			w.picture(s, whole(codingB))
			w.picture(s, whole(codingP))
			w.picture(s, whole(codingI))
			w.picture(s, whole(codingP))
		}, []int{2, 3}},
		{"not a P picture after a sequence header, as streams without I pictures begin", func(w *streamWriter) {
			w.sequence(s)
			w.picture(s, whole(codingP))
			w.picture(s, whole(codingP))
		}, []int{0, 1}},
	} {
		if got := display(t, NewDecoder(), packetsOf(c.write)); !slices.Equal(got, c.want) {
			t.Errorf("%s: pictures of packets %v, want %v", c.name, got, c.want)
		}
	}
}

// After a Reset, decoding from an I picture gives the pictures the whole
// stream does, but for the leading B pictures, which are lost.
func TestResetDecodesFromAnyIPicture(t *testing.T) {
	packets := splitPackets(stream(t, "progressive"))
	d := NewDecoder()
	want := decodeAll(t, d, packets)
	from := -1
	for i, p := range packets {
		if i > 0 && bytes.Contains(p, []byte{0, 0, 1, groupStart}) {
			from = i
		}
	}
	if from < 0 {
		t.Fatal("the stream has one group of pictures")
	}
	if _, err := d.Decode(packets[1], 0); err != nil {
		t.Fatal(err)
	}
	d.Reset()
	got := decodeAll(t, d, packets[from:])
	var after []shown
	for i, p := range want {
		if p.pts == time.Duration(from)*frameTime {
			after = want[i:]
		}
	}
	if len(got) == 0 || len(got) != len(after) {
		t.Fatalf("%d pictures from the second group on, want %d", len(got), len(after))
	}
	for i := range got {
		if !slices.EqualFunc(got[i].planes[:], after[i].planes[:], bytes.Equal) {
			t.Errorf("picture %d differs from the one decoded from the start", i)
		}
	}
}

func TestALowDelayStreamHoldsNothingBack(t *testing.T) {
	s := small
	s.lowDelay = true
	d := NewDecoder()
	for i, p := range packetsOf(func(w *streamWriter) {
		w.sequence(s)
		w.picture(s, whole(codingI))
		w.picture(s, whole(codingP))
	}) {
		if pictures, err := d.Decode(p, 0); err != nil || len(pictures) != 1 {
			t.Errorf("packet %d: %d pictures, %v; want 1", i, len(pictures), err)
		}
	}
	if left := d.Flush(); len(left) != 0 {
		t.Errorf("%d pictures held back", len(left))
	}
}

func TestASequenceHeaderChangesTheSize(t *testing.T) {
	first, second := splitPackets(stream(t, "progressive")), splitPackets(stream(t, "interlaced-422"))
	want := slices.Concat(decodeAll(t, NewDecoder(), first), decodeAll(t, NewDecoder(), second))
	got := decodeAll(t, NewDecoder(), slices.Concat(first, second))
	if len(got) != len(want) {
		t.Fatalf("%d pictures, want %d", len(got), len(want))
	}
	for i := range got {
		if !slices.EqualFunc(got[i].planes[:], want[i].planes[:], bytes.Equal) {
			t.Errorf("picture %d differs from the streams' decoded apart", i)
		}
	}
}

// Fields decode alike whether a packet has one or both of a frame.
func TestFieldsMayComeInPacketsOfTheirOwn(t *testing.T) {
	packets := splitPackets(stream(t, "fields-tff"))
	want := decodeAll(t, NewDecoder(), packets)
	var apart [][]byte
	picture := []byte{0, 0, 1, pictureStart}
	for _, p := range packets {
		at := bytes.LastIndex(p, picture)
		apart = append(apart, p[:at], p[at:])
	}
	got := decodeAll(t, NewDecoder(), apart)
	if len(got) != len(want) {
		t.Fatalf("%d pictures, want %d", len(got), len(want))
	}
	for i := range got {
		if !slices.EqualFunc(got[i].planes[:], want[i].planes[:], bytes.Equal) {
			t.Errorf("picture %d differs", i)
		}
	}
}

// A field whose other never comes fills both its frame's fields.
func TestAFieldAloneIsShownAsAFrame(t *testing.T) {
	packets := splitPackets(stream(t, "fields-tff"))
	alone := packets[0][:bytes.LastIndex(packets[0], []byte{0, 0, 1, pictureStart})]
	got := decodeAll(t, NewDecoder(), [][]byte{alone})
	if len(got) != 1 {
		t.Fatalf("%d pictures, want 1", len(got))
	}
	const width = 64
	for y := 0; y < width; y += 2 {
		if !bytes.Equal(got[0].planes[0][y*width:][:width], got[0].planes[0][(y+1)*width:][:width]) {
			t.Fatalf("lines %d and %d differ", y, y+1)
		}
	}
}

// sliceAt is where the data of the slice in a row begins in a packet.
func sliceAt(t *testing.T, packet []byte, row int) int {
	t.Helper()
	at := bytes.Index(packet, []byte{0, 0, 1, byte(sliceStartMin + row)})
	if at < 0 {
		t.Fatalf("no slice in row %d", row)
	}
	return at + 4
}

// A slice that is lost or broken shows the reference picture in its
// place, or grey where there is none, and the slices around it decode.
func TestABrokenSliceIsConcealed(t *testing.T) {
	const row, width = 1, 64
	for _, c := range []struct {
		name  string
		spoil func(packet []byte, at int) []byte
	}{
		{"broken", func(packet []byte, at int) []byte {
			packet[at] = 0
			return packet
		}},
		{"lost", func(packet []byte, at int) []byte {
			return slices.Delete(packet, at-4, at+bytes.Index(packet[at:], []byte{0, 0, 1}))
		}},
	} {
		for _, coded := range []int{0, 1} {
			packets := splitPackets(stream(t, "interlaced"))[:2]
			want := decodeAll(t, NewDecoder(), packets)
			packets[coded] = bytes.Clone(packets[coded])
			packets[coded] = c.spoil(packets[coded], sliceAt(t, packets[coded], row))
			got := decodeAll(t, NewDecoder(), packets)
			if len(got) != len(want) {
				t.Fatalf("%s slice: %d pictures, want %d", c.name, len(got), len(want))
			}
			from, to := row*mbSize*width, (row+1)*mbSize*width
			luma, whole := got[coded].planes[0], want[coded].planes[0]
			concealed := bytes.Repeat([]byte{neutral}, to-from)
			if coded == 1 {
				concealed = got[0].planes[0][from:to]
			}
			if !bytes.Equal(luma[from:to], concealed) {
				t.Errorf("%s slice of picture %d: its row is not the reference's", c.name, coded)
			}
			if !bytes.Equal(luma[:from], whole[:from]) || !bytes.Equal(luma[to:], whole[to:]) {
				t.Errorf("%s slice of picture %d: other rows changed", c.name, coded)
			}
		}
	}
}

func TestDecodeRejectsWhatItCannotDecode(t *testing.T) {
	good := splitPackets(stream(t, "progressive"))
	picture := bytes.Index(good[0], []byte{0, 0, 1, pictureStart})
	slice := sliceAt(t, good[0], 0) - 4
	withCoding := func(coding codingType) []byte {
		b := bytes.Clone(good[0])
		b[picture+5] = b[picture+5]&^0x38 | byte(coding)<<3
		return b
	}
	var broken []byte
	for _, code := range []byte{1, 2, 3} {
		broken = append(broken, 0, 0, 1, code, 0, 0xff)
	}
	large := newStreamWriter(fixtureSeed)
	large.sequence(synthSequence{width: 4095, height: 4095})
	for _, c := range []struct {
		name   string
		packet []byte
		want   error
	}{
		{"an empty packet", nil, ErrInvalidPacket},
		{"no start code", []byte("not MPEG video"), ErrInvalidPacket},
		{"headers alone", good[0][:picture], ErrInvalidPacket},
		{"a picture without a sequence header", good[0][picture:], ErrInvalidPacket},
		{"a picture without its extension", slices.Concat(good[0][:picture+9], good[0][slice:]), ErrInvalidPacket},
		{"a picture without slices", good[0][:slice], ErrInvalidPacket},
		{"a picture of broken slices", slices.Concat(good[0][:slice], broken), ErrInvalidPacket},
		{"a D picture", withCoding(codingD), ErrUnsupported},
		{"a reserved picture type", withCoding(7), ErrInvalidPacket},
		{"a picture too large", slices.Concat(large.b, good[0][picture:]), ErrUnsupported},
	} {
		if pictures, err := NewDecoder().Decode(c.packet, 0); !errors.Is(err, c.want) || pictures != nil {
			t.Errorf("%s: %d pictures, %v; want %v", c.name, len(pictures), err, c.want)
		}
	}
	d := NewDecoder()
	if _, err := d.Decode([]byte("not MPEG video"), 0); err == nil {
		t.Fatal("no error")
	}
	if got := decodeAll(t, d, good); len(got) != len(good) {
		t.Errorf("%d pictures after an error, want %d", len(got), len(good))
	}
}

// Whatever a packet holds, decoding it ends, and every picture it gives is
// whole.
func TestDamagedStreamsDoNotPanic(t *testing.T) {
	const rounds = 40
	rng := rand.New(rand.NewPCG(1, 2))
	for _, name := range fixtureNames() {
		packets := splitPackets(stream(t, name))
		for range rounds {
			d := NewDecoder()
			for _, p := range packets {
				p = bytes.Clone(p)
				switch rng.IntN(3) {
				case 0:
					p = p[:rng.IntN(len(p)+1)]
				case 1:
					for range 1 + rng.IntN(4) {
						p[rng.IntN(len(p))] = byte(rng.IntN(256))
					}
				}
				decodeUntrusted(t, d, p)
			}
			d.Flush()
		}
	}
}

func decodeUntrusted(t *testing.T, d *Decoder, packet []byte) {
	t.Helper()
	pictures, err := d.Decode(packet, 0)
	if err != nil && !errors.Is(err, ErrInvalidPacket) && !errors.Is(err, ErrUnsupported) {
		t.Fatalf("an error of neither kind: %v", err)
	}
	for _, p := range pictures {
		show(p)
	}
}

func FuzzDecode(f *testing.F) {
	for _, name := range fixtureNames() {
		f.Add(stream(f, name))
	}
	f.Fuzz(func(t *testing.T, es []byte) {
		if s, err := ParseSequence(es); err == nil && s.Width*s.Height > 1<<16 {
			return
		}
		d := NewDecoder()
		for _, p := range splitPackets(es) {
			decodeUntrusted(t, d, p)
		}
		d.Flush()
	})
}

func TestDecodeAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for _, name := range []string{"interlaced", "fields-tff"} {
		packets := splitPackets(stream(t, name))
		d := NewDecoder()
		decodeAll(t, d, packets)
		i := 0
		if allocs := testbuild.AllocsPerRun(2*len(packets), func() {
			if _, err := d.Decode(packets[i%len(packets)], 0); err != nil {
				t.Fatal(err)
			}
			i++
		}); allocs != 0 {
			t.Errorf("%s: Decode allocates %.1f times per packet, want 0", name, allocs)
		}
	}
}

func BenchmarkDecode(b *testing.B) {
	packets := splitPackets(stream(b, "interlaced"))
	d := NewDecoder()
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		if _, err := d.Decode(packets[i%len(packets)], 0); err != nil {
			b.Fatal(err)
		}
	}
}

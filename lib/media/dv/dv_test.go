package dv_test

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/media/dv"
	"github.com/stubbedev/lys/lib/media/dv/dvtest"
)

type coding struct {
	width, lines int
	ratio        image.YCbCrSubsampleRatio
	options      dvtest.Options
	system       dv.System
	bytes        int
}

var (
	sd411 = image.YCbCrSubsampleRatio411
	sd420 = image.YCbCrSubsampleRatio420
	s422  = image.YCbCrSubsampleRatio422
)

var codings = []coding{
	{720, 480, sd411, dvtest.Options{}, dv.System525, 120000},
	{720, 480, sd411, dvtest.Options{Mode248: true}, dv.System525, 120000},
	{720, 576, sd420, dvtest.Options{}, dv.System625, 144000},
	{720, 576, sd420, dvtest.Options{Mode248: true}, dv.System625, 144000},
	{720, 576, sd411, dvtest.Options{}, dv.System625, 144000},
	{720, 480, s422, dvtest.Options{}, dv.System525, 240000},
	{720, 576, s422, dvtest.Options{Mode248: true}, dv.System625, 288000},
	{1280, 1080, s422, dvtest.Options{}, dv.System1080i60, 480000},
	{1280, 1080, s422, dvtest.Options{FieldDCT: true}, dv.System1080i60, 480000},
	{1280, 1080, s422, dvtest.Options{Lines1035: true}, dv.System1035i60, 480000},
	{1440, 1080, s422, dvtest.Options{}, dv.System1080i50, 576000},
	{1440, 1080, s422, dvtest.Options{FieldDCT: true}, dv.System1080i50, 576000},
	{960, 720, s422, dvtest.Options{}, dv.System720p60, 240000},
	{960, 720, s422, dvtest.Options{SecondFrame: true}, dv.System720p60, 240000},
	{960, 720, s422, dvtest.Options{Hz50: true}, dv.System720p50, 288000},
	{960, 720, s422, dvtest.Options{Hz50: true, SecondFrame: true, FieldDCT: true}, dv.System720p50, 288000},
	{720, 480, sd411, dvtest.Options{Display: dvtest.Display16x9}, dv.System525, 120000},
	{720, 576, sd420, dvtest.Options{Display: dvtest.Display4x3}, dv.System625, 144000},
	{720, 576, s422, dvtest.Options{Display: dvtest.Display16x9}, dv.System625, 288000},
}

func (c coding) String() string {
	return fmt.Sprintf("%dx%d %v %+v", c.width, c.lines, c.ratio, c.options)
}

// worst is the largest difference the coding leaves in the test
// picture: the field DCT of a progressive picture rings more at the
// corners of its rectangle.
func (c coding) worst() int {
	if c.options.FieldDCT {
		return 12
	}
	return 8
}

func (c coding) picture(seed int) *image.YCbCr { return picture(c.width, c.lines, c.ratio, seed) }

func picture(width, lines int, ratio image.YCbCrSubsampleRatio, seed int) *image.YCbCr {
	p := image.NewYCbCr(image.Rect(0, 0, width, lines), ratio)
	for y := range lines {
		for x := range width {
			v := 40 + (x+seed)*160/width + y*20/lines
			switch {
			case x >= 200 && x < 330 && y >= 100 && y < 220:
				v = 220
			case x >= 400 && x < 464 && y >= 300 && y < 364 && (x/2+y/2)%2 == 0:
				v = 30
			}
			p.Y[y*p.YStride+x] = uint8(v)
		}
	}
	cw := p.CStride
	for i := range p.Cb {
		x, y := i%cw, i/cw
		p.Cb[i] = uint8(90 + x*80/cw)
		p.Cr[i] = uint8(170 - y*80/(len(p.Cr)/cw))
	}
	return p
}

func encode(t testing.TB, p *image.YCbCr, o dvtest.Options) []byte {
	t.Helper()
	frame, err := dvtest.Encode(p, o)
	if err != nil {
		t.Fatal(err)
	}
	return frame
}

func difference(a, b []byte) (worst int, mean float64) {
	sum := 0
	for i := range a {
		d := int(a[i]) - int(b[i])
		d = max(d, -d)
		worst, sum = max(worst, d), sum+d
	}
	return worst, float64(sum) / float64(len(a))
}

func TestDecodesWhatItsEncoderCodes(t *testing.T) {
	for _, c := range codings {
		t.Run(c.String(), func(t *testing.T) {
			t.Parallel()
			want := c.picture(0)
			frame := encode(t, want, c.options)
			if len(frame) != c.bytes {
				t.Fatalf("a frame of %d bytes, want %d", len(frame), c.bytes)
			}
			var d dv.Decoder
			f, err := d.Decode(frame)
			if err != nil {
				t.Fatal(err)
			}
			got := f.Picture
			if f.System != c.system || f.Concealed != 0 || got.Rect != want.Rect || got.SubsampleRatio != c.ratio {
				t.Fatalf("a %v %v frame of %v, %d segments concealed", f.System, got.SubsampleRatio, got.Rect, f.Concealed)
			}
			for _, plane := range []struct {
				name      string
				got, want []byte
			}{{"Y", got.Y, want.Y}, {"Cb", got.Cb, want.Cb}, {"Cr", got.Cr, want.Cr}} {
				if worst, mean := difference(plane.got, plane.want); worst > c.worst() || mean > 0.25 {
					t.Errorf("%s differs by up to %d, %.2f on average", plane.name, worst, mean)
				}
			}
		})
	}
}

// A DV25 or DVCPRO50 frame's display aspect is its VAUX source control
// pack's DISP field, as SMPTE 314M codes it or, at APT 0, IEC 61834; a
// frame without the pack states none; DVCPRO HD is 16:9.
func TestAspect(t *testing.T) {
	for _, c := range []struct {
		coding coding
		x, y   int
	}{
		{coding{720, 480, sd411, dvtest.Options{Display: dvtest.Display4x3}, dv.System525, 0}, 4, 3},
		{coding{720, 480, sd411, dvtest.Options{Display: dvtest.Display16x9}, dv.System525, 0}, 16, 9},
		{coding{720, 576, sd420, dvtest.Options{Display: dvtest.Display4x3}, dv.System625, 0}, 4, 3},
		{coding{720, 576, sd420, dvtest.Options{Display: dvtest.Display16x9}, dv.System625, 0}, 16, 9},
		{coding{720, 576, sd411, dvtest.Options{Display: dvtest.Display16x9}, dv.System625, 0}, 16, 9},
		{coding{720, 480, s422, dvtest.Options{Display: dvtest.Display16x9}, dv.System525, 0}, 16, 9},
		{coding{720, 576, s422, dvtest.Options{Display: dvtest.Display4x3}, dv.System625, 0}, 4, 3},
		{coding{720, 480, sd411, dvtest.Options{}, dv.System525, 0}, 0, 0},
		{coding{720, 576, s422, dvtest.Options{}, dv.System625, 0}, 0, 0},
		{coding{1280, 1080, s422, dvtest.Options{}, dv.System1080i60, 0}, 16, 9},
		{coding{1440, 1080, s422, dvtest.Options{}, dv.System1080i50, 0}, 16, 9},
		{coding{960, 720, s422, dvtest.Options{Hz50: true}, dv.System720p50, 0}, 16, 9},
	} {
		t.Run(c.coding.String(), func(t *testing.T) {
			frame := encode(t, c.coding.picture(0), c.coding.options)
			if x, y, err := dv.Aspect(frame); err != nil || x != c.x || y != c.y {
				t.Errorf("aspect %d:%d, %v, want %d:%d", x, y, err, c.x, c.y)
			}
		})
	}
	if _, _, err := dv.Aspect(make([]byte, 80)); !errors.Is(err, dv.ErrInvalidFrame) {
		t.Errorf("a frame of one DIF block: %v, want ErrInvalidFrame", err)
	}
}

// The DISP code of 16:9 differs between SMPTE 314M and IEC 61834: each
// in a frame of the other standard's APT is 4:3.
func TestAspectReadsDISPByTheFramesStandard(t *testing.T) {
	for _, c := range []struct {
		name  string
		ratio image.YCbCrSubsampleRatio
		lines int
	}{{"SMPTE 314M", sd411, 480}, {"IEC 61834", sd420, 576}} {
		frame := encode(t, picture(720, c.lines, c.ratio, 0), dvtest.Options{Display: dvtest.Display16x9})
		pc2 := vauxSourceControlPC2(t, frame)
		frame[pc2] ^= 0x02 ^ 0x07
		if x, y, err := dv.Aspect(frame); err != nil || x != 4 || y != 3 {
			t.Errorf("%s with the other standard's 16:9: %d:%d, %v, want 4:3", c.name, x, y, err)
		}
	}
}

func vauxSourceControlPC2(t *testing.T, frame []byte) int {
	t.Helper()
	const blockBytes, firstVAUX, packs, packBytes = 80, 3, 15, 5
	for b := firstVAUX; b < firstVAUX+3; b++ {
		for p := range packs {
			if i := b*blockBytes + 3 + p*packBytes; frame[i] == 0x61 {
				return i + 2
			}
		}
	}
	t.Fatal("no VAUX source control pack")
	return 0
}

func TestRejectsMalformedFrames(t *testing.T) {
	ntsc := encode(t, codings[0].picture(0), dvtest.Options{})
	with := func(edit func([]byte) []byte) []byte { return edit(append([]byte(nil), ntsc...)) }
	for _, c := range []struct {
		name  string
		frame []byte
	}{
		{"empty", nil},
		{"shorter than a DIF block", ntsc[:79]},
		{"truncated", ntsc[:len(ntsc)-1]},
		{"a DIF sequence short", ntsc[:len(ntsc)-12000]},
		{"three channels", append(append(append([]byte(nil), ntsc...), ntsc...), ntsc...)},
		{"a 625-line header on 525 lines", with(func(b []byte) []byte { b[3] |= 0x80; return b })},
		{"a sequence opening with a video block", with(func(b []byte) []byte { b[12000] = 0x9f; return b })},
		{"sequences out of order", with(func(b []byte) []byte { b[12001] = 0x27; return b })},
		{"a second channel's mark", with(func(b []byte) []byte { b[1] |= 0x08; return b })},
	} {
		t.Run(c.name, func(t *testing.T) {
			var d dv.Decoder
			if f, err := d.Decode(c.frame); !errors.Is(err, dv.ErrInvalidFrame) {
				t.Fatalf("Decode is %v, %v; want ErrInvalidFrame", f, err)
			}
		})
	}
}

// The VS pack's PC3 in dvtest's frames: pack 39 of the first DIF
// sequence, the tenth of its third VAUX block.
const sourcePC3 = 5*80 + 3 + 9*5 + 3

func TestRejectsMalformedHDFrames(t *testing.T) {
	hd := encode(t, codings[7].picture(0), codings[7].options)
	lines1035 := encode(t, codings[9].picture(0), codings[9].options)
	p720 := encode(t, codings[12].picture(0), codings[12].options)
	with := func(frame []byte, edit func([]byte)) []byte {
		b := slices.Clone(frame)
		edit(b)
		return b
	}
	for _, c := range []struct {
		name  string
		frame []byte
	}{
		{"three channels of 1080 lines", hd[:360000]},
		{"a 1080-line frame from the third channel", with(hd, func(b []byte) { b[1] &^= 0x04 })},
		{"a third channel's mark in the second", with(hd, func(b []byte) { b[120001] &^= 0x04 })},
		{"a 1080-line frame of a 720-line signal type", with(hd, func(b []byte) { b[sourcePC3] = 0xd8 })},
		{"1035 lines at 50 Hz", with(lines1035, func(b []byte) { b[3] |= 0x80 })},
		{"a reserved HD signal type", with(hd, func(b []byte) { b[sourcePC3] = 0xdf })},
		{"two 720-line video frames", append(slices.Clone(p720), encode(t, codings[13].picture(0), codings[13].options)...)},
		{"a 720-line video frame of one channel", p720[:120000]},
		{"a 720-line video frame from the second channel", p720[120000:]},
	} {
		t.Run(c.name, func(t *testing.T) {
			var d dv.Decoder
			if f, err := d.Decode(c.frame); !errors.Is(err, dv.ErrInvalidFrame) {
				t.Fatalf("Decode is %v, %v; want ErrInvalidFrame", f, err)
			}
		})
	}
}

func TestConcealsSegmentsFlaggedAsErrors(t *testing.T) {
	first := codings[2].picture(0)
	second := codings[2].picture(300)
	var d dv.Decoder
	if _, err := d.Decode(encode(t, first, dvtest.Options{})); err != nil {
		t.Fatal(err)
	}
	before := append([]byte(nil), first.Y...)
	f, err := d.Decode(encode(t, second, dvtest.Options{Error: true}))
	if err != nil {
		t.Fatal(err)
	}
	if f.Concealed != 1 {
		t.Fatalf("%d segments concealed, want 1", f.Concealed)
	}
	kept, changed := 0, 0
	for y := range 576 {
		for x := range 720 {
			i := y*f.Picture.YStride + x
			switch d := int(f.Picture.Y[i]) - int(second.Y[i]); {
			case d >= -24 && d <= 24:
				changed++
			case int(f.Picture.Y[i])-int(before[i]) >= -24 && int(f.Picture.Y[i])-int(before[i]) <= 24:
				kept++
			}
		}
	}
	if segment := 5 * 16 * 16; kept < segment/2 || changed < 720*576-segment {
		t.Errorf("%d pixels kept the last frame's and %d took the new one's, want one segment's kept", kept, changed)
	}
}

// Seven compressed macroblocks into a DIF sequence: its first video
// block's STA and QNO, and the byte of its first block's mode and class.
const (
	firstQNO   = 7*80 + 3
	firstClass = firstQNO + 2
)

func TestConcealsHDSegments(t *testing.T) {
	hd := encode(t, codings[7].picture(0), codings[7].options)
	with := func(edit func([]byte)) []byte {
		b := slices.Clone(hd)
		edit(b)
		return b
	}
	for _, c := range []struct {
		name      string
		frame     []byte
		concealed int
	}{
		{"flagged as an error", encode(t, codings[7].picture(0), dvtest.Options{Error: true}), 1},
		{"of QNO 0, which Table 26 has no step for", with(func(b []byte) { b[firstQNO] &^= 0x0f }), 1},
		{"of QNO 15 in class 3, a cell Table 26 leaves empty", with(func(b []byte) { b[firstQNO] |= 0x0f; b[firstClass] |= 0x30 }), 1},
		{"of QNO 1 in class 3, which Table 26 has", with(func(b []byte) { b[firstQNO] = b[firstQNO]&0xf0 | 1; b[firstClass] |= 0x30 }), 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			var d dv.Decoder
			f, err := d.Decode(c.frame)
			if err != nil || f.Concealed != c.concealed {
				t.Fatalf("Decode is %v, %v; want %d segments concealed", f, err, c.concealed)
			}
		})
	}
}

func TestSplits720LineDIFFrames(t *testing.T) {
	first, second := codings[12].picture(0), codings[12].picture(150)
	halves := func(o dvtest.Options) ([]byte, []byte) {
		a := encode(t, first, o)
		o.SecondFrame = true
		return a, encode(t, second, o)
	}
	for _, c := range []struct {
		output dvtest.Output
		want   [2]int
	}{
		{dvtest.OutputInOrder, [2]int{0, 1}},
		{dvtest.OutputReversed, [2]int{1, 0}},
		{dvtest.OutputFirstTwice, [2]int{0, 0}},
		{dvtest.OutputSecondTwice, [2]int{1, 1}},
	} {
		a, b := halves(dvtest.Options{Output: c.output})
		frame := append(slices.Clone(a), b...)
		got, err := dv.AppendVideoFrames(nil, frame)
		if err != nil || len(got) != 2 {
			t.Fatalf("output %d: %d frames, %v", c.output, len(got), err)
		}
		pictures := [2]*image.YCbCr{first, second}
		var d dv.Decoder
		for i, vf := range got {
			fr, err := d.Decode(vf)
			if err != nil {
				t.Fatalf("output %d frame %d: %v", c.output, i, err)
			}
			if worst, _ := difference(fr.Picture.Y, pictures[c.want[i]].Y); worst > 8 || fr.System != dv.System720p60 {
				t.Errorf("output %d frame %d: a %v frame differing from picture %d by up to %d", c.output, i, fr.System, c.want[i], worst)
			}
		}
	}
	for _, i := range []int{0, 5, 7, 10, 12, 14} {
		frame := encode(t, codings[i].picture(0), codings[i].options)
		if got, err := dv.AppendVideoFrames(nil, frame); err != nil || len(got) != 1 || len(got[0]) != len(frame) {
			t.Errorf("%v: %d frames, %v; want the one", codings[i], len(got), err)
		}
	}
	if got, err := dv.AppendVideoFrames(nil, make([]byte, 400)); !errors.Is(err, dv.ErrInvalidFrame) || len(got) != 0 {
		t.Errorf("400 bytes: %d frames, %v; want ErrInvalidFrame", len(got), err)
	}
}

func FuzzDecode(f *testing.F) {
	var frames [][]byte
	for _, i := range []int{0, 3, 5, 8, 11, 15} {
		c := codings[i]
		frames = append(frames, encode(f, c.picture(0), c.options))
	}
	frames = append(frames, append(encode(f, codings[12].picture(0), codings[12].options), frames[5]...))
	f.Add(uint8(0), uint32(0), []byte{}, uint32(0))
	f.Add(uint8(1), uint32(7*80+3), []byte{0x7f, 0xff, 0xff}, uint32(0))
	f.Add(uint8(2), uint32(130*80+20), []byte{0xfc, 0x00, 0xff, 0xfe}, uint32(0))
	f.Add(uint8(0), uint32(3), []byte{0x80}, uint32(60000))
	f.Add(uint8(3), uint32(sourcePC3), []byte{0xd8}, uint32(0))
	f.Add(uint8(4), uint32(firstQNO), []byte{0x00}, uint32(0))
	f.Add(uint8(5), uint32(1), []byte{0x03}, uint32(0))
	f.Add(uint8(6), uint32(sourcePC3+5), []byte{0x3c}, uint32(400000))
	f.Fuzz(func(t *testing.T, which uint8, at uint32, patch []byte, cut uint32) {
		frame := slices.Clone(frames[int(which)%len(frames)])
		copy(frame[int(at%uint32(len(frame))):], patch)
		if cut != 0 {
			frame = frame[:int(cut%uint32(len(frame)))]
		}
		videoFrames, err := dv.AppendVideoFrames(nil, frame)
		if err != nil && !errors.Is(err, dv.ErrInvalidFrame) {
			t.Fatalf("AppendVideoFrames: %v, want ErrInvalidFrame", err)
		}
		var d dv.Decoder
		for _, vf := range videoFrames {
			fr, err := d.Decode(vf)
			if err != nil {
				if !errors.Is(err, dv.ErrInvalidFrame) {
					t.Fatalf("%v, want ErrInvalidFrame", err)
				}
				continue
			}
			p := fr.Picture
			if p.Rect.Dx() > dv.MaxWidth || p.Rect.Dy() > dv.MaxHeight || len(p.Y) < p.YStride*p.Rect.Dy() {
				t.Fatalf("a %v picture of %d luma samples", p.Rect, len(p.Y))
			}
		}
	})
}

func BenchmarkDecode(b *testing.B) {
	for _, i := range []int{0, 2, 6, 7, 10, 12} {
		c := codings[i]
		frame := encode(b, c.picture(0), c.options)
		b.Run(c.String(), func(b *testing.B) {
			var d dv.Decoder
			b.SetBytes(int64(len(frame)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := d.Decode(frame); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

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
	lines   int
	ratio   image.YCbCrSubsampleRatio
	mode248 bool
	system  dv.System
	bytes   int
}

var codings = []coding{
	{480, image.YCbCrSubsampleRatio411, false, dv.System525, 120000},
	{480, image.YCbCrSubsampleRatio411, true, dv.System525, 120000},
	{576, image.YCbCrSubsampleRatio420, false, dv.System625, 144000},
	{576, image.YCbCrSubsampleRatio420, true, dv.System625, 144000},
	{576, image.YCbCrSubsampleRatio411, false, dv.System625, 144000},
	{480, image.YCbCrSubsampleRatio422, false, dv.System525, 240000},
	{576, image.YCbCrSubsampleRatio422, true, dv.System625, 288000},
}

func (c coding) String() string {
	mode := "8-8"
	if c.mode248 {
		mode = "2-4-8"
	}
	return fmt.Sprintf("%d lines %v %s", c.lines, c.ratio, mode)
}

func picture(lines int, ratio image.YCbCrSubsampleRatio, seed int) *image.YCbCr {
	p := image.NewYCbCr(image.Rect(0, 0, 720, lines), ratio)
	for y := range lines {
		for x := range 720 {
			v := 40 + (x+seed)*160/720 + y*20/lines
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
			want := picture(c.lines, c.ratio, 0)
			frame := encode(t, want, dvtest.Options{Mode248: c.mode248})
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
				if worst, mean := difference(plane.got, plane.want); worst > 8 || mean > 0.25 {
					t.Errorf("%s differs by up to %d, %.2f on average", plane.name, worst, mean)
				}
			}
		})
	}
}

func TestRejectsMalformedFrames(t *testing.T) {
	ntsc := encode(t, picture(480, image.YCbCrSubsampleRatio411, 0), dvtest.Options{})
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

func TestConcealsSegmentsFlaggedAsErrors(t *testing.T) {
	first := picture(576, image.YCbCrSubsampleRatio420, 0)
	second := picture(576, image.YCbCrSubsampleRatio420, 300)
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

func FuzzDecode(f *testing.F) {
	var frames [][]byte
	for _, i := range []int{0, 3, 5} {
		c := codings[i]
		frames = append(frames, encode(f, picture(c.lines, c.ratio, 0), dvtest.Options{Mode248: c.mode248}))
	}
	f.Add(uint8(0), uint32(0), []byte{}, uint32(0))
	f.Add(uint8(1), uint32(7*80+3), []byte{0x7f, 0xff, 0xff}, uint32(0))
	f.Add(uint8(2), uint32(130*80+20), []byte{0xfc, 0x00, 0xff, 0xfe}, uint32(0))
	f.Add(uint8(0), uint32(3), []byte{0x80}, uint32(60000))
	f.Fuzz(func(t *testing.T, which uint8, at uint32, patch []byte, cut uint32) {
		frame := slices.Clone(frames[int(which)%len(frames)])
		copy(frame[int(at%uint32(len(frame))):], patch)
		if cut != 0 {
			frame = frame[:int(cut%uint32(len(frame)))]
		}
		var d dv.Decoder
		fr, err := d.Decode(frame)
		if err != nil {
			if !errors.Is(err, dv.ErrInvalidFrame) {
				t.Fatalf("%v, want ErrInvalidFrame", err)
			}
			return
		}
		p := fr.Picture
		if p.Rect.Dx() > dv.MaxWidth || p.Rect.Dy() > dv.MaxHeight || len(p.Y) < p.YStride*p.Rect.Dy() {
			t.Fatalf("a %v picture of %d luma samples", p.Rect, len(p.Y))
		}
	})
}

func BenchmarkDecode(b *testing.B) {
	for _, i := range []int{0, 2, 6} {
		c := codings[i]
		frame := encode(b, picture(c.lines, c.ratio, 0), dvtest.Options{Mode248: c.mode248})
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

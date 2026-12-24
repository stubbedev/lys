package widget

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/render"
)

const (
	longFrames = 24
	longW      = 160
	longH      = 120
)

// longGIF is an animation too large to hold every frame of: a square
// moving over what the frames before left, every third restored and
// every fourth cleared.
func longGIF(t testing.TB) *render.Animation {
	t.Helper()
	pal := color.Palette{color.RGBA{}, color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}, color.RGBA{0, 0, 255, 255}}
	g := &gif.GIF{Config: image.Config{Width: longW, Height: longH}}
	for i := range longFrames {
		r := image.Rect(5*i, 3*i, 5*i+40, 3*i+40)
		if i == 0 {
			r = image.Rect(0, 0, longW, longH)
		}
		p := image.NewPaletted(r, pal)
		for k := range p.Pix {
			p.Pix[k] = uint8((k/7 + i) % len(pal))
		}
		g.Image, g.Delay = append(g.Image, p), append(g.Delay, 10)
		g.Disposal = append(g.Disposal, [...]byte{gif.DisposalNone, gif.DisposalNone, gif.DisposalPrevious, gif.DisposalBackground}[i%4])
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	img, err := render.DecodeImage(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	a, ok := img.(*render.Animation)
	if !ok || a.Len() != longFrames || a.Frames() != nil {
		t.Fatalf("decoded %T, want an animation of %d frames compositing them as they show", img, longFrames)
	}
	return a
}

// heldFrames is a holding every frame composited.
func heldFrames(t testing.TB, a *render.Animation) *render.Animation {
	t.Helper()
	d := a.Decoder()
	frames := make([]render.AnimFrame, a.Len())
	for i := range frames {
		img, err := d.Frame(i)
		if err != nil {
			t.Fatal(err)
		}
		frames[i] = render.AnimFrame{Image: render.NewStillImage(&image.RGBA{Pix: slices.Clone(img.Pix), Stride: img.Stride, Rect: img.Rect}), Delay: a.Delay(i)}
	}
	held, err := render.NewAnimation(frames, a.Loops())
	if err != nil {
		t.Fatal(err)
	}
	return held
}

func pixelsOf(w Widget, width, height int) []byte {
	buf := make([]byte, render.Stride(width)*height)
	w.Paint(render.New(buf, render.Stride(width), width, height))
	return buf
}

// playedWidget is an animated widget and what counts its frames.
type playedWidget struct {
	Widget
	play *imagePlayback
}

func animatedWidgets(a *render.Animation) map[string]func() playedWidget {
	image := func(scale ImageScale) func() playedWidget {
		return func() playedWidget {
			im := NewImage(a)
			im.SetScale(scale)
			return playedWidget{im, &im.play}
		}
	}
	return map[string]func() playedWidget{
		"natural": image(ImageNone),
		"fitted":  image(ImageFit),
		"covered": image(ImageCover),
		"view": func() playedWidget {
			v := NewImageView(a, exif.RightTop)
			return playedWidget{v, &v.play}
		},
	}
}

// An animation compositing its frames as they show paints, in an Image
// and an ImageView, natural, scaled, cropped and turned, the pixels one
// holding every frame does, over two loops, with a loop to prepare the
// next frame off and without; it decodes each frame at most once a loop.
// A scaled frame draws straight from its source until the raster resampled
// off the loop lands, in other pixels, so no raster lands between the two
// paints that are compared.
func TestAnAnimationCompositedAsItShowsPaintsTheSame(t *testing.T) {
	a := longGIF(t)
	held := heldFrames(t, a)
	for name, make := range animatedWidgets(a) {
		for _, looped := range []bool{false, true} {
			t.Run(name+map[bool]string{false: "", true: " on a loop"}[looped], func(t *testing.T) {
				resetImageCache(t)
				holdRasters := func() (land func()) { return func() {} }
				if looped {
					f := newFakeInvoker(t)
					holdRasters = func() func() {
						release := occupyAssetWorkers(t)
						return func() {
							release()
							settleAssets(t, f)
						}
					}
				}
				const w, h = 100, 90
				c := pinAnimClock(t)
				got, want := make(), animatedWidgets(held)[name]()
				for _, p := range []playedWidget{got, want} {
					c.host(t, p.Widget)
					SizeWithin(p.Widget, Size{W: w, H: h})
					p.Arrange(render.Rect{W: w, H: h})
				}
				for k := range 2*longFrames + 3 {
					if got.play.frame != k%longFrames || want.play.frame != got.play.frame {
						t.Fatalf("step %d shows frames %d and %d", k, got.play.frame, want.play.frame)
					}
					for range 2 {
						land := holdRasters()
						if !bytes.Equal(pixelsOf(got.Widget, w, h), pixelsOf(want.Widget, w, h)) {
							t.Fatalf("step %d, frame %d paints other pixels than the frame held", k, got.play.frame)
						}
						land()
					}
					c.step()
				}
				if n := got.play.player.Decoded(); n < longFrames-1 || n > 2*longFrames+3 {
					t.Errorf("two loops of %d frames decoded %d", longFrames, n)
				}
			})
		}
	}
}

// A frame whose rasters are all held paints without decoding anything,
// so a scaled animation that fits the cache decodes for its first loop
// alone.
func TestAScaledAnimationDecodesOnlyWhatItLacks(t *testing.T) {
	a := longGIF(t)
	for _, name := range []string{"fitted", "view"} {
		t.Run(name, func(t *testing.T) {
			resetImageCache(t)
			f := newFakeInvoker(t)
			c := pinAnimClock(t)
			p := animatedWidgets(a)[name]()
			c.host(t, p.Widget)
			p.Arrange(render.Rect{W: 100, H: 90})
			loop := func() int {
				for range longFrames {
					pixelsOf(p.Widget, 100, 90)
					settleAssets(t, f)
					c.step()
				}
				return p.play.player.Decoded()
			}
			first := loop()
			if first != longFrames-1 {
				t.Errorf("the first loop decoded %d frames, want each past the first once, %d", first, longFrames-1)
			}
			if again := loop(); again != first {
				t.Errorf("the second loop decoded %d frames, want none", again-first)
			}
		})
	}
}

// Leaving the screen for good lets go of the frames composited, and a
// widget shown again goes on from the frame it was at.
func TestADetachedAnimationHoldsNoFrame(t *testing.T) {
	a := longGIF(t)
	c := pinAnimClock(t)
	for name, make := range animatedWidgets(a) {
		p := make()
		c.host(t, p.Widget)
		p.Arrange(render.Rect{W: 100, H: 90})
		for range 5 {
			c.step()
		}
		want := pixelsOf(p.Widget, 100, 90)
		p.Widget.(detacher).detach()
		if p.play.player != nil {
			t.Errorf("%s: detached, it still holds its player", name)
		}
		if got := pixelsOf(p.Widget, 100, 90); p.play.frame == 0 || !bytes.Equal(got, want) {
			t.Errorf("%s: shown again at frame %d, it paints other pixels", name, p.play.frame)
		}
		p.play.stop()
	}
}

// A video playing such an animation shows what it does of one holding
// every frame, scaled each once, however often it loops.
func TestAVideoOfACompositedAnimationPaintsTheSame(t *testing.T) {
	a := longGIF(t)
	const w, h = 80, 80
	resetImageCache(t)
	play := func(a *render.Animation) (map[int][]byte, int) {
		s := streamAnimation(t, a)
		v := NewVideo(TextFace{Font: testFace(t), Px: 13}, s)
		pumpUntil(t, func() bool { return s.Frame().RGBA != nil })
		SizeWithin(v, Size{W: w, H: h})
		v.Arrange(render.Rect{W: w, H: h})
		_, before := cacheStats()
		s.SetLoop(true)
		s.Play()
		shown := map[int][]byte{}
		pictures := map[render.ImageID]bool{}
		for k := range 2 * longFrames {
			i := k % longFrames
			got := pixelsOf(v.view, w, h)
			if seen, again := shown[i]; again && !bytes.Equal(seen, got) {
				t.Fatalf("frame %d paints other pixels on the second loop", i)
			}
			shown[i] = got
			pictures[s.Picture()] = true
			seq := s.FrameSeq()
			pumpUntil(t, func() bool { return s.FrameSeq() != seq })
		}
		if len(pictures) != longFrames || pictures[0] {
			t.Errorf("two loops named %d pictures, want %d", len(pictures), longFrames)
		}
		_, misses := cacheStats()
		return shown, misses - before
	}
	got, resampled := play(a)
	want, _ := play(heldFrames(t, a))
	if resampled != longFrames {
		t.Errorf("two loops resampled %d frames, want each of %d once", resampled, longFrames)
	}
	for i := range longFrames {
		if !bytes.Equal(got[i], want[i]) {
			t.Errorf("frame %d paints other pixels than the frame held", i)
		}
	}
}

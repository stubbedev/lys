package widget

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestAStillImageArrangesAndPaintsWithoutAllocating(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	c := pinAnimClock(t)
	im := NewImage(image.NewRGBA(image.Rect(0, 0, 32, 32)))
	scaled := NewImage(image.NewRGBA(image.Rect(0, 0, 32, 32)))
	scaled.SetScale(ImageStretch)
	root := NewBox(Column, 0, 0).Append(im, false).Append(scaled, false)
	c.frame(t, root, 64, 64)
	cv := render.New(make([]byte, render.Stride(64)*64), render.Stride(64), 64, 64)
	r := render.Rect{W: 64, H: 64}
	at := 0
	step := func() {
		at = 1 - at
		im.Arrange(render.Rect{X: at, Y: at, W: 32, H: 32})
		im.Paint(cv)
		scaled.Arrange(render.Rect{X: at, Y: 32 + at, W: 24, H: 24})
		scaled.Paint(cv)
	}
	for range 4 {
		step()
	}
	root.Arrange(r)
	if got := testbuild.AllocsPerRun(50, step); got != 0 {
		t.Errorf("still images, one drawn one to one and one resampled, arranged and painted allocate %v times, want none", got)
	}
}

func TestAnAnimatedImagePlaysItsFramesWithoutAllocating(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	c := pinAnimClock(t)
	im := NewBytesImage(animatedGIF(t, 0), "anim.gif")
	view := NewImageView(im.img, 1)
	root := NewBox(Column, 0, 0).Append(im, false).Append(view, false)
	c.host(t, root)
	SizeWithin(root, Size{W: 64, H: 64})
	root.Arrange(render.Rect{W: 64, H: 64})
	frames := 0
	step := func() {
		before, viewBefore := im.Frame(), view.Frame()
		if !c.step() {
			t.Fatal("the animation left the clock idle")
		}
		if im.Frame() != (before+1)%3 || view.Frame() != (viewBefore+1)%3 {
			t.Fatalf("a step moved the image from frame %d to %d and the view from %d to %d, want one frame on", before, im.Frame(), viewBefore, view.Frame())
		}
		frames++
	}
	step()
	if got := testbuild.AllocsPerRun(30, step); got != 0 {
		t.Errorf("an animated image and image view allocate %v times per frame, want none", got)
	}
	if frames < 30 {
		t.Errorf("played %d frames, want one per step", frames)
	}
}

package render

import (
	"fmt"
	"image"
	"image/draw"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/rasterx"
)

const morphSquareSVG = `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa'
     gpa:version='1' gpa:state-names='off on' gpa:state='off' width='24' height='24' viewBox='0 0 24 24'>
  <path d='M6 6h12v12h-12z' fill='none' stroke='black' stroke-width='2'
        gpa:states='on' gpa:transition-type='morph' gpa:transition-duration='240ms'/>
</svg>`

const morphArcSVG = `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa'
     gpa:version='1' gpa:state-names='off on' gpa:state='off' width='24' height='24' viewBox='0 0 24 24'>
  <path d='M5 12.859a10 10 0 0 1 14 0' fill='none' stroke='black' stroke-width='2' stroke-linecap='round'
        gpa:states='on' gpa:transition-type='morph' gpa:transition-duration='240ms'/>
</svg>`

func inked(a *image.Alpha) (n int) {
	for _, v := range a.Pix {
		if v != 0 {
			n++
		}
	}
	return n
}

func TestGoldenStatefulMorph(t *testing.T) {
	const size = 32
	icon := mustLoadStateful(t, morphSquareSVG, size)
	p := NewIconPlayer(icon, 0)
	p.SetState(icon, 1, 0)
	for _, k := range []int{0, gpaSteps / 2, gpaSteps} {
		dst := image.NewRGBA(image.Rect(0, 0, size, size))
		p.Draw(icon, dst, time.Duration(k)*10*time.Millisecond, RGBA(255, 255, 255, 255))
		shot := image.NewNRGBA(dst.Rect)
		draw.Draw(shot, shot.Rect, dst, image.Point{}, draw.Src)
		golden.Check(t, "testdata/golden", fmt.Sprintf("stateful-morph-step%d", k), shot, golden.Tolerance{})
	}
}

func TestStatefulMorphSteps(t *testing.T) {
	icon := mustLoadStateful(t, morphSquareSVG, 32)
	steps := icon.transition[0][0]
	if len(steps) != gpaSteps+1 {
		t.Fatalf("morph steps = %d, want %d", len(steps), gpaSteps+1)
	}
	if steps[gpaSteps] != icon.full[0][0] {
		t.Fatal("the last morph step is not the resting mask")
	}
	full := icon.full[0][0]
	spread := 0
	for i, v := range steps[0].Pix {
		if v != 0 && full.Pix[i] == 0 {
			spread++
		}
	}
	if spread == 0 {
		t.Fatal("morph step 0 inks nothing outside the path: no blur")
	}
	if a, b := inked(steps[0]), inked(full); a <= b {
		t.Fatalf("morph step 0 inks %d pixels, the path %d: want the blob wider", a, b)
	}
	plain := mustLoadStateful(t, strings.Replace(morphSquareSVG, "gpa:transition-type='morph'", "gpa:transition-type='fade'", 1), 32)
	for i, want := range plain.full[0][0].Pix {
		got := full.Pix[i]
		if want == 0 && got != 0 || want >= 3 && got != want {
			t.Fatalf("resting morph pixel %d = %d, the unfiltered path's %d: want the identity filter", i, got, want)
		}
	}
}

func TestStatefulMorphClipsToItsRegion(t *testing.T) {
	icon := mustLoadStateful(t, morphArcSVG, 48)
	doc, err := parseSVG([]byte(morphArcSVG))
	if err != nil {
		t.Fatal(err)
	}
	p := &doc.icon.SVGPaths[0]
	local := flattenPath(p, rasterx.Identity)
	region := morphRegion(&local, icon.fit.Mult(p.Transform()), 48, 48)
	if region.Dy() >= 48 || region.Dy() <= 0 {
		t.Fatalf("region %v, want a band around the arc", region)
	}
	for k, step := range icon.transition[0][0] {
		for y := range 48 {
			for x := range 48 {
				if step.Pix[y*step.Stride+x] != 0 && !(image.Point{X: x, Y: y}).In(region) {
					t.Fatalf("morph step %d inks (%d, %d) outside the filter region %v", k, x, y, region)
				}
			}
		}
	}
}

func TestIconPlayerMorphPlaysBothWays(t *testing.T) {
	icon := mustLoadStateful(t, morphSquareSVG, 24)
	ms := time.Millisecond
	p := NewIconPlayer(icon, 0)
	p.SetState(icon, 1, 0)
	frames, moving := playerFrames(p, icon, 120*ms)
	if !moving || frames[0].kind != gpaMaskTransition || frames[0].step != gpaSteps/2 {
		t.Fatalf("morph in halfway = %+v moving=%v, want step %d", frames[0], moving, gpaSteps/2)
	}
	frames, moving = playerFrames(p, icon, 240*ms)
	if moving || frames[0].kind != gpaMaskFull || frames[0].opacity != 1 {
		t.Fatalf("morph in done = %+v moving=%v, want the resting path", frames[0], moving)
	}
	p.SetState(icon, 0, time.Second)
	last := gpaSteps + 1
	for _, at := range []time.Duration{0, 60 * ms, 120 * ms, 180 * ms, 239 * ms} {
		frames, _ = playerFrames(p, icon, time.Second+at)
		if frames[0].kind != gpaMaskTransition || frames[0].step >= last {
			t.Fatalf("morph out at %v = %+v, want a step below %d", at, frames[0], last)
		}
		last = frames[0].step
	}
	frames, moving = playerFrames(p, icon, time.Second+240*ms)
	if moving || frames[0].opacity != 0 {
		t.Fatalf("morph out done = %+v moving=%v, want hidden", frames[0], moving)
	}
}

func TestStatefulMorphWithoutDurationFiltersAtRest(t *testing.T) {
	icon := mustLoadStateful(t, strings.Replace(morphSquareSVG, "gpa:transition-duration='240ms'", "", 1), 32)
	if icon.transition[0][0] != nil {
		t.Fatal("a morph without a duration rasterized morph steps")
	}
	if icon.full[0][0] == nil || inked(icon.full[0][0]) == 0 {
		t.Fatal("a morph without a duration draws nothing at rest")
	}
}

func TestLoadStatefulSVGRejectsAMorphWithoutArea(t *testing.T) {
	svg := strings.Replace(morphSquareSVG, "M6 6h12v12h-12z", "M4 12h16", 1)
	if _, err := LoadStatefulSVG([]byte(svg), 24, 24, StrokeRegular); err == nil || !strings.Contains(err.Error(), "shape #0 morphs but its bounding box has no area") {
		t.Fatalf("err = %v, want the flat morph refused", err)
	}
}

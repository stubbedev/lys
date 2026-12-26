package render

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/rasterx"
)

const attachedArrowSVG = `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa'
     gpa:version='1' gpa:state-names='off on' gpa:state='off' width='24' height='24' viewBox='0 0 24 24'>
  <path id='line' d='M4 12h16' fill='none' stroke='black' stroke-width='2'
        gpa:states='on' gpa:transition-type='animate' gpa:transition-duration='240ms'/>
  <path d='M-3 -3L0 0L-3 3' fill='none' stroke='black' stroke-width='2' stroke-linecap='round'
        gpa:states='on' gpa:origin='0.5' gpa:attach-to='line' gpa:attach-pos='1'/>
</svg>`

const (
	arrowLine = iota
	arrowHead
)

func mustLoadStateful(t testing.TB, svg string, size int) *StatefulIcon {
	t.Helper()
	ic, err := LoadStatefulSVG([]byte(svg), size, size, StrokeRegular)
	if err != nil {
		t.Fatalf("LoadStatefulSVG: %v", err)
	}
	return ic.Stateful()
}

func within(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestParseGPAAttachment(t *testing.T) {
	doc := mustParseGPA(t, attachedArrowSVG)
	if doc.paths[arrowLine].attach != nil {
		t.Fatalf("the target carries an attachment: %+v", doc.paths[arrowLine].attach)
	}
	a := doc.paths[arrowHead].attach
	if a == nil || a.target != arrowLine || a.pos != 1 {
		t.Fatalf("arrowhead attachment = %+v, want shape #%d at 1", a, arrowLine)
	}
	if a.moving != nil {
		t.Fatalf("moving points %v for a target without an animation", a.moving)
	}
	doc = mustParseGPA(t, `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1'>
  <path id='t' d='M0 0h4' stroke='black' gpa:animation-direction='segment' gpa:animation-duration='1s' gpa:animation-segment='0.25'/>
  <path d='M0 0h1' stroke='black' gpa:attach-to='t'/>
</svg>`)
	if got := doc.paths[1].attach; got.pos != 0 || !slices.Equal(got.moving, []float64{0, 1}) {
		t.Fatalf("default attach-pos on a segment target = %+v, want pos 0 riding 0 to 1", got)
	}
}

func TestPathTrack(t *testing.T) {
	doc, err := parseSVG([]byte(`<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 20 20'><path d='M0 0h10v10' fill='none' stroke='black'/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	tr := flattenPath(&doc.icon.SVGPaths[0], rasterx.Identity)
	if tr.length != 20 {
		t.Fatalf("length = %v, want 20", tr.length)
	}
	for _, tc := range []struct {
		offset, x, y, angle float64
	}{
		{0, 0, 0, 0},
		{0.25, 5, 0, 0},
		{0.75, 10, 5, math.Pi / 2},
		{1, 10, 10, math.Pi / 2},
		{-1, 0, 0, 0},
		{2, 10, 10, math.Pi / 2},
	} {
		x, y, angle := tr.at(tc.offset)
		if !within(x, tc.x, 1e-9) || !within(y, tc.y, 1e-9) || !within(angle, tc.angle, 1e-9) {
			t.Errorf("at(%v) = (%v, %v, %v), want (%v, %v, %v)", tc.offset, x, y, angle, tc.x, tc.y, tc.angle)
		}
	}
	if !tr.hasArea() {
		t.Error("an L has no area")
	}
	empty := pathTrack{startX: 3, startY: 4}
	if x, y, angle := empty.at(0.5); x != 3 || y != 4 || angle != 0 {
		t.Errorf("a track without length at 0.5 = (%v, %v, %v), want its start", x, y, angle)
	}
}

func TestAttachedArrowRidesTheDrawnEnd(t *testing.T) {
	icon := mustLoadStateful(t, attachedArrowSVG, 48)
	a := icon.doc.paths[arrowHead].attach
	p := NewIconPlayer(icon, 0)
	p.SetState(icon, 1, 0)
	for _, k := range []int{0, 6, 12, 18} {
		now := time.Duration(k) * 10 * time.Millisecond
		f, _ := p.frame(icon.doc.paths[arrowLine], arrowLine, now)
		if f.kind != gpaMaskTransition || f.step != k {
			t.Fatalf("line at %v = %+v, want draw step %d", now, f, k)
		}
		x, y, angle := p.placement(icon, a, now)
		wx, wy := icon.fit.Transform(4+16*float64(k)/gpaSteps, 12)
		if !within(x, wx, 1e-9) || !within(y, wy, 1e-9) || angle != 0 {
			t.Errorf("arrowhead at draw step %d = (%v, %v, %v), want (%v, %v, 0)", k, x, y, angle, wx, wy)
		}
	}
	x, _, _ := p.placement(icon, a, time.Second)
	if wx, _ := icon.fit.Transform(20, 12); !within(x, wx, 1e-9) {
		t.Errorf("arrowhead at rest at x %v, want the line's end %v", x, wx)
	}
	p.SetState(icon, 0, 2*time.Second)
	x, _, _ = p.placement(icon, a, 2*time.Second+120*time.Millisecond)
	if wx, _ := icon.fit.Transform(12, 12); !within(x, wx, 1e-9) {
		t.Errorf("arrowhead halfway through the line's out transition at x %v, want %v", x, wx)
	}
	x, _, _ = p.placement(icon, a, 3*time.Second)
	if wx, _ := icon.fit.Transform(4, 12); !within(x, wx, 1e-9) {
		t.Errorf("arrowhead once the line is gone at x %v, want the line's origin %v", x, wx)
	}
}

func inkCentroid(img *image.RGBA) (x, y float64, ink int) {
	var sx, sy float64
	for py := range img.Rect.Dy() {
		for px := range img.Rect.Dx() {
			a := int(img.Pix[py*img.Stride+4*px+3])
			sx += float64(a) * (float64(px) + 0.5)
			sy += float64(a) * (float64(py) + 0.5)
			ink += a
		}
	}
	if ink == 0 {
		return 0, 0, 0
	}
	return sx / float64(ink), sy / float64(ink), ink
}

func TestAttachedMaskFollowsPlacement(t *testing.T) {
	icon := mustLoadStateful(t, attachedArrowSVG, 48)
	mask := icon.full[arrowHead][0]
	if mask.Rect.Dx() != 96 || mask.Rect.Dy() != 96 {
		t.Fatalf("attached mask is %v, want twice the icon around the point it rides by", mask.Rect)
	}
	whole := 0
	for _, v := range mask.Pix {
		whole += int(v)
	}
	for _, tc := range []struct {
		name  string
		angle float64
		left  bool
	}{
		{"along x", 0, true},
		{"down", math.Pi / 2, false},
	} {
		dst := image.NewRGBA(image.Rect(0, 0, 48, 48))
		icon.blendPlaced(dst, mask, 255, 24, 24, tc.angle)
		cx, cy, ink := inkCentroid(dst)
		if ink < whole*9/10 || ink > whole*11/10 {
			t.Fatalf("%s: placed ink %d, want about the mask's %d", tc.name, ink, whole)
		}
		along, across := 24-cx, cy-24
		if !tc.left {
			along, across = 24-cy, cx-24
		}
		if along <= 1 || along >= 8 || math.Abs(across) > 0.5 {
			t.Errorf("%s: arrowhead ink centred at (%.2f, %.2f), want behind its tip at (24, 24) along the direction", tc.name, cx, cy)
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, 48, 48))
	icon.blendPlaced(dst, mask, 255, -40, -40, 0)
	if _, _, ink := inkCentroid(dst); ink != 0 {
		t.Fatalf("an arrowhead placed off the icon left %d ink", ink)
	}
}

func TestAttachmentOffset(t *testing.T) {
	ms := time.Millisecond
	drawOn := gpaPath{origin: 0.5, transition: gpaTransitionSpec{kind: gpaTransitionAnimate, duration: 300 * ms}}
	fade := gpaPath{transition: gpaTransitionSpec{kind: gpaTransitionFade, duration: 300 * ms}}
	morph := gpaPath{transition: gpaTransitionSpec{kind: gpaTransitionMorph, duration: 300 * ms}}
	segment := gpaPath{animation: gpaAnimationSpec{direction: gpaDirectionSegment, duration: time.Second, segment: 0.2}}
	normal := gpaPath{animation: gpaAnimationSpec{direction: gpaDirectionNormal, duration: time.Second}}
	at := func(target gpaPath, pos float64) *gpaAttachment {
		return &gpaAttachment{pos: pos, moving: target.movingPoints(pos)}
	}
	for _, tc := range []struct {
		name   string
		target gpaPath
		pos    float64
		f      gpaPathFrame
		want   float64
	}{
		{"draw-on start sits at the origin", drawOn, 1, gpaPathFrame{opacity: 1, kind: gpaMaskTransition}, 0.5},
		{"draw-on halfway", drawOn, 1, gpaPathFrame{opacity: 1, kind: gpaMaskTransition, step: gpaSteps / 2}, 0.75},
		{"draw-on at rest", drawOn, 1, gpaPathFrame{opacity: 1}, 1},
		{"draw-on target gone parks at its origin", drawOn, 1, gpaPathFrame{}, 0.5},
		{"fading target holds the position", fade, 0.3, gpaPathFrame{opacity: 0.5}, 0.3},
		{"faded target holds the position", fade, 0.3, gpaPathFrame{}, 0.3},
		{"morphing target holds the position", morph, 0.3, gpaPathFrame{opacity: 1, kind: gpaMaskTransition, step: 3}, 0.3},
		{"normal animation halfway", normal, 1, gpaPathFrame{opacity: 1, kind: gpaMaskAnimation, step: gpaSteps / 2}, 0.5},
		{"segment animation starts at its share", segment, 1, gpaPathFrame{opacity: 1, kind: gpaMaskAnimation}, 0.2},
		{"segment animation wraps past the end", segment, 1, gpaPathFrame{opacity: 1, kind: gpaMaskAnimation, step: 21}, 0.2 + 21.0/24 - 1},
	} {
		if got := at(tc.target, tc.pos).offset(tc.target, tc.f); !within(got, tc.want, 1e-9) {
			t.Errorf("%s: offset = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestLoadStatefulSVGAttachRejects(t *testing.T) {
	svg := strings.Replace(attachedArrowSVG, "gpa:attach-to='line'", "gpa:attach-to='lines'", 1)
	if _, err := LoadStatefulSVG([]byte(svg), 24, 24, StrokeRegular); err == nil || !strings.Contains(err.Error(), `no element has id "lines"`) {
		t.Fatalf("err = %v, want the missing id named", err)
	}
}

func TestStatefulDrawAttachedAndMorphAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	svg := strings.Replace(attachedArrowSVG, "stroke-linecap='round'", "stroke-linecap='round' gpa:transition-type='morph' gpa:transition-duration='240ms'", 1)
	icon := mustLoadStateful(t, svg, 48)
	if icon.transition[arrowHead][0] == nil {
		t.Fatal("the morphing arrowhead has no morph steps")
	}
	dst := image.NewRGBA(image.Rect(0, 0, 48, 48))
	p := NewIconPlayer(icon, 0)
	p.SetState(icon, 1, 0)
	now := time.Duration(0)
	const frames = 20
	frame := func() {
		now += 8 * time.Millisecond
		p.Draw(icon, dst, now, RGBA(255, 255, 255, 255))
	}
	allocs := testbuild.AllocatedAfter(frame, func() {
		for range frames {
			frame()
		}
	}).Mallocs
	if allocs != 0 {
		t.Fatalf("%d frames with an attached, morphing path allocate %d times", frames, allocs)
	}
}

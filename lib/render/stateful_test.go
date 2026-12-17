package render

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"
)

const statefulWifiSVG = `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa'
     gpa:version='1' gpa:state-names='zero low high full connecting' gpa:state='full'
     width='24' height='24' viewBox='0 0 24 24'>
  <path d='M12 20h.01' fill='none' stroke='black' stroke-width='2' stroke-linecap='round' gpa:states='zero low high full'/>
  <path d='M8.5 16.429a5 5 0 0 1 7 0' fill='none' stroke='black' stroke-width='2' stroke-linecap='round'
        gpa:states='low high full' gpa:transition-type='animate' gpa:transition-duration='300ms'/>
  <path d='M5 12.859a10 10 0 0 1 14 0' fill='none' stroke='black' stroke-width='2' stroke-linecap='round'
        gpa:states='high full' gpa:transition-type='fade' gpa:transition-duration='200ms' gpa:transition-delay='100ms'/>
  <path d='M2 8.82a15 15 0 0 1 20 0' fill='none' stroke='black' stroke-width='2' stroke-linecap='round'
        gpa:states='full' gpa:transition-type='animate' gpa:transition-duration='0.4s' gpa:origin='0.5' gpa:transition-easing='ease-out'/>
  <path d='M2 8.82a15 15 0 0 1 20 0' fill='none' stroke='black' stroke-width='2' stroke-linecap='round'
        gpa:states='connecting' gpa:animation-direction='segment' gpa:animation-duration='1s' gpa:animation-repeat='2'/>
</svg>`

const (
	wifiDot = iota
	wifiInner
	wifiMiddle
	wifiOuter
	wifiSweep
)

func mustParseGPA(t *testing.T, svg string) *gpaDoc {
	t.Helper()
	doc, err := parseGPA([]byte(svg))
	if err != nil {
		t.Fatalf("parseGPA: %v", err)
	}
	return doc
}

func TestParseGPA(t *testing.T) {
	doc := mustParseGPA(t, statefulWifiSVG)
	if got := strings.Join(doc.stateNames, " "); got != "zero low high full connecting" {
		t.Fatalf("state names = %q", got)
	}
	if doc.initial != 3 {
		t.Fatalf("initial = %d, want 3 (full)", doc.initial)
	}
	if len(doc.paths) != 5 {
		t.Fatalf("paths = %d, want 5", len(doc.paths))
	}
	dot := doc.paths[wifiDot]
	if dot.states != 0b1111 || dot.transitions() || dot.animates() {
		t.Fatalf("dot = %+v", dot)
	}
	if !math.IsInf(dot.animation.repeat, 1) || dot.animation.segment != gpaSegmentShare {
		t.Fatalf("dot animation defaults = %+v, want repeat forever, segment %v", dot.animation, gpaSegmentShare)
	}
	middle := doc.paths[wifiMiddle]
	want := gpaTransitionSpec{kind: gpaTransitionFade, duration: 200 * time.Millisecond, delay: 100 * time.Millisecond}
	if middle.transition != want {
		t.Fatalf("middle transition = %+v, want %+v", middle.transition, want)
	}
	outer := doc.paths[wifiOuter]
	if outer.origin != 0.5 || outer.transition.easing != gpaEasingEaseOut || outer.transition.duration != 400*time.Millisecond {
		t.Fatalf("outer = %+v", outer)
	}
	sweep := doc.paths[wifiSweep]
	if sweep.animation.direction != gpaDirectionSegment || sweep.animation.repeat != 2 || sweep.animation.duration != time.Second {
		t.Fatalf("sweep animation = %+v", sweep.animation)
	}
}

func TestParseGPANumberedStatesAndKeywords(t *testing.T) {
	doc := mustParseGPA(t, `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1' gpa:state='2' viewBox='0 0 4 4'>
  <path d='M0 0h4' stroke='black' gpa:states='0 2'/>
  <path d='M0 1h4' stroke='black' gpa:states='none'/>
  <path d='M0 2h4' stroke='black' gpa:states='all' gpa:animation-type='none' gpa:animation-direction='normal' gpa:animation-duration='1s'/>
</svg>`)
	if doc.initial != 2 || doc.paths[0].states != 0b101 || doc.paths[1].states != 0 || doc.paths[2].states != gpaAllStates {
		t.Fatalf("doc = %+v", doc)
	}
	if doc.paths[2].animates() {
		t.Fatal("animation-type none still animates")
	}
}

func TestParseGPARejects(t *testing.T) {
	path := func(attrs string) string {
		return `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1' gpa:state-names='a b'><path d='M0 0h1' stroke='black' ` + attrs + `/></svg>`
	}
	for _, tc := range []struct {
		name, svg, want string
	}{
		{"version other than 1", `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='3'/>`, `gpa:version is "3"`},
		{"unknown state name", path(`gpa:states='a c'`), `"c" is neither a state name`},
		{"state out of range", path(`gpa:states='64'`), `"64" is neither`},
		{"unknown transition", path(`gpa:transition-type='wipe'`), `gpa:transition-type="wipe": unknown value`},
		{"unknown direction", path(`gpa:animation-direction='sideways'`), `gpa:animation-direction="sideways"`},
		{"unknown easing", path(`gpa:transition-easing='bounce'`), `gpa:transition-easing="bounce"`},
		{"negative duration", path(`gpa:transition-duration='-1s'`), `negative`},
		{"duration without unit", path(`gpa:animation-duration='300'`), `not a time in s or ms`},
		{"origin past 1", path(`gpa:origin='1.5'`), `not a number from 0 to 1`},
		{"bad repeat", path(`gpa:animation-repeat='often'`), `not a count or indefinite`},
		{"attach-pos alone", path(`gpa:attach-pos='0.5'`), `gpa:attach-pos="0.5": without gpa:attach-to`},
		{"attach-pos past 1", path(`gpa:attach-to='a' gpa:attach-pos='2'`), `gpa:attach-pos="2": not a number from 0 to 1`},
		{"attach-to a missing id", path(`gpa:attach-to='nope'`), `shape #0: gpa:attach-to="nope": no element has id "nope"`},
		{"attach-to a group", `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1'><g id='g'/><path d='M0 0h1' stroke='black' gpa:attach-to='g'/></svg>`, `the element with id "g" is not a drawn shape`},
		{"attach-to a shape in defs", `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1'><defs><path id='d' d='M0 0h1'/></defs><path d='M0 0h1' stroke='black' gpa:attach-to='d'/></svg>`, `the element with id "d" is not a drawn shape`},
		{"attach-to a duplicate id", `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1'><path id='a' d='M0 0h1'/><path id='a' d='M0 1h1'/><path d='M0 0h1' stroke='black' gpa:attach-to='a'/></svg>`, `id "a" names more than one element`},
		{"attach-to itself", path(`id='me' gpa:attach-to='me'`), `shape #0 with id "me" is itself attached`},
		{"attach-to an attached shape", `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1'><path id='a' d='M0 0h1'/><path id='b' d='M0 1h1' gpa:attach-to='a'/><path d='M0 0h1' gpa:attach-to='b'/></svg>`, `shape #2: gpa:attach-to="b": shape #1 with id "b" is itself attached`},
		{"keyword state name", `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1' gpa:state-names='on all'/>`, `"all" is a keyword`},
		{"unknown initial state", `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1' gpa:state-names='on' gpa:state='off'/>`, `gpa:state: "off"`},
		{"use", `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1'><use href='#a'/></svg>`, `<use> is not supported`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseGPA([]byte(tc.svg))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
	if _, err := parseGPA([]byte(`<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1' gpa:transition-delay='-50ms'/>`)); err != nil {
		t.Fatalf("a root without paths: %v", err)
	}
	doc := mustParseGPA(t, path(`gpa:transition-delay='-50ms'`))
	if doc.paths[0].transition.delay != -50*time.Millisecond {
		t.Fatalf("negative delay = %v", doc.paths[0].transition.delay)
	}
}

func TestIsStatefulSVG(t *testing.T) {
	for _, tc := range []struct {
		name string
		svg  string
		want bool
	}{
		{"stateful", statefulWifiSVG, true},
		{"lys version 3 symbolic", `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='3'><path d='M0 0' gpa:fill='foreground'/></svg>`, false},
		{"version 1 without states", `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1'><path d='M0 0' gpa:fill='foreground'/></svg>`, false},
		{"attachment only", `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1'><path id='a' d='M0 0h4'/><path d='M0 0h1' gpa:attach-to='a'/></svg>`, true},
		{"plain svg", testCircleSVG, false},
	} {
		if got := IsStatefulSVG([]byte(tc.svg)); got != tc.want {
			t.Errorf("%s: IsStatefulSVG = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestKeyframeIntervals(t *testing.T) {
	near := func(got, want [][2]float64) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if math.Abs(got[i][0]-want[i][0]) > 1e-9 || math.Abs(got[i][1]-want[i][1]) > 1e-9 {
				return false
			}
		}
		return true
	}
	grow := gpaGrow(0)
	centered := gpaGrow(0.5)
	inOut := gpaPath{origin: 0, animation: gpaAnimationSpec{direction: gpaDirectionInOut}}.motion()
	segment := gpaPath{animation: gpaAnimationSpec{direction: gpaDirectionSegment, segment: 0.2}}.motion()
	for _, tc := range []struct {
		name string
		k    gpaKeyframe
		want [][2]float64
	}{
		{"grow start draws nothing", grow.at(0, gpaEasingLinear), nil},
		{"grow halfway draws the first half", grow.at(0.5, gpaEasingLinear), [][2]float64{{0, 0.5}}},
		{"grow end draws the path", grow.at(1, gpaEasingLinear), [][2]float64{{0, 1}}},
		{"origin grows both ways", centered.at(0.5, gpaEasingLinear), [][2]float64{{0.25, 0.75}}},
		{"in-out midpoint draws the path", inOut.at(0.5, gpaEasingLinear), [][2]float64{{0, 1}}},
		{"in-out erases from the start", inOut.at(0.75, gpaEasingLinear), [][2]float64{{0.5, 1}}},
		{"in-out end draws nothing", inOut.at(1, gpaEasingLinear), nil},
		{"segment starts at the start", segment.at(0, gpaEasingLinear), [][2]float64{{0, 0.2}}},
		{"segment travels", segment.at(0.5, gpaEasingLinear), [][2]float64{{0.5, 0.7}}},
		{"segment wraps", segment.at(0.9, gpaEasingLinear), [][2]float64{{0, 0.1}, {0.9, 1}}},
		{"zero dash array is solid", gpaKeyframe{dash: []float64{0, 0}}, [][2]float64{{0, 1}}},
	} {
		if got := tc.k.intervals(); !near(got, tc.want) {
			t.Errorf("%s: intervals = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestEasingEndpoints(t *testing.T) {
	for e := gpaEasingLinear; e <= gpaEasingEase; e++ {
		if e.at(0) != 0 || e.at(1) != 1 {
			t.Errorf("easing %d: at(0)=%v at(1)=%v", e, e.at(0), e.at(1))
		}
	}
	if got := gpaEasingEaseOut.at(0.25); got <= 0.25 {
		t.Errorf("ease-out at 0.25 = %v, want ahead of linear", got)
	}
}

func mustStateful(t testing.TB, size int) *StatefulIcon {
	t.Helper()
	ic, err := LoadStatefulSVG([]byte(statefulWifiSVG), size, size, StrokeRegular)
	if err != nil {
		t.Fatalf("LoadStatefulSVG: %v", err)
	}
	if ic.Stateful() == nil {
		t.Fatal("stateful icon carries no states")
	}
	return ic.Stateful()
}

func playerFrames(p *IconPlayer, icon *StatefulIcon, now time.Duration) ([]gpaPathFrame, bool) {
	out := make([]gpaPathFrame, len(icon.doc.paths))
	moving := false
	for i, path := range icon.doc.paths {
		f, more := p.frame(path, i, now)
		out[i] = f
		moving = moving || more
	}
	return out, moving
}

func TestIconPlayerTransitions(t *testing.T) {
	icon := mustStateful(t, 24)
	low, full := 1, 3
	ms := time.Millisecond
	p := NewIconPlayer(icon, 0)
	frames, moving := playerFrames(p, icon, 10*ms)
	if moving {
		t.Fatal("a player resting in its initial state is moving")
	}
	for i, want := range []float64{1, 1, 1, 1, 0} {
		if frames[i].opacity != want || frames[i].kind != gpaMaskFull {
			t.Fatalf("rest path %d = %+v, want opacity %v full", i, frames[i], want)
		}
	}

	p.SetState(icon, low, 1000*ms)
	frames, moving = playerFrames(p, icon, 1000*ms+50*ms)
	if !moving {
		t.Fatal("leaving full for low is not moving")
	}
	if f := frames[wifiMiddle]; f.opacity != 1 {
		t.Fatalf("middle during its out delay = %+v, want still shown", f)
	}
	if f := frames[wifiOuter]; f.kind != gpaMaskTransition || f.step <= 0 || f.step >= gpaSteps {
		t.Fatalf("outer leaving = %+v, want a partial draw step", f)
	}
	if f := frames[wifiInner]; f.opacity != 1 || f.kind != gpaMaskFull {
		t.Fatalf("inner staying = %+v, want shown whole", f)
	}
	frames, moving = playerFrames(p, icon, 1000*ms+400*ms)
	if moving || frames[wifiMiddle].opacity != 0 || frames[wifiOuter].opacity != 0 {
		t.Fatalf("after the out transitions: moving=%v middle=%+v outer=%+v", moving, frames[wifiMiddle], frames[wifiOuter])
	}

	p.SetState(icon, full, 2000*ms)
	frames, _ = playerFrames(p, icon, 2000*ms+50*ms)
	if f := frames[wifiMiddle]; f.opacity != 0 {
		t.Fatalf("middle in its in delay = %+v, want hidden", f)
	}
	frames, _ = playerFrames(p, icon, 2000*ms+200*ms)
	if f := frames[wifiMiddle]; f.opacity <= 0 || f.opacity >= 1 {
		t.Fatalf("middle fading in = %+v", f)
	}
	if f := frames[wifiOuter]; f.kind != gpaMaskTransition || f.step <= 0 || f.step >= gpaSteps {
		t.Fatalf("outer drawing on = %+v", f)
	}
	frames, moving = playerFrames(p, icon, 2000*ms+500*ms)
	if moving || frames[wifiMiddle].opacity != 1 || frames[wifiOuter].kind != gpaMaskFull {
		t.Fatalf("after the in transitions: moving=%v middle=%+v outer=%+v", moving, frames[wifiMiddle], frames[wifiOuter])
	}
}

func TestIconPlayerOutTransitionsPlayFirst(t *testing.T) {
	icon := mustStateful(t, 24)
	ms := time.Millisecond
	p := NewIconPlayer(icon, 0)
	p.SetState(icon, 4, 0)
	frames, _ := playerFrames(p, icon, 100*ms)
	if frames[wifiSweep].opacity != 0 {
		t.Fatalf("sweep entering while full's paths leave = %+v, want hidden until they are gone", frames[wifiSweep])
	}
	if frames[wifiDot].opacity != 1 || frames[wifiDot].kind != gpaMaskFull {
		t.Fatalf("dot, leaving without a transition, during the out span = %+v, want shown until the change lands", frames[wifiDot])
	}
	frames, _ = playerFrames(p, icon, 50*ms)
	if f := frames[wifiMiddle]; f.opacity != 1 {
		t.Fatalf("middle 350ms before the change lands = %+v, want its 300ms out not yet begun", f)
	}
	frames, _ = playerFrames(p, icon, 200*ms)
	if f := frames[wifiMiddle]; f.opacity <= 0 || f.opacity >= 1 {
		t.Fatalf("middle fading out = %+v, want partly faded", f)
	}
	frames, _ = playerFrames(p, icon, 350*ms)
	if f := frames[wifiMiddle]; f.opacity != 0 {
		t.Fatalf("middle in its out delay = %+v, want gone before the change lands", f)
	}
	frames, _ = playerFrames(p, icon, 400*ms)
	if frames[wifiDot].opacity != 0 {
		t.Fatalf("dot once the change landed = %+v, want hidden", frames[wifiDot])
	}
	frames, moving := playerFrames(p, icon, 400*ms+250*ms)
	if !moving || frames[wifiSweep].kind != gpaMaskAnimation {
		t.Fatalf("sweep after the out span = %+v moving=%v, want animating", frames[wifiSweep], moving)
	}
}

func TestIconPlayerAnimationRepeats(t *testing.T) {
	icon := mustStateful(t, 24)
	p := NewIconPlayer(icon, 0)
	p.SetState(icon, 4, 0)
	start := icon.leaveSpan(3, 4) + icon.blendSpan(3, 4)
	frames, moving := playerFrames(p, icon, start+500*time.Millisecond)
	if !moving || frames[wifiSweep].kind != gpaMaskAnimation || frames[wifiSweep].step != gpaSteps/2 {
		t.Fatalf("sweep halfway through its first cycle = %+v", frames[wifiSweep])
	}
	frames, moving = playerFrames(p, icon, start+2*time.Second)
	if moving || frames[wifiSweep].kind != gpaMaskFull || frames[wifiSweep].opacity != 1 {
		t.Fatalf("sweep after repeat 2 = %+v moving=%v, want the whole path at rest", frames[wifiSweep], moving)
	}
}

func TestIconPlayerSettled(t *testing.T) {
	icon := mustStateful(t, 24)
	p := NewIconPlayer(icon, 0)
	p.SetSettled(true)
	p.SetState(icon, 4, 0)
	frames, moving := playerFrames(p, icon, time.Millisecond)
	if moving {
		t.Fatal("a settled player is moving")
	}
	for i, want := range []float64{0, 0, 0, 0, 1} {
		if frames[i].opacity != want {
			t.Fatalf("settled path %d = %+v, want opacity %v", i, frames[i], want)
		}
	}
	if f := frames[wifiSweep]; f.kind != gpaMaskAnimation || f.step != 0 {
		t.Fatalf("settled sweep = %+v, want its segment held at the start", f)
	}
}

func TestSettledLoopsRest(t *testing.T) {
	for _, tc := range []struct {
		direction string
		want      gpaMaskKind
	}{
		{"segment", gpaMaskAnimation},
		{"segment-alternate", gpaMaskAnimation},
		{"normal", gpaMaskFull},
		{"in-out", gpaMaskFull},
	} {
		t.Run(tc.direction, func(t *testing.T) {
			svg := `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1' gpa:state-names='busy' width='16' height='16' viewBox='0 0 16 16'>
  <path d='M2 8L14 8' fill='none' stroke='black' stroke-width='2' gpa:animation-direction='` + tc.direction + `' gpa:animation-duration='1s'/>
</svg>`
			icon := mustPosed(t, svg, 16, StrokeRegular)
			p := NewIconPlayer(icon, 0)
			p.SetSettled(true)
			f, moving := p.frame(icon.doc.paths[0], 0, time.Second/3)
			if moving || f.kind != tc.want || f.step != 0 || f.opacity != 1 {
				t.Fatalf("held still = %+v moving=%v, want kind %v at step 0", f, moving, tc.want)
			}
			dst := image.NewRGBA(image.Rect(0, 0, 16, 16))
			p.Draw(icon, dst, 0, RGBA(255, 255, 255, 255))
			whole := 0
			for _, v := range icon.full[0][0].Pix {
				whole += int(v)
			}
			if tc.want == gpaMaskFull && alphaSum(dst) != whole {
				t.Fatalf("a loop that does not chase rests on %d of ink, want the whole path's %d", alphaSum(dst), whole)
			}
			if lo, hi := inkColumns(dst); tc.want == gpaMaskAnimation && (lo > 2 || hi > 8) {
				t.Fatalf("a chasing segment rests on columns %d to %d, want a piece at the path's start", lo, hi)
			}
		})
	}
}

const opaqueSVG = `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa' xmlns:lys='https://github.com/stubbedev/lys/icon' gpa:version='1' gpa:state-names='on' width='16' height='16' viewBox='0 0 16 16'>
  <path d='M8 1L8 15' fill='none' stroke='black' stroke-width='2'/>
  <path d='M1 8L15 8' fill='none' stroke='black' stroke-width='2' stroke-opacity='0.35' lys:opaque='OPAQUE'/>
  <path d='M12 1L12 15' fill='none' stroke='black' stroke-width='2'/>
</svg>`

func TestOpaqueShapeCoversWhatIsUnderIt(t *testing.T) {
	const dim = 89
	for _, tc := range []struct {
		opaque              string
		under, beside, over uint8
	}{
		{"true", dim, dim, 255},
		{"false", 255, dim, 255},
	} {
		t.Run("opaque="+tc.opaque, func(t *testing.T) {
			icon := mustPosed(t, strings.Replace(opaqueSVG, "OPAQUE", tc.opaque, 1), 16, StrokeRegular)
			p := NewIconPlayer(icon, 0)
			p.SetSettled(true)
			dst := image.NewRGBA(image.Rect(0, 0, 16, 16))
			p.Draw(icon, dst, 0, RGBA(255, 255, 255, 255))
			alpha := func(x, y int) uint8 { return dst.Pix[y*dst.Stride+4*x+3] }
			if got := alpha(8, 8); got != tc.under {
				t.Errorf("where the dim stroke crosses the one drawn before it: alpha %d, want %d", got, tc.under)
			}
			if got := alpha(4, 8); got != tc.beside {
				t.Errorf("the dim stroke alone: alpha %d, want %d", got, tc.beside)
			}
			if got := alpha(12, 8); got != tc.over {
				t.Errorf("where the stroke drawn after it crosses: alpha %d, want %d", got, tc.over)
			}
		})
	}
}

func TestParseOpaqueRejects(t *testing.T) {
	head := `<svg xmlns:gpa='https://www.gtk.org/grappa' xmlns:lys='https://github.com/stubbedev/lys/icon' gpa:version='1' gpa:state-names='on' viewBox='0 0 16 16'>`
	for _, tc := range []struct{ name, paths, want string }{
		{"not a boolean", `<path d='M0 0h4' stroke='black' lys:opaque='mostly'/>`, `lys:opaque="mostly"`},
		{"riding another", `<path id='t' d='M0 0h4' stroke='black'/><path d='M0 0h1' stroke='black' lys:opaque='true' gpa:attach-to='t'/>`, "an opaque shape cannot ride another"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseGPA([]byte(head + tc.paths + `</svg>`))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func alphaSum(img *image.RGBA) int {
	sum := 0
	for i := 3; i < len(img.Pix); i += 4 {
		sum += int(img.Pix[i])
	}
	return sum
}

func TestLoadStatefulSVGRestsInItsInitialState(t *testing.T) {
	ic, err := LoadStatefulSVG([]byte(statefulWifiSVG), 24, 24, StrokeRegular)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := LoadSymbolicSVG([]byte(strings.Replace(statefulWifiSVG, "gpa:states='connecting'", "visibility='hidden' stroke-opacity='0'", 1)), 24, 24, StrokeRegular)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := alphaSum(ic.Image()), alphaSum(plain.Image()); got != want {
		t.Fatalf("initial state coverage = %d, want %d (every path but the sweep)", got, want)
	}
}

func TestStatefulDrawSteps(t *testing.T) {
	icon := mustStateful(t, 48)
	steps := icon.transition[wifiOuter][0]
	if len(steps) != gpaSteps+1 {
		t.Fatalf("outer transition steps = %d, want %d", len(steps), gpaSteps+1)
	}
	sum := func(a *image.Alpha) int {
		s := 0
		for _, v := range a.Pix {
			s += int(v)
		}
		return s
	}
	if sum(steps[0]) != 0 {
		t.Fatal("draw step 0 has ink")
	}
	if got, want := sum(steps[gpaSteps]), sum(icon.full[wifiOuter][0]); got != want {
		t.Fatalf("last draw step coverage = %d, want the whole path's %d", got, want)
	}
	for k := 1; k <= gpaSteps; k++ {
		if sum(steps[k]) < sum(steps[k-1]) {
			t.Fatalf("draw step %d covers less than step %d", k, k-1)
		}
	}
	if icon.transition[wifiMiddle][0] != nil || icon.animation[wifiOuter] != nil || icon.transition[wifiDot][0] != nil {
		t.Fatal("masks rasterized for a motion the path does not have")
	}
	if n := len(icon.animation[wifiSweep]); n != gpaSteps+1 {
		t.Fatalf("sweep animation steps = %d, want %d", n, gpaSteps+1)
	}
}

func TestStatefulDrawStates(t *testing.T) {
	icon := mustStateful(t, 24)
	dst := image.NewRGBA(image.Rect(0, 0, 24, 24))
	p := NewIconPlayer(icon, 0)
	p.SetSettled(true)
	coverage := make([]int, 4)
	for state := range coverage {
		p.SetState(icon, state, 0)
		p.Draw(icon, dst, 0, RGBA(255, 255, 255, 255))
		coverage[state] = alphaSum(dst)
	}
	for s := 1; s < len(coverage); s++ {
		if coverage[s] <= coverage[s-1] {
			t.Fatalf("coverage by state = %v, want each level to add ink", coverage)
		}
	}
	p.Draw(icon, dst, 0, RGBA(0, 0, 255, 128))
	for i := 0; i < len(dst.Pix); i += 4 {
		if dst.Pix[i] != 0 || dst.Pix[i+1] != 0 || dst.Pix[i+2] > dst.Pix[i+3] {
			t.Fatalf("pixel %d = %v, want premultiplied blue", i/4, dst.Pix[i:i+4])
		}
	}
}

func TestStatefulDrawRejectsWrongSize(t *testing.T) {
	icon := mustStateful(t, 24)
	defer func() {
		if recover() == nil {
			t.Fatal("drawing into a raster of another size did not panic")
		}
	}()
	NewIconPlayer(icon, 0).Draw(icon, image.NewRGBA(image.Rect(0, 0, 16, 16)), 0, RGBA(255, 255, 255, 255))
}

func TestLoadStatefulSVGRejectsClips(t *testing.T) {
	svg := `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1' gpa:state-names='a' viewBox='0 0 4 4'>
  <clipPath id='c'><rect width='2' height='2'/></clipPath>
  <path d='M0 0h4' stroke='black' clip-path='url(#c)' gpa:states='a'/>
</svg>`
	if _, err := LoadStatefulSVG([]byte(svg), 8, 8, StrokeRegular); err == nil || !strings.Contains(err.Error(), "clip-path") {
		t.Fatalf("err = %v, want a clip-path refusal", err)
	}
}

func TestStatefulDrawAllocatesNothing(t *testing.T) {
	icon := mustStateful(t, 48)
	dst := image.NewRGBA(image.Rect(0, 0, 48, 48))
	p := NewIconPlayer(icon, 0)
	p.SetState(icon, 1, 0)
	now := time.Duration(0)
	allocs := testing.AllocsPerRun(100, func() {
		now += 16 * time.Millisecond
		p.Draw(icon, dst, now, RGBA(255, 255, 255, 255))
	})
	if allocs != 0 {
		t.Fatalf("a frame allocates %v times", allocs)
	}
}

func BenchmarkStatefulDraw(b *testing.B) {
	icon := mustStateful(b, 48)
	dst := image.NewRGBA(image.Rect(0, 0, 48, 48))
	p := NewIconPlayer(icon, 0)
	p.SetState(icon, 4, 0)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		p.Draw(icon, dst, time.Duration(i)*16*time.Millisecond, RGBA(255, 255, 255, 255))
	}
}

func TestIconPlayerRestLandsWithoutATransition(t *testing.T) {
	icon := mustStateful(t, 24)
	p := NewIconPlayer(icon, 0)
	p.Rest(1, 500*time.Millisecond)
	frames, moving := playerFrames(p, icon, 500*time.Millisecond)
	if moving {
		t.Fatal("a player put at rest in a state is moving")
	}
	for i, want := range []float64{1, 1, 0, 0, 0} {
		if frames[i].opacity != want || frames[i].kind != gpaMaskFull {
			t.Fatalf("path %d at rest in low = %+v, want opacity %v whole", i, frames[i], want)
		}
	}
	p.Rest(4, time.Second)
	frames, moving = playerFrames(p, icon, time.Second+500*time.Millisecond)
	if !moving || frames[wifiSweep].kind != gpaMaskAnimation {
		t.Fatalf("sweep at rest in connecting = %+v, want its animation running from the rest", frames[wifiSweep])
	}
}

func TestParseGPASkippedElementsLeaveDepthAsItWas(t *testing.T) {
	const root = `<svg xmlns:gpa='https://www.gtk.org/grappa' gpa:version='1'>`
	for _, tc := range []struct{ name, skipped string }{
		{"metadata with a stroke source", `<metadata><svg viewBox='0 0 16 16'><path d='M1 1h4' stroke='black'/></svg></metadata>`},
		{"clipPath", `<clipPath id='c'><rect width='4' height='4'/></clipPath>`},
		{"empty metadata", `<metadata/>`},
	} {
		skipped := tc.skipped
		t.Run(tc.name, func(t *testing.T) {
			doc := mustParseGPA(t, root+skipped+`<path d='M2 2h4' stroke='black'/><g><path d='M3 3h4' stroke='black'/></g></svg>`)
			if len(doc.paths) != 2 {
				t.Fatalf("paths = %d, want the 2 shapes after the skipped element", len(doc.paths))
			}
			_, err := parseGPA([]byte(root + skipped + `</svg><path d='M2 2h4' stroke='black'/>`))
			if err == nil || !strings.Contains(err.Error(), "root is <path>, not <svg>") {
				t.Fatalf("a second top-level element after the root closes: err = %v, want it read as a root", err)
			}
		})
	}
}

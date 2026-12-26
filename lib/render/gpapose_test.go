package render

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
)

const posedSVG = `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa' xmlns:lys='https://github.com/stubbedev/lys/icon'
     gpa:version='1' gpa:state-names='off on' gpa:state='off' width='16' height='16' viewBox='0 0 16 16'>
  <path d='M4 2L4 14' fill='none' stroke='black' stroke-width='1.33' stroke-linecap='round'
        gpa:states='off on' lys:pose-states='on' lys:pose-d='M12 2L12 14' lys:pose-duration='300ms' lys:pose-easing='ease-in-out'/>
  <path d='M2 8L14 8' fill='none' stroke='black' stroke-width='1.33' stroke-linecap='round'
        gpa:states='off on' lys:pose-states='on' lys:pose-trim='0 0.25' lys:pose-duration='200ms' lys:pose-delay='50ms'/>
  <path d='M6 6L10 10' fill='none' stroke='black' stroke-width='1.33' stroke-linecap='round'
        gpa:states='on' gpa:transition-type='animate' gpa:transition-duration='100ms'/>
</svg>`

const (
	posedBar = iota
	posedTrim
	posedEntering
)

func mustPosed(t testing.TB, svg string, size int, weight StrokeWeight) *StatefulIcon {
	t.Helper()
	ic, err := LoadStatefulSVG([]byte(svg), size, size, weight)
	if err != nil {
		t.Fatalf("LoadStatefulSVG: %v", err)
	}
	return ic.Stateful()
}

func inkColumns(img *image.RGBA) (lo, hi int) {
	lo, hi = img.Rect.Dx(), -1
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if img.Pix[y*img.Stride+4*x+3] > 0 {
				lo, hi = min(lo, x), max(hi, x)
			}
		}
	}
	return lo, hi
}

func drawPath(t *testing.T, icon *StatefulIcon, p *IconPlayer, now time.Duration, path int) *image.RGBA {
	t.Helper()
	dst := image.NewRGBA(image.Rect(0, 0, icon.w, icon.h))
	f, _ := p.frame(icon.doc.paths[path], path, now)
	blendCoverage(dst, icon.maskFor(path, f), 255)
	return dst
}

func TestParseLysPose(t *testing.T) {
	doc := mustParseGPA(t, posedSVG)
	bar, trim := doc.paths[posedBar], doc.paths[posedTrim]
	if bar.pose == nil || bar.pose.states != 0b10 || bar.pose.d != "M12 2L12 14" || bar.pose.trim != gpaWhole {
		t.Fatalf("bar pose = %+v", bar.pose)
	}
	if bar.pose.tween.duration != 300*time.Millisecond || bar.pose.tween.easing != gpaEasingEaseInOut {
		t.Fatalf("bar blend = %+v", bar.pose.tween)
	}
	if trim.pose == nil || trim.pose.trim != (gpaTrim{0, 0.25}) || trim.pose.tween.delay != 50*time.Millisecond {
		t.Fatalf("trim pose = %+v", trim.pose)
	}
	if doc.paths[posedEntering].pose != nil {
		t.Fatal("a path without lys:pose-states has a pose")
	}
}

func TestParseLysRejects(t *testing.T) {
	head := `<svg xmlns:gpa='https://www.gtk.org/grappa' xmlns:lys='https://github.com/stubbedev/lys/icon' gpa:version='1' gpa:state-names='off on' viewBox='0 0 16 16'>`
	for _, tc := range []struct{ name, path, want string }{
		{"pose without states", `<path d='M0 0h4' stroke='black' lys:pose-d='M1 0h4'/>`, "lys:pose-d without lys:pose-states"},
		{"pose in no state", `<path d='M0 0h4' stroke='black' lys:pose-states='none'/>`, "names no state"},
		{"pose in an unknown state", `<path d='M0 0h4' stroke='black' lys:pose-states='dim'/>`, `lys:pose-states="dim"`},
		{"pose and animation", `<path d='M0 0h4' stroke='black' gpa:animation-direction='normal' gpa:animation-duration='1s' lys:pose-states='on'/>`, "cannot also animate"},
		{"trim backwards", `<path d='M0 0h4' stroke='black' lys:pose-states='on' lys:pose-trim='0.5 0.25'/>`, "from <= to"},
		{"trim past a lap", `<path d='M0 0h4' stroke='black' lys:pose-states='on' lys:pose-trim='0.5 1.75'/>`, "from <= to <= from+1"},
		{"trim of one number", `<path d='M0 0h4' stroke='black' lys:pose-states='on' lys:pose-trim='0.5'/>`, "two fractions"},
		{"unknown weight", `<path d='M0 0h4' stroke='black' lys:weight='heavy'/>`, "unknown weight"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseGPA([]byte(head + tc.path + `</svg>`))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestLoadStatefulSVGRejectsPoses(t *testing.T) {
	head := `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa' xmlns:lys='https://github.com/stubbedev/lys/icon' gpa:version='1' gpa:state-names='off on' viewBox='0 0 16 16'>`
	for _, tc := range []struct{ name, path, want string }{
		{"shape of other commands", `<path d='M2 2L14 14' fill='none' stroke='black' lys:pose-states='on' lys:pose-d='M2 2C4 4 8 8 14 14' lys:pose-duration='1s'/>`, "does not have the commands of d"},
		{"trimmed fill", `<path d='M2 2L14 2L14 14Z' fill='black' lys:pose-states='on' lys:pose-trim='0 0.5' lys:pose-duration='1s'/>`, "filled"},
		{"posed morph", `<path d='M2 2L14 14' fill='none' stroke='black' gpa:transition-type='morph' gpa:transition-duration='1s' lys:pose-states='on' lys:pose-d='M2 4L14 12' lys:pose-duration='1s'/>`, "both morphs and changes pose"},
		{"rides a path of another weight", `<path id='t' d='M2 2L14 14' fill='none' stroke='black' lys:weight='bold'/><path d='M0 0L1 1' fill='none' stroke='black' gpa:attach-to='t'/>`, "not drawn at weight regular"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadStatefulSVG([]byte(head+tc.path+`</svg>`), 16, 16, StrokeRegular)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestIconPlayerBlendsPoses(t *testing.T) {
	icon := mustPosed(t, posedSVG, 32, StrokeRegular)
	ms := time.Millisecond
	p := NewIconPlayer(icon, 0)
	if lo, hi := inkColumns(drawPath(t, icon, p, 0, posedBar)); lo > 9 || hi < 7 {
		t.Fatalf("bar at rest off spans columns %d-%d, want it at x=4 (column 8)", lo, hi)
	}
	p.SetState(icon, 1, 1000*ms)
	if leave, blend := icon.leaveSpan(0, 1), icon.blendSpan(0, 1); leave != 0 || blend != 300*ms {
		t.Fatalf("leave span %v, blend span %v, want nothing leaving and the 300ms blend the change waits for", leave, blend)
	}
	frames, moving := playerFrames(p, icon, 1150*ms)
	if !moving || frames[posedBar].kind != gpaMaskTween || frames[posedBar].step <= 0 || frames[posedBar].step >= gpaSteps {
		t.Fatalf("bar halfway = %+v moving=%v, want a blend step", frames[posedBar], moving)
	}
	if lo, hi := inkColumns(drawPath(t, icon, p, 1150*ms, posedBar)); lo < 10 || hi > 22 {
		t.Fatalf("bar halfway spans columns %d-%d, want it between x=4 and x=12", lo, hi)
	}
	if f := frames[posedEntering]; f.opacity != 0 {
		t.Fatalf("a path entering during the blend = %+v, want it to wait for the blend", f)
	}
	frames, _ = playerFrames(p, icon, 1040*ms)
	if f := frames[posedTrim]; f.kind != gpaMaskTween || f.step != 0 {
		t.Fatalf("trim in its blend delay = %+v, want the step before the blend", f)
	}
	frames, _ = playerFrames(p, icon, 1350*ms)
	if f := frames[posedEntering]; f.kind != gpaMaskTransition {
		t.Fatalf("entering after the blend = %+v, want drawing on", f)
	}
	if frames[posedBar].kind != gpaMaskFull || frames[posedBar].pose != 1 || frames[posedTrim].pose != 1 {
		t.Fatalf("after the blend: bar=%+v trim=%+v, want both whole in pose 1", frames[posedBar], frames[posedTrim])
	}
	if _, moving := playerFrames(p, icon, 1500*ms); moving {
		t.Fatal("a player past every blend and transition is moving")
	}
	if lo, hi := inkColumns(drawPath(t, icon, p, 1500*ms, posedBar)); lo < 22 || hi > 26 {
		t.Fatalf("bar at rest on spans columns %d-%d, want it at x=12 (column 24)", lo, hi)
	}
	if lo, hi := inkColumns(drawPath(t, icon, p, 1500*ms, posedTrim)); lo > 5 || hi > 12 {
		t.Fatalf("trimmed bar spans columns %d-%d, want its first quarter only", lo, hi)
	}

	p.SetState(icon, 0, 2000*ms)
	if leave, blend := icon.leaveSpan(1, 0), icon.blendSpan(1, 0); leave != 100*ms || blend != 300*ms {
		t.Fatalf("leave span %v, blend span %v, want the 100ms the entered path takes to leave, then the blend", leave, blend)
	}
	frames, moving = playerFrames(p, icon, 2050*ms)
	if f := frames[posedEntering]; !moving || f.kind != gpaMaskTransition {
		t.Fatalf("the path leaving = %+v, want it drawing off first", f)
	}
	if lo, hi := inkColumns(drawPath(t, icon, p, 2095*ms, posedBar)); lo < 22 || hi > 26 {
		t.Fatalf("bar while a path leaves spans columns %d-%d, want it still at x=12: blends wait for what leaves", lo, hi)
	}
	frames, _ = playerFrames(p, icon, 2250*ms)
	if f := frames[posedBar]; f.kind != gpaMaskTween || f.step <= 0 || f.step >= gpaSteps || f.pose != 0 {
		t.Fatalf("bar blending back = %+v", f)
	}
}

func TestIconPlayerSettledLandsInThePose(t *testing.T) {
	icon := mustPosed(t, posedSVG, 32, StrokeRegular)
	p := NewIconPlayer(icon, 0)
	p.SetSettled(true)
	p.SetState(icon, 1, 0)
	frames, moving := playerFrames(p, icon, time.Millisecond)
	if moving || frames[posedBar].kind != gpaMaskFull || frames[posedBar].pose != 1 {
		t.Fatalf("settled bar = %+v moving=%v, want pose 1 whole at once", frames[posedBar], moving)
	}
}

func TestStatefulDrawOfABlendAllocatesNothing(t *testing.T) {
	icon := mustPosed(t, posedSVG, 32, StrokeRegular)
	dst := image.NewRGBA(image.Rect(0, 0, 32, 32))
	p := NewIconPlayer(icon, 0)
	on := true
	now := time.Duration(0)
	allocs := testbuild.AllocsPerRun(100, func() {
		now += 16 * time.Millisecond
		if now%(400*time.Millisecond) < 16*time.Millisecond {
			p.SetState(icon, map[bool]int{true: 1, false: 0}[on], now)
			on = !on
		}
		p.Draw(icon, dst, now, RGBA(255, 255, 255, 255))
	})
	if allocs != 0 {
		t.Fatalf("a frame allocates %v times", allocs)
	}
}

const weightedSVG = `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa' xmlns:lys='https://github.com/stubbedev/lys/icon'
     gpa:version='1' gpa:state-names='a' width='16' height='16' viewBox='0 0 16 16'>
  <path d='M8 2L8 14' fill='none' stroke='black' stroke-width='1.33' gpa:states='a'/>
  <path d='M2 4L6 4' fill='none' stroke='black' stroke-width='1.33' gpa:states='a' lys:weight='regular'/>
  <path d='M10 12L14 12' fill='none' stroke='black' stroke-width='1.33' gpa:states='a' lys:weight='bold'/>
</svg>`

func TestLoadStatefulSVGDrawsOnlyTheWeightsShapes(t *testing.T) {
	inkAt := func(img *image.RGBA, x, y int) bool { return img.Pix[y*img.Stride+4*x+3] > 0 }
	for _, tc := range []struct {
		weight            StrokeWeight
		regular, boldOnly bool
	}{{StrokeRegular, true, false}, {StrokeBold, false, true}} {
		ic, err := LoadStatefulSVG([]byte(weightedSVG), 16, 16, tc.weight)
		if err != nil {
			t.Fatal(err)
		}
		img := ic.Image()
		if !inkAt(img, 8, 8) {
			t.Errorf("%s: the shape drawn at every weight is missing", tc.weight)
		}
		if inkAt(img, 4, 4) != tc.regular || inkAt(img, 12, 12) != tc.boldOnly {
			t.Errorf("%s: regular shape drawn %v, bold shape drawn %v", tc.weight, inkAt(img, 4, 4), inkAt(img, 12, 12))
		}
		if n := len(ic.Stateful().doc.paths); n != 2 {
			t.Errorf("%s: %d paths kept, want 2", tc.weight, n)
		}
	}
}

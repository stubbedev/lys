package widget

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/anim"
)

// A focused entry's caret spans the font's extents and blinks as GTK's
// does: a half cycle of 600ms each way, only its own rect repainting,
// solid again on every input, solid for good after 10s idle, and still
// once the field loses focus (#387).
func TestCaretBlinks(t *testing.T) {
	clock := pinAnimClock(t)
	e := NewEntry(TextFace{Font: testFace(t), Px: 14}, render.RGB(255, 255, 255))
	e.SetText("hello")
	other := newFocusTarget()
	root := NewBox(Column, 0, 0)
	root.Append(e, false).Append(other, false)
	clock.host(t, root)
	SizeWithin(root, Size{W: 160, H: 80})
	root.Arrange(render.Rect{W: 160, H: 80})
	r := &Router{Root: root}
	if err := r.SetFocus(e); err != nil {
		t.Fatal(err)
	}
	sh := e.shape(e.displayText())
	caret, ok := e.caretRect(sh)
	if !ok {
		t.Fatal("a focused entry has no caret")
	}
	if want := int(sh.Ascent()+0.5) + int(sh.Descent()+0.5); caret.H != want || caret.H >= e.contentRect().H {
		t.Errorf("caret %dpx tall in a %dpx field, want the font's extents %d", caret.H, e.contentRect().H, want)
	}

	CollectDamage(root)
	start := clock.now()
	if !clock.stepUntil(e.blink.Hidden) {
		t.Fatal("the caret did not blink off after half a cycle")
	}
	if got := clock.now().Sub(start); got != caretBlinkTime/2 {
		t.Errorf("first blink after %v, want %v", got, caretBlinkTime/2)
	}
	if rects, _ := CollectDamage(root); len(rects) != 1 || rects[0] != caret {
		t.Errorf("the blink damaged %v, want only the caret %v", rects, caret)
	}
	r.Type('!')
	if e.blink.Hidden() {
		t.Error("typing left the caret hidden")
	}

	toggles := 0
	for clock.step() {
		toggles++
	}
	if e.blink.Hidden() {
		t.Error("the caret stayed hidden after the blink timeout")
	}
	if want := int(caretBlinkTimeout/(caretBlinkTime/2)) - 1; toggles < want {
		t.Errorf("%d toggles before the timeout, want at least %d", toggles, want)
	}

	if err := r.SetFocus(e); err != nil {
		t.Fatal(err)
	}
	r.Type('?')
	if err := r.SetFocus(other); err != nil {
		t.Fatal(err)
	}
	if e.blink.flip.Pending() || e.blink.Hidden() {
		t.Error("the blink outlived the focus")
	}
}

// Reduced motion keeps the caret solid.
func TestCaretDoesNotBlinkUnderReducedMotion(t *testing.T) {
	e := NewEntry(TextFace{Font: testFace(t), Px: 14}, render.RGB(255, 255, 255))
	root := NewBox(Column, 0, 0)
	root.Append(e, false)
	t.Cleanup(Host(root, motionClock(anim.MotionReduced)))
	SizeWithin(root, Size{W: 160, H: 40})
	root.Arrange(render.Rect{W: 160, H: 40})
	if err := (&Router{Root: root}).SetFocus(e); err != nil {
		t.Fatal(err)
	}
	if e.blink.flip.Pending() {
		t.Error("a blink started under reduced motion")
	}
}

// A field focused before its tree has a host, as a popover's search
// entry is while its surface is still to be configured, keeps its caret
// solid once the tree lands on a clock under reduced motion.
func TestCaretFocusedBeforeHostingDoesNotBlinkUnderReducedMotion(t *testing.T) {
	clock := pinAnimClock(t)
	clock.clock.SetMotion(anim.MotionReduced)
	e := NewEntry(TextFace{Font: testFace(t), Px: 14}, render.RGB(255, 255, 255))
	root := NewBox(Column, 0, 0)
	root.Append(e, false)
	SizeWithin(root, Size{W: 160, H: 40})
	root.Arrange(render.Rect{W: 160, H: 40})
	if err := (&Router{Root: root}).SetFocus(e); err != nil {
		t.Fatal(err)
	}
	clock.host(t, root)
	AttachAnimations(clock.clock)
	clock.drive()
	if e.blink.flips != 0 || e.blink.Hidden() {
		t.Errorf("the caret flipped %d times once hosted under reduced motion, want it solid", e.blink.flips)
	}
	if clock.scheduled() {
		t.Error("the blink still holds the clock under reduced motion")
	}
}

// Clicking moves the caret and repaints it where it was and where it
// is, nothing more; a drag repaints the rows its selection covers
// (#400).
func TestTextAreaClickRepaintsTheCaret(t *testing.T) {
	ta := NewTextArea(TextFace{Font: testFace(t), Px: 14}, render.RGB(255, 255, 255))
	lines := make([]string, 30)
	for i := range lines {
		lines[i] = "a line of text in the area"
	}
	ta.SetText(strings.Join(lines, "\n"))
	root := NewBox(Column, 0, 0)
	root.Append(ta, true)
	arrangeTree(t, root, 300, 600)
	r := &Router{Root: root}
	if err := r.SetFocus(ta); err != nil {
		t.Fatal(err)
	}
	CollectDamage(root)
	old, _ := ta.caretRect()
	ta.ClickAt(Point{X: ta.Bounds().X + 60, Y: ta.Bounds().Y + 200})
	now, _ := ta.caretRect()
	if now == old {
		t.Fatal("the click did not move the caret")
	}
	rects, _ := CollectDamage(root)
	if len(rects) != 2 || !slices.Contains(rects, old) || !slices.Contains(rects, now) {
		t.Errorf("the click damaged %v, want the caret where it was %v and is %v", rects, old, now)
	}
	ta.DragMove(Point{X: ta.Bounds().X + 120, Y: ta.Bounds().Y + 260})
	rects, _ = CollectDamage(root)
	band := render.UnionAll(rects)
	if band.Empty() || band.H >= ta.Bounds().H/2 {
		t.Errorf("the drag damaged %v, want the rows its selection covers", band)
	}
}

// A surface closing with a field still focused takes the blink with it:
// its timeline would otherwise wake the loop and shape the field's text
// for up to gtk-cursor-blink-timeout, for a widget nobody can see, and
// race whatever the next surface's owner is doing to the theme.
func TestDetachingATreeStopsItsCaret(t *testing.T) {
	c := pinAnimClock(t)
	for name, field := range map[string]Widget{
		"entry":    NewEntry(TextFace{Font: testFace(t), Px: 14}, render.RGB(255, 255, 255)),
		"textarea": NewTextArea(TextFace{Font: testFace(t), Px: 14}, render.RGB(255, 255, 255)),
	} {
		root := NewBox(Column, 0, 0)
		root.Append(NewBox(Column, 0, 0).Append(field, false), false)
		c.host(t, root)
		SizeWithin(root, Size{W: 160, H: 80})
		root.Arrange(render.Rect{W: 160, H: 80})
		r := &Router{Root: root}
		if err := r.SetFocus(field); err != nil {
			t.Fatal(err)
		}
		if !c.active() {
			t.Fatalf("%s: focus should start the blink", name)
		}
		Detach(root)
		if c.active() {
			t.Errorf("%s: the blink outlived its surface", name)
		}
	}
}

func TestTypingMovesTheNextFlipAndLaunchesNothing(t *testing.T) {
	clock := pinAnimClock(t)
	e := NewEntry(TextFace{Font: testFace(t), Px: 14}, render.RGB(255, 255, 255))
	e.SetText("hello")
	root := NewBox(Column, 0, 0).Append(e, false)
	clock.host(t, root)
	SizeWithin(root, Size{W: 160, H: 80})
	root.Arrange(render.Rect{W: 160, H: 80})
	r := &Router{Root: root}
	if err := r.SetFocus(e); err != nil {
		t.Fatal(err)
	}
	t.Run("allocations", func(t *testing.T) {
		testbuild.SkipAllocBudget(t)
		if allocs := testbuild.AllocsPerRun(100, e.RestartBlink); allocs != 0 {
			t.Errorf("a keystroke's blink restart allocates %v", allocs)
		}
	})
	start := clock.now()
	clock.set(start.Add(caretBlinkHalf - time.Millisecond))
	e.RestartBlink()
	retyped := clock.now()
	for e.blink.flips == 0 {
		if !clock.step() {
			t.Fatal("the blink stopped before its first flip")
		}
	}
	if got := clock.now().Sub(retyped); got != caretBlinkHalf {
		t.Errorf("first flip %v after the last keystroke, want %v", got, caretBlinkHalf)
	}
}

// The caret fades out at the end of its on half and back in at the end of
// its off half, a step at a time, each half as long as a hard blink's.
func TestCaretFadesBetweenItsPhases(t *testing.T) {
	clock := pinAnimClock(t)
	e := NewEntry(TextFace{Font: testFace(t), Px: 14}, render.RGB(255, 255, 255))
	root := NewBox(Column, 0, 0).Append(e, false)
	clock.arrangeTree(t, root, 160, 80)
	r := &Router{Root: root}
	if err := r.SetFocus(e); err != nil {
		t.Fatal(err)
	}
	white := render.RGB(255, 255, 255)
	for half, want := range [][]uint8{{204, 153, 102, 51, 0}, {51, 102, 153, 204, 255}} {
		start := clock.now()
		for i, alpha := range want {
			if !clock.step() {
				t.Fatal("the blink stopped in its first cycle")
			}
			if got := e.blink.Ink(white).A(); got != alpha {
				t.Errorf("half %d step %d paints alpha %d, want %d", half, i, got, alpha)
			}
		}
		if got := clock.now().Sub(start); got != caretBlinkHalf {
			t.Errorf("half %d took %v, want %v", half, got, caretBlinkHalf)
		}
	}
	clock.step()
	r.Type('x')
	if got := e.blink.Ink(white); got != white {
		t.Errorf("typing during the fade left the caret at %v, want it solid", got)
	}
}

// A caret no caret-color colors is the text's color, softened; one a sheet
// colors is exactly that.
func TestCaretColorOfTextAndSheet(t *testing.T) {
	text := render.RGB(255, 255, 255)
	for css, want := range map[string]render.Color{
		"":                                scaleAlpha(text, caretStrength),
		"entry { caret-color: auto; }":    scaleAlpha(text, caretStrength),
		"entry { caret-color: #112233; }": render.RGB(0x11, 0x22, 0x33),
	} {
		loadCSS(t, css)
		e := NewEntry(TextFace{Font: testFace(t), Px: 14}, text)
		if got := caretColor(e.style(e), text); got != want {
			t.Errorf("%q colors the caret %v, want %v", css, got, want)
		}
	}
}

func TestInputOTPCaretBlinks(t *testing.T) {
	clock := pinAnimClock(t)
	o := NewInputOTP(testFace(t), OTPDigits, 6)
	root := NewBox(Column, 0, 0)
	root.Append(o, false)
	clock.arrangeTree(t, root, 400, 80)
	r := &Router{Root: root}
	if err := r.SetFocus(o); err != nil {
		t.Fatal(err)
	}
	if _, ok := o.caretRect(); !ok {
		t.Fatal("a focused empty code shows no caret")
	}
	if !clock.stepUntil(o.blink.Hidden) {
		t.Fatal("the caret did not blink off after half a cycle")
	}
	r.Type('1')
	if o.blink.Hidden() {
		t.Error("typing left the caret hidden")
	}
}

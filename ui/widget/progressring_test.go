package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The value clamps, the sweep follows it, and assistive technology
// reads it as a progress bar.
func TestProgressRingValue(t *testing.T) {
	r := NewProgressRing(1.5)
	hostStill(t, r)
	if r.Value() != 1 {
		t.Fatalf("value %v, want it clamped to 1", r.Value())
	}
	r.SetValue(0.4)
	if r.Value() != 0.4 || r.shown != 0.4 {
		t.Errorf("value %v shown %v, want 0.4 both", r.Value(), r.shown)
	}
	st := Describe(r)
	if st.Role != RoleProgressBar || st.Max != 1 || st.Value != 0.4 {
		t.Errorf("described as %+v, want a progress bar at 0.4 of 1", st)
	}
}

// The ring's min sizes set the diameter, and the child centers in it.
func TestProgressRingSizesFromCSS(t *testing.T) {
	r := NewProgressRing(0.5)
	if sz := SizeWithin(r, Size{W: 200, H: 200}); sz != (Size{W: progressRingSize, H: progressRingSize}) {
		t.Errorf("unstyled ring measures %v, want %d square", sz, progressRingSize)
	}
	loadCSS(t, `progressring { min-width: 48px; }`)
	label := NewLabel(TextFace{Font: goldenFace(t), Px: 12}, "50%", 0)
	r.SetChild(label)
	arrangeTree(t, NewBox(Column, 0, 0).Append(r, false), 200, 200)
	if b := r.Bounds(); b.H != 48 {
		t.Errorf("styled ring is %d tall, want 48", b.H)
	}
	rb, lb := r.trough.bounds, label.Bounds()
	if rb.W != 48 || lb.X+lb.W/2 != rb.X+rb.W/2 || lb.Y+lb.H/2 != rb.Y+rb.H/2 {
		t.Errorf("ring square %v, label %v; want a 48 square with the label centered", rb, lb)
	}
}

// TestGoldenProgressRing pins the ring empty, partway with a centered
// label, full, and in the status variants, in both palettes.
func TestGoldenProgressRing(t *testing.T) {
	face := goldenFace(t)
	for _, tc := range []struct {
		name string
		th   *Theme
	}{{"dark", DarkTheme()}, {"light", LightTheme()}} {
		t.Run(tc.name, func(t *testing.T) {
			SetTheme(tc.th)
			defer SetTheme(nil)
			row := NewBox(Row, 16, 0)
			row.Append(NewProgressRing(0), false)
			labelled := NewProgressRing(0.66)
			labelled.SetChild(NewLabel(TextFace{Font: face, Px: 11}, "66%", 0))
			row.Append(labelled, false)
			row.Append(NewProgressRing(1), false)
			for _, class := range []string{css.Success, css.Warning, css.Error} {
				ring := NewProgressRing(0.4)
				ring.AddClass(class)
				row.Append(ring, false)
			}
			NewGolden(t, row, "progressring-"+tc.name, goldenTheme(tc.th), goldenFrame(300, 60))
		})
	}
}

// SetValueNow shows its value at once and starts no ease, ending one
// under way; SetValue after it eases from there.
func TestProgressRingSetValueNowShowsAtOnce(t *testing.T) {
	r := NewProgressRing(0)
	r.SetValue(0.8)
	if r.cancel == nil || r.shown == 0.8 {
		t.Fatalf("SetValue showed %v with no ease, want an ease toward 0.8", r.shown)
	}
	r.SetValueNow(0.3)
	if r.shown != 0.3 || r.Value() != 0.3 || r.cancel != nil {
		t.Errorf("SetValueNow left shown %v, value %v, ease %v; want 0.3 at once and no ease", r.shown, r.Value(), r.cancel != nil)
	}
	r.SetValue(0.6)
	if r.cancel == nil || r.shown != 0.3 {
		t.Errorf("SetValue after SetValueNow shows %v with ease %v, want an ease from 0.3", r.shown, r.cancel != nil)
	}
}

// A ring for work of unknown length has an arc go round while it is on
// screen, and shows its value again after.
func TestProgressRingSpins(t *testing.T) {
	c := pinAnimClock(t)
	r := NewProgressRing(0.5)
	c.host(t, r)
	r.SetSpinning(true)
	if c.scheduled() {
		t.Error("a ring off the screen turns")
	}
	SizeWithin(r, Size{W: 100, H: 100})
	r.Arrange(render.Rect{W: 32, H: 32})
	from, length := r.sweep()
	if !c.scheduled() || !c.step() {
		t.Fatal("a ring on the screen stands still")
	}
	if on, now := r.sweep(); on <= from || now != length {
		t.Errorf("the arc goes from %v, %v long, to %v, %v long", from, length, on, now)
	}
	r.SetSpinning(false)
	if from, length := r.sweep(); from != 0 || length != 0.5 || r.Spinning() || c.scheduled() {
		t.Errorf("a ring that stopped shows %v from %v", length, from)
	}
}

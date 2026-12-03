package barview

import (
	"bytes"
	"fmt"
	"image"
	"io/fs"
	"path"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources"
	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// bundledIcon is lys's own icon name, put in state, at the bar's icon
// size.
func bundledIcon(t *testing.T, name string, state config.IconState) *widget.Icon {
	t.Helper()
	svg, err := fs.ReadFile(resources.Icons, path.Join(resources.IconsDir, name+".svg"))
	if err != nil {
		t.Fatalf("%s is not bundled: %v", name, err)
	}
	icon := widget.NewSVGIcon(svg, IconPx)
	ShowIcon(icon, config.IconChoice{Name: name, State: state})
	return icon
}

// sameOutside reports whether a and b, frames of one size, show the
// same pixels in the bands a span leaves free: [0, left) and [right,
// the frame's width), each row by row.
func sameOutside(a, b *image.RGBA, left, right int) bool {
	w, h := a.Bounds().Dx(), a.Bounds().Dy()
	for y := range h {
		for _, band := range [][2]int{{0, min(left, w)}, {max(right, 0), w}} {
			from, to := band[0]*4, band[1]*4
			if to <= from {
				continue
			}
			if !bytes.Equal(a.Pix[y*a.Stride+from:y*a.Stride+to], b.Pix[y*b.Stride+from:y*b.Stride+to]) {
				return false
			}
		}
	}
	return true
}

type iconCalls []string

func (c *iconCalls) SetThemeName(name string)  { *c = append(*c, "name "+name) }
func (c *iconCalls) SetIconState(state string) { *c = append(*c, "state "+state) }

// A choice moves the icon's name first, so a new icon starts in the
// state, then its state; a choice without a state clears the last one
// instead of leaving it on the next icon.
func TestShowIconMovesTheNameThenTheState(t *testing.T) {
	var calls iconCalls
	ShowIcon(&calls, config.IconChoice{Name: config.WifiAnimatedIcon, State: config.WifiLow})
	ShowIcon(&calls, config.IconChoice{Name: "plain-symbolic"})
	want := iconCalls{"name " + config.WifiAnimatedIcon, "state low", "name plain-symbolic", "state "}
	if !slices.Equal(calls, want) {
		t.Errorf("calls %q, want %q", calls, want)
	}
}

// A module's icon follows its state inside the module's own button:
// the change draws itself over frames within the button, damaging it
// alone and leaving what sits beside it untouched, and under reduced
// motion the new state lands in the first frame.
func TestAModulesIconChangeStaysInsideItsModule(t *testing.T) {
	const w, h = 240, 40
	for _, reduced := range []bool{false, true} {
		anim.SetReduced(reduced)
		icon := bundledIcon(t, config.MicAnimatedIcon, config.MicOn)
		button := NewButton(config.Defaults(), treetest.Font(t), icon, "")
		beside := widget.NewLabel(treetest.Font(t), 14, "beside", 0)
		root := widget.NewBox(widget.Row, 8, 0)
		root.Append(button, false)
		root.Append(beside, false)
		frames := treetest.NewFrames(treetest.DrawRaster)
		frames.Start(t, root, w, h, 120, render.RGB(0, 0, 0))
		frames.Frame(t)
		if !frames.SettleIdle(t, 60) {
			t.Fatalf("reduced motion %v: the button never came to rest", reduced)
		}
		whole := render.Rect{W: w, H: h}
		rest := frames.Shown(t, whole)
		box := button.Bounds()
		if box.Empty() {
			t.Fatal("the button laid out nowhere")
		}

		ShowIcon(icon, config.IconChoice{Name: config.MicAnimatedIcon, State: config.MicOff})
		draw := func(frame int, want bool) {
			t.Helper()
			st := frames.Frame(t)
			module := frames.DeviceRect(button.Bounds())
			what := fmt.Sprintf("reduced motion %v, frame %d", reduced, frame)
			if !damagedWithin(t, what, st, module, module) && want {
				t.Errorf("%s: the icon's change damaged %v, none of it the module's %v", what, st.Damage, module)
			}
		}
		draw(0, true)
		if icon.Err() != nil {
			t.Fatalf("reduced motion %v: the icon took the off state: %v", reduced, icon.Err())
		}
		if animates := frames.Busy(); animates == reduced {
			t.Errorf("reduced motion %v: the icon's state change animates %v", reduced, animates)
		}
		for frame := 1; ; frame++ {
			now := frames.Shown(t, whole)
			if !sameOutside(rest, now, box.X, box.X+box.W) {
				t.Errorf("reduced motion %v, frame %d: the icon's change repainted outside the button's %v", reduced, frame, box)
				break
			}
			if reduced && bytes.Equal(now.Pix, rest.Pix) {
				t.Errorf("reduced motion %v, frame %d: the new state did not land at once", reduced, frame)
				break
			}
			if !frames.Busy() || frame == 120 {
				break
			}
			draw(frame, false)
		}
	}
	anim.SetReduced(false)
}

// The bar builds the icon a view names and none for a hidden or unnamed
// one.
func TestIconBuildsTheChosenIcon(t *testing.T) {
	choice := config.IconChoice{Name: config.BatteryAnimatedIcon, State: config.BatteryCharging}
	if icon := Icon(config.ChoiceIcon(true, choice, config.ColorValue{})); icon == nil || icon.Name() != choice.Name {
		t.Errorf("a shown choice builds %v, want %s", icon, choice.Name)
	}
	if icon := Icon(config.ChoiceIcon(false, choice, config.ColorValue{})); icon != nil {
		t.Errorf("a hidden icon builds %s", icon.Name())
	}
	if icon := Icon(config.ChoiceIcon(true, config.IconChoice{State: config.BatteryCharging}, config.ColorValue{})); icon != nil {
		t.Errorf("an unnamed icon builds %s", icon.Name())
	}
}

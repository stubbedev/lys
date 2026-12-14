package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/widget/css"
)

// A toolbar's small icon button and a dismissible chip keep their
// padding and their marks in proportion at every interface scale: the
// button stays a square around its icon with the same margin, the
// chip's cross and its button grow with the chip's text, and nothing
// stays at the size scale 1 gives it.
func TestAnIconButtonAndAChipFollowTheThemeScale(t *testing.T) {
	const iconPx = 16
	for _, scale := range []int{1, 2} {
		t.Run(fmt.Sprintf("%dx", scale), func(t *testing.T) {
			SetTheme(DarkTheme().WithScale(float64(scale)))
			defer SetTheme(nil)
			th := Current()
			icon := NewSymbol(SymbolSearch, th.Px(iconPx))
			button := NewButton(icon, 0, 0)
			button.AddClass(css.Ghost, css.Icon, css.Small)
			chip := NewChip(goldenFace(t), "grace@example.org")
			chip.SetDismiss(entfernen, func() {})
			row := NewBox(Row, 0, 0)
			row.AppendAligned(button, false, AlignStart)
			row.AppendAligned(chip, false, AlignStart)
			arrangeTree(t, row, 600*scale, 100*scale)
			cv := render.NewRecorder(600*scale, 100*scale, render.DeviceScale{Num: 1, Denom: 1})
			row.Paint(cv)

			bb := button.Bounds()
			if want := 32 * scale; bb.W != want || bb.H != want {
				t.Errorf("the icon button is %dx%d, want %dx%d", bb.W, bb.H, want, want)
			}
			if got, want := (bb.W-icon.size)/2, 8*scale; got != want {
				t.Errorf("the icon button's padding is %d, want %d", got, want)
			}
			if got, want := chip.dismiss.Bounds().W, 16*scale; got != want {
				t.Errorf("the chip's dismiss button is %d wide, want %d", got, want)
			}
			sym, ok := chip.dismiss.child.(*Symbol)
			if !ok {
				t.Fatalf("the chip's dismiss shows a %T", chip.dismiss.child)
			}
			if got, want := min(sym.Bounds().W, sym.Bounds().H, sym.size), chipDismissPx*scale; got != want {
				t.Errorf("the chip's cross is %d wide, want %d", got, want)
			}
			if got, want := chip.label.Bounds().X-chip.Bounds().X, 11*scale; got != want {
				t.Errorf("the chip's text starts %d in, want its border and padding %d", got, want)
			}
		})
	}
}

// A theme refuses a scale that is not a positive, finite number.
func TestAThemeRefusesAScaleThatIsNotPositive(t *testing.T) {
	for _, s := range []float64{0, -1} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("WithScale(%v) made a theme", s)
				}
			}()
			DarkTheme().WithScale(s)
		}()
	}
	defer func() {
		if recover() == nil {
			t.Error("a theme at scale -2 was prepared")
		}
	}()
	th := DarkTheme()
	th.Scale = -2
	PrepareTheme(th)
}

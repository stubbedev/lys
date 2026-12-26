package bar

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

var menuInk = render.RGB(0x20, 0x50, 0xa0)

// flatMenus paints a menu's card, rows and labels in menuInk alone, so
// any other pixel between two cards is a gap.
const flatMenus = `
popover, popover contents, popover modelbutton, popover modelbutton:hover {
  background: #2050a0; color: #2050a0; border: none; border-radius: 0; box-shadow: none;
}`

// A submenu's card and its parent's show no pixel between them, on
// either side, whatever fraction of a pixel the output's scale leaves
// their edges at, and overlap by no more than a border's width.
func TestHeadlessASubmenuLeavesNoPixelToItsParent(t *testing.T) {
	ctx := styledContext(t, config.Defaults())
	t.Cleanup(widget.AddStylesheet(flatMenus, widget.StylePriorityUser).Remove)
	a := apptest.Run(t)
	var layer *app.LayerWindow
	button := widget.NewButton(widget.NewSpacer(60, 30), 0, 0)
	clicks := 0
	button.OnClick = func() { clicks++ }
	if err := apptest.On(a, func() (err error) {
		root := widget.NewBox(widget.Row, 0, 0)
		root.Append(button, false)
		layer, err = a.NewLayer(app.LayerConfig{
			Root: root, Anchor: app.AnchorTop | app.AnchorLeft | app.AnchorRight,
			Height: 40, Namespace: "submenu-edges", Layer: app.LayerTop,
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	apptest.UntilSlow(t, a, "the button is laid out", func() bool { return button.Bounds() != render.Rect{} })
	pointer, err := vinput.Dial("", vinput.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer pointer.Close()
	screen, err := capture.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = screen.Close() }()
	shot := func() (*image.RGBA, error) {
		f, err := screen.CaptureOutput(screen.Outputs()[0], capture.Options{})
		if err != nil {
			return nil, err
		}
		return f.Image()
	}
	first, err := shot()
	if err != nil {
		t.Fatal(err)
	}
	width := first.Bounds().Dx()

	for _, scale := range []float64{1, 1.25, 1.5, 1.75, 2} {
		swaytest.Msg(t, "output", "*", "scale", strconv.FormatFloat(scale, 'f', -1, 64))
		logical := int(float64(width) / scale)
		apptest.UntilSlow(t, a, "the layer at the new scale", func() bool { w, _ := layer.Size(); return w == logical || w == logical+1 })
		for _, left := range []bool{false, true} {
			for shift := range 4 {
				x := 20 + shift
				if left {
					x = logical - 60 + shift
				}
				t.Run(fmt.Sprintf("scale %v left %v at %d", scale, left, x), func(t *testing.T) {
					before := apptest.On(a, func() int { return clicks })
					if err := pointer.MotionAbsolute(20, 15, uint32(logical), uint32(float64(first.Bounds().Dy())/scale)); err != nil {
						t.Fatal(err)
					}
					for _, pressed := range []bool{true, false} {
						if err := pointer.Button(evdev.BTNLeft, pressed); err != nil {
							t.Fatal(err)
						}
						if err := pointer.Roundtrip(); err != nil {
							t.Fatal(err)
						}
					}
					apptest.UntilSlow(t, a, "the click", func() bool { return clicks > before })
					var m *app.MenuPopover
					var parent, row, sub render.Rect
					if err := apptest.On(a, func() (err error) {
						m, err = a.OpenMenuPopover(layer, app.MenuPopoverConfig{
							Anchor: app.AnchorRect(render.Rect{X: x, Y: 0, W: 30, H: 30}), Face: ctx.Font, SizePx: 14, Gap: widget.PopoverGap(),
							Items: []widget.MenuItem{{Label: "Open"}, {Label: "Recent files", Items: []widget.MenuItem{{Label: "one"}, {Label: "a longer name"}, {Label: "three"}}}, {Label: "Quit"}},
						})
						return err
					}); err != nil {
						t.Fatal(err)
					}
					defer apptest.On(a, func() bool { m.Dismiss(); return true })
					apptest.UntilSlow(t, a, "the menu to be laid out", func() bool { return m.Level(0).RowBounds(1).H > 0 && m.Level(0).Bounds().X > 0 })
					apptest.On(a, func() bool {
						r := m.Level(0).RowBounds(1)
						m.Level(0).HoverMove(widget.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
						return true
					})
					apptest.UntilSlow(t, a, "the submenu", func() bool {
						if m.Depth() < 2 {
							return false
						}
						parent, row, sub = m.Level(0).Bounds(), m.Level(0).RowBounds(1), m.Level(1).Bounds()
						return sub.W > 0
					})
					// Low in the row, under its arrow.
					below := row.Y + row.H - 2 - parent.Y
					both := float64(parent.W+sub.W) * scale
					wltest.Eventually(t, "both cards side by side", func() error {
						img, err := shot()
						if err != nil {
							return err
						}
						y := int(math.Round(float64(30+widget.PopoverGap()+below) * scale))
						from, to := inkRun(img, int(float64(x+15)*scale), y)
						if run := float64(to - from); run < both-4*scale || run > both+2 {
							return fmt.Errorf("the ink at y %d runs %v px from %d, want both cards' %v, less at most a border", y, run, from, both)
						}
						return nil
					})
				})
			}
		}
	}
}

// inkRun is the run of menuInk around x in row y of img.
func inkRun(img *image.RGBA, x, y int) (from, to int) {
	inked := func(x int) bool {
		c := img.RGBAAt(x, y)
		return image.Pt(x, y).In(img.Bounds()) && c.R == menuInk.R() && c.G == menuInk.G() && c.B == menuInk.B()
	}
	if !inked(x) {
		return x, x
	}
	from, to = x, x+1
	for inked(from - 1) {
		from--
	}
	for inked(to) {
		to++
	}
	return from, to
}

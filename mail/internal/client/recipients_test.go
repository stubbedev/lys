package client

import (
	"image"
	"image/draw"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// shownCard is what a popover's card paints on its own surface, and
// where that surface sits over the window.
type shownCard struct {
	img  *image.RGBA
	at   render.Rect
	edge render.Insets
}

// showPopover paints p's content as the toolkit's popover shows it: the
// card styled as the `popover` element under its anchor, on a surface
// of its own cleared to transparent, hanging its gap below the anchor
// from its start edge.
func (hs *harness) showPopover(t *testing.T, p *shownPopover) shownCard {
	t.Helper()
	var shown shownCard
	hs.run(func() {
		card := p.content.(interface {
			widget.Widget
			SetElement(string)
			AddClass(...string)
		})
		card.SetElement("popover")
		card.AddClass(css.Background)
		widget.SetStyleAnchor(card, widget.AnchorWidget(p.anchor))
		anchor := p.anchor.Bounds()
		size := widget.SizeWithinAsChild(card, widget.Size{W: anchor.W * 4, H: anchor.H * 40})
		shown.at = render.Rect{X: anchor.X, Y: anchor.Y + anchor.H + widget.PopoverGap(), W: size.W, H: size.H}
		widget.ArrangeAsChild(card, render.Rect{W: size.W, H: size.H})
		buf := make([]byte, render.Stride(size.W)*size.H)
		widget.PaintRoot(render.NewScaled(buf, render.Stride(size.W), size.W, size.H, render.DeviceScale{Num: 120, Denom: 120}), card)
		shown.img = image.NewRGBA(image.Rect(shown.at.X, shown.at.Y, shown.at.X+size.W, shown.at.Y+size.H))
		for i := 0; i < len(buf); i += 4 {
			shown.img.Pix[i], shown.img.Pix[i+1], shown.img.Pix[i+2], shown.img.Pix[i+3] = buf[i+2], buf[i+1], buf[i], buf[i+3]
		}
		c := widget.CornerRadii(card)
		shown.edge = render.UniformInsets(max(c.TopLeft, c.TopRight, c.BottomRight, c.BottomLeft))
	})
	return shown
}

// over is c composited over below, as the compositor stacks a popup
// over its window.
func (c shownCard) over(below *image.RGBA) *image.RGBA {
	out := image.NewRGBA(below.Bounds())
	draw.Draw(out, out.Bounds(), below, out.Bounds().Min, draw.Src)
	draw.Draw(out, c.img.Bounds(), c.img, c.img.Bounds().Min, draw.Over)
	return out
}

// The suggestions open over the formatting toolbar on a surface of
// their own: inside their card, a tool they cover leaves no ink through
// them, and they read the same over the toolbar as over nothing.
func TestTheSuggestionsCoverTheToolbarTheyOpenOver(t *testing.T) {
	hs := newHarnessStyled(t, composingMail(t), func(s *config.StylingConfig) { s.Appearance = config.AppearanceDark })
	hs.start()
	const w, h = 1280, 800
	win := newFrameWindow(t, hs, w, h)
	hs.key(nil, 'n', app.ModCtrl)
	m := hs.composing(t)
	hs.do(func() { m.to.input.SetText("gr") })
	win.settle(t, "the suggestions", func() bool { return hs.popover() != nil })
	hs.run(func() { win.d.Settle(t, 10) })
	card := hs.showPopover(t, hs.popover())
	var window *image.RGBA
	hs.run(func() { window = win.d.Shown(t, render.Rect{W: w, H: h}) })
	shown := card.over(window)
	alone := card.over(image.NewRGBA(window.Bounds()))
	saveShot(t, "compose-suggestions.png", shown)

	inside := card.edge.Shrink(card.at)
	var covered int
	hs.run(func() {
		for _, tool := range treetest.WithClass(m.root, "mail-compose-tool") {
			r := tool.(widget.Boundser).Bounds().Intersect(inside)
			if r.Empty() {
				continue
			}
			covered++
			for y := r.Y; y < r.Y+r.H; y++ {
				for x := r.X; x < r.X+r.W; x++ {
					if got, want := shown.RGBAAt(x, y), alone.RGBAAt(x, y); got != want {
						t.Fatalf("at %d,%d inside the suggestions at %+v the toolbar shows through: %v, the suggestions alone %v", x, y, card.at, got, want)
					}
				}
			}
		}
	})
	if covered == 0 {
		t.Fatalf("the suggestions at %+v cover no tool of the toolbar", card.at)
	}
}

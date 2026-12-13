package app

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/internal/layersurface"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/widget"
)

// liftedCard is a 300x120 card in a revealer that reserves a lift,
// arranged at the origin, and its size.
func liftedCard() (*widget.Revealer, widget.Size) {
	size := widget.Size{W: 300, H: 120}
	rev := widget.NewRevealer(widget.NewSpacer(size.W, size.H))
	rev.ReserveTransitions(widget.RevealFade, widget.RevealLift)
	widget.SizeWithin(rev, size)
	rev.Arrange(render.Rect{W: size.W, H: size.H})
	return rev, size
}

// A layer surface sized to its content reserves the room its content's
// motion reaches past it; one stretched along an axis, holding an
// exclusive zone, or playing its own motion keeps its content edge to
// edge.
func TestALayerReservesRoomForItsContentsMotion(t *testing.T) {
	rev, size := liftedCard()
	both := fitAxes{w: true, h: true}
	want := int((widget.LiftScale - 1) / 2 * float64(size.H))
	if got := paintGutter(&surfx.Profile{}, rev, size, both, LayerConfig{}); got < want {
		t.Errorf("a content-sized layer reserves %d around a lifting card, want at least %d", got, want)
	}
	for name, c := range map[string]struct {
		fit fitAxes
		cfg LayerConfig
	}{
		"stretched":      {fitAxes{h: true}, LayerConfig{}},
		"exclusive zone": {both, LayerConfig{ExclusiveZone: 30}},
		"own motion":     {both, LayerConfig{OwnMotion: true}},
	} {
		if got := paintGutter(&surfx.Profile{}, rev, size, c.fit, c.cfg); got != 0 {
			t.Errorf("a %s layer reserves %d, want its content edge to edge", name, got)
		}
	}
}

// A content-sized surface whose content changes shape must not reserve
// room from the room it already has: the reach is measured with the
// content arranged at its own size, so a frame drawn in a surface of
// another size reserves the same room. Measured on the frame's own
// arrangement, the box the last gutter grew reaches into the reach, and
// the surface chases its own size frame after frame - the jitter a
// notification stack settled while the pointer rested on it.
func TestAGuttersReachIsMeasuredOnTheContentNotTheSurface(t *testing.T) {
	rev, _ := liftedCard()
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(rev, true)
	fit := fitAxes{w: true, h: true}
	cfg := LayerConfig{Root: root}
	// Creation measures the tree as it settles; every frame after it
	// measures the tree the frame before left arranged.
	_, _, gutter := fitLayer(root, fitRequest{axes: fit, bounds: fitBounds(nil, nil), measure: naturalSize, motion: &surfx.Profile{}}, 0, cfg)
	if gutter <= 0 {
		t.Fatalf("a lifting card reserves %d around itself, want its motion's room", gutter)
	}
	sw, sh, want := fitLayer(root, fitRequest{axes: fit, bounds: fitBounds(nil, nil), measure: measureOnly, motion: &surfx.Profile{}}, gutter, cfg)
	for _, delta := range []int{-6, 4, 12, 40} {
		root.Arrange(render.Rect{X: want + delta, Y: want + delta, W: int(sw) + 2*delta, H: int(sh) + 2*delta})
		gw, gh, got := fitLayer(root, fitRequest{axes: fit, bounds: fitBounds(nil, nil), measure: measureOnly, motion: &surfx.Profile{}}, want, cfg)
		if got != want {
			t.Errorf("a content drawn %+d inside its surface reserves %d, want the %d its own size asks for", delta, got, want)
		}
		if gw != sw || gh != sh {
			t.Errorf("a content drawn %+d inside its surface sizes to %dx%d, want %dx%d", delta, gw, gh, sw, sh)
		}
	}
}

// The gutter rides outside the margins the app asked for: the content
// keeps its distance from the anchored edges.
func TestALayersGutterComesOffItsMargins(t *testing.T) {
	l := &LayerWindow{cfg: LayerConfig{Margin: layersurface.Margins{Top: 40, Right: 20}}, gutter: 12}
	if got, want := l.shiftedMargin(), (layersurface.Margins{Top: 28, Right: 8, Bottom: -12, Left: -12}); got != want {
		t.Errorf("margins %+v under a 12px gutter, want %+v", got, want)
	}
	l.gutter = 0
	if got := l.shiftedMargin(); got != l.cfg.Margin {
		t.Errorf("margins %+v without a gutter, want the asked %+v", got, l.cfg.Margin)
	}
}

// A dialog's margin holds what its card paints outside itself: the
// theme's shadow ring when nothing styles the card, and a stylesheet
// shadow reaching further than that widens it.
func TestADialogsMarginHoldsItsCardsShadow(t *testing.T) {
	plain := dialogCard(widget.NewBox(widget.Column, 0, 0))
	ring := -widget.Current().ShadowRing(render.Rect{W: 10, H: 10}).X
	plain.fitMargin(&surfx.Profile{}, 400)
	if plain.margin != ring {
		t.Errorf("an unstyled dialog's margin is %d, want the theme's %dpx shadow ring", plain.margin, ring)
	}
	styled := dialogCard(widget.NewBox(widget.Column, 0, 0))
	styled.pad.AttachStylesheet(widget.NewStylesheet("dialog { box-shadow: 0 30px 20px black; }", 0))
	styled.fitMargin(&surfx.Profile{}, 400)
	if styled.margin < 50 {
		t.Errorf("a dialog whose shadow reaches 50px below its card keeps a %dpx margin", styled.margin)
	}
}

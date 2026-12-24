package launcher

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

func TestFitPxIsTheLargestSizeThatFits(t *testing.T) {
	for _, limit := range []int{12, 13, 100, 479, 480} {
		asked := 0
		got := fitPx(largeTypeMinPx, largeTypeMaxPx, func(px int) bool { asked++; return px <= limit })
		if got != limit {
			t.Errorf("limit %d: %d", limit, got)
		}
		if asked > 10 {
			t.Errorf("limit %d: %d sizes tried, want a binary search", limit, asked)
		}
	}
	if got := fitPx(largeTypeMinPx, largeTypeMaxPx, func(int) bool { return false }); got != largeTypeMinPx {
		t.Errorf("nothing fits: %d, want the smallest size", got)
	}
}

func TestCtrlLShowsTheRowsTextAcrossTheOutputAndAnyKeyDismissesIt(t *testing.T) {
	h := newPanelHarness(t)
	h.s.d.Sheet = apptheme.New(h.cfg).Sheet
	p, _ := h.openPanel()
	h.typed(p, "6*7")
	h.until("the answer", func() bool { return p.selectedTitle() == "42" })
	if !hasHint(p, "Ctrl+L") {
		t.Error("the footer does not offer Large Type")
	}
	if !h.key("Control+l") {
		t.Fatal("Ctrl+L on an answer was not taken")
	}
	if p.v.large.text != "42" {
		t.Fatalf("Large Type shows %q", p.v.large.text)
	}
	out := render.Rect{W: 1600, H: 1000}
	p.v.root.Arrange(out)
	if got := p.v.large.box.Bounds(); got != out {
		t.Errorf("Large Type covers %+v of %+v", got, out)
	}
	if px := p.v.large.label.SizePx(); px < 200 {
		t.Errorf("two digits on a 1600×1000 output at %vpx: not large", px)
	}
	if region := widget.BackdropRegion(p.v.root); len(region) != 1 || region[0] != out {
		t.Errorf("blur %+v under Large Type, want the output", region)
	}
	if !h.key("Control_L") {
		t.Error("a modifier alone reached the field")
	}
	if !p.v.large.shown() {
		t.Fatal("a modifier alone dismissed Large Type")
	}
	if !h.key("a") {
		t.Error("the dismissing key reached the field")
	}
	if p.v.large.shown() {
		t.Fatal("a key left Large Type up")
	}
	if p.v.Entry.Text() != "6*7" || h.s.panel != p {
		t.Errorf("dismissing changed the panel: field %q", p.v.Entry.Text())
	}
}

func TestLargeTypeWrapsLongTextToFit(t *testing.T) {
	h := newPanelHarness(t)
	h.s.d.Sheet = apptheme.New(h.cfg).Sheet
	p, _ := h.openPanel()
	text := "the quick brown fox jumps over the lazy dog and keeps running across the whole wide screen"
	p.v.large.show(text)
	out := render.Rect{W: 1200, H: 800}
	p.v.root.Arrange(out)
	label := p.v.large.label
	b := label.Bounds()
	if b.Y < out.Y || b.Y+b.H > out.Y+out.H || b.X < out.X || b.X+b.W > out.X+out.W {
		t.Errorf("the text at %+v leaves the output %+v", b, out)
	}
	if label.Measure(widget.Column, b.W).Nat <= int(label.SizePx())*2 {
		t.Errorf("a long text at %vpx is not wrapped", label.SizePx())
	}
}

func TestCtrlLOnARowWithoutTextGoesToTheField(t *testing.T) {
	h := newPanelHarness(t)
	p, _ := h.openPanel()
	h.typed(p, "alpha")
	h.waitTitles(p, "Alpha Docs", "Alpha Issues", webRow("alpha"))
	if hasHint(p, "Ctrl+L") {
		t.Error("the footer offers Large Type on a link")
	}
	if h.key("Control+l") {
		t.Error("Ctrl+L on a link was taken")
	}
	if p.v.large.shown() {
		t.Error("a link showed Large Type")
	}
}

func TestAClickDismissesLargeTypeAndLeavesThePanel(t *testing.T) {
	h := newPanelHarness(t)
	p, _ := h.openPanel()
	h.typed(p, "6*7")
	h.until("the answer", func() bool { return p.selectedTitle() == "42" })
	h.key("Control+l")
	h.harness.windows[0].cfg.OnPress(evdev.BTNLeft, p.v.root)
	if p.v.large.shown() || h.s.panel != p {
		t.Errorf("a click: Large Type %t, panel kept %t", p.v.large.shown(), h.s.panel == p)
	}
}

// hasHint reports the footer naming key.
func hasHint(p *panel, key string) bool {
	return slices.ContainsFunc(hintFor(p, nil), func(h launcherview.FooterHint) bool { return h.Key == key })
}

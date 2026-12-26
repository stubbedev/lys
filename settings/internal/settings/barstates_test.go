package settings

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func steppedOf(t *testing.T, k *kit, page string) *steppedPreview {
	t.Helper()
	spec, ok := pageByID(layout(config.Defaults(), bothParts), page)
	if !ok {
		t.Fatalf("no page %q", page)
	}
	previews := partsIn[*steppedPreview](spec.lead(k))
	if len(previews) != 1 {
		t.Fatalf("the %s page opens with %d previews stepping through states, want one", page, len(previews))
	}
	return previews[0]
}

func chipNames(p *steppedPreview) []string {
	out := make([]string, len(p.states))
	for i, s := range p.states {
		out[i] = s.name
	}
	return out
}

func previewLabel(t *testing.T, p *steppedPreview) string {
	t.Helper()
	buttons := treetest.All[*barview.Button](p.shown.widget())
	if len(buttons) != 1 {
		t.Fatalf("the preview holds %d buttons, want the module's one", len(buttons))
	}
	return buttons[0].Label().Text()
}

func TestTheKeybindModePreviewNamesLysWMsSubmaps(t *testing.T) {
	k, _, _, _ := wmKit(t, "submaps:\n  resize:\n    - {chord: Escape, action: kill}\n  move:\n    - {chord: Escape, action: kill}\n")
	if err := k.store.set("modules.keybind-mode.format", "[{{ mode }}]"); err != nil {
		t.Fatal(err)
	}
	p := steppedOf(t, k, "keybind-mode")
	if got, want := chipNames(p), []string{"Default", "move", "resize"}; !slices.Equal(got, want) {
		t.Fatalf("chips %v, want %v", got, want)
	}
	pressChip(p.chips, 2)
	if got := previewLabel(t, p); got != "[resize]" {
		t.Errorf("the resize chip previews %q, want [resize]", got)
	}
	if !slices.Equal(p.chips.Checked(), []int{2}) || !p.chips.Chip(2).HasState(widget.StateChecked) {
		t.Error("the picked chip is not the one marked")
	}
	if p.problem.root.Visible() {
		t.Errorf("reading the submaps reports %q", p.problem.Text())
	}
}

func TestTheKeyboardInputChipCyclesThroughTheConfiguredLayouts(t *testing.T) {
	k, _, _, _ := wmKit(t, "input:\n  keyboard:\n    layout: us,de\n    variant: \",nodeadkeys\"\n")
	if err := k.store.set("modules.keyboard-input.format", "{{ alias }}"); err != nil {
		t.Fatal(err)
	}
	if err := k.store.set("modules.keyboard-input.layout-alias-map", map[string]any{"English (US)": "EN"}); err != nil {
		t.Fatal(err)
	}
	p := steppedOf(t, k, "keyboard-input")
	if got, want := chipNames(p), []string{"English (US)", "German (no dead keys)"}; !slices.Equal(got, want) {
		t.Fatalf("chips %v, want %v", got, want)
	}
	var seen []string
	for range 3 {
		seen = append(seen, previewLabel(t, p))
		treetest.All[*barview.Button](p.shown.widget())[0].ClickAt(widget.Point{})
	}
	if want := []string{"EN", "German (no dead keys)", "EN"}; !slices.Equal(seen, want) {
		t.Errorf("pressing the chip showed %v, want %v", seen, want)
	}
}

func TestALayoutOutsideTheXKBRegistryIsSaidNotGuessed(t *testing.T) {
	k, _, _, _ := wmKit(t, "input:\n  keyboard:\n    layout: us,zz\n")
	p := steppedOf(t, k, "keyboard-input")
	if !p.problem.root.Visible() || len(p.states) != 1 || p.problem.Text() != locale.T().Get("settings-bar-states-unread") || !strings.Contains(p.problem.detail.Text(), "zz") || p.problem.detail.Visible() {
		t.Errorf("an unknown layout gave states %v and problem shown %v reading %q over %q, want the one known layout and the problem said", chipNames(p), p.problem.root.Visible(), p.problem.Text(), p.problem.detail.Text())
	}
	if p.picker.Visible() {
		t.Error("a single state offers chips to pick it")
	}
}

func TestWithoutLysWMThePreviewKeepsItsSamples(t *testing.T) {
	k := testKit(t, "")
	k.parts.wm = false
	p := steppedOf(t, k, "keybind-mode")
	if len(p.states) != 0 || p.picker.Visible() || p.problem.root.Visible() {
		t.Errorf("without lys-wm the preview offers %v, chips shown %v, problem shown %v", chipNames(p), p.picker.Visible(), p.problem.root.Visible())
	}
	if previewLabel(t, p) == "" {
		t.Error("without lys-wm the preview shows no sample label")
	}
}

// The chips picking a preview's state stood under no caption, where
// every other group of chips under a bar item's preview has one. They
// stand under a caption naming what they pick: a submap for
// keybind-mode, a keyboard layout for keyboard-input.
func TestASteppedPreviewsChipsStandUnderTheirCaption(t *testing.T) {
	for _, c := range []struct{ page, config, caption string }{
		{"keybind-mode", "submaps:\n  resize:\n    - {chord: Escape, action: kill}\n", "settings-bar-states-submap"},
		{"keyboard-input", "input:\n  keyboard:\n    layout: us,de\n", "settings-region-layout"},
	} {
		k, _, _, _ := wmKit(t, c.config)
		p := steppedOf(t, k, c.page)
		p.root.Arrange(render.Rect{W: windowWidth, H: widget.SizeWithin(p.widget(), widget.Size{W: windowWidth, H: windowHeight}).H})
		label := treetest.LabelReading(t, p.widget(), locale.T().Get(c.caption))
		caption, chips := label.Bounds(), p.chips.Bounds()
		if !p.picker.Visible() || !treetest.Contains(p.picker, p.chips) || !label.HasClass(css.Caption) {
			t.Errorf("%s: the chips stand in no caption tile", c.page)
		}
		if caption.Y+caption.H > chips.Y || caption.X != chips.X {
			t.Errorf("%s: the caption at %v does not head the chips at %v", c.page, caption, chips)
		}
	}
}

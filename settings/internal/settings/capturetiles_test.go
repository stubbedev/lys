package settings

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/settings/internal/locale"
)

func TestTheMicrophoneCaptureIndicatorsAreOneRowOfTiles(t *testing.T) {
	r := pageRow(t, "microphone", "modules.microphone.icon-live")
	want := []string{
		"modules.microphone.icon-muted", "modules.microphone.capture-camera-icon", "modules.microphone.capture-screen-icon",
		"modules.microphone.hide-when-idle", "modules.microphone.capture-color",
	}
	if !slices.Equal(r.also, want) {
		t.Fatalf("the capture row also holds %q", r.also)
	}
	k := testKit(t, "modules:\n  microphone:\n    icon-live: ld-mic-symbolic\n    hide-when-idle: true\n")
	c := mustPartAt[*captureTiles](fieldControl(k, k.store, r).widget())
	if len(c.icons) != 4 {
		t.Fatalf("%d icon pickers, want one per state", len(c.icons))
	}
	if c.icons[0].slot.shown() != symbolic.Mic || c.icons[2].slot.shown() != symbolic.Webcam {
		t.Errorf("the tiles show %q and %q", c.icons[0].slot.shown(), c.icons[2].slot.shown())
	}
	if c.hide.Selected() != 1 {
		t.Errorf("a microphone hidden while idle shows choice %d", c.hide.Selected())
	}
	pickChoice(c.hide, 0)
	if v := k.store.value("modules.microphone.hide-when-idle"); v != false {
		t.Fatalf("always showing the microphone stored %v", v)
	}
	if err := k.store.set("modules.microphone.hide-when-idle", true); err != nil {
		t.Fatal(err)
	}
	c.refresh()
	if c.hide.Selected() != 1 {
		t.Errorf("after the config hid the microphone the tile shows choice %d", c.hide.Selected())
	}
	if v := k.store.value("modules.microphone.hide-when-idle"); v != true {
		t.Errorf("refreshing the tiles wrote the choice back: %v", v)
	}
}

func TestTheAudioPageLeavesTheCaptureIndicatorsToTheMicrophonePage(t *testing.T) {
	k := testKit(t, "")
	k.nav = layout(k.store.svc.Config(), bothParts)
	audio, ok := pageByID(k.nav, "audio")
	if !ok {
		t.Fatal("no audio page")
	}
	for _, s := range audio.sections {
		if s.title == "settings-section-capture" {
			t.Errorf("the audio page still holds the capture section")
		}
	}
	mic, ok := pageByID(k.nav, "microphone")
	if !ok {
		t.Fatal("no microphone page")
	}
	if !slices.ContainsFunc(mic.sections, func(s sectionSpec) bool { return s.title == "settings-section-capture" }) {
		t.Errorf("the microphone page has no capture section")
	}
}

// The Indicators cards were each as wide as what they held (166, 90 and
// 84px), and Microphone's dropdown stood under no caption. The cards are
// one size, and every control in them is captioned.
func TestTheCaptureIndicatorsAreCardsOfOneSizeWithCaptionedControls(t *testing.T) {
	win := laidOutPage(t, "", "microphone", windowWidth)
	tiles := partsIn[*captureTiles](win.page)
	if len(tiles) != 1 {
		t.Fatalf("the page shows %d capture rows", len(tiles))
	}
	sizes := map[[2]int]bool{}
	cards := treetest.WithClass(tiles[0].widget(), "capture-tile")
	for _, c := range cards {
		b := boundsOf(c)
		sizes[[2]int{b.W, b.H}] = true
	}
	if len(cards) != len(microphoneCaptureTiles) || len(sizes) != 1 {
		t.Errorf("%d cards of sizes %v, want %d of one size", len(cards), sizes, len(microphoneCaptureTiles))
	}
	caption := treetest.LabelReading(t, tiles[0].widget(), locale.T().Get("settings-capture-mic-shown")).Bounds()
	if hide := tiles[0].hide.Bounds(); caption.Y >= hide.Y || caption.X != hide.X {
		t.Errorf("the caption at %v does not head the dropdown at %v", caption, hide)
	}
}

package settings

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"
)

func screenshotChord(t *testing.T, s *bindRecorders, sub string) *actionChord {
	t.Helper()
	i := slices.IndexFunc(screenshotCaptures, func(c screenshotCapture) bool { return c.command == "lysctl capture "+sub })
	if i < 0 {
		t.Fatalf("no capture %q", sub)
	}
	return s.chords[i]
}

func TestTheScreenshotPageRecordsTheChordOfEachCapture(t *testing.T) {
	k, w, _, files := wmKit(t, "binds:\n  - {chord: SUPER + Print, action: exec lysctl capture region}\n  - {chord: SUPER + Q, action: kill}\n")
	s := mustPartAt[*bindRecorders](fieldControl(k, w, screenshotShortcutsRow()).widget())
	if len(s.chords) != len(screenshotCaptures) {
		t.Fatalf("%d recorders for %d captures", len(s.chords), len(screenshotCaptures))
	}
	region, window, text := screenshotChord(t, s, "region"), screenshotChord(t, s, "window"), screenshotChord(t, s, "text")
	if region.recorder.Accel() != "Super+Print" || window.recorder.Accel() != "" || region.clash.Visible() {
		t.Fatalf("the region reads %q and the window %q", region.recorder.Accel(), window.recorder.Accel())
	}
	window.recorder.StartRecording()
	window.recorder.RecordPress(xkb.Keysym('W'), widget.ModSuper)
	got := fileText(t, files.runtime)
	if !strings.Contains(got, "exec lysctl capture window") || !strings.Contains(got, "SUPER + W") || !strings.Contains(got, "exec lysctl capture region") {
		t.Fatalf("binding the window capture wrote %q", got)
	}
	text.recorder.StartRecording()
	text.recorder.RecordPress(xkb.Keysym('Q'), widget.ModSuper)
	s.refresh()
	if !text.clash.Visible() || !strings.Contains(i18n.Unisolated(text.clash.Text()), "Close window") {
		t.Fatalf("a chord another bind holds reads %v %q", text.clash.Visible(), text.clash.Text())
	}
	region.recorder.StartRecording()
	region.recorder.RecordPress(xkb.KeyBackSpace, 0)
	if got := fileText(t, files.runtime); strings.Contains(got, "capture region") || !strings.Contains(got, "kill") || !strings.Contains(got, "capture window") {
		t.Fatalf("unbinding the region capture wrote %q", got)
	}
}

func TestTheScreenshotShortcutsLinkToEveryShortcutOnlyWhereThatPageIs(t *testing.T) {
	k, w, _, _ := wmKit(t, "")
	k.nav = layout(k.store.svc.Config(), bothParts)
	var opened []string
	k.openPage = func(id string) { opened = append(opened, id) }
	links := partsIn[*pageLinkRow](fieldControl(k, w, screenshotShortcutsRow()).widget())
	if len(links) != 1 {
		t.Fatalf("%d links beside the captures, want one", len(links))
	}
	links[0].root.ClickAt(widget.Point{})
	if !slices.Equal(opened, []string{wmBindsID}) {
		t.Errorf("opened %q", opened)
	}
	k.nav = nil
	if buttons := treetest.All[*widget.Button](fieldControl(k, w, screenshotShortcutsRow()).widget()); len(buttons) != 0 {
		t.Errorf("without the shortcuts page %d buttons remain", len(buttons))
	}
}

func TestTheScreenshotShortcutsAreLysWMsAndLeaveWithoutIt(t *testing.T) {
	section := func(installed parts) (sectionSpec, bool) {
		p, ok := pageByID(layout(config.Defaults(), installed), "screenshot")
		if !ok {
			t.Fatal("no screenshot page")
		}
		i := slices.IndexFunc(p.sections, func(s sectionSpec) bool { return s.title == "settings-section-screenshot-shortcuts" })
		if i < 0 {
			return sectionSpec{}, false
		}
		return p.sections[i], true
	}
	s, ok := section(bothParts)
	if !ok || len(s.rows) != 1 || !s.rows[0].wm || s.rows[0].path != bindsKey {
		t.Fatalf("with lys-wm the shortcuts section is %+v", s)
	}
	if _, ok := section(parts{shell: true}); ok {
		t.Error("without lys-wm the screenshot page still offers its binds")
	}
}

func TestTheScreenshotButtonOffersEveryCapture(t *testing.T) {
	var got []string
	for _, c := range actionChoices(config.ModuleScreenshot) {
		got = append(got, c.command)
	}
	want := []string{"lysctl capture region", "lysctl capture output", "lysctl capture window", "lysctl capture text", "lysctl capture qr"}
	if !slices.Equal(got, want) {
		t.Errorf("the screenshot button offers %q, want %q", got, want)
	}
}

package settings

import (
	"slices"
	"testing"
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
	c := fieldControl(k, k.store, r).(*captureTiles)
	if len(c.icons) != 4 {
		t.Fatalf("%d icon pickers, want one per state", len(c.icons))
	}
	if c.icons[0].slot.text() != "ld-mic-symbolic" || c.icons[2].slot.text() != "ld-webcam-symbolic" {
		t.Errorf("the tiles show %q and %q", c.icons[0].slot.text(), c.icons[2].slot.text())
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

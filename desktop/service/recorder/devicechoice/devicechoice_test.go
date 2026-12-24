package devicechoice

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/kernfs"
)

func TestMicrophoneChoices(t *testing.T) {
	if got := MicrophoneChoices(nil); !slices.Equal(got, []DeviceChoice{{"", "Default"}}) {
		t.Errorf("no sources = %v", got)
	}
	got := MicrophoneChoices([]Source{
		{Name: "speakers.monitor", Description: "Monitor of Speakers", Monitor: true},
		{Name: "mic", Description: "Microphone"},
		{Name: "usb"},
		{Description: "nameless"},
	})
	want := []DeviceChoice{{"", "Default"}, {"mic", "Microphone"}, {"usb", "usb"}}
	if !slices.Equal(got, want) {
		t.Errorf("= %v, want %v", got, want)
	}
}

func TestCameras(t *testing.T) {
	sys := t.TempDir()
	for _, n := range []string{"video2", "video0", "video1", "video10", "media0"} {
		if err := os.Mkdir(filepath.Join(sys, n), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cards := map[string]string{"/dev/video0": "Integrated", "/dev/video2": "USB Cam", "/dev/video10": "Integrated"}
	probe := func(path string) (string, bool) { c, ok := cards[path]; return c, ok }
	got, err := cameras(sys, probe)
	want := []DeviceChoice{{"", "Automatic"}, {"/dev/video0", "Integrated"}, {"/dev/video2", "USB Cam"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("= %v, %v; want %v", got, err, want)
	}
	if got, err := cameras(filepath.Join(sys, "missing"), probe); err != nil || !slices.Equal(got, NoCameras()) {
		t.Errorf("no video4linux class = %v, %v; want only Automatic", got, err)
	}
}

func TestCamerasThatCannotBeListedAreAnError(t *testing.T) {
	notADir := filepath.Join(t.TempDir(), kernfs.Video4Linux)
	if err := os.WriteFile(notADir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := cameras(notADir, func(string) (string, bool) { return "", false })
	if err == nil || !strings.Contains(err.Error(), notADir) || got != nil {
		t.Errorf("cameras over a file = %v, %v; want an error naming %s", got, err, notADir)
	}
}

func TestChoiceIndexLabelsAndSaved(t *testing.T) {
	c := []DeviceChoice{{"", "Default"}, {"a", "A"}, {"b", "B"}}
	if ChoiceIndex(c, "b") != 2 || ChoiceIndex(c, "gone") != 0 || ChoiceIndex(c, "") != 0 {
		t.Error("ChoiceIndex")
	}
	if l := ChoiceLabels(c); !slices.Equal(l, []string{"Default", "A", "B"}) {
		t.Errorf("labels = %v", l)
	}
	if got := WithSaved(c, "gone"); len(got) != 4 || got[3] != (DeviceChoice{"gone", "gone"}) || len(c) != 3 {
		t.Errorf("WithSaved(gone) = %v (input %v)", got, c)
	}
	if got := WithSaved(c, "a"); len(got) != 3 {
		t.Errorf("an offered device was appended: %v", got)
	}
	if got := WithSaved(c, ""); len(got) != 3 {
		t.Errorf("the default was appended: %v", got)
	}
}

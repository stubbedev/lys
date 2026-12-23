package linetest

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/formercommand"
)

func TestCheckRefusesWhatLysctlDoes(t *testing.T) {
	for line, taken := range map[string]bool{
		"lysctl audio volume -5 --input": true,
		"lysctl audio volume --input -5": true,
		"lysctl launcher -show drun":     true,
		"lysctl audio volume loud":       false,
		"lysctl audio volume 5 6":        false,
		"lysctl audio mute sometimes":    false,
		"lysctl audio volume --inputs 5": false,
		"lysctl audio loudness":          false,
		"lysctl audios volume":           false,
		"lysctl config get":              false,
		"lysctl audio":                   false,
		"lys-shell audio status":         false,
		`lysctl audio use "HDMI Audio"`:  true,
		"lysctl audio use HDMI Audio":    false,
		`lysctl audio use "HDMI Audio`:   false,
		"lysctl --help":                  true,
		"lysctl --hlep":                  false,
		identity.Name:                    false,
	} {
		if err := Check(line); (err == nil) != taken {
			t.Errorf("%s: %v, want it taken: %v", line, err, taken)
		}
	}
}

// arguments are what the commands take that need some.
var arguments = map[string]string{
	"lysctl media use":                "Spotify",
	"lysctl notification dismiss":     "12",
	"lysctl notification dnd --until": "17:30",
	"lysctl tray activate":            "nm-applet",
	"lysctl wallpaper set":            "beach.jpg",
	"lysctl wallpaper cycle":          "Pictures",
	"lysctl config get":               "bar.location",
	"lysctl config set":               "bar.location bottom",
	"lysctl config reset":             "bar.location",
	"lysctl icon install":             "tabler home",
	"lysctl icon import":              "logo.svg",
	"lysctl icon remove":              "cm-logo-symbolic",
	"lysctl icon export":              "icons",
	"lysctl launcher run":             "apps/app:firefox.desktop",
	"lysctl wm dispatch":              "kill",
	"lysctl wm upgrade":               "/usr/bin/lys-wm",
	"lysctl output create":            "1920x1080",
	"lysctl output remove":            "HEADLESS-1",
	"lysctl workspace set-layout":     "{}",
	"lysctl window icon":              "7",
}

func TestLysctlTakesWhatTookOverEveryFormerCommand(t *testing.T) {
	for _, c := range formercommand.Commands {
		if got := Check(c.With(arguments[c.Current])); got != nil {
			t.Errorf("%s: %v", c, got)
		}
		for _, given := range c.Rewritten {
			if err := Check(c.With(given)); err != nil {
				t.Errorf("%s with %q: %v", c, given, err)
			}
		}
	}
	for current := range arguments {
		if Check(current) == nil || !slices.ContainsFunc(formercommand.Commands, func(c formercommand.Command) bool { return c.Current == current }) {
			t.Errorf("%s needs no argument here", current)
		}
	}
}

func TestLysctlTakesEveryDefaultCommandOfTheShell(t *testing.T) {
	var lines []string
	for _, line := range config.Commands(config.Defaults()) {
		lines = append(lines, line)
	}
	for _, b := range config.ShellBuiltins() {
		lines = append(lines, b.String())
	}
	for _, m := range config.ScreenshotModes {
		lines = append(lines, m.Command())
	}
	for _, r := range config.ScreenReadings {
		lines = append(lines, r.Command())
	}
	Require(t, append(lines, config.ScreenshotBinding{Mode: config.ScreenshotOutput, Output: "DP-1"}.String()))
}

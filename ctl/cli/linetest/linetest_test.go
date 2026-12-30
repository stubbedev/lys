package linetest

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/formercommand"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/service/network/openconnect"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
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
	"lysctl agent run":                "hello",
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
	"lysctl compositor dispatch":      "kill",
	"lysctl compositor upgrade":       "/usr/bin/lys-wm",
	"lysctl output create":            "1920x1080",
	"lysctl output remove":            "HEADLESS-1",
	"lysctl workspace set-layout":     "{}",
	"lysctl window icon":              "7",
	"lysctl widget update":            "gpu 72°C",
	"lysctl vpn complete-sign-in":     "globalprotectcallback:answer",
}

func TestLysctlTakesWhatTookOverEveryFormerCommand(t *testing.T) {
	for _, c := range formercommand.Commands {
		if c.Current == settingspage.Program {
			continue
		}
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

func TestTheLinkHandlersHandLysctlTheirLinks(t *testing.T) {
	for uri, entry := range map[string]string{
		rowid.Scheme + "://run/apps/app:x":                 "dev.stubbe.lys.launcher-link.desktop",
		openconnect.CallbackScheme + "://run/apps/app:x":   "dev.stubbe.lys.vpn-sso-callback.desktop",
		link.Address{Kind: link.Note, ID: "a.md"}.String(): "dev.stubbe.lys.link.desktop",
	} {
		file, err := desktopentry.LoadKeyFile("../../../shell/resources/"+entry, nil)
		if err != nil {
			t.Fatal(err)
		}
		line, _ := file.String(desktopentry.DesktopGroup, "Exec")
		words, ok := strings.CutSuffix(line, " %u")
		if err := Check(words + " " + uri); err != nil || !ok {
			t.Errorf("%s: Exec=%s: %v, want it to take the link", entry, line, err)
		}
		scheme, _, _ := strings.Cut(uri, ":")
		if mime, _ := file.String(desktopentry.DesktopGroup, "MimeType"); mime != opener.SchemeType(scheme)+";" {
			t.Errorf("%s: MimeType=%s, want the scheme %s", entry, mime, scheme)
		}
	}
}

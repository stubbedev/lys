package formercommand

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/identity"
	shellidentity "github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestEveryFormerCommandIsNamedOnce(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range Commands {
		if seen[c.Former] || c.Former != strings.Join(strings.Fields(c.Former), " ") || (c.Current != settingspage.Program && !strings.HasPrefix(c.Current, identity.Name+" ")) {
			t.Errorf("%+v", c)
		}
		seen[c.Former] = true
		if found, ok := Find(c.Former); !ok || found.Former != c.Former {
			t.Errorf("Find(%q) = %+v %v", c.Former, found, ok)
		}
	}
}

func TestEveryRenameIsNamedOnce(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range Renames {
		if seen[r.Former] || r.Former != strings.Join(strings.Fields(r.Former), " ") || r.Current != strings.Join(strings.Fields(r.Current), " ") || !strings.HasPrefix(r.Current, identity.Name+" ") {
			t.Errorf("%+v", r)
		}
		seen[r.Former] = true
		if found, ok := Find(r.Former); !ok || found.Former != r.Former || found.Current != r.Current {
			t.Errorf("Find(%q) = %+v %v", r.Former, found, ok)
		}
	}
}

func TestOnlyTheLinesLysWroteAreRewritten(t *testing.T) {
	for line, want := range map[string]string{
		"lys-wmctl dispatch submap reset":    "lysctl compositor submap reset",
		"lys-shell audio output-volume +5":   "lysctl audio volume +5",
		"lys-shell audio input-volume -5":    "lysctl audio volume --input -5",
		"lys-shell  audio output-mute ":      "lysctl audio mute toggle",
		"lys-shell idle toggle":              "lysctl idle toggle",
		"lys-shell idle toggle --indefinite": "lysctl idle toggle forever",
		"lys-shell screenshot":               "lysctl capture region",
		"lys-shell colorpicker":              "lysctl capture color --copy",
		"lys-shell logout":                   "lysctl session logout --yes",
		"lys-shell audio output-volume +3":   "",
		"lys-shell media next spotify":       "",
		"lys-shell notify dnd --until 10m":   "",
		"lys-shell recorder toggle && beep":  "",
		"/usr/bin/lys-shell recorder toggle": "",
		"lys-shell lock":                     "",
		"lys-shell shell":                    "",
		"lysctl audio volume +5":             "",
		"lysctl wm submap reset":             "lysctl compositor submap reset",
		`lysctl wm dispatch "exec  foot"`:    `lysctl compositor dispatch "exec  foot"`,
		"  lysctl\twm  reload":               "lysctl compositor  reload",
		"lysctl wm":                          "lysctl compositor",
		"lysctl wmx reload":                  "",
		"lysctl compositor reload":           "",
		"/usr/bin/lysctl wm reload":          "",
		"lysctl todo add buy  milk":          "lysctl todo create buy  milk",
		"lysctl note add '# a'":              "lysctl note create '# a'",
		"lysctl note new --small":            "lysctl note compose --small",
		"lysctl calendar add Work":           "",
		"lys-agent sessions":                 "lysctl agent list",
		"lys-agent sessions show 3kq":        "lysctl agent show 3kq",
		"lys-agent models --json":            "lysctl agent models --json",
		"lys-agent run hello":                "",
		"":                                   "",
	} {
		if got, ok := Rewrite(line); got != want || ok != (want != "") {
			t.Errorf("Rewrite(%q) = %q %v, want %q", line, got, ok, want)
		}
	}
}

func TestAFormerCommandIsFoundInAShellLine(t *testing.T) {
	for line, want := range map[string]string{
		"lys-shell audio output-volume +3":                      "lysctl audio volume",
		"/run/current-system/sw/bin/lys-shell notify dnd -u 1h": "lysctl notification dnd --until",
		"sleep 1; lys-shell lock":                               "lysctl session lock",
		`sh -c "lys-shell media next spotify"`:                  "lysctl media next",
		"playerctl stop&&lys-shell media stop":                  "lysctl media stop",
		"lys-shell idle remaining +5":                           "lysctl idle status",
		"lys-shell colorpicker --no-copy":                       "lysctl capture color",
		"lys-wmctl dispatch workspace 3":                        "lysctl compositor dispatch",
		"sh -c 'lysctl wm reload'":                              "lysctl compositor",
		"/run/current-system/sw/bin/lysctl wm watch --json":     "lysctl compositor",
		"lysctl wmx reload":                                     "",
		"lysctl compositor reload":                              "",
		"lys-shell shell":                                       "",
		"lys-shell notifying":                                   "",
		"lys-power run":                                         "",
		"echo lysctl session lock":                              "",
		shellidentity.Name:                                      "",
		"":                                                      "",
	} {
		if got, ok := Find(line); got.Current != want || ok != (want != "") {
			t.Errorf("Find(%q) = %+v %v, want %q", line, got, ok, want)
		}
	}
}

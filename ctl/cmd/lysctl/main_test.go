package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

// TestLinksNoUserInterface keeps lysctl a client: a key press starts it,
// so it links the clients of the services, and nothing that draws, that
// serves, or that costs every command its initialisation. It speaks
// through the Fluent engine and its own catalogue, never a user
// interface's.
func TestLinksNoUserInterface(t *testing.T) {
	links := opstest.Links(t, ".")
	ours := opstest.Ours(links)
	for _, tree := range []string{
		"files", "login/cmd", "login/internal", "settings", "shell/cmd", "shell/internal", "splash", "ui", "viewer", "wm",
		"desktop/i18n/greeterlocale", "desktop/i18n/settingslocale", "desktop/i18n/shelllocale",
		"desktop/widget", "lib/gpu", "lib/pam", "lib/render", "lib/third_party/typesetting", "lib/third_party/wayland", "lib/wltest", "lib/testhome", "lib/testbuild",
	} {
		for _, link := range ours {
			if link == tree || strings.HasPrefix(link, tree+"/") {
				t.Errorf("lysctl links %s", link)
			}
		}
	}
	for _, link := range links {
		for _, heavy := range []string{"charm.land/", "encoding/gob", "github.com/charmbracelet/", "github.com/mattn/go-runewidth", "golang.org/x/image", "modernc.org/", "testing"} {
			if link == heavy || strings.HasPrefix(link, heavy) && strings.HasSuffix(heavy, "/") {
				t.Errorf("lysctl links %s", link)
			}
		}
	}
	for _, want := range []string{"ctl/ops/audio", "ctl/locale", "desktop/i18n"} {
		if !slices.Contains(ours, want) {
			t.Errorf("lysctl links no %s, so the list is not that of lysctl: %q", want, ours)
		}
	}
}

package bar

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/hyprland"
)

// startFakeEventStream serves one burst of socket2 lines and keeps the
// connection open.
func startFakeEventStream(t *testing.T, lines []string) string {
	t.Helper()
	return serveUnix(t, ".socket2.sock", func(conn net.Conn, stop <-chan struct{}) {
		for _, line := range lines {
			if _, err := conn.Write([]byte(line)); err != nil {
				return
			}
		}
		<-stop
	})
}

func TestWindowTitleLabel(t *testing.T) {
	if got := windowTitleLabel("{{ title }}", "vim ~/.zshrc", "foot"); got != "vim ~/.zshrc" {
		t.Errorf("= %q", got)
	}
	if got := windowTitleLabel("{{ app }}: {{ title }}", "doc.txt", "nvim"); got != "nvim: doc.txt" {
		t.Errorf("= %q, want the combined render", got)
	}
	// A blank render (no window, empty format) falls back to Desktop.
	if got := windowTitleLabel("{{ title }}", "", ""); got != shelllocale.T("bar-window-title-empty") {
		t.Errorf("= %q, want Desktop", got)
	}
}

func TestParseEventActiveWindow(t *testing.T) {
	event, err := hyprland.ParseEvent("activewindow>>foot,tmux a -t work, more")
	if err != nil {
		t.Fatal(err)
	}
	if event.Class != "foot" || event.Title != "tmux a -t work, more" {
		t.Errorf("class=%q title=%q, want the title run to end-of-line", event.Class, event.Title)
	}
	// Focus lost: hyprland emits an empty pair.
	event, err = hyprland.ParseEvent("activewindow>>,")
	if err != nil || event.Class != "" || event.Title != "" {
		t.Errorf("= %+v %v, want an empty window", event, err)
	}
	// No comma at all fails to parse.
	if _, err := hyprland.ParseEvent("activewindow>>"); err == nil {
		t.Error("missing comma: want an error")
	}
}

// The module reads the focused window at start, follows focus and
// title changes, reads blank (Desktop and icon-name) with nothing
// focused, and resolves the class's icon.
func TestWindowTitleModuleFollowsTheFocusedWindow(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	f, conn := startFakeHypr(t, map[string]string{
		"j/activewindow": `{"address":"0xaa","class":"foot","title":"neovim"}`,
	})
	ctx.Hyprland = conn
	module, err := createOnHeadlessLoop(config.ModuleWindowTitle, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	m := module.(*windowTitleModule)
	label := findLabel(module.Root())
	icon := func() string { return onHeadlessLoop(m.ctx.loop, func() string { return m.icon.Name() }) }
	if label.Text() != "neovim" || icon() != symbolic.Terminal {
		t.Fatalf("start: label %q icon %q, want the snapshot and foot's icon", label.Text(), icon())
	}

	f.set("j/activewindow", `{"address":"0xbb","class":"firefox","title":"Mozilla"}`)
	f.emit(t, "activewindow>>firefox,Mozilla")
	waitForText(t, ctx.loop, label, "Mozilla")
	if got := icon(); got != symbolic.LogoFirefox {
		t.Errorf("firefox icon = %q", got)
	}

	f.set("j/activewindow", `{"address":"0xbb","class":"firefox","title":"Docs"}`)
	f.emit(t, "windowtitlev2>>bb,Docs")
	waitForText(t, ctx.loop, label, "Docs")

	f.set("j/activewindow", `{}`)
	f.emit(t, "activewindow>>,")
	waitForText(t, ctx.loop, label, shelllocale.T("bar-window-title-empty"))
	if got := icon(); got != cfg.WindowTitle.IconName {
		t.Errorf("nothing focused icon = %q, want icon-name", got)
	}
}

// The icon order: the user's title: patterns against the title,
// the user's class patterns, with app: or without (pattern order), and then the built-ins
// against the class, then icon-name.
func TestWindowTitleIcon(t *testing.T) {
	cfg := config.DefaultsWindowTitle()
	cfg.IconMappings = map[string]string{
		"title:*YouTube*":  "yt",
		"app:org.sketch.*": "user-sketch",
		"*fire*":           "user-fire",
		"*firefox*":        "user-firefox",
	}
	for _, tc := range []struct{ title, app, want string }{
		{"Cats - YouTube", "firefox", "yt"},
		{"Docs", "firefox", "user-fire"},
		{"term", "foot", symbolic.Terminal},
		{"x", "unknown-app", cfg.IconName},
		{"YouTube", "", "yt"},
		{"Untitled", "org.sketch.Pad", "user-sketch"},
		{"org.sketch.Pad", "unknown-app", cfg.IconName},
		{"x", "app:org.sketch.Pad", cfg.IconName},
	} {
		window := focusedWindow{title: tc.title, appID: tc.app}
		if got := windowTitleIcons(cfg).Resolve(window.app()); got != tc.want {
			t.Errorf("%q/%q = %q, want %q", tc.title, tc.app, got, tc.want)
		}
	}
}

// Without a supported compositor the module is skipped with an error.
func TestNewWindowTitleNeedsACompositor(t *testing.T) {
	clearCompositorEnv(t)
	ctx := newTestContext(t, config.Defaults())
	ctx.Hyprland = nil
	if _, err := createOnHeadlessLoop(config.ModuleWindowTitle, ctx); err == nil {
		t.Fatal("no compositor: want an error, got a module")
	}
}

func TestLoadFileAppliesWindowTitle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "modules:\n  window-title:\n    format: \"{{ app }} | {{ title }}\"\n    label-max-length: 12\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if c.WindowTitle.Format != "{{ app }} | {{ title }}" || c.WindowTitle.LabelMaxLength != 12 {
		t.Errorf("config = %+v", c.WindowTitle)
	}

	if err := os.WriteFile(path, []byte("modules:\n  window-title:\n    label-max-length: -3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadFile(path); err == nil {
		t.Error("negative max length: want a load error")
	}
}

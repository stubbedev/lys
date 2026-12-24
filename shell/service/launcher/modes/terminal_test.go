package modes

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/launchertest"
)

// wantNoTerminalMessage requires a to keep the panel open saying what
// has no terminal to run in, in the launcher's words: the error's own
// text is the log's.
func wantNoTerminalMessage(t *testing.T, a launcher.Action, what string) {
	t.Helper()
	_, err := terminal.Detect("", os.Getenv)
	none, ok := errors.AsType[*terminal.NotFoundError](err)
	if !ok {
		t.Fatalf("the test's environment has a terminal: %v", err)
	}
	reload, ok := a.(launcher.ActionReload)
	if !ok || reload.State.Message == nil {
		t.Fatalf("action = %#v, want the panel kept open with a message", a)
	}
	if got, want := *reload.State.Message, pango.Escape(shelllocale.T("launcher-no-terminal", i18n.Str("what", what))); got != want || strings.Contains(got, pango.Escape(none.Error())) {
		t.Errorf("message %q, want %q without the error", got, want)
	}
}

func wantClosed(t *testing.T, a launcher.Action) {
	t.Helper()
	if _, ok := a.(launcher.ActionClose); !ok {
		t.Errorf("action = %#v, want the panel closed", a)
	}
}

func terminalApp(t *testing.T) *Drun {
	t.Helper()
	dir := t.TempDir()
	body := "[Desktop Entry]\nType=Application\nName=Tui\nExec=tui %f\nTerminal=true\n"
	if err := os.WriteFile(filepath.Join(dir, "tui.desktop"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(xdg.CurrentDesktopEnv, "")
	d := NewDrun(DefaultDrunConfig(testSpawner(t), testTerminal()), nil, systemResolver)
	d.dirs = []string{dir}
	return d
}

func TestRunInATerminalWithoutOneStaysAndSaysSo(t *testing.T) {
	launchertest.OnlyOnPath(t, "mytool")
	h, err := launcher.OpenHistoryAt(":memory:", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	r := NewRun(testRunConfig(t), h)
	if st := r.Load(bg); len(st.Items) != 1 {
		t.Fatalf("items = %+v, want the one program on the path", st.Items)
	}
	a := r.Activate(bg, launcher.RowTarget(0), launcher.ActivateAlt{}, "")
	wantNoTerminalMessage(t, a, "mytool")
	if st := a.(launcher.ActionReload).State; len(st.Items) != 1 {
		t.Errorf("the list after the refusal = %+v, want it kept", st.Items)
	}
	if got, _ := h.Recent(config.LauncherModeRun); len(got) != 0 {
		t.Errorf("history = %v, want nothing recorded of a command that did not run", got)
	}
}

func TestRunInATerminalUsesTheConfiguredOne(t *testing.T) {
	desktop := openertest.New(t)
	term := desktop.Tool(t, "term")
	cfg := testRunConfig(t)
	cfg.Terminal = launcher.FindTerminal("term", os.Getenv)
	r := NewRun(cfg, nil)
	r.commands = []string{"mytool"}
	wantClosed(t, r.Activate(bg, launcher.RowTarget(0), launcher.ActivateAlt{}, ""))
	if got := term.Ran(t); got != "-e mytool|" {
		t.Errorf("the terminal ran with %q", got)
	}
}

func TestSSHWithoutATerminalStaysAndSaysSo(t *testing.T) {
	launchertest.OnlyOnPath(t)
	h, err := launcher.OpenHistoryAt(":memory:", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	s := NewSSH(DefaultSSHConfig(testSpawner(t), t.TempDir(), testTerminal()), h)
	wantNoTerminalMessage(t, s.Activate(bg, launcher.NoRow, launcher.ActivateCustom{Text: "build.example"}, ""), "build.example")
	if got, _ := h.Recent(config.LauncherModeSSH); len(got) != 0 {
		t.Errorf("history = %v, want nothing recorded of a host not connected to", got)
	}
}

func TestSSHConnectsInTheConfiguredTerminal(t *testing.T) {
	desktop := openertest.New(t)
	term := desktop.Tool(t, "term")
	cfg := DefaultSSHConfig(testSpawner(t), t.TempDir(), testTerminal())
	cfg.Terminal = launcher.FindTerminal("term", os.Getenv)
	wantClosed(t, NewSSH(cfg, nil).Activate(bg, launcher.NoRow, launcher.ActivateCustom{Text: "build.example"}, ""))
	if got := term.Ran(t); got != "-e ssh build.example|" {
		t.Errorf("the terminal ran with %q", got)
	}
}

func TestDrunTerminalAppWithoutATerminalStaysAndSaysSo(t *testing.T) {
	launchertest.OnlyOnPath(t, "tui")
	d := terminalApp(t)
	if st := d.Load(bg); len(st.Items) != 1 {
		t.Fatalf("items = %+v, want the terminal app", st.Items)
	}
	a := d.Activate(bg, launcher.RowTarget(0), launcher.ActivateDefault{}, "")
	wantNoTerminalMessage(t, a, "Tui")
	if st := a.(launcher.ActionReload).State; len(st.Items) != 1 || !st.MarkupRows {
		t.Errorf("the list after the refusal = %+v, want it kept", st)
	}
}

func TestDrunTerminalAppRunsInTheConfiguredTerminal(t *testing.T) {
	desktop := openertest.New(t)
	desktop.Tool(t, "tui")
	term := desktop.Tool(t, "term")
	d := terminalApp(t)
	d.cfg.Terminal = launcher.FindTerminal("term", os.Getenv)
	if st := d.Load(bg); len(st.Items) != 1 {
		t.Fatalf("items = %+v, want the terminal app", st.Items)
	}
	wantClosed(t, d.Activate(bg, launcher.RowTarget(0), launcher.ActivateDefault{}, ""))
	if got := term.Ran(t); got != "-e tui|" {
		t.Errorf("the terminal ran with %q, want the Exec line without its field code", got)
	}
}

func TestFileBrowserTerminalHandlerWithoutATerminalStaysAndSaysSo(t *testing.T) {
	desktop := openertest.New(t)
	files := desktop.Tool(t, "files")
	desktop.Write(t, filepath.Join("data", "applications", "files.desktop"),
		"[Desktop Entry]\nType=Application\nName=files\nExec=files %u\nTerminal=true\nMimeType=inode/directory;\n")
	t.Setenv("PATH", filepath.Join(desktop.Root, "bin"))
	t.Setenv("TERMINAL", "")
	dir := filepath.Join(t.TempDir(), "a dir")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultFileBrowserConfig(testSpawner(t), t.TempDir(), testTerminal())
	cfg.Directory = filepath.Dir(dir)
	wantNoTerminalMessage(t, NewFileBrowser(cfg, systemResolver).open(bg, dir), "a dir")
	if files.HasRun() {
		t.Error("the handler ran without a terminal")
	}
}

package launcher

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/shell/service/launcher/launchertest"
)

func TestInTerminalWrapsTheCommandOrSaysThereIsNoTerminal(t *testing.T) {
	launchertest.OnlyOnPath(t)
	got, err := InTerminal(FindTerminal("term", os.Getenv), "sh", "-c", "echo hi")
	if err != nil || !slices.Equal(got, []string{"term", "-e", "sh", "-c", "echo hi"}) {
		t.Errorf("in a configured terminal = %q, %v", got, err)
	}
	got, err = InTerminal(FindTerminal("", os.Getenv), "sh", "-c", "echo hi")
	if _, ok := errors.AsType[*terminal.NotFoundError](err); !ok || got != nil {
		t.Errorf("with no terminal = %q, %v; want a terminal.NotFoundError and nothing to run", got, err)
	}
}

func TestRenderInTerminalLooksForATerminalOnlyWhenTheTemplateNamesOne(t *testing.T) {
	launchertest.OnlyOnPath(t)
	values := map[string]string{"cmd": "htop"}
	if got, err := RenderInTerminal("mine -e {cmd}", FindTerminal("", os.Getenv), values); err != nil || got != "mine -e htop" {
		t.Errorf("a template with its own terminal = %q, %v; want it rendered without one found", got, err)
	}
	got, err := RenderInTerminal("{terminal} -e {cmd}", FindTerminal("", os.Getenv), values)
	if _, ok := errors.AsType[*terminal.NotFoundError](err); !ok || got != "" {
		t.Errorf("a template naming the terminal with none = %q, %v; want a terminal.NotFoundError and no command", got, err)
	}
	if got, err := RenderInTerminal("{terminal} -e {cmd}", FindTerminal("term", os.Getenv), values); err != nil || got != "term -e htop" {
		t.Errorf("with a configured terminal = %q, %v", got, err)
	}
}

func testSpawner(t *testing.T) *spawn.Spawner {
	t.Helper()
	sp := spawn.New()
	t.Cleanup(sp.Settle)
	return sp
}

func terminalDesktop(t *testing.T) (viewer, browser, term openertest.Tool) {
	t.Helper()
	desktop := openertest.New(t)
	viewer = desktop.Tool(t, "viewer")
	desktop.Write(t, filepath.Join("data", "applications", "viewer.desktop"),
		"[Desktop Entry]\nType=Application\nName=viewer\nExec=viewer %u\nTerminal=true\nMimeType=x-scheme-handler/gopher;\n")
	browser = desktop.Handler(t, "browser", "x-scheme-handler/https")
	term = desktop.Tool(t, "term")
	t.Setenv("PATH", filepath.Join(desktop.Root, "bin"))
	t.Setenv("TERMINAL", "")
	return viewer, browser, term
}

func TestOpenRefusesATerminalHandlerWithoutATerminal(t *testing.T) {
	viewer, browser, term := terminalDesktop(t)
	err := opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())).Open("gopher://host/page", AppContext(testSpawner(t), FindTerminal("", os.Getenv), ""))
	if _, ok := errors.AsType[*terminal.NotFoundError](err); !ok {
		t.Fatalf("a terminal handler with no terminal = %v, want a terminal.NotFoundError", err)
	}
	for _, want := range []string{"viewer.desktop", "gopher://host/page"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message %q does not name %s", err, want)
		}
	}
	if viewer.HasRun() || term.HasRun() {
		t.Error("the handler ran without a terminal")
	}
	if err := opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())).Open("https://example.com/", AppContext(testSpawner(t), FindTerminal("", os.Getenv), "tok")); err != nil {
		t.Fatalf("a handler that needs no terminal, with none installed = %v", err)
	}
	if got := browser.Ran(t); got != "https://example.com/|tok" {
		t.Errorf("the browser ran with %q", got)
	}
}

func TestOpenRunsATerminalHandlerInTheConfiguredTerminal(t *testing.T) {
	viewer, _, term := terminalDesktop(t)
	if err := opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())).Open("gopher://host/page", AppContext(testSpawner(t), FindTerminal("term", os.Getenv), "")); err != nil {
		t.Fatal(err)
	}
	if got := term.Ran(t); got != "-e viewer gopher://host/page|" {
		t.Errorf("the terminal ran with %q, want -e and the handler's command", got)
	}
	if viewer.HasRun() {
		t.Error("the handler ran outside the terminal")
	}
}

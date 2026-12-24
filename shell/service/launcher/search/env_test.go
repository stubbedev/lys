package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/launchertest"
)

func runAction(t *testing.T, actions []Action, title string) Outcome {
	t.Helper()
	i := slices.IndexFunc(actions, func(a Action) bool { return a.Title == title })
	if i < 0 {
		t.Fatalf("no action titled %q among %d", title, len(actions))
	}
	return actions[i].Run(context.Background())
}

func wantNoTerminalNotice(t *testing.T, o Outcome, what string, ran *spawned) {
	t.Helper()
	_, err := terminal.Detect("", os.Getenv)
	none, ok := errors.AsType[*terminal.NotFoundError](err)
	if !ok {
		t.Fatalf("the test's environment has a terminal: %v", err)
	}
	f, ok := o.(Failed)
	_, noTerminal := errors.AsType[*terminal.NotFoundError](f.Err)
	if !ok || !noTerminal || f.Summary != shelllocale.T("launcher-no-terminal", i18n.Str("what", what)) || strings.Contains(f.Summary, none.Error()) {
		t.Errorf("outcome = %#v, want the panel kept open saying %s has no terminal to run in, the error apart", o, what)
	}
	if len(ran.argv) != 0 {
		t.Errorf("spawned %q with no terminal to run it in", ran.argv)
	}
}

func TestATerminalActionWithoutATerminalStaysAndSaysSo(t *testing.T) {
	launchertest.OnlyOnPath(t, "tui")
	inTerminal := shelllocale.T("launcher-action-run-in-terminal")

	ran := &spawned{}
	shell := NewShell(ran.env())
	wantNoTerminalNotice(t, runAction(t, shell.Actions(shell.Answer("> htop -d 5")[0]), inTerminal), "htop -d 5", ran)

	entry := filepath.Join(t.TempDir(), "tui.desktop")
	if err := os.WriteFile(entry, []byte("[Desktop Entry]\nType=Application\nName=Tui\nExec=tui %f\nTerminal=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app, ok := desktopentry.LoadApp("tui.desktop", entry, nil)
	if !ok {
		t.Fatal("the terminal app did not load")
	}
	apps := NewApps(ran.env(), nil, nil, FocusCheck{})
	wantNoTerminalNotice(t, runAction(t, apps.Actions(Entry{Data: appData{app: &app}}), shelllocale.T("launcher-action-open")), "Tui", ran)

	files := NewFiles(ran.env(), FilesConfig{})
	dir := t.TempDir()
	here := shelllocale.T("launcher-action-open-terminal-here")
	wantNoTerminalNotice(t, runAction(t, files.Actions(Entry{Data: &fileData{path: dir, dir: true}}), here), here, ran)

	scriptDir := t.TempDir()
	top := filepath.Join(scriptDir, "top")
	fdtest.WriteExecutable(t, top, []byte("#!/bin/sh\n# @lys.title Top\n# @lys.output terminal\n"))
	scripts := NewScripts(ScriptsDeps{Env: ran.env(), Dir: scriptDir})
	wantNoTerminalNotice(t, scripts.run(context.Background(), Script{Path: top, Title: "Top", Output: ScriptTerminal}, nil), "Top", ran)
}

func TestATerminalActionRunsInTheConfiguredTerminal(t *testing.T) {
	launchertest.OnlyOnPath(t)
	ran := &spawned{}
	env := ran.env()
	env.Terminal = launcher.FindTerminal("term", os.Getenv)
	shell := NewShell(env)
	o := runAction(t, shell.Actions(shell.Answer("> htop -d 5")[0]), shelllocale.T("launcher-action-run-in-terminal"))
	if _, closed := o.(Close); !closed {
		t.Errorf("outcome = %#v, want the panel closed", o)
	}
	if want := [][]string{{"term", "-e", "sh", "-c", "htop -d 5"}}; !slices.EqualFunc(ran.argv, want, slices.Equal) {
		t.Errorf("spawned %q, want %q", ran.argv, want)
	}
}

func TestAFailedOpenStaysAndSaysWhy(t *testing.T) {
	refused := &terminal.NotFoundError{Candidates: []string{"foot"}}
	var opened []string
	env := Env{Open: func(target string) error {
		opened = append(opened, target)
		if strings.HasPrefix(target, "gopher:") {
			return refused
		}
		return nil
	}}
	open := shelllocale.T("launcher-action-open")
	o := runAction(t, webActions(env, "gopher://host/page"), open)
	if f, ok := o.(Failed); !ok || !errors.Is(f.Err, refused) || f.Summary != shelllocale.T("launcher-no-terminal", i18n.Str("what", open)) {
		t.Errorf("a refused open = %#v, want the panel kept open saying so, the error apart", o)
	}
	o = runAction(t, webActions(env, "https://example.com/"), open)
	if _, closed := o.(Close); !closed {
		t.Errorf("an open that worked = %#v, want the panel closed", o)
	}
	if want := []string{"gopher://host/page", "https://example.com/"}; !slices.Equal(opened, want) {
		t.Errorf("opened %q, want %q", opened, want)
	}
}

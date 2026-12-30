package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notestest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestTheArgumentsAskForOneThing(t *testing.T) {
	for _, c := range []struct {
		args []string
		want command
		path string
		bad  bool
	}{
		{nil, serve, "", false},
		{[]string{"--version"}, printVersion, "", false},
		{[]string{"-h"}, printHelp, "", false},
		{[]string{"--folder", "/a/b"}, serve, "/a/b", false},
		{[]string{"--folder"}, serve, "", true},
		{[]string{"--config", "x"}, serve, "", true},
		{[]string{"extra"}, serve, "", true},
	} {
		if got, path, err := parseArgs(c.args); got != c.want || path != c.path || (err != nil) != c.bad {
			t.Errorf("%q: %v, %q, %v", c.args, got, path, err)
		}
	}
}

// The launcher's notes are the first ones, where and as they are.
func TestTheUsualFolderIsTheOneTheLauncherHad(t *testing.T) {
	home := t.TempDir()
	env := xdg.Env(func(name string) string { return map[string]string{"HOME": home}[name] })
	at := filepath.Join(home, ".local", "share", identity.Name, notesDir, "20260101-101010.md")
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		t.Fatal(err)
	}
	const text = "call the bank\n"
	if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := config.Load(t.TempDir(), config.StderrDiagnostics)
	homes, err := chosen(settings, env)
	if err != nil {
		t.Fatal(err)
	}
	notes, err := homes.Open(settings.Config().Notes.Folder)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := notes.Read(notesapi.ID(filepath.Base(at))); err != nil || string(got) != text {
		t.Errorf("the note reads %q, %v", got, err)
	}
	if err := homes.Keep("~/Notes"); err != nil {
		t.Fatal(err)
	}
	if again := config.Load(settings.Dir(), config.StderrDiagnostics).Config().Notes.Folder; again != "~/Notes" {
		t.Errorf("the next start finds %q chosen", again)
	}
}

func TestAChoiceThatCannotBeSavedIsNotMade(t *testing.T) {
	settings := config.Load(t.TempDir(), config.StderrDiagnostics)
	if err := os.MkdirAll(filepath.Join(settings.RuntimePath(), "in the way"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := save(settings, "/other"); err == nil || settings.Config().Notes.Folder != "" {
		t.Errorf("%q is chosen: %v", settings.Config().Notes.Folder, err)
	}
}

// told passes on that a service told something.
type told chan struct{}

func (c told) Notes(notesapi.NotesEvent) { c <- struct{}{} }

func TestAChoiceInTheSettingsIsFollowed(t *testing.T) {
	settings := config.Load(t.TempDir(), config.StderrDiagnostics)
	changed := make(told, 1)
	n := notestest.New(t, time.Unix(0, 0), changed)
	<-changed
	other, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	failed, ended := make(chan error, 1), make(chan struct{})
	seen := settings.Config()
	go func() {
		defer close(ended)
		followChoice(ctx, settings, seen, n.Service, func(err error) { failed <- err })
	}()
	choose := func(folder string) {
		if err := settings.SetByPath(settingspage.NotesPath, folder); err != nil {
			t.Fatal(err)
		}
	}
	choose(other)
	<-changed
	if n.Home() != other {
		t.Errorf("the notes are in %s, want %s", n.Home(), other)
	}
	choose(filepath.Join(other, "gone"))
	if err := <-failed; err == nil || n.Home() != other {
		t.Errorf("a folder that is not there is used: %v", err)
	}
	stop()
	<-ended
}

func TestTheServiceEndsQuietlyWhileItConnects(t *testing.T) {
	dbusxtest.EndsWhileItConnects(t, func() error { return run("") })
}

func TestTheServiceEndsWithTheSessionBus(t *testing.T) {
	dbusxtest.EndsWithTheBus(t, notesapi.ServiceAddress.Name, func() error { return run("") })
}

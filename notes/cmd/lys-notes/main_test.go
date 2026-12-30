package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/notes/notesapi"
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
	notes, err := openFolder("", env)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := notes.Read(notesapi.ID(filepath.Base(at))); err != nil || string(got) != text {
		t.Errorf("the note reads %q, %v", got, err)
	}
	if _, err := openFolder(filepath.Join(home, "away"), env); err == nil {
		t.Error("a folder that was chosen and is not there was opened")
	}
	if _, err := os.Lstat(filepath.Join(home, "away")); err == nil {
		t.Error("a folder that was chosen was made")
	}
}

func TestTheServiceEndsQuietlyWhileItConnects(t *testing.T) {
	dbusxtest.EndsWhileItConnects(t, func() error { return run("") })
}

func TestTheServiceEndsWithTheSessionBus(t *testing.T) {
	dbusxtest.EndsWithTheBus(t, notesapi.ServiceAddress.Name, func() error { return run("") })
}

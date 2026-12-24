package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/inotify"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
)

func runCaptured(t *testing.T, args ...string) (stdout, stderr string, code appcli.Status) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return out.String(), errOut.String(), code
}

func noSession(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(xdg.RuntimeDirEnv, dir)
	t.Setenv(xdg.ConfigHomeEnv, filepath.Join(dir, "config"))
	t.Setenv("HOME", dir)
	t.Setenv(wldisplay.Env, "no-such-wayland")
	t.Setenv(dbusx.SessionBusEnv, "unix:path="+dir+"/no-such-bus")
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{identity.Name, wmipc.Program} {
		fdtest.WriteExecutable(t, filepath.Join(bin, name), []byte("#!/bin/sh\nexit 1\n"))
	}
	t.Setenv("PATH", bin)
}

func TestHelpAndVersionNeedNoSession(t *testing.T) {
	noSession(t)
	for _, tc := range []struct{ arg, want string }{
		{"-h", usage},
		{"--help", usage},
		{"--version", "lys-settings dev\n"},
		{"-V", "lys-settings dev\n"},
	} {
		stdout, stderr, code := runCaptured(t, tc.arg)
		if code != appcli.OK || stderr != "" || stdout != tc.want {
			t.Errorf("lys-settings %s: code %d stderr %q stdout\n%s", tc.arg, code, stderr, stdout)
		}
	}
}

func TestWhatTheCommandDoesNotTakeIsAUsageError(t *testing.T) {
	noSession(t)
	for _, args := range [][]string{{"--bogus"}, {"stray"}, {"--page"}} {
		stdout, stderr, code := runCaptured(t, args...)
		if code != appcli.Misused || stdout != "" || !strings.HasPrefix(stderr, "error: ") {
			t.Errorf("lys-settings %q: code %d stdout %q stderr %q", args, code, stdout, stderr)
		}
	}
}

func TestListPagesPrintsJSONWithoutASession(t *testing.T) {
	noSession(t)
	stdout, stderr, code := runCaptured(t, "--list-pages")
	if code != appcli.OK || stderr != "" {
		t.Fatalf("code %d stderr %q", code, stderr)
	}
	var pages []struct{ ID, Title, Icon string }
	if err := json.Unmarshal([]byte(stdout), &pages); err != nil {
		t.Fatalf("%v: %s", err, stdout)
	}
	if len(pages) == 0 || pages[0].ID == "" || pages[0].Title == "" {
		t.Fatalf("%+v", pages)
	}
	if entries, err := os.ReadDir(os.Getenv(xdg.ConfigHomeEnv)); err == nil && len(entries) != 0 {
		t.Fatalf("listing the pages wrote %v", entries)
	}
}

func TestListPagesDoesNotReadTheConfig(t *testing.T) {
	noSession(t)
	dir := filepath.Join(os.Getenv(xdg.ConfigHomeEnv), identity.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("bar: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runCaptured(t, "--list-pages")
	if code != appcli.OK || stderr != "" || !strings.Contains(stdout, `"id"`) {
		t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
}

func TestAnUnknownSettingIsAUsageErrorNamingIt(t *testing.T) {
	noSession(t)
	for args, want := range map[string][]string{
		`"does.not.exist"`: {"--setting", "does.not.exist"},
		`"bar"`:            {"--page", "theme", "--setting", "bar.location"},
	} {
		stdout, stderr, code := runCaptured(t, want...)
		if code != appcli.Misused || stdout != "" || !strings.HasPrefix(stderr, "error: ") || !strings.Contains(stderr, args) {
			t.Errorf("lys-settings %q: code %d stdout %q stderr %q", want, code, stdout, stderr)
		}
	}
}

func TestListPagesOpensNoConfigFile(t *testing.T) {
	noSession(t)
	home := os.Getenv(xdg.ConfigHomeEnv)
	watch, err := inotify.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Close() })
	for _, dir := range []string{home, filepath.Join(home, identity.Name), filepath.Join(home, wmipc.Program)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := watch.Add(dir, unix.IN_OPEN|unix.IN_ACCESS); err != nil {
			t.Fatal(err)
		}
	}
	if _, stderr, code := runCaptured(t, "--list-pages"); code != appcli.OK {
		t.Fatalf("code %d stderr %q", code, stderr)
	}
	if err := watch.Drain(func(e inotify.Event) {
		t.Errorf("listing the pages opened or read %q under the config", e.Name)
	}); err != nil {
		t.Fatal(err)
	}
}

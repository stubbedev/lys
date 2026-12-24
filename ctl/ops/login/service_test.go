package login

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/login/cursorrecord"
	"github.com/stubbedev/lys/login/dmsocket"
	"github.com/stubbedev/lys/login/dmsocket/dmsockettest"
	"github.com/stubbedev/lys/login/program"
)

func runAt(dir string, env map[string]string, args ...string) clitest.Outcome {
	on := onDisplayManager(dir, func(name string) string { return env[name] })
	return clitest.Run(noun(on, onLockScreen()), append([]string{"login"}, args...)...)
}

func staged(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "greeter.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheDisplayManagerIsAsked(t *testing.T) {
	dir := sockdir.Dir(t)
	bibata := map[string]string{xcursor.ThemeEnv: "Bibata", xcursor.SizeEnv: "32"}
	change := staged(t, "login:\n  show-clock: false\n")

	switches := dmsockettest.Serve(t, dmsocket.Switch, dir, dmsocket.Answer("", nil))
	if got := runAt(dir, nil, "switch-user"); got != (clitest.Outcome{}) {
		t.Errorf("switch-user: %+v, want nothing said", got)
	}
	switches.Next(t)

	cursors := dmsockettest.Serve(t, dmsocket.Cursor, dir, dmsocket.Answer("/var/1000", nil))
	if got := runAt(dir, bibata, "record-cursor"); got != (clitest.Outcome{Out: "/var/1000\n"}) {
		t.Errorf("record-cursor: %+v, want its file", got)
	}
	if got, want := cursors.Next(t), (cursorrecord.Cursor{Theme: "Bibata", Size: 32}); got != want {
		t.Errorf("recorded %+v, want %+v", got, want)
	}
	if got := runAt(dir, nil, "record-cursor"); got.Status != 0 || len(cursors) != 0 {
		t.Errorf("without a cursor: %+v and %d requests, want none", got, len(cursors))
	}

	changes := dmsockettest.Serve(t, dmsocket.Apply, dir, dmsocket.Answer("/var/runtime.yaml", nil))
	if got := runAt(dir, nil, "apply-config", change); got != (clitest.Outcome{Out: "/var/runtime.yaml\n"}) {
		t.Errorf("apply-config: %+v, want its file", got)
	}
	if got := changes.Next(t); !strings.Contains(got.Staged, "show-clock: false") {
		t.Errorf("sent %+v, want the staged file", got)
	}
	if got := runAt(dir, nil, "apply-config", staged(t, "general:\n  foo: 1\n")); got.Status != 4 || !strings.Contains(got.Err, "no recognised login screen keys") || len(changes) != 0 {
		t.Errorf("a file with no login keys: %+v and %d requests, want status 4 and none", got, len(changes))
	}
	if got := runAt(dir, nil, "apply-config", filepath.Join(dir, "none.yaml")); got.Status != 1 || len(changes) != 0 {
		t.Errorf("a missing file: %+v and %d requests, want status 1 and none", got, len(changes))
	}
}

func TestWhyTheDisplayManagerDidNot(t *testing.T) {
	for name, tc := range map[string]struct {
		refusal dmsocket.Refusal
		status  int
	}{
		"unauthorized": {dmsocket.Unauthorized, 4},
		"dismissed":    {dmsocket.Dismissed, 4},
		"invalid":      {dmsocket.Invalid, 4},
		"failed":       {dmsocket.Failed, 1},
	} {
		dir := sockdir.Dir(t)
		dmsockettest.Serve(t, dmsocket.Switch, dir, dmsocket.Answer("", dmsocket.Refuse(tc.refusal, "the reason")))
		if got := runAt(dir, nil, "switch-user"); got.Status != tc.status || !strings.Contains(got.Err, "the reason") {
			t.Errorf("%s: %+v, want status %d and why", name, got, tc.status)
		}
	}
	if got := runAt(sockdir.Dir(t), nil, "switch-user"); got.Status != 3 || !strings.Contains(got.Err, "not running") {
		t.Errorf("without a display manager: %+v, want status 3", got)
	}
}

func TestCheckPAMIsLysLoginsAnswer(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if got := runAt("", nil, "check-pam", "login"); got.Status != 3 || !strings.Contains(got.Err, program.Login) {
		t.Errorf("without lys-login: %+v, want status 3 naming it", got)
	}
	fdtest.WriteExecutable(t, filepath.Join(bin, program.Login), []byte(`#!/bin/sh
[ "$1 $2" = "check-pam login" ] && exit 0
echo "lys-login check-pam: PAM service $2: no such file" >&2
exit 1
`))
	if got := runAt("", nil, "check-pam", "login"); got != (clitest.Outcome{}) {
		t.Errorf("a service that can: %+v, want nothing said", got)
	}
	if got := runAt("", nil, "check-pam", "su"); got.Status != 1 || !strings.Contains(got.Err, "PAM service su: no such file") || strings.Contains(got.Err, "lys-login check-pam:") {
		t.Errorf("a service that cannot: %+v, want status 1 and why", got)
	}
}

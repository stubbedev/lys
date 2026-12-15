package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"

	"github.com/stubbedev/lys/shell/internal/launcheripc"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

func TestParseRunTargetTakesARowOrItsLink(t *testing.T) {
	want := rowid.New(config.SearchFiles, "/home/me/a b.txt")
	for _, arg := range []string{string(want), want.URL()} {
		got, err := parseRunTarget([]string{arg})
		if err != nil || got != want {
			t.Errorf("parseRunTarget(%q) = %q, %v; want %q", arg, got, err, want)
		}
	}
	for _, bad := range [][]string{nil, {"apps/a", "apps/b"}, {"apps"}, {"nosuch/x"}, {"lys-launcher://open/apps/a"}, {"lys-launcher://run/apps/a?x"}} {
		if got, err := parseRunTarget(bad); err == nil {
			t.Errorf("parseRunTarget(%q) = %q, want an error", bad, got)
		}
	}
}

func TestEveryNoRowReasonIsSaid(t *testing.T) {
	for _, r := range []launcheripc.NoRowReason{launcheripc.NoRowMalformed, launcheripc.NoRowSourceOff, launcheripc.NoRowGone, launcheripc.NoRowNothingToRun} {
		if noRowMessages[r] == "" {
			t.Errorf("no message for %q", r)
		}
	}
}

// runCLI starts `lys-shell launcher run <arg>` against d and is the
// session's open frame, the connection and the finished command.
func runCLI(t *testing.T, d *fakeDaemon, arg string) (open string, reply func(frame string), wait func() (int, string, string)) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "launcher", "run", arg)
	cmd.Env = append(os.Environ(), "LYS_SHELL_TEST_CLI=1", "XDG_RUNTIME_DIR="+d.runtimeDir)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	conn, err := d.listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	return string(buf[:n]), func(frame string) {
			if _, err := conn.Write([]byte("{\"type\":\"opened\"}\n" + frame + "\n")); err != nil {
				t.Fatal(err)
			}
		}, func() (int, string, string) {
			err := cmd.Wait()
			if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
				return exitErr.ExitCode(), stdout.String(), stderr.String()
			}
			if err != nil {
				t.Fatal(err)
			}
			return 0, stdout.String(), stderr.String()
		}
}

func TestLauncherRunAsksTheShellToRunTheRowALinkNames(t *testing.T) {
	d := bindDaemon(t)
	open, reply, wait := runCLI(t, d, "lys-launcher://run/apps/foot.desktop")
	if !strings.Contains(open, `"run":"apps/foot.desktop"`) || strings.Contains(open, `"mode"`) {
		t.Fatalf("open frame %q, want the row to run and no mode", open)
	}
	reply(`{"type":"result","code":0,"selected":[],"filter":""}`)
	if code, out, errOut := wait(); code != 0 || out != "" || errOut != "" {
		t.Errorf("code %d stdout %q stderr %q", code, out, errOut)
	}
}

func TestLauncherRunSaysWhyARowDidNotRun(t *testing.T) {
	d := bindDaemon(t)
	_, reply, wait := runCLI(t, d, "apps/gone.desktop")
	reply(`{"type":"no-row","code":1,"reason":"gone"}`)
	code, _, errOut := wait()
	if code != 1 || errOut != "lys-shell launcher: row apps/gone.desktop: its source no longer lists it\n" {
		t.Errorf("code %d stderr %q", code, errOut)
	}
}

func TestLauncherRunRefusesAnUnknownReason(t *testing.T) {
	d := bindDaemon(t)
	_, reply, wait := runCLI(t, d, "apps/gone.desktop")
	reply(`{"type":"no-row","code":1,"reason":"tired"}`)
	if code, _, errOut := wait(); code != 1 || !strings.Contains(errOut, "protocol error") {
		t.Errorf("code %d stderr %q", code, errOut)
	}
}

func TestLauncherRunWithoutARowNeverReachesTheShell(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	var stderr strings.Builder
	if code := runLauncher([]string{"run", "nosuch/x"}, nil, io.Discard, &stderr); code != 1 || !strings.HasPrefix(stderr.String(), "Error: row \"nosuch/x\": unknown search source") {
		t.Errorf("code %d stderr %q", code, stderr.String())
	}
}

// The desktop entry that handles lys-launcher links hands them to
// `lys-shell launcher run`, for the scheme ParseURL reads.
func TestTheLinkHandlerRunsTheLinkItIsGiven(t *testing.T) {
	kf, err := desktopentry.LoadKeyFile("../../resources/dev.stubbe.lys.launcher-link.desktop", nil)
	if err != nil {
		t.Fatal(err)
	}
	if exec, _ := kf.String(desktopentry.DesktopGroup, "Exec"); exec != "lys-shell launcher "+launcherRun+" %u" {
		t.Errorf("Exec=%s", exec)
	}
	if mime, _ := kf.String(desktopentry.DesktopGroup, "MimeType"); mime != "x-scheme-handler/"+rowid.Scheme+";" {
		t.Errorf("MimeType=%s", mime)
	}
}

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// migrateGreeterRuntime moves the changes lys-login kept beside the greeter's
// system config, with the background image it wrote there, and moves nothing
// the second time: apply-config writes over what it moved, and the greetd
// oneshot runs it at every boot.
func TestMigrateGreeterRuntimeMovesTheFormerChangesOnce(t *testing.T) {
	etc, state := t.TempDir(), t.TempDir()
	configPath, runtimePath := filepath.Join(etc, "config.yaml"), filepath.Join(state, "greeter", "runtime.yaml")
	former := filepath.Join(etc, "runtime.yaml")
	background := filepath.Join(etc, "greeter-background.png")
	if err := os.WriteFile(background, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := "styling:\n  theme: kept\nlogin:\n  background-image: " + background + "\n"
	if err := os.WriteFile(former, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := migrateGreeterRuntime(configPath, runtimePath, "test"); err != nil {
		t.Fatalf("migrateGreeterRuntime = %v; want the former changes moved", err)
	}
	data, err := os.ReadFile(runtimePath)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(filepath.Dir(runtimePath), filepath.Base(background))
	if !strings.Contains(string(data), "theme: kept") || !strings.Contains(string(data), want) {
		t.Errorf("the runtime file =\n%s\nwant the former tables and the background moved beside it", data)
	}
	for _, gone := range []string{former, background} {
		if _, err := os.Lstat(gone); err == nil {
			t.Errorf("%s stayed where the greeter no longer reads it", gone)
		}
	}

	if err := migrateGreeterRuntime(configPath, runtimePath, "test"); err != nil {
		t.Errorf("the second run = %v; want nothing to move and no error", err)
	}
	if again, err := os.ReadFile(runtimePath); err != nil || !bytes.Equal(again, data) {
		t.Errorf("after the second run the runtime file =\n%s\n%v\nwant it as the first left it", again, err)
	}
}

// migrate-greeter takes no argument and is root's: a user reaches the login
// screen through the display manager, never by moving the system's files.
func TestMigrateGreeterUsage(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root runs it")
	}
	dir := t.TempDir()
	for _, c := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"a staged file", []string{filepath.Join(dir, "staged.yaml")}, 2, "usage"},
		{"non-root", []string{"--config", filepath.Join(dir, "config.yaml"), "--runtime", filepath.Join(dir, "runtime.yaml")}, 2, "only root"},
	} {
		out, code := runLysLogin(t, "migrate-greeter", c.args...)
		if code != c.code || !strings.Contains(out, c.want) {
			t.Errorf("%s: exit %d, stderr %q; want %d and %q", c.name, code, out, c.code, c.want)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, "runtime.yaml")); err == nil {
		t.Error("a refused run wrote the runtime file")
	}
}

// As root, the mode is the oneshot greetd systems run: it moves the former
// changes, says where they went, and a second run exits 0 with nothing to do.
func TestMigrateGreeterMovesTheFormerChangesAsRoot(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("migrate-greeter is root's")
	}
	dir := t.TempDir()
	configPath, runtimePath := filepath.Join(dir, "config.yaml"), filepath.Join(dir, "greeter", "runtime.yaml")
	if err := os.WriteFile(filepath.Join(dir, "runtime.yaml"), []byte("login:\n  show-clock: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := runLysLogin(t, "migrate-greeter", "--config", configPath, "--runtime", runtimePath)
	if code != 0 || !strings.Contains(out, "moved the login screen's changes") {
		t.Fatalf("the first run: exit %d, stderr %q; want the move reported", code, out)
	}
	data, err := os.ReadFile(runtimePath)
	if err != nil || !strings.Contains(string(data), "show-clock: false") {
		t.Fatalf("the runtime file = %q, %v; want the former changes", data, err)
	}
	out, code = runLysLogin(t, "migrate-greeter", "--config", configPath, "--runtime", runtimePath)
	if code != 0 || out != "" {
		t.Errorf("the second run: exit %d, stderr %q; want 0 and nothing said", code, out)
	}
}

// runLysLogin runs the mode in this test binary and returns what it said.
func runLysLogin(t *testing.T, mode string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{mode}, args...)...)
	cmd.Env = append(os.Environ(), "LYS_LOGIN_TEST_MAIN=1")
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("run %s: %v", mode, err)
	}
	return out.String(), cmd.ProcessState.ExitCode()
}

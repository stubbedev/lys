package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/login/greeterconfig"
)

// apply-config refuses what it cannot carry out before it reaches the
// display manager: a missing staged file, --config from a user, and a
// staged file without login screen keys.
func TestApplyConfigUsage(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes the config itself")
	}
	staged := filepath.Join(t.TempDir(), "staged.yaml")
	if err := os.WriteFile(staged, []byte("general:\n  foo: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"no staged file", nil, 2, "usage"},
		{"two staged files", []string{"a", "b"}, 2, "usage"},
		{"--config from a user", []string{"--config", "/etc/x/config.yaml", staged}, 2, "--config is root's"},
		{"--runtime from a user", []string{"--runtime", "/var/lib/x/runtime.yaml", staged}, 2, "--runtime is root's"},
		{"no login keys", []string{staged}, 1, "no recognised login screen keys"},
	} {
		cmd := exec.Command(os.Args[0], append([]string{"apply-config"}, c.args...)...)
		cmd.Env = append(os.Environ(), "LYS_LOGIN_TEST_MAIN=1")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		_ = cmd.Run()
		if code := cmd.ProcessState.ExitCode(); code != c.code || !strings.Contains(stderr.String(), c.want) {
			t.Errorf("%s: exit %d, stderr %q; want %d and %q", c.name, code, stderr.String(), c.code, c.want)
		}
	}
}

// Root's apply-config moves the changes lys-login kept beside the system
// config before it writes, so the earlier ones and the new one meet in
// the runtime file; a move that fails writes nothing.
func TestRootsApplyConfigMovesTheFormerChangesFirst(t *testing.T) {
	etc, state := t.TempDir(), t.TempDir()
	configPath, runtimePath := filepath.Join(etc, "config.yaml"), filepath.Join(state, "greeter", "runtime.yaml")
	former := filepath.Join(etc, "runtime.yaml")
	if err := os.WriteFile(former, []byte("styling:\n  theme: kept\nlogin:\n  show-clock: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	change, err := greeterconfig.NewChange("login:\n  background-color: \"#123456\"\n")
	if err != nil {
		t.Fatal(err)
	}
	dest, err := writeConfig(change, configPath, runtimePath)
	if err != nil || dest != runtimePath {
		t.Fatalf("writeConfig = %q, %v; want %s", dest, err, runtimePath)
	}
	data, err := os.ReadFile(runtimePath)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); !strings.Contains(got, "theme: kept") || !strings.Contains(got, "#123456") {
		t.Errorf("the runtime file =\n%s\nwant the former tables and the change", got)
	}
	if _, err := os.Lstat(former); err == nil {
		t.Error("the former runtime file stayed beside the config")
	}

	if err := os.WriteFile(former, []byte("login: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := writeConfig(change, configPath, filepath.Join(state, "other", "runtime.yaml")); err == nil || !strings.Contains(err.Error(), former) {
		t.Errorf("a former file that cannot move = %v, want an error naming it", err)
	}
	if _, err := os.Lstat(filepath.Join(state, "other")); err == nil {
		t.Error("a failed move wrote the change anyway")
	}
}

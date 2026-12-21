package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/lib/waittest"
)

func testEnvGetenv(env map[string]string) func(string) string {
	return func(key string) string { return env[key] }
}

func TestLoadSettingsMergesShellRuntimeOverlayOnBaseConfig(t *testing.T) {
	dir := t.TempDir()
	shellDir := filepath.Join(dir, "lys-shell")
	if err := os.MkdirAll(shellDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shellDir, "config.yaml"), []byte("mcp:\n  deny:\n    groups: [secrets]\n  confirm: [mail.send]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shellDir, "runtime.yaml"), []byte("mcp:\n  deny:\n    tools: [mail.delete]\n  mail:\n    folders:\n      deny: [Spam]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"XDG_CONFIG_HOME": dir}
	s, path, err := LoadSettings(testEnvGetenv(env))
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(shellDir, "config.yaml") {
		t.Fatalf("base path = %q", path)
	}
	if !slices.Equal(s.Deny.Groups, []string{"secrets"}) || !slices.Equal(s.Deny.Tools, []string{"mail.delete"}) {
		t.Errorf("deny = %+v", s.Deny)
	}
	if !slices.Equal(s.Mail.Folders.Deny, []string{"Spam"}) {
		t.Errorf("mail folders = %+v", s.Mail)
	}
	if !slices.Equal(s.ConfirmPatterns(), []string{"mail.send"}) {
		t.Errorf("confirm = %v", s.ConfirmPatterns())
	}
	// An explicit empty confirm in runtime.yaml wins over the base list.
	if err := os.WriteFile(filepath.Join(shellDir, "runtime.yaml"), []byte("mcp:\n  confirm: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _, err = LoadSettings(testEnvGetenv(env))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.ConfirmPatterns()) != 0 {
		t.Errorf("decimal confirm = %v, want empty", s.ConfirmPatterns())
	}
	if !slices.Equal(s.Deny.Groups, []string{"secrets"}) {
		t.Errorf("absent overlay keys dropped base groups: %v", s.Deny.Groups)
	}
}

func TestWatchSettingsReloadsTheShellRuntimeOverlay(t *testing.T) {
	for _, name := range []string{"config", "con*fig[1]{a,b}?"} {
		t.Run(name, func(t *testing.T) { testWatchSettingsReloads(t, filepath.Join(t.TempDir(), name)) })
	}
}

func testWatchSettingsReloads(t *testing.T, dir string) {
	shellDir := filepath.Join(dir, "lys-shell")
	if err := os.MkdirAll(shellDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shellDir, "config.yaml"), []byte("mcp:\n  deny:\n    groups: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"XDG_CONFIG_HOME": dir}
	paths := SettingsWatchPaths(testEnvGetenv(env))
	if !slices.Contains(paths, filepath.Join(shellDir, "runtime.yaml")) {
		t.Fatalf("watch paths = %v, want the shell runtime overlay", paths)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	changed := make(chan Settings, 4)
	go WatchSettings(ctx, nil, paths, 10*time.Millisecond, func() (Settings, error) {
		s, _, err := LoadSettings(testEnvGetenv(env))
		return s, err
	}, func(s Settings) { changed <- s })

	time.Sleep(40 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(shellDir, "runtime.yaml"), []byte("mcp:\n  deny:\n    groups: [secrets]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-changed:
		if !slices.Equal(got.Deny.Groups, []string{"secrets"}) || got.ToolAllowed("secrets.read") {
			t.Fatalf("reloaded settings = %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("settings watcher did not notice runtime.yaml")
	}
}

type chanLogger chan string

func (l chanLogger) Logf(format string, args ...any) { l <- fmt.Sprintf(format, args...) }

func TestFollowSettingsReloadsAfterLostEvents(t *testing.T) {
	errs := make(chan error)
	logged := make(chanLogger, 1)
	reloads := make(chan struct{}, 2)
	go followSettings(t.Context(), logged, nil, errs, func() { reloads <- struct{}{} })

	errs <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
	waittest.For(t, reloads, "a reload after lost events")

	errs <- errors.New("watch broke")
	if msg := waittest.For(t, logged, "the watch error logged"); msg != "settings watch: watch broke" {
		t.Errorf("logged %q", msg)
	}
	if len(reloads) != 0 {
		t.Error("a watch error that lost no events reloaded the settings")
	}
}

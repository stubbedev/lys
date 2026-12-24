package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
)

func testEnvGetenv(env map[string]string) func(string) string {
	return func(key string) string { return env[key] }
}

func TestLoadSettingsMergesShellRuntimeOverlayOnBaseConfig(t *testing.T) {
	dir := t.TempDir()
	shellDir := filepath.Join(dir, identity.Name)
	if err := os.MkdirAll(shellDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shellDir, "config.yaml"), []byte("mcp:\n  deny:\n    groups: [secrets]\n  confirm: [mail.send]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shellDir, "runtime.yaml"), []byte("mcp:\n  deny:\n    tools: [mail.delete]\n  mail:\n    folders:\n      deny: [Spam]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{xdg.ConfigHomeEnv: dir}
	s, path := LoadSettings(testEnvGetenv(env))
	if s.Unread != nil {
		t.Fatal(s.Unread)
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
	s, _ = LoadSettings(testEnvGetenv(env))
	if s.Unread != nil {
		t.Fatal(s.Unread)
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
	shellDir := filepath.Join(dir, identity.Name)
	if err := os.MkdirAll(shellDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shellDir, "config.yaml"), []byte("mcp:\n  deny:\n    groups: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{xdg.ConfigHomeEnv: dir}
	paths := SettingsWatchPaths(testEnvGetenv(env))
	if !slices.Contains(paths, filepath.Join(shellDir, "runtime.yaml")) {
		t.Fatalf("watch paths = %v, want the shell runtime overlay", paths)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	changed := make(chan Settings, 4)
	go WatchSettings(ctx, nil, paths, 10*time.Millisecond, func() {
		s, _ := LoadSettings(testEnvGetenv(env))
		changed <- s
	})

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

func savedSettings(t *testing.T, text string) Settings {
	t.Helper()
	path := filepath.Join(t.TempDir(), configfile.Main)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := LoadSettings(testEnvGetenv(map[string]string{explicitFile: path}))
	return s
}

// TestAKeyThatNobodyReadsMakesEveryCallAsk saves settings with a key that is
// wrong, and wants its name in the error and what could be read kept.
func TestAKeyThatNobodyReadsMakesEveryCallAsk(t *testing.T) {
	for text, key := range map[string]string{
		"deny:\n  tools: [mail.delete]\n":                                      "deny",
		"mcp:\n  deny: {tools: [mail.send]}\nconfirmed: [mail.list]\n":         "confirmed",
		"mcp:\n  deny: {tools: [mail.send], tool: [mail.list]}\n":              "tool not found",
		"mcp:\n  denied: {tools: [mail.list]}\n  deny: {tools: [mail.send]}\n": "denied",
		"mcp:\n  mail: {account: {deny: [work]}}\n":                            "account",
	} {
		s := savedSettings(t, text)
		if s.Unread == nil || !strings.Contains(s.Unread.Error(), key) || !s.NeedsConfirm("mail.list") {
			t.Errorf("%q: %v, want an error with %s and every tool to ask", text, s.Unread, key)
		}
		if strings.Contains(text, "[mail.send]") && s.ToolAllowed("mail.send") {
			t.Errorf("%q: the rule that is right is lost", text)
		}
	}
	for _, text := range []string{"", "# nothing\n", "mcp:\n", "mcp: {}\n", "mcp:\n  deny: {tools: }\n"} {
		if s := savedSettings(t, text); s.Unread != nil || !slices.Equal(s.ConfirmPatterns(), DefaultSettings().ConfirmPatterns()) {
			t.Errorf("%q: %+v, want the defaults", text, s)
		}
	}
}

func TestTheShellKeepsOtherSettingsBesideThose(t *testing.T) {
	dir := t.TempDir()
	for file, text := range map[string]string{configfile.Main: "bar: {height: 30}\nmcp:\n  deny: {tools: [mail.send]}\n", configfile.Runtime: "dock: {}\n"} {
		path := filepath.Join(dir, shellDir, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, _ := LoadSettings(testEnvGetenv(map[string]string{xdg.ConfigHomeEnv: dir}))
	if s.Unread != nil || s.ToolAllowed("mail.send") || s.NeedsConfirm("mail.list") {
		t.Errorf("%+v, want the shell's rules", s)
	}
}

func TestSettingsThatCannotBeReadAskForEverything(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"broken YAML":                   {"lys-mcp/config.yaml": "mcp: ["},
		"a rule of another type":        {"lys-mcp/config.yaml": "mcp:\n  confirm: {a: b}\n"},
		"a broken overlay":              {"lys-shell/config.yaml": "mcp: {}\n", "lys-shell/runtime.yaml": "mcp:\n  deny: 7\n"},
		"an unknown key of the shell's": {"lys-shell/config.yaml": "mcp:\n  denied: []\n"},
		"a folder in its place":         {"lys-mcp/config.yaml/file": ""},
	} {
		dir := t.TempDir()
		for file, text := range files {
			path := filepath.Join(dir, file)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if s, _ := LoadSettings(testEnvGetenv(map[string]string{xdg.ConfigHomeEnv: dir})); s.Unread == nil || !s.NeedsConfirm("mail.list") {
			t.Errorf("%s: %+v, want every tool to ask", name, s)
		}
	}
	s, _ := LoadSettings(testEnvGetenv(map[string]string{xdg.ConfigHomeEnv: t.TempDir()}))
	if s.Unread != nil || s.NeedsConfirm("mail_list") || !s.NeedsConfirm("mail_send") {
		t.Errorf("without a config: %+v, want the defaults", s)
	}
	if s, _ := LoadSettings(testEnvGetenv(map[string]string{explicitFile: filepath.Join(t.TempDir(), "gone")})); s.Unread == nil || !s.NeedsConfirm("mail.list") {
		t.Errorf("a named config that is missing: %+v", s)
	}
}

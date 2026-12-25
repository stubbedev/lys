// Package e2e holds lys-settings to a real lys-wm: a headless compositor in a
// private runtime directory, its real parser, its real reload, and the real app
// as its client. It runs under `just test`, and so in `just docker check` and CI,
// never from a plain `go test` on a desktop.
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/settings/internal/wmtest"
	"github.com/stubbedev/lys/ui/app"
)

const (
	bound       = wmtest.Bound
	poll        = 50 * time.Millisecond
	settingsApp = "dev.stubbe.lys.settings"
)

type session struct {
	*wmtest.Session
	t    *testing.T
	file *wmconfig.File
}

// openFile is the config of the lys-wm on PATH, which the one of the test's
// session, where there is one, reloads.
func openFile(t *testing.T) *wmconfig.File {
	t.Helper()
	path, err := wmclient.Find(os.Getenv)
	if err != nil && !errors.Is(err, wmclient.ErrNotRunning) {
		t.Fatal(err)
	}
	f, err := wmconfig.Open(os.Getenv, wmconfig.Over(wmclient.New(path)))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func start(t *testing.T) *session {
	t.Helper()
	s := &session{Session: wmtest.Start(t, declared), t: t}
	s.file = openFile(t)
	if s.file.Path() != s.Path {
		t.Fatalf("the file is %s, want %s", s.file.Path(), s.Path)
	}
	return s
}

func (s *session) reducedMotion() bool {
	s.t.Helper()
	out, err := s.Ctl("compositor", "status", "--json")
	if err != nil {
		s.t.Fatal(err)
	}
	var status struct {
		ReducedMotion bool `json:"reduced_motion"`
	}
	if err := json.Unmarshal([]byte(out), &status); err != nil {
		s.t.Fatalf("lysctl compositor status answered %q: %v", out, err)
	}
	return status.ReducedMotion
}

const declared = "# my config\nxwayland:\n  enabled: false # no X here\n"

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (s *session) content() string {
	s.t.Helper()
	return read(s.t, s.Path)
}

func (s *session) overrides() string {
	s.t.Helper()
	return read(s.t, s.file.Runtime())
}

type effectiveKey struct {
	Path   []string `json:"path"`
	Source string   `json:"source"`
	File   string   `json:"file"`
	Line   int      `json:"line"`
	Value  any      `json:"value"`
}

func effective(t *testing.T) []effectiveKey {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	out, err := wmconfig.Exec(ctx, wmipc.Program, "--effective-config")
	if err != nil {
		t.Fatal(err)
	}
	var info struct {
		Keys []effectiveKey `json:"keys"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		t.Fatal(err)
	}
	return info.Keys
}

func jsonValue(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func agreesWithLysWM(t *testing.T, f *wmconfig.File) {
	t.Helper()
	base, exists, err := f.Read()
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		data, err := f.BuiltIn()
		if err != nil {
			t.Fatal(err)
		}
		if base, err = wmconfig.Tree(data); err != nil {
			t.Fatal(err)
		}
	}
	over, err := f.Overrides()
	if err != nil {
		t.Fatal(err)
	}
	merged := wmconfig.Merge(base, over)
	keys := effective(t)
	if len(keys) == 0 {
		t.Fatal("lys-wm reports no keys")
	}
	for _, k := range keys {
		if got := wmconfig.Overridden(over, k.Path); got != (k.Source == "runtime") {
			t.Errorf("%v: lys-wm says %s, this app says overridden %v", k.Path, k.Source, got)
		}
		v, ok := wmconfig.Lookup(merged, k.Path)
		if !ok || jsonValue(t, v) != jsonValue(t, k.Value) {
			t.Errorf("%v: lys-wm reads %s, this app %s", k.Path, jsonValue(t, k.Value), jsonValue(t, v))
		}
	}
}

func source(t *testing.T, path []string) effectiveKey {
	t.Helper()
	for _, k := range effective(t) {
		if slices.Equal(k.Path, path) {
			return k
		}
	}
	return effectiveKey{}
}

var motion = []string{"animations", "reduced_motion"}

func TestAChangeReachesTheRunningCompositorAndARefusedOneDoesNot(t *testing.T) {
	s := start(t)
	if got := s.reducedMotion(); got {
		t.Fatalf("at the start: %t", got)
	}

	applied, err := s.file.Apply([]wmconfig.Edit{{Path: motion, Value: true}})
	if err != nil || applied.Reload != wmconfig.Reloaded {
		t.Fatalf("%+v, %v", applied, err)
	}
	if got := s.reducedMotion(); !got {
		t.Fatalf("the running lys-wm did not take the change: %t", got)
	}
	if got := s.overrides(); got != "animations:\n  reduced_motion: true\n" {
		t.Fatalf("%q", got)
	}
	if got := s.content(); got != declared {
		t.Fatalf("the config changed: %q", got)
	}
	if k := source(t, motion); k.Source != "runtime" || k.File != s.file.Runtime() || k.Value != true {
		t.Fatalf("lys-wm does not read the override: %+v", k)
	}
	if k := source(t, []string{"xwayland", "enabled"}); k.Source != "config" || k.File != s.Path {
		t.Fatalf("%+v", k)
	}
	agreesWithLysWM(t, s.file)

	before := s.overrides()
	_, err = s.file.Apply([]wmconfig.Edit{{Path: []string{"gaps", "inner"}, Value: -1}})
	var rejected *wmconfig.RejectedError
	if !errors.As(err, &rejected) {
		t.Fatalf("lys-wm's parser did not refuse it: %v", err)
	}
	if !strings.Contains(err.Error(), s.file.Runtime()) || !strings.Contains(err.Error(), "gaps.inner") {
		t.Fatalf("the refusal does not name the file and key: %v", err)
	}
	if s.overrides() != before {
		t.Fatal("a refused change reached the file")
	}
	if got := s.reducedMotion(); !got {
		t.Fatalf("after a refusal: %t", got)
	}

	_, err = s.file.Apply([]wmconfig.Edit{{Path: []string{"no_such_key"}, Value: 1}})
	if !errors.As(err, &rejected) {
		t.Fatalf("an unknown key was not refused: %v", err)
	}

	if _, err := s.file.Apply([]wmconfig.Edit{{Path: motion, Unset: true}}); err != nil {
		t.Fatal(err)
	}
	if got := s.reducedMotion(); got {
		t.Fatalf("after removing the override: %t", got)
	}
	if k := source(t, motion); k.Source != "" {
		t.Fatalf("a reset key still comes from %+v", k)
	}

	if _, err := s.file.Apply([]wmconfig.Edit{{Path: motion, Value: true}, {Path: []string{"gaps", "inner"}, Value: 4}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.file.ResetAll(); err != nil {
		t.Fatal(err)
	}
	if got := s.reducedMotion(); got {
		t.Fatalf("after a reset of everything: %t", got)
	}
	agreesWithLysWM(t, s.file)

	s.Stop()
	applied, err = s.file.Apply([]wmconfig.Edit{{Path: motion, Value: true}})
	if err != nil || applied.Reload != wmconfig.NotRunning {
		t.Fatalf("with lys-wm gone: %+v, %v", applied, err)
	}
	if !strings.Contains(s.overrides(), "reduced_motion: true") {
		t.Fatal("the change did not reach the file for the next lys-wm")
	}
}

func TestAHomeManagerLinkTakesChangesAsOverridesAndStays(t *testing.T) {
	s := start(t)
	store := filepath.Join(filepath.Dir(s.Path), "..", "store-config.yaml")
	if err := os.WriteFile(store, []byte(s.content()), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(s.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(store, s.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := s.file.Apply([]wmconfig.Edit{{Path: motion, Value: true}}); err != nil {
		t.Fatal(err)
	}
	if got := s.reducedMotion(); !got {
		t.Fatalf("%t", got)
	}
	if target, err := os.Readlink(s.Path); err != nil || target != store {
		t.Fatalf("the link moved: %q, %v", target, err)
	}
	if got := read(t, store); got != declared {
		t.Fatalf("%q", got)
	}
	agreesWithLysWM(t, s.file)
}

func TestTheBuiltInConfigAndSchemaAreWhatThisAppExpects(t *testing.T) {
	wmtest.Need(t)
	wmtest.Private(t)
	f := openFile(t)
	schema, err := f.Schema()
	if err != nil {
		t.Fatal(err)
	}
	if field, ok := schema.Field([]string{"decoration", "shadow", "render_power"}); !ok || field.Kind != wmconfig.Int || field.Min != 1 || field.Max != 4 || !field.HasDefault {
		t.Fatalf("%+v %v", field, ok)
	}
	data, err := f.BuiltIn()
	if err != nil {
		t.Fatal(err)
	}
	tree, err := wmconfig.Tree(data)
	if err != nil {
		t.Fatal(err)
	}
	if binds, ok := tree["binds"].([]any); !ok || len(binds) == 0 {
		t.Fatalf("no binds: %v", tree["binds"])
	}
	if _, err := f.Apply([]wmconfig.Edit{{Path: []string{"xwayland", "enabled"}, Value: false}}); err != nil {
		t.Fatal(err)
	}
	if _, exists, err := f.Read(); err != nil || exists {
		t.Fatalf("a first change made a config: %v %v", exists, err)
	}
	if got := read(t, f.Runtime()); got != "xwayland:\n  enabled: false\n" {
		t.Fatalf("%q", got)
	}
	if k := source(t, []string{"binds"}); k.Source != "built-in" {
		t.Fatalf("a first change lost the built-in binds: %+v", k)
	}
	agreesWithLysWM(t, f)
}

func buildApp(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), settingspage.Program)
	out, err := exec.Command("go", "build", "-tags", "lysdebug", "-o", bin, "github.com/stubbedev/lys/settings/cmd/lys-settings").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return bin
}

func TestTheAppOpensOnALysWMPageAsAClientOfLysWM(t *testing.T) {
	s := start(t)
	bin := buildApp(t)

	s.Display()

	out, err := exec.Command(bin, settingspage.ListFlag).Output()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := settingspage.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range pages {
		found = found || p.ID == "wm-keyboard"
	}
	if !found {
		t.Fatalf("the launcher would not see the lys-wm pages: %+v", pages)
	}

	if out, err := exec.Command(bin, settingspage.PageFlag, "wm-no-such-page").CombinedOutput(); err == nil || !strings.Contains(string(out), "no page") {
		t.Fatalf("a page that does not exist: %v, %s", err, out)
	}

	var appLog bytes.Buffer
	app := exec.Command(bin, settingspage.PageFlag, "wm-keyboard")
	app.Stdout, app.Stderr = &appLog, &appLog
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_ = app.Wait()
		if t.Failed() {
			t.Logf("the app said:\n%s", appLog.String())
		}
	})
	waittest.UntilSlow(t, func() bool {
		windows, err := s.Ctl("window", "list", "--json")
		return err == nil && strings.Contains(windows, settingsApp)
	}, "settings window")
}

func (s *session) settingsWindows() int {
	s.t.Helper()
	out, err := s.Ctl("window", "list", "--json")
	if err != nil {
		s.t.Fatal(err)
	}
	return strings.Count(out, settingsApp)
}

func (s *session) launch(t *testing.T, bin string, args ...string) {
	t.Helper()
	var appLog bytes.Buffer
	app := exec.Command(bin, args...)
	app.Env = append(os.Environ(), debug.Env+"=input,settings")
	app.Stdout, app.Stderr = &appLog, &appLog
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_ = app.Wait()
		if t.Failed() {
			t.Logf("the app said:\n%s", appLog.String())
		}
	})
}

func press(t *testing.T, key string) {
	t.Helper()
	if out, err := exec.Command("wtype", "-k", key).CombinedOutput(); err != nil {
		t.Fatalf("wtype -k %s: %v\n%s", key, err, out)
	}
}

func TestASettingLinkOpensItsPageWithTheControlFocused(t *testing.T) {
	s := start(t)
	if _, err := exec.LookPath("wtype"); err != nil {
		t.Fatalf("the dev shell provides wtype: %v", err)
	}
	bin := buildApp(t)
	s.Display()

	out, err := exec.Command(bin, settingspage.SettingFlag, "does.not.exist").CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 || !strings.Contains(string(out), `"does.not.exist"`) {
		t.Fatalf("an unknown setting: %v, %s", err, out)
	}

	s.launch(t, bin, settingspage.SettingFlag, "input.touchpad.natural_scroll")
	waittest.UntilSlow(t, func() bool { return s.settingsWindows() == 1 }, "settings window")
	s.chooseOn(t, bin, "input.touchpad.natural_scroll", "natural_scroll: true")
}

func TestASettingLinkMovesTheRunningWindowWithoutASecond(t *testing.T) {
	s := start(t)
	if _, err := exec.LookPath("wtype"); err != nil {
		t.Fatalf("the dev shell provides wtype: %v", err)
	}
	bin := buildApp(t)
	s.Display()

	s.launch(t, bin, settingspage.PageFlag, "wm-windows")
	waittest.UntilSlow(t, func() bool { return s.settingsWindows() == 1 }, "settings window")
	forward(t, bin, "wm:input.touchpad.tap")
	if n := s.settingsWindows(); n != 1 {
		t.Fatalf("%d settings windows after a forwarded launch", n)
	}
	s.chooseOn(t, bin, "wm:input.touchpad.tap", "tap: true")
	if n := s.settingsWindows(); n != 1 {
		t.Fatalf("%d settings windows", n)
	}
}

const settle = 3 * time.Second

// forward launches bin on setting while the window runs, which hands the
// link to that window and exits.
func forward(t *testing.T, bin, setting string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	if out, err := exec.CommandContext(ctx, bin, settingspage.SettingFlag, setting).CombinedOutput(); err != nil {
		t.Fatalf("the forwarded launch of %s: %v\n%s", setting, err, out)
	}
}

// chooseOn picks On in the segments of an on/off setting with no
// default, which read Inherit, On, Off with Inherit picked: the setting's
// link focuses the segments and Right picks On. Each try waits for lys-wm
// to give the settings window the keys, then follows the link again, so a
// Right that reached the window before the forwarded link did starts over
// from the same focus. A failure names the window lys-wm last had focused
// and the file's last content; the app's log shows what it focused.
func (s *session) chooseOn(t *testing.T, bin, setting, want string) {
	t.Helper()
	var saw string
	defer func() {
		if t.Failed() {
			t.Logf("the last try saw: %s", saw)
		}
	}()
	written := func() bool {
		data, err := os.ReadFile(s.file.Runtime())
		saw = fmt.Sprintf("active window %+v, %s holding %q (%v)", s.active(), s.file.Runtime(), data, err)
		return err == nil && strings.Contains(string(data), want)
	}
	waittest.UntilSlow(t, func() bool {
		if !within(s.keyed) {
			saw = fmt.Sprintf("active window %+v", s.active())
			return false
		}
		press(t, "Escape")
		forward(t, bin, setting)
		press(t, "Right")
		return within(written)
	}, "the focused control's segments choosing On, writing "+want)
}

type activeWindow struct {
	AppID    string `json:"app_id"`
	Focused  bool   `json:"focused"`
	Inhibits bool   `json:"inhibits_shortcuts"`
	Err      error  `json:"-"`
}

func (s *session) active() activeWindow {
	out, err := s.Ctl("window", "show", "--json")
	if err != nil {
		return activeWindow{Err: err}
	}
	var w activeWindow
	if err := json.Unmarshal([]byte(out), &w); err != nil {
		return activeWindow{Err: fmt.Errorf("lysctl window show answered %q: %w", out, err)}
	}
	return w
}

func (s *session) keyed() bool {
	w := s.active()
	return w.AppID == settingsApp && w.Focused
}

func (s *session) inhibiting() bool {
	w := s.active()
	return w.AppID == settingsApp && w.Inhibits
}

func within(ok func() bool) bool {
	deadline := time.Now().Add(settle)
	for !ok() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(poll)
	}
	return true
}

func TestTheShortcutRecorderHoldsLysWMsBindsOffAndWritesTheChord(t *testing.T) {
	s := start(t)
	if _, err := exec.LookPath("wtype"); err != nil {
		t.Fatalf("the dev shell provides wtype: %v", err)
	}
	if _, err := s.file.Apply([]wmconfig.Edit{{Path: []string{"binds"}, Value: []any{map[string]any{"chord": "SUPER + SHIFT + K", "action": "kill"}}}}); err != nil {
		t.Fatal(err)
	}
	bin := buildApp(t)
	s.Display()
	s.launch(t, bin, settingspage.PageFlag, "wm-keyboard")
	waittest.UntilSlow(t, func() bool { return s.settingsWindows() == 1 }, "settings window")
	waittest.UntilSlow(t, func() bool {
		for _, args := range [][]string{{settingspage.PageFlag, "wm-keyboard"}, {settingspage.SettingFlag, "wm:binds"}} {
			if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %v\n%s", args, err, out)
			}
		}
		time.Sleep(settle / 6)
		for _, key := range []string{"Tab", "Tab", "space", "Tab", "Tab", "Tab", "space"} {
			press(t, key)
		}
		if within(s.inhibiting) {
			return true
		}
		press(t, "Escape")
		return false
	}, "the bind's recorder recording, with lys-wm's shortcuts inhibited")
	if out, err := exec.Command("wtype", "-M", "logo", "-M", "shift", "-k", "j", "-m", "shift", "-m", "logo").CombinedOutput(); err != nil {
		t.Fatalf("wtype: %v\n%s", err, out)
	}
	waittest.UntilSlow(t, func() bool {
		return strings.Contains(s.overrides(), "chord: SUPER + SHIFT + J")
	}, "the recorded chord in lys-wm's syntax, taken by lys-wm")
	waittest.UntilSlow(t, func() bool { return !s.inhibiting() }, "the inhibitor dropped once the chord was recorded")
	if problems, err := s.Ctl("compositor", "problems"); err != nil || strings.Contains(problems, "binds") {
		t.Fatalf("lys-wm reports %q, %v", problems, err)
	}
}

func registerShortcut(t *testing.T, appID, id string) <-chan bool {
	t.Helper()
	sess, err := app.Connect()
	if err != nil {
		t.Fatal(err)
	}
	a := app.NewApplication(sess)
	release := a.Hold()
	presses := make(chan bool, 16)
	registered := make(chan error, 1)
	a.Invoke(func() {
		a.RegisterGlobalShortcut(id, appID, "a test shortcut", "", func(pressed bool, _ uint64) { presses <- pressed }, func(_ *app.GlobalShortcut, err error) { registered <- err })
	})
	ran := make(chan error, 1)
	go func() { ran <- a.Run() }()
	t.Cleanup(sess.Close)
	t.Cleanup(func() {
		a.Invoke(release)
		waittest.ForSlow(t, ran, "the shortcut client to stop")
	})
	if err := waittest.ForSlow(t, registered, "an answer to registering "+appID+":"+id); err != nil {
		t.Fatalf("register %s:%s: %v", appID, id, err)
	}
	return presses
}

func TestARecordedAppShortcutPressesWhatTheAppRegistered(t *testing.T) {
	s := start(t)
	if _, err := exec.LookPath("wtype"); err != nil {
		t.Fatalf("the dev shell provides wtype: %v", err)
	}
	state := filepath.Join(os.Getenv("HOME"), "state")
	t.Setenv(xdg.StateHomeEnv, state)
	if err := os.MkdirAll(filepath.Join(state, identity.Name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, identity.Name, "portal-shortcuts.json"), []byte(`{"org.example.Recorder":[{"id":"start","description":"Start recording"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.file.Apply([]wmconfig.Edit{{Path: []string{"binds"}, Value: []any{map[string]any{"chord": "SUPER + SHIFT + K", "action": "kill"}}}, {Path: []string{"submaps"}, Value: nil}}); err != nil {
		t.Fatal(err)
	}
	bin := buildApp(t)
	s.Display()
	presses := registerShortcut(t, "org.example.Recorder", "start")
	s.launch(t, bin, settingspage.PageFlag, "wm-keyboard")
	waittest.UntilSlow(t, func() bool { return s.settingsWindows() == 1 }, "settings window")
	waittest.UntilSlow(t, func() bool {
		for _, args := range [][]string{{settingspage.PageFlag, "wm-keyboard"}, {settingspage.SettingFlag, "wm:binds"}} {
			if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %v\n%s", args, err, out)
			}
		}
		time.Sleep(settle / 6)
		for _, key := range []string{"Tab", "Tab", "Tab", "Tab", "Tab", "Tab", "space"} {
			press(t, key)
		}
		if within(s.inhibiting) {
			return true
		}
		press(t, "Escape")
		return false
	}, "the app shortcut's recorder recording")
	if out, err := exec.Command("wtype", "-M", "logo", "-M", "alt", "-k", "r", "-m", "alt", "-m", "logo").CombinedOutput(); err != nil {
		t.Fatalf("wtype: %v\n%s", err, out)
	}
	waittest.UntilSlow(t, func() bool {
		o := s.overrides()
		return strings.Contains(o, "chord: SUPER + ALT + R") && strings.Contains(o, "action: global org.example.Recorder:start")
	}, "a global bind for the app's shortcut, taken by lys-wm")
	if out, err := s.Ctl("compositor", "dispatch", "global org.example.Recorder:start"); err != nil {
		t.Fatalf("dispatch the bind's action: %v %s", err, out)
	}
	if !waittest.ForSlow(t, presses, "the app's shortcut to be pressed") {
		t.Fatal("the app saw a release before any press")
	}
}

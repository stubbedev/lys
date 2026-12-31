package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/nixstore"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
)

func collectDiags() (DiagnosticSink, func() []Diagnostic) {
	var mu sync.Mutex
	var got []Diagnostic
	return func(d Diagnostic) {
			mu.Lock()
			defer mu.Unlock()
			got = append(got, d)
		}, func() []Diagnostic {
			mu.Lock()
			defer mu.Unlock()
			return append([]Diagnostic(nil), got...)
		}
}

func TestRuntimeLayerOverridesConfig(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", "bar:\n  location: bottom\n")
	writeFile(t, dir, "runtime.yaml", "bar:\n  location: left\n")
	svc := Load(dir, DiscardDiagnostics)
	if got := svc.Config().Bar.Location; got != LocationLeft {
		t.Errorf("runtime > config: location = %q", got)
	}
	cleared, err := svc.ResetByPath("bar.location")
	if err != nil || !cleared {
		t.Fatalf("reset: %v %v", cleared, err)
	}
	if got := svc.Config().Bar.Location; got != LocationBottom {
		t.Errorf("after reset: location = %q, want the config value", got)
	}
	if cleared, _ := svc.ResetByPath("bar.location"); cleared {
		t.Error("second reset: nothing left to clear")
	}
}

func TestSetSavesAndReadsBack(t *testing.T) {
	dir := t.TempDir()
	svc := Load(dir, DiscardDiagnostics)
	if err := svc.SetByPath("bar.padding", ParseCLIValue("0.35")); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetByPath("modules.clock.format", ParseCLIValue("%H:%M")); err != nil {
		t.Fatal(err)
	}
	if err := svc.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "runtime.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	// f32 values widen to f64; tables in field order.
	want := "bar:\n  padding: 0.3499999940395355\nmodules:\n  clock:\n    format: '%H:%M'\n"
	if string(data) != want {
		t.Errorf("runtime.yaml =\n%s\nwant\n%s", data, want)
	}
	reloaded := Load(dir, DiscardDiagnostics)
	if reloaded.Config().Clock.Format.String() != "%H:%M" {
		t.Errorf("reloaded format = %q", reloaded.Config().Clock.Format)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if p := filepath.Join(dir, e.Name()); atomicfile.IsTemporary(svc.RuntimePath(), p) {
			t.Errorf("%s left behind", p)
		}
	}
}

func TestSetRejectsBadValueWithTheRuntimeMessage(t *testing.T) {
	sink, diags := collectDiags()
	svc := Load(t.TempDir(), sink)
	err := svc.SetByPath("bar.location", "sideways")
	var rv *RuntimeValueError
	if !errors.As(err, &rv) || !strings.HasPrefix(err.Error(), "invalid value for 'bar.location': unknown variant `sideways`") {
		t.Fatalf("err = %v", err)
	}
	if d := diags(); len(d) != 1 || d[0].Title != "invalid runtime value" {
		t.Errorf("diagnostics = %+v", d)
	}
	if svc.Config().Bar.Location != LocationTop {
		t.Error("a rejected value must not apply")
	}
}

func TestSetRejectsAPathThatNamesNoField(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	t.Cleanup(svc.Close)
	for _, tc := range []struct {
		path  string
		value any
		named string
	}{
		{"modules.clok.format", "%H:%M", "modules.clok.format"},
		{"bar.nope", true, "bar.nope"},
		{"imports", []any{"other.yaml"}, "imports"},
		{"modules", map[string]any{"clok": map[string]any{"format": "%H"}}, "modules.clok"},
		{"bar", map[string]any{"location": "left", "locaton": "right"}, "bar.locaton"},
		{"modules", map[string]any{"clock": map[string]any{"format": "%H", "fromat": "%M"}, "dashboard": map[string]any{"icon-override": "star"}}, "modules.clock.fromat"},
		{"modules.dashboard", map[string]any{"dropdown-reboot-command": "reboot-now", "icon-overide": "star"}, "modules.dashboard.icon-overide"},
	} {
		err := svc.SetByPath(tc.path, tc.value)
		if want := "config: " + tc.named + " names no config field"; err == nil || err.Error() != want {
			t.Errorf("%s to %v: err = %v, want %q", tc.path, tc.value, err, want)
		}
	}
	if cfg := svc.Config(); cfg.Bar.Location != LocationTop || cfg.Dashboard.IconOverride != "" {
		t.Errorf("a refused section applied location %v and icon %q", cfg.Bar.Location, cfg.Dashboard.IconOverride)
	}
	if doc, err := runtimeDocument(svc.cur.Load().staged); err != nil || len(bytes.TrimSpace(doc)) != 0 {
		t.Errorf("refused paths left runtime overrides %q, %v", doc, err)
	}
	for path, v := range map[string]any{
		"modules.clock.format":           "%H:%M",
		"modules.notification.icon-name": "bell-off",
		"animations.osd":                 map[string]any{"enter": "zoom"},
	} {
		if err := svc.SetByPath(path, v); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
	if cfg := svc.Config(); cfg.Clock.Format.String() != "%H:%M" || cfg.Animations.Osd.Enter == nil || *cfg.Animations.Osd.Enter != AnimationZoom {
		t.Errorf("the known paths did not apply: format %q, osd enter %v", cfg.Clock.Format, cfg.Animations.Osd.Enter)
	}
}

func TestSetRejectsAnUnknownKeyInAValueStruct(t *testing.T) {
	sink, diags := collectDiags()
	svc := Load(t.TempDir(), sink)
	t.Cleanup(svc.Close)
	err := svc.SetByPath("animations.osd", map[string]any{"entr": "fade"})
	var rv *RuntimeValueError
	if !errors.As(err, &rv) || rv.Path != "animations.osd.entr" || !strings.HasPrefix(rv.Err.Error(), "unknown field, expected one of `enter`, `exit`") {
		t.Fatalf("err = %v, want an unknown field at animations.osd.entr", err)
	}
	if d := diags(); len(d) != 1 || d[0].Field("Field") != "animations.osd.entr" {
		t.Errorf("diagnostics = %+v, want one naming animations.osd.entr", d)
	}
	if doc, err := runtimeDocument(svc.cur.Load().staged); err != nil || len(bytes.TrimSpace(doc)) != 0 {
		t.Errorf("a refused table left runtime overrides %q, %v", doc, err)
	}
	if err := svc.SetByPath("animations.osd", map[string]any{"enter": "fade"}); err != nil {
		t.Fatalf("a known key: %v", err)
	}
	if got := svc.Config().Animations.Osd.Enter; got == nil || *got != AnimationFade {
		t.Errorf("osd enter = %v, want fade", got)
	}
}

func TestGetByPath(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	v, err := svc.GetByPath("bar.location")
	if err != nil || v != "top" {
		t.Errorf("bar.location = %v, %v", v, err)
	}
	v, _ = svc.GetByPath("bar.padding")
	if got := FormatGetValue(v); got != "0.3499999940395355" {
		t.Errorf("f32 get = %q", got)
	}
	_, err = svc.GetByPath("bar.nope")
	if err == nil || err.Error() != "invalid config field 'nope' in bar.nope: field not found" {
		t.Errorf("unknown path: %v", err)
	}
}

func TestResetByPathErrors(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	for path, want := range map[string]string{
		"bar":                            "empty path",
		"bar.nope":                       "unknown field 'nope'",
		"bar.location.x":                 "no nested field at 'x'",
		"imports":                        "unknown field 'imports'",
		"modules.notification.icon-name": "",
	} {
		_, err := svc.ResetByPath(path)
		if want == "" {
			if err != nil {
				t.Errorf("%s: alias path: %v", path, err)
			}
			continue
		}
		if err == nil || err.Error() != want {
			t.Errorf("%s: err = %v, want %q", path, err, want)
		}
	}
}

func TestReloadWarnsWhenRuntimeShadowsConfig(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", "bar:\n  location: bottom\n")
	sink, diags := collectDiags()
	svc := Load(dir, sink)
	if err := svc.SetByPath("bar.location", "left"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Save(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "config.yaml", "bar:\n  location: right\n")
	if err := svc.reloadMain(); err != nil {
		t.Fatal(err)
	}
	var warned bool
	for _, d := range diags() {
		if d.Kind == DiagnosticWarning && d.Field("Field") == "bar.location" && d.Hint == "lysctl config reset bar.location" {
			warned = true
		}
	}
	if !warned {
		t.Errorf("no shadow warning in %+v", diags())
	}
	if svc.Config().Bar.Location != LocationLeft {
		t.Error("the runtime override must still win")
	}
	// A broken main file keeps everything.
	writeFile(t, dir, "config.yaml", "bar: [unclosed\n")
	if err := svc.reloadMain(); err == nil {
		t.Error("broken config: want an error")
	}
	if svc.Config().Bar.Location != LocationLeft {
		t.Error("a failed reload must keep the previous config")
	}
}

// Overrides left in a runtime.toml from before the YAML switch are
// reported instead of silently dropped, and the next save writes
// runtime.yaml.
func TestLegacyRuntimeTOMLIsReported(t *testing.T) {
	dir := t.TempDir()
	legacy := writeFile(t, dir, "runtime.toml", "[bar]\nlocation = \"left\"\n")
	if _, err := readRuntime(filepath.Join(dir, "runtime.yaml")); err == nil ||
		!strings.Contains(err.Error(), legacy+" is TOML, which lys-shell no longer reads: convert it to "+filepath.Join(dir, "runtime.yaml")) {
		t.Errorf("legacy runtime.toml: %v", err)
	}
	svc := Load(dir, DiscardDiagnostics)
	if svc.Config().Bar.Location != LocationTop {
		t.Error("the TOML overrides applied")
	}
	if err := svc.SetByPath("bar.location", "right"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Save(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "runtime.yaml")); string(data) != "bar:\n  location: right\n" {
		t.Errorf("runtime.yaml = %q", data)
	}
	if _, err := readRuntime(filepath.Join(dir, "runtime.yaml")); err != nil {
		t.Errorf("with runtime.yaml present the TOML file is irrelevant: %v", err)
	}
}

func TestResetAllRuntime(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "runtime.yaml", "bar:\n  location: left\n")
	svc := Load(dir, DiscardDiagnostics)
	if err := svc.ResetAllRuntime(); err != nil {
		t.Fatal(err)
	}
	if svc.Config().Bar.Location != LocationTop {
		t.Error("overrides survived")
	}
	if _, err := os.Stat(filepath.Join(dir, "runtime.yaml")); err == nil {
		t.Error("runtime.yaml survived")
	}
	if err := svc.ResetAllRuntime(); err != nil {
		t.Errorf("no file: %v", err)
	}
}

func TestWatcherReloadsAfterTheDebounce(t *testing.T) {
	for _, name := range []string{"config", "con*fig[1]{a,b}?"} {
		t.Run(name, func(t *testing.T) { testWatcherReloads(t, filepath.Join(t.TempDir(), name)) })
	}
}

func testWatcherReloads(t *testing.T, dir string) {
	writeFile(t, dir, "config.yaml", "bar:\n  location: bottom\n")
	svc := Load(dir, DiscardDiagnostics)
	if err := svc.startWatcher(noEnv); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	changed := make(chan Location, 4)
	svc.Subscribe(svc.Config(), func(c *Config) { changed <- c.Bar.Location })
	writeFile(t, dir, "config.yaml", "bar:\n  location: left\n")
	if l := waittest.For(t, changed, "a reload after a config write"); l != LocationLeft {
		t.Errorf("reloaded location = %q", l)
	}
	writeFile(t, dir, "runtime.yaml", "bar:\n  location: right\n")
	if l := waittest.For(t, changed, "a reload after a runtime.yaml write"); l != LocationRight {
		t.Errorf("runtime reload = %q", l)
	}
}

// A file is read once its writer closed it, however long it pauses with
// the file half written.
func TestWatcherReloadsAFileOnceItsWriterClosedIt(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", "bar:\n  location: bottom\n")
	svc := Load(dir, DiscardDiagnostics)
	if err := svc.startWatcher(noEnv); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	changed := make(chan Location, 4)
	svc.Subscribe(svc.Config(), func(c *Config) { changed <- c.Bar.Location })
	f, err := os.OpenFile(filepath.Join(dir, "config.yaml"), os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("bar:\n  location: left\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case l := <-changed:
		t.Errorf("a file still being written reloaded location %q", l)
	case <-time.After(3 * debounceDelay):
	}
	if _, err := f.WriteString("  # saved\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if l := waittest.For(t, changed, "a reload once the writer closed the file"); l != LocationLeft {
		t.Errorf("reloaded location = %q", l)
	}
}

// A change in a directory made after the watch started reloads, and a
// batch the kernel lost events from reloads every layer and signals the
// secrets and themes, though it names no path.
func TestWatcherFollowsNewDirectoriesAndReloadsAllOnLostEvents(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", "imports: [nested/more.yaml]\n")
	svc := Load(dir, DiscardDiagnostics)
	if err := svc.startWatcher(noEnv); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	changed := make(chan Location, 4)
	svc.Subscribe(svc.Config(), func(c *Config) { changed <- c.Bar.Location })
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool {
		writeFile(t, filepath.Join(dir, "nested"), "more.yaml", "bar:\n  location: left\n")
		select {
		case l := <-changed:
			return l == LocationLeft
		case <-time.After(maxDebounceDelay):
			return false
		}
	}, "a reload after a write in a directory made after the watch started")

	themes, secrets := make(chan struct{}, 1), make(chan struct{}, 1)
	svc.SubscribeThemes(func() { themes <- struct{}{} })
	svc.SubscribeSecrets(func() { secrets <- struct{}{} })
	writeFile(t, dir, "config.yaml", "bar:\n  location: right\n")
	if err := svc.reloadChanges(changes{}); err != nil {
		t.Fatal(err)
	}
	if got := svc.Config().Bar.Location; got != LocationLeft {
		t.Fatalf("a batch naming nothing reloaded the config: location %q", got)
	}
	if err := svc.reloadChanges(changes{all: true}); err != nil {
		t.Fatal(err)
	}
	if got := svc.Config().Bar.Location; got != LocationRight {
		t.Errorf("a lost batch did not reload the config: location %q", got)
	}
	waittest.For(t, themes, "the themes signalled after a lost batch")
	waittest.For(t, secrets, "the secrets signalled after a lost batch")
}

func TestWatcherReloadsAllAfterEitherWatchLosesEvents(t *testing.T) {
	for _, parent := range []bool{false, true} {
		dir := t.TempDir()
		writeFile(t, dir, "config.yaml", "bar:\n  location: left\n")
		svc := Load(dir, DiscardDiagnostics)
		treeErrs, parentErrs := make(chan error), make(chan error)
		lost := treeErrs
		if parent {
			lost = parentErrs
		}
		w := &watcher{svc: svc, done: make(chan struct{})}
		w.wg.Add(1)
		go w.debounce(nil, treeErrs, nil, parentErrs)
		writeFile(t, dir, "config.yaml", "bar:\n  location: right\n")
		lost <- errors.New("watch broke")
		close(w.done)
		w.wg.Wait()
		if got := svc.Config().Bar.Location; got != LocationLeft {
			t.Fatalf("parent %v: a watch error that lost no events reloaded the config: location %q", parent, got)
		}

		changed := make(chan Location, 1)
		svc.Subscribe(svc.Config(), func(c *Config) { changed <- c.Bar.Location })
		w = &watcher{svc: svc, done: make(chan struct{})}
		w.wg.Add(1)
		go w.debounce(nil, treeErrs, nil, parentErrs)
		lost <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
		if l := waittest.For(t, changed, "a reload after lost events"); l != LocationRight {
			t.Errorf("parent %v: lost events reloaded location %q", parent, l)
		}
		close(w.done)
		w.wg.Wait()
	}
}

func TestDebounceCeiling(t *testing.T) {
	start := time.Unix(0, 0)
	ceiling := start.Add(maxDebounceDelay)
	if got := nextDeadline(start, ceiling); !got.Equal(start.Add(debounceDelay)) {
		t.Errorf("isolated event: %v", got.Sub(start))
	}
	late := start.Add(maxDebounceDelay - 10*time.Millisecond)
	if got := nextDeadline(late, ceiling); !got.Equal(ceiling) {
		t.Errorf("continuous stream: deadline %v past the ceiling", got.Sub(start))
	}
}

func noEnv(string) string { return "" }

func TestIsImmutableStore(t *testing.T) {
	if !isImmutableStore(nixstore.Dir, noEnv) || isImmutableStore(nixstore.Dir+"/abc-source", noEnv) || isImmutableStore("/home/u/.config/lys-shell", noEnv) {
		t.Error("only the store root is immutable")
	}
	other := func(k string) string { return map[string]string{"NIX_STORE_DIR": "/gnu/store"}[k] }
	if !isImmutableStore("/gnu/store", other) || isImmutableStore(nixstore.Dir, other) {
		t.Error("$NIX_STORE_DIR does not name the store")
	}
}

func TestSecrets(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ".env", "LYS_SHELL_TEST_A=one\n# comment\nexport LYS_SHELL_TEST_B=\"two words\"\n")
	writeFile(t, dir, ".api.env", "LYS_SHELL_TEST_C='three' \n")
	writeFile(t, dir, "not.env", "LYS_SHELL_TEST_D=four\n")
	t.Setenv("LYS_SHELL_TEST_A", "preset")
	for _, k := range []string{"LYS_SHELL_TEST_B", "LYS_SHELL_TEST_C", "LYS_SHELL_TEST_D"} {
		_ = os.Unsetenv(k)
		t.Cleanup(func() { _ = os.Unsetenv(k) })
	}
	LoadEnvFiles(dir)
	if got, _ := ResolveSecret("${LYS_SHELL_TEST_A}"); got != "preset" {
		t.Errorf("an existing variable was overridden: %q", got)
	}
	if got, unset := ResolveSecret("${LYS_SHELL_TEST_B}"); unset != "" || got != "two words" {
		t.Errorf("B = %q, %q unset", got, unset)
	}
	if got, unset := ResolveSecret("${LYS_SHELL_TEST_C}"); unset != "" || got != "three" {
		t.Errorf("C = %q, %q unset", got, unset)
	}
	if _, unset := ResolveSecret("${LYS_SHELL_TEST_D}"); unset == "" {
		t.Error("not.env is not a secrets file")
	}
	if got, unset := ResolveSecret("literal"); unset != "" || got != "literal" {
		t.Errorf("literal = %q", got)
	}
	var got string
	if out := logged(t, func() { got, _ = ResolveSecret("$LYS_SHELL_TEST_B") }); got != "two words" || !strings.Contains(out, "deprecated") || strings.Contains(out, "LYS_SHELL_TEST_B") {
		t.Errorf("the former spelling = %q, log %q; want the variable, and a warning without its name", got, out)
	}
	if out := logged(t, func() { got, _ = ResolveSecret("Bearer ${LYS_SHELL_TEST_B}") }); got != "Bearer two words" || out != "" {
		t.Errorf("a variable within a value = %q, log %q", got, out)
	}
	if !isEnvFile("/x/.env") || !isEnvFile("/x/.a.env") || isEnvFile("/x/a.env") {
		t.Error("isEnvFile")
	}
}

// logged runs fn with the standard logger writing to a buffer and
// returns what it logged.
func logged(t *testing.T, fn func()) string {
	t.Helper()
	logs := logtest.Capture(t)
	fn()
	return logs.String()
}

// runtime.yaml exists only once an override was written: without it
// the config loads silently, and deleting it drops the overrides. A
// runtime.yaml that cannot be read or parsed still says so.
func TestMissingRuntimeYAMLIsNoOverrides(t *testing.T) {
	dir := t.TempDir()
	var svc *Service
	if out := logged(t, func() { svc = Load(dir, DiscardDiagnostics) }); out != "" {
		t.Errorf("loading without runtime.yaml logged %q", out)
	}
	if svc.Config().Bar.Location != LocationTop {
		t.Errorf("bar.location = %v without overrides", svc.Config().Bar.Location)
	}

	runtime := writeFile(t, dir, "runtime.yaml", "bar:\n  location: left\n")
	if err := svc.reloadRuntime(); err != nil {
		t.Fatal(err)
	}
	if svc.Config().Bar.Location != LocationLeft {
		t.Fatalf("bar.location = %v after the override", svc.Config().Bar.Location)
	}
	if err := os.Remove(runtime); err != nil {
		t.Fatal(err)
	}
	if err := svc.reloadRuntime(); err != nil {
		t.Fatal(err)
	}
	if svc.Config().Bar.Location != LocationTop {
		t.Errorf("bar.location = %v after runtime.yaml was deleted", svc.Config().Bar.Location)
	}

	for name, write := range map[string]func(string){
		"malformed":  func(p string) { writeFile(t, dir, "runtime.yaml", "bar: [\n") },
		"unreadable": func(p string) { writeFile(t, dir, "runtime.yaml", "bar: {}\n"); _ = os.Chmod(p, 0) },
	} {
		write(runtime)
		if out := logged(t, func() { Load(dir, DiscardDiagnostics) }); !strings.Contains(out, "config: runtime.yaml failed") {
			t.Errorf("%s runtime.yaml logged %q", name, out)
		}
		_ = os.Remove(runtime)
	}
}

func TestAReadByPathWalksTheConfigEncodedOnceAndHandsOutACopy(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	defer svc.Close()
	whole := testbuild.AllocsPerRun(5, func() { widenFloats(encode(svc.Config())) })
	if _, err := svc.GetByPath("bar.location"); err != nil {
		t.Fatal(err)
	}
	if leaf := testbuild.AllocsPerRun(50, func() { _, _ = svc.GetByPath("bar.location") }); leaf*100 > whole {
		t.Fatalf("a leaf read allocates %v, near the %v of encoding the whole config", leaf, whole)
	}
	bar, err := svc.GetByPath("bar")
	if err != nil {
		t.Fatal(err)
	}
	bar.(*table).set("location", "mutated")
	if v, _ := svc.GetByPath("bar.location"); v == "mutated" {
		t.Fatal("a caller's change to a read reached the service")
	}
	if err := svc.SetByPath("bar.location", "bottom"); err != nil {
		t.Fatal(err)
	}
	if v, _ := svc.GetByPath("bar.location"); v != "bottom" {
		t.Fatalf("a read after a change shows %v", v)
	}
}

func TestADefaultByPathWalksTheDefaultsEncodedOnceAndHandsOutACopy(t *testing.T) {
	whole := testbuild.AllocsPerRun(5, func() { widenFloats(encode(Defaults())) })
	if _, err := DefaultValue("bar.location"); err != nil {
		t.Fatal(err)
	}
	if leaf := testbuild.AllocsPerRun(50, func() { _, _ = DefaultValue("bar.location") }); leaf*100 > whole {
		t.Fatalf("a default read allocates %v, near the %v of encoding the defaults", leaf, whole)
	}
	bar, err := DefaultValue("bar")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := DefaultValue("bar.location")
	bar.(*table).set("location", "mutated")
	if v, _ := DefaultValue("bar.location"); v != want {
		t.Fatalf("a caller's change to a default reached the defaults: %v", v)
	}
}

func costService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", "bar:\n  location: bottom\nanimations:\n  osd:\n    enter: fade\n    exit-duration-ms: 120\nlauncher:\n  display-names:\n    drun: apps\n    run: commands\n")
	svc := Load(dir, DiscardDiagnostics)
	t.Cleanup(svc.Close)
	for path, v := range map[string]any{
		"bar.layer":                          "overlay",
		"modules.window-title.icon-mappings": map[string]any{"firefox": "web", "foot": "term"},
		"animations.dropdown":                map[string]any{"enter-duration-ms": int64(90)},
		"modules.notification.icon-name":     "bell",
		"general.font-sans":                  "Sans",
		"styling.palette.bg":                 "#101010",
		"animations.osd":                     map[string]any{"enter": "zoom"},
		"modules.clock.format":               "%H:%M",
		"launcher.display-names":             map[string]any{"drun": "programs"},
		"modules.window-title.format":        "{title}",
	} {
		if err := svc.SetByPath(path, v); err != nil {
			t.Fatalf("set %s: %v", path, err)
		}
	}
	return svc
}

// heldAt is what whole, an encoding with its floats widened, holds at path.
func heldAt(whole any, path string) (any, error) {
	v := whole
	for seg := range strings.SplitSeq(path, ".") {
		next, ok := lookup(v, seg)
		if !ok {
			return nil, &InvalidFieldError{Field: seg, Component: path, Reason: FieldNotFound}
		}
		v = next
	}
	return v, nil
}

func encodedPaths(v any, prefix string, out []string) []string {
	keys, get, ok := tableEntries(v)
	if !ok {
		return out
	}
	for _, k := range keys {
		path := joinPath(prefix, k)
		out = append(out, path, path+".nope")
		out = encodedPaths(get(k), path, out)
	}
	return out
}

func schemaPaths(t reflect.Type, prefix string, out []string) []string {
	for _, f := range fieldsOf(t) {
		path := joinPath(prefix, f.key)
		out = append(out, path)
		if isContainer(f.typ) || f.typ.Implements(valueStructType) {
			out = schemaPaths(f.typ, path, out)
		}
	}
	return out
}

func TestAReadByPathGivesWhatTheWholeEncodingHoldsAtThatPath(t *testing.T) {
	svc := costService(t)
	whole := widenFloats(encode(svc.Config()))
	paths := encodedPaths(whole, "", []string{"", "nope", "bar.", ".bar", "bar..location"})
	paths = schemaPaths(typeOf[Config](), "", paths)
	for _, path := range paths {
		want, wantErr := heldAt(whole, path)
		got, err := svc.GetByPath(path)
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(err, wantErr) {
			t.Errorf("%q: got %#v, %v; the whole encoding holds %#v, %v", path, got, err, want, wantErr)
		}
	}
}

func TestAWriteLeavesTheSnapshotAFullRebuildGives(t *testing.T) {
	svc := costService(t)
	if err := svc.SetByPath("modules.notification.icon-name", "bell-off"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"animations.osd", "animations.dropdown", "bar.exclusive"} {
		if _, err := svc.ResetByPath(path); err != nil {
			t.Fatal(err)
		}
	}
	cur := svc.cur.Load()
	rebuilt := build(cur.tree, toPlain(cur.staged), nil, DiscardDiagnostics)
	if !reflect.DeepEqual(cur.cfg, rebuilt.cfg) {
		t.Error("the snapshot after incremental writes differs from a rebuild of its layers")
	}
	if !reflect.DeepEqual(cur.configSet, rebuilt.configSet) {
		t.Error("the config layer after incremental writes differs from a rebuild of it")
	}
	got, _ := yamlDocument(cur.staged)
	want, _ := yamlDocument(rebuilt.staged)
	if got != want {
		t.Errorf("the runtime layer after a reset is\n%s\na rebuild orders it\n%s", got, want)
	}
}

func TestAWriteCostsTheSameWhateverElseTheConfigHolds(t *testing.T) {
	bare := Load(t.TempDir(), DiscardDiagnostics)
	t.Cleanup(bare.Close)
	full := costService(t)
	write := func(svc *Service) func() {
		var i int
		return func() {
			i++
			if err := svc.SetByPath("bar.exclusive", i%2 == 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	few := testbuild.AllocsPerRun(50, write(bare))
	many := testbuild.AllocsPerRun(50, write(full))
	if many > few+2 {
		t.Fatalf("a write allocates %v beside ten overrides and a config file, %v beside none: it rebuilds what it did not touch", many, few)
	}
	read := func(svc *Service) func() {
		w := write(svc)
		return func() {
			w()
			if _, err := svc.GetByPath("bar.exclusive"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if withRead := testbuild.AllocsPerRun(50, read(full)); withRead > many+2 {
		t.Fatalf("a leaf read after a write allocates %v more: it encodes more than the leaf", withRead-many)
	}
}

func TestSubscribersHearOnlyEffectiveChanges(t *testing.T) {
	svc := costService(t)
	var calls int
	cancel := svc.Subscribe(svc.Config(), func(*Config) { calls++ })
	defer cancel()
	steps := []struct {
		name string
		do   func() error
		fire bool
	}{
		{"set to the value it holds", func() error { return svc.SetByPath("bar.layer", "overlay") }, false},
		{"set a new value", func() error { return svc.SetByPath("bar.layer", "bottom") }, true},
		{"set a map to the one it holds", func() error {
			return svc.SetByPath("modules.window-title.icon-mappings", map[string]any{"foot": "term", "firefox": "web"})
		}, false},
		{"set a value struct field", func() error {
			return svc.SetByPath("animations.osd", map[string]any{"enter": "fade"})
		}, true},
		{"reset to the config value it holds", func() error {
			if err := svc.SetByPath("bar.location", "bottom"); err != nil {
				return err
			}
			_, err := svc.ResetByPath("bar.location")
			return err
		}, false},
		{"reset to a different value", func() error { _, err := svc.ResetByPath("bar.layer"); return err }, true},
		{"reset with nothing to drop", func() error { _, err := svc.ResetByPath("bar.layer"); return err }, false},
		{"session takes reduced motion", func() error { svc.SetSessionReducedMotion(true); return nil }, true},
		{"reset all", svc.ResetAllRuntime, true},
		{"reset all again", svc.ResetAllRuntime, false},
	}
	for _, step := range steps {
		calls = 0
		if err := step.do(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if fired := calls > 0; fired != step.fire {
			t.Errorf("%s: subscribers fired %v, want %v", step.name, fired, step.fire)
		}
	}
}

func TestSaveDoesNoWorkBeyondReadingAndRenderingTheDocument(t *testing.T) {
	svc := costService(t)
	if err := svc.Save(); err != nil {
		t.Fatal(err)
	}
	set := func() {
		if err := svc.SetByPath("bar.layer", "bottom"); err != nil {
			t.Fatal(err)
		}
	}
	allocs := func(work func()) float64 { return testbuild.AllocsPerRun(3, work) }
	render := allocs(func() {
		if _, err := yamlDocumentBytes(widenFloats(svc.cur.Load().staged)); err != nil {
			t.Fatal(err)
		}
	})
	parse := allocs(func() {
		if _, err := readOverlay(svc.RuntimePath()); err != nil {
			t.Fatal(err)
		}
	})
	save := func() {
		if err := svc.Save(); err != nil {
			t.Fatal(err)
		}
	}
	changed := allocs(func() { set(); save() }) - allocs(set)
	if beyond := changed - render - parse; beyond > 20 {
		t.Errorf("Save allocates %v, %v beyond reading and rendering the document, want at most 20: a file nobody else wrote is not built again", changed, beyond)
	}
	if nothing := allocs(save); nothing > parse+12 {
		t.Errorf("Save with nothing unsaved allocates %v, %v of them for reading the file", nothing, parse)
	}
	data, err := os.ReadFile(svc.RuntimePath())
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := svc.RuntimeYAML(); string(data) != want {
		t.Errorf("runtime.yaml =\n%s\nwant\n%s", data, want)
	}
}

func TestSaveNamesTheFileItCouldNotWriteAndKeepsTheOldOne(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes into a read-only directory")
	}
	svc := costService(t)
	if err := svc.Save(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(svc.RuntimePath())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(svc.Dir(), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(svc.Dir(), 0o700) })
	if err := svc.SetByPath("bar.layer", "bottom"); err != nil {
		t.Fatal(err)
	}
	err = svc.Save()
	if err == nil || !strings.HasPrefix(err.Error(), "cannot persist config to '"+svc.RuntimePath()+"': ") || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("save into a read-only directory: %v", err)
	}
	if after, _ := os.ReadFile(svc.RuntimePath()); !bytes.Equal(after, before) {
		t.Errorf("a failed save changed runtime.yaml to\n%s", after)
	}
}

func TestASavesTemporaryReloadsOnlyTheRuntimeLayer(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", "bar:\n  location: bottom\n")
	svc := Load(dir, DiscardDiagnostics)
	t.Cleanup(svc.Close)
	var tmp string
	if err := atomicfile.Write(svc.RuntimePath(), 0o600, func(io.Writer) error {
		entries, err := os.ReadDir(dir)
		for _, e := range entries {
			if p := filepath.Join(dir, e.Name()); atomicfile.IsTemporary(svc.RuntimePath(), p) {
				tmp = p
			}
		}
		return err
	}); err != nil || tmp == "" {
		t.Fatalf("no temporary seen during a write: %v", err)
	}
	writeFile(t, dir, "config.yaml", "bar:\n  location: left\n")
	if err := svc.reloadChanges(changes{paths: map[string]bool{tmp: true}}); err != nil {
		t.Fatal(err)
	}
	if got := svc.Config().Bar.Location; got != LocationBottom {
		t.Errorf("runtime.yaml's temporary reloaded the config file: location %q", got)
	}
	if err := svc.reloadChanges(changes{paths: map[string]bool{filepath.Join(dir, "config.yaml"): true}}); err != nil {
		t.Fatal(err)
	}
	if got := svc.Config().Bar.Location; got != LocationLeft {
		t.Errorf("a config file change did not reload it: location %q", got)
	}
}

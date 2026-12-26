package bar

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/ui/widget"
)

func TestParseCustomOutputPlain(t *testing.T) {
	parsed := parseCustomOutput(" 42\x1b[0m\n")
	if parsed.raw != "42\x1b[0m" || parsed.json != nil || parsed.text != nil {
		t.Errorf("plain = %+v", parsed)
	}
	if got := parsed.templateContext()["output"]; got != "42\x1b[0m" {
		t.Errorf("output var = %q", got)
	}
}

func TestANumberNoFloatHoldsStaysAsWritten(t *testing.T) {
	for written, want := range map[string]any{"3": int64(3), "0.5": 0.5, "1e2": 100.0, "1e999": "1e999"} {
		if got := parseCustomOutput(`{"n":` + written + `}`).templateContext()["n"]; got != want {
			t.Errorf("%s = %T(%v), want %T(%v)", written, got, got, want, want)
		}
	}
}

func TestParseCustomOutputJSON(t *testing.T) {
	parsed := parseCustomOutput(`{"text":"Hello","alt":"muted","percentage":150,"tooltip":"tip","class":"warn","state":"on","n":3,"output":"ignored"}`)
	if *parsed.text != "Hello" || *parsed.alt != "muted" || *parsed.tooltip != "tip" || !slices.Equal(parsed.class, []string{"warn"}) {
		t.Errorf("reserved fields = %+v", parsed)
	}
	if *parsed.percentage != 100 {
		t.Errorf("percentage = %d, want clamped to 100", *parsed.percentage)
	}
	ctx := parsed.templateContext()
	if ctx["state"] != "on" || ctx["n"] != int64(3) {
		t.Errorf("context = %v", ctx)
	}
	// The raw output wins over a JSON "output" field.
	if ctx["output"] == "ignored" {
		t.Error("output var was overwritten by a JSON field")
	}
	if got := parseCustomOutput(`{"class":["a","b"]}`).class; !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("class array = %v", got)
	}
}

// The reserved fields decode together: one of the wrong type
// leaves every one unset, while the JSON still feeds the template.
func TestParseCustomOutputReservedFieldsAreAllOrNothing(t *testing.T) {
	for _, bad := range []string{`{"text":5,"alt":"x"}`, `{"percentage":75.5,"alt":"x"}`, `{"percentage":300,"alt":"x"}`, `{"class":[1],"alt":"x"}`, `{"class":{},"alt":"x"}`} {
		p := parseCustomOutput(bad)
		if p.alt != nil || p.text != nil || p.percentage != nil {
			t.Errorf("%s: reserved fields = %+v, want none", bad, p)
		}
		if p.json == nil {
			t.Errorf("%s: the JSON was dropped", bad)
		}
	}
	// An array is JSON without reserved fields; the context is only
	// the output.
	p := parseCustomOutput(`[1, 2]`)
	if p.json == nil || len(p.templateContext()) != 1 {
		t.Errorf("array = %+v", p)
	}
}

func TestParseCustomOutputBrokenOrHugeJSONFallsBack(t *testing.T) {
	if p := parseCustomOutput("{oops"); p.json != nil || p.raw != "{oops" {
		t.Errorf("broken = %+v", p)
	}
	huge := `{"text":"` + strings.Repeat("x", maxCustomJSONBytes) + `"}`
	if p := parseCustomOutput(huge); p.json != nil || p.text != nil {
		t.Error("JSON over 64 KiB was parsed")
	}
}

func TestFormatCustomLabelTextWins(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	if got := formatCustomLabel(def, parseCustomOutput(`{"text":"override"}`)); got != "override" {
		t.Errorf("= %q, want the text field", got)
	}
	plain := parseCustomOutput("42%")
	if got := formatCustomLabel(def, plain); got != "42%" {
		t.Errorf("= %q, want the raw output", got)
	}
	def.Format = "{{ state | upper }}: {{ output }} {{ n + 1 }}"
	if got := formatCustomLabel(def, parseCustomOutput(`{"state":"on","n":1}`)); got != `ON: {"state":"on","n":1} 2` {
		t.Errorf("= %q, want the rendered template", got)
	}
	def.Format = "{{ missing }}x"
	if got := formatCustomLabel(def, plain); got != "x" {
		t.Errorf("= %q, want undefined to render empty", got)
	}
	def.Format = "{{ missing.attr }}x"
	if got := formatCustomLabel(def, plain); got != "" {
		t.Errorf("= %q, want a failed render to show nothing", got)
	}
}

func TestResolveCustomIconPriority(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	def.IconName = "static"
	names := []string{"low", "mid", "high"}
	icons := map[string]string{"muted": "mute-icon", "default": "default-icon"}
	def.IconNames, def.IconMap = &names, &icons
	for out, want := range map[string]string{
		`{"alt":"muted","percentage":90}`: "mute-icon",
		`{"alt":"other","percentage":0}`:  "low",
		`{"percentage":50}`:               "mid",
		`{"percentage":100}`:              "high",
		`{"alt":"other"}`:                 "default-icon",
	} {
		if got := resolveCustomIcon(def, parseCustomOutput(out)); got != want {
			t.Errorf("%s = %q, want %q", out, got, want)
		}
	}
	def.IconMap = nil
	if got := resolveCustomIcon(def, parseCustomOutput("x")); got != "static" {
		t.Errorf("fallback = %q", got)
	}
}

func TestResolveCustomColorsAndClasses(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	if _, ok := resolveCustomColors(def, parseCustomOutput(`{"alt":"x"}`)); ok {
		t.Error("colors without a color-map")
	}
	red := config.TokenRed.Color()
	blue := config.TokenBlue.Color()
	cm := map[string]config.StateColors{"hot": {LabelColor: &red}, "default": {IconColor: &blue}}
	def.ColorMap = &cm
	hot, _ := resolveCustomColors(def, parseCustomOutput(`{"alt":"hot"}`))
	if *hot.LabelColor != red || *hot.IconColor != def.IconColor {
		t.Errorf("hot = %+v", hot)
	}
	cold, _ := resolveCustomColors(def, parseCustomOutput(`{"alt":"cold"}`))
	if *cold.IconColor != blue || *cold.LabelColor != def.LabelColor {
		t.Errorf("default state = %+v", cold)
	}
	format := "state-{{ alt }} warn"
	def.ClassFormat = &format
	if got := resolveCustomClasses(def, parseCustomOutput(`{"alt":"hot","class":["warn","x"]}`)); !slices.Equal(got, []string{"warn", "x", "state-hot"}) {
		t.Errorf("classes = %v", got)
	}
}

func TestFormatCustomTooltip(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	if _, ok := formatCustomTooltip(def, parseCustomOutput("x")); ok {
		t.Error("a tooltip without tooltip-format or JSON tooltip")
	}
	tf := "out: {{ output }}"
	def.TooltipFormat = &tf
	if tip, ok := formatCustomTooltip(def, parseCustomOutput("x")); !ok || tip != "out: x" {
		t.Errorf("tooltip-format = %q %v", tip, ok)
	}
	if tip, _ := formatCustomTooltip(def, parseCustomOutput(`{"tooltip":"json"}`)); tip != "json" {
		t.Errorf("JSON tooltip = %q", tip)
	}
}

// newTestCustom builds the module without the loop: commands run and
// their output applies through the headless Invoke.
func newTestCustom(t *testing.T, def config.CustomModuleDefinition) *customModule {
	t.Helper()
	ctx := newTestContext(t, config.Defaults())
	ctx.CustomUpdates = newCustomUpdates()
	ctx.gen = newMountGen()
	t.Cleanup(ctx.gen.retire)
	m := onHeadlessLoop(ctx.loop, func() *customModule {
		m := newCustomModule(ctx, def)
		m.icon = widget.NewThemeIcon("x", 16)
		m.btn = newBarButton(ctx, m.icon, "")
		m.life, m.stop = context.WithCancel(ctx.Life())
		ctx.CustomUpdates.register(m)
		return m
	})
	t.Cleanup(m.Stop)
	return m
}

func TestCustomCommandOutputApplies(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	def.Id = "t"
	m := newTestCustom(t, def)
	m.runCommand(`printf '{"text":"hi","class":"c1"}'; exit 3`)
	// A nonzero exit still delivers its output.
	waitForText(t, m.ctx.loop, m.btn.Label(), "hi")
	waitHeadless(t, m.ctx.loop, "the JSON class", func() bool { return m.btn.HasClass("c1") })
	m.runCommand(`printf plain`)
	waitForText(t, m.ctx.loop, m.btn.Label(), "plain")
	waitHeadless(t, m.ctx.loop, "the old class to go", func() bool { return !m.btn.HasClass("c1") })
	// The output outlives the module: a rebuilt one starts from it.
	m.ctx.CustomUpdates.mu.Lock()
	got := m.ctx.CustomUpdates.last[m.def.Id]
	m.ctx.CustomUpdates.mu.Unlock()
	if got != "plain" {
		t.Errorf("remembered = %q", got)
	}
}

func TestACustomCommandThatTimesOutMarksTheButtonFailedUntilTheNextOutput(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	def.Id = "t"
	m := newTestCustom(t, def)
	m.deliver("hi")
	waitForText(t, m.ctx.loop, m.btn.Label(), "hi")
	if onHeadlessLoop(m.ctx.loop, func() bool { return m.btn.HasClass(barview.FailedClass) }) {
		t.Fatal("a module with output shows failed")
	}

	expiring, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	s, ok := m.commandOutput(expiring, "sleep 5")
	if want := shelllocale.T("bar-custom-command-timed-out"); !ok || s.failure != want || s.output != "" {
		t.Fatalf("a timed out command gave %+v (%v), want the failure %q", s, ok, want)
	}
	m.take(s)
	waitHeadless(t, m.ctx.loop, "the failed mark", func() bool { return m.btn.HasClass(barview.FailedClass) })
	label, tip := onHeadlessLoop(m.ctx.loop, m.btn.Label().Text), onHeadlessLoop(m.ctx.loop, m.btn.TooltipText)
	if label != "hi" || !strings.Contains(tip, s.failure) {
		t.Errorf("a failed module shows %q with tooltip %q, want the last output and the failure", label, tip)
	}

	m.take(customSample{output: "hi"})
	waitHeadless(t, m.ctx.loop, "the failed mark to go", func() bool { return !m.btn.HasClass(barview.FailedClass) })
	if tip := onHeadlessLoop(m.ctx.loop, m.btn.TooltipText); strings.Contains(tip, s.failure) {
		t.Errorf("the tooltip %q still says the failure once the command gave output", tip)
	}

	canceled, stop := context.WithCancel(context.Background())
	stop()
	if s, ok := m.commandOutput(canceled, "sleep 5"); ok {
		t.Errorf("a command canceled with its module gave %+v, want nothing", s)
	}
}

func TestAFailedCustomModuleShowsThoughHideIfEmptyHidesItsOutput(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	def.Id = "t"
	def.HideIfEmpty = true
	m := newTestCustom(t, def)
	m.apply("")
	if onHeadlessLoop(m.ctx.loop, m.btn.Visible) {
		t.Fatal("an empty output left the button visible")
	}
	failure := shelllocale.T("bar-custom-command-failed")
	m.take(customSample{failure: failure})
	waitHeadless(t, m.ctx.loop, "the failed button shown", func() bool { return m.btn.Visible() && m.btn.HasClass(barview.FailedClass) })
	if got, want := onHeadlessLoop(m.ctx.loop, m.btn.Label().Text), shelllocale.T("bar-module-failed"); got != want {
		t.Errorf("a failed module without output shows %q, want %q", got, want)
	}
	m.take(customSample{})
	waitHeadless(t, m.ctx.loop, "the empty output hidden again", func() bool { return !m.btn.Visible() && !m.btn.HasClass(barview.FailedClass) })
}

func TestCustomHideIfEmptyHidesTheButton(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	def.HideIfEmpty = true
	m := newTestCustom(t, def)
	m.apply("false")
	if m.btn.Visible() {
		t.Error("false output left the button visible")
	}
	m.apply("1")
	if !m.btn.Visible() {
		t.Error("1 output left the button hidden")
	}
}

func TestCustomOnActionFollowsShellBindingsOnly(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	onAction := "printf done"
	def.OnAction = &onAction
	m := newTestCustom(t, def)
	m.followAction(config.ClickAction{Kind: config.ClickDropdown, Dropdown: "x"}, inputPress)
	time.Sleep(quietWindow)
	if got := onHeadlessLoop(m.ctx.loop, m.btn.Label().Text); got == "done" {
		t.Fatal("a dropdown binding ran on-action")
	}
	m.followAction(config.ClickAction{Kind: config.ClickShell, Command: "true"}, inputScroll)
	m.followAction(config.ClickAction{Kind: config.ClickShell, Command: "true"}, inputScroll)
	waitForText(t, m.ctx.loop, m.btn.Label(), "done")
}

func TestCustomUpdatesReachEveryInstance(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	def.Id = "shared"
	a := newTestCustom(t, def)
	b := newTestCustom(t, def)
	b.ctx.CustomUpdates = a.ctx.CustomUpdates
	a.ctx.CustomUpdates.register(b)
	a.ctx.CustomUpdates.dispatch("shared", "pushed")
	if a.btn.Label().Text() != "pushed" || b.btn.Label().Text() != "pushed" {
		t.Errorf("a = %q, b = %q; both bars show the push", a.btn.Label().Text(), b.btn.Label().Text())
	}
	a.ctx.CustomUpdates.dispatch("other", "nope")
	if a.btn.Label().Text() != "pushed" {
		t.Error("an update for another id applied")
	}
}

func TestShouldHideCustom(t *testing.T) {
	if shouldHideCustom("1", true) {
		t.Error("1 should not hide")
	}
	for _, out := range []string{"", "0", "false", "False"} {
		if !shouldHideCustom(out, true) {
			t.Errorf("%q should hide", out)
		}
	}
	if shouldHideCustom("", false) {
		t.Error("hide-if-empty off must never hide")
	}
}

func TestCustomDefinitionLookup(t *testing.T) {
	cfg := config.Defaults()
	def := config.DefaultsCustomModuleDefinition()
	def.Id = "cpu-temp"
	cmd := "echo 42"
	def.Command = &cmd
	cfg.Custom = []config.CustomModuleDefinition{def}

	got, ok := barview.CustomDefinition("custom-cpu-temp", cfg)
	if !ok || got.Id != "cpu-temp" {
		t.Errorf("lookup = %+v ok=%v", got, ok)
	}
	if _, ok := barview.CustomDefinition(config.ModuleClock, cfg); ok {
		t.Error("plain module names must not match the custom- prefix")
	}
	if _, ok := barview.CustomDefinition("custom-missing", cfg); ok {
		t.Error("unknown id matched")
	}
}

func TestApplyCustomDefinitionsValidates(t *testing.T) {
	path := t.TempDir() + "/config.yaml"
	good := "modules:\n  custom:\n    - id: x\n      command: echo hi\n      interval-ms: 100\n      hide-if-empty: true\n"
	if err := os.WriteFile(path, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if len(c.Custom) != 1 || c.Custom[0].Id != "x" || c.Custom[0].IntervalMs != 100 || !c.Custom[0].HideIfEmpty {
		t.Errorf("custom = %+v", c.Custom)
	}
	for _, bad := range []string{
		"modules:\n  custom:\n    - command: echo hi\n",
		"modules:\n  custom:\n    - id: a\n      mode: stream\n",
		"modules:\n  custom:\n    - id: a\n      interval-ms: -5\n",
		"modules:\n  custom:\n    - id: a\n      label-max-length: -1\n",
	} {
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadFile(path); err == nil {
			t.Errorf("%q: want a load error", bad)
		}
	}
}

func TestCustomLabelMaxLengthCapsTheButton(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	def.LabelMaxLength = 3
	parsed := parseCustomOutput("abcdef")
	if got := formatCustomLabel(def, parsed); got != "abcdef" {
		t.Errorf("label text = %q, want it whole (the button caps the width)", got)
	}
	if got := def.Button().LabelMaxLength; got != 3 {
		t.Errorf("button label-max-length = %d, want the definition's 3", got)
	}
}

// A watch command's script stops whole with its module: the children
// it started run while the module does and stop when it goes, so a bar
// rebuild leaves no watcher behind.
func TestCustomWatchStopsItsScriptWithTheModule(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child")
	def := config.DefaultsCustomModuleDefinition()
	def.Id = "w"
	m := newTestCustom(t, def)
	go m.supervise(m.life, "sleep 30 & echo $! > "+pidFile+"; wait", m.take)
	var child int
	waitHeadless(t, m.ctx.loop, "the script's child", func() bool {
		data, _ := os.ReadFile(pidFile)
		child, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		return child > 0
	})
	t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })
	running := func() bool {
		stat, err := os.ReadFile(kernfs.Proc + "/" + strconv.Itoa(child) + "/stat")
		return err == nil && !strings.Contains(string(stat), ") Z ")
	}
	if !running() {
		t.Fatal("the watch script's child is not running while the module is")
	}
	m.Stop()
	waitHeadless(t, m.ctx.loop, "the script's child to stop with the module", func() bool { return !running() })
}

func TestCustomIdenticalOutputCausesNoDamage(t *testing.T) {
	def := config.DefaultsCustomModuleDefinition()
	def.Id = "t"
	m := newTestCustom(t, def)
	root := widget.NewBox(widget.Row, 0, 0)
	root.Append(m.btn, false)
	widget.SizeWithin(root, widget.Size{W: 400, H: 40})
	line := `{"text":"hi","class":"c1"}`
	m.deliver(line)
	waitForText(t, m.ctx.loop, m.btn.Label(), "hi")
	onHeadlessLoop(m.ctx.loop, func() bool {
		widget.CollectDamage(root)
		return true
	})
	onHeadlessLoop(m.ctx.loop, func() bool {
		m.apply(line)
		return true
	})
	m.deliver(line)
	if onHeadlessLoop(m.ctx.loop, func() bool { _, damaged := widget.CollectDamage(root); return damaged }) {
		t.Error("an identical line damaged the bar")
	}
}

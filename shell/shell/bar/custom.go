package bar

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/ui/widget"
)

// Custom module limits.
const (
	customScrollWait   = 50 * time.Millisecond
	maxCustomJSONBytes = 64 * 1024
)

// parsedOutput is the trimmed raw output,
// the reserved JSON fields, and the JSON itself for the template.
type parsedOutput struct {
	raw        string
	text       *string
	alt        *string
	percentage *int
	tooltip    *string
	class      []string
	json       any
}

// parseCustomOutput parses output starting with "{" or "[" (at most
// 64 KiB) that is valid JSON; anything else is raw text. The reserved
// fields decode all together, so one of the wrong type (a non-string text, a fractional percentage)
// leaves them all unset.
func parseCustomOutput(out string) parsedOutput {
	trimmed := strings.TrimSpace(out)
	p := parsedOutput{raw: trimmed}
	if !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") || len(trimmed) > maxCustomJSONBytes {
		return p
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil || dec.More() {
		return p
	}
	p.json = jsonValue(doc)
	if m, ok := p.json.(map[string]any); ok {
		applyReserved(&p, m)
	}
	return p
}

// applyReserved decodes the reserved fields: all fields or none.
func applyReserved(p *parsedOutput, m map[string]any) {
	var r parsedOutput
	optString := func(key string) (*string, bool) {
		switch v := m[key].(type) {
		case nil:
			return nil, true
		case string:
			return &v, true
		}
		return nil, false
	}
	var ok bool
	if r.text, ok = optString("text"); !ok {
		return
	}
	if r.alt, ok = optString("alt"); !ok {
		return
	}
	if r.tooltip, ok = optString("tooltip"); !ok {
		return
	}
	switch v := m["percentage"].(type) {
	case nil:
	case int64:
		if v < 0 || v > 255 {
			return
		}
		pct := int(min(v, 100))
		r.percentage = &pct
	default:
		return
	}
	switch v := m["class"].(type) {
	case nil:
	case string:
		r.class = []string{v}
	case []any:
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return
			}
			r.class = append(r.class, s)
		}
	default:
		return
	}
	p.text, p.alt, p.tooltip, p.percentage, p.class = r.text, r.alt, r.tooltip, r.percentage, r.class
}

// jsonValue maps decoded JSON onto template values: numbers become
// integers when they have no fraction or exponent and are in range, else
// floats; one no float holds stays as written.
func jsonValue(v any) any {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	case map[string]any:
		for k, item := range x {
			x[k] = jsonValue(item)
		}
	case []any:
		for i, item := range x {
			x[i] = jsonValue(item)
		}
	}
	return v
}

// templateContext merges the JSON object's fields with the raw output
// as "output".
func (p parsedOutput) templateContext() map[string]any {
	ctx := map[string]any{}
	if m, ok := p.json.(map[string]any); ok {
		maps.Copy(ctx, m)
	}
	ctx["output"] = p.raw
	return ctx
}

func renderCustom(format string, p parsedOutput) string {
	return jinja.RenderOr(format, p.templateContext())
}

// formatCustomLabel is the JSON text wins over the
// rendered format.
func formatCustomLabel(def config.CustomModuleDefinition, p parsedOutput) string {
	if p.text != nil {
		return *p.text
	}
	return renderCustom(def.Format, p)
}

// formatCustomTooltip is the JSON tooltip, else the
// rendered tooltip-format, else none.
func formatCustomTooltip(def config.CustomModuleDefinition, p parsedOutput) (string, bool) {
	if p.tooltip != nil {
		return *p.tooltip, true
	}
	if def.TooltipFormat == nil {
		return "", false
	}
	return renderCustom(*def.TooltipFormat, p), true
}

// resolveCustomIcon: icon-map[alt], then icon-names by
// percentage, then icon-map["default"], then icon-name.
func resolveCustomIcon(def config.CustomModuleDefinition, p parsedOutput) string {
	if def.IconMap != nil && p.alt != nil {
		if icon, ok := (*def.IconMap)[*p.alt]; ok {
			return icon
		}
	}
	if def.IconNames != nil && len(*def.IconNames) > 0 && p.percentage != nil {
		names := *def.IconNames
		if i := *p.percentage * len(names) / 101; i < len(names) {
			return names[i]
		}
	}
	if def.IconMap != nil {
		if icon, ok := (*def.IconMap)["default"]; ok {
			return icon
		}
	}
	return def.IconName
}

// resolveCustomColors is the color-map state for alt
// (else "default"), each unset color falling back to the static one.
// Nothing without a color-map.
func resolveCustomColors(def config.CustomModuleDefinition, p parsedOutput) (config.ThresholdColors, bool) {
	if def.ColorMap == nil {
		return config.ThresholdColors{}, false
	}
	state, ok := config.StateColors{}, false
	if p.alt != nil {
		state, ok = (*def.ColorMap)[*p.alt]
	}
	if !ok {
		state = (*def.ColorMap)["default"]
	}
	pick := func(sel *config.ColorValue, fallback config.ColorValue) *config.ColorValue {
		if sel != nil {
			return sel
		}
		return &fallback
	}
	return config.ThresholdColors{
		IconColor:     pick(state.IconColor, def.IconColor),
		IconBgColor:   pick(state.IconBgColor, def.IconBgColor),
		LabelColor:    pick(state.LabelColor, def.LabelColor),
		ButtonBgColor: pick(state.ButtonBgColor, def.ButtonBgColor),
		BorderColor:   pick(state.BorderColor, def.BorderColor),
	}, true
}

// resolveCustomClasses is the JSON classes, then the
// rendered class-format split on whitespace, without repeats.
func resolveCustomClasses(def config.CustomModuleDefinition, p parsedOutput) []string {
	classes := slices.Clone(p.class)
	if def.ClassFormat != nil {
		for c := range strings.FieldsSeq(renderCustom(*def.ClassFormat, p)) {
			if !slices.Contains(classes, c) {
				classes = append(classes, c)
			}
		}
	}
	return classes
}

// shouldHideCustom reports whether empty, "0", or "false"
// (any case) hides the module when hide-if-empty is set.
func shouldHideCustom(output string, hideIfEmpty bool) bool {
	if !hideIfEmpty {
		return false
	}
	return output == "" || output == "0" || strings.EqualFold(output, "false")
}

// customUpdates routes the outputs pushed through Widget1 to every module
// with the target id (one per bar) and
// keeps each id's last output, so a module rebuilt by a reload, or one
// whose bar was hidden, starts from it.
type customUpdates struct {
	mu      sync.Mutex
	modules map[string][]*customModule
	last    map[string]string
}

func newCustomUpdates() *customUpdates {
	return &customUpdates{modules: map[string][]*customModule{}, last: map[string]string{}}
}

func (c *customUpdates) register(m *customModule) (last string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.modules[m.def.Id] = append(c.modules[m.def.Id], m)
	last, ok = c.last[m.def.Id]
	return last, ok
}

func (c *customUpdates) unregister(m *customModule) {
	c.mu.Lock()
	c.modules[m.def.Id] = slices.DeleteFunc(c.modules[m.def.Id], func(x *customModule) bool { return x == m })
	c.mu.Unlock()
}

func (c *customUpdates) remember(id, output string) {
	c.mu.Lock()
	c.last[id] = output
	c.mu.Unlock()
}

// dispatch applies one push to every module with the id, now and as they
// are built.
func (c *customUpdates) dispatch(id, output string) {
	c.remember(id, output)
	c.mu.Lock()
	targets := slices.Clone(c.modules[id])
	c.mu.Unlock()
	for _, m := range targets {
		m.deliver(output)
	}
}

// customModule is one [[modules.custom]] definition on a bar.
type customModule struct {
	ctx  ModuleContext
	def  config.CustomModuleDefinition
	btn  *barButton
	icon *widget.Icon

	life    context.Context
	stop    context.CancelFunc
	mu      sync.Mutex
	command context.CancelFunc // the in-flight command (poll or on-action)
	scroll  *time.Timer        // the on-action scroll debounce
	classes []string

	views   *feed.Latest[customView]
	lastRaw string
	hasRaw  bool
	failing bool
}

// customSample is one run of the module's command: its output, or the
// failure that left it none.
type customSample struct {
	output  string
	failure string
}

// newCustomByID resolves the definition behind a "custom-<id>" layout
// entry.
func newCustomByID(ctx ModuleContext, id string) (Module, error) {
	def, ok := ctx.Config.CustomByID(id)
	if !ok {
		return nil, errors.New("custom: no definition with id " + id)
	}
	return newCustom(ctx, def)
}

func newCustomModule(ctx ModuleContext, def config.CustomModuleDefinition) *customModule {
	m := &customModule{ctx: ctx, def: def}
	m.views = feed.NewLatest(ctx.Invoke, m.show)
	return m
}

func newCustom(ctx ModuleContext, def config.CustomModuleDefinition) (Module, error) {
	if ctx.App == nil {
		return nil, errors.New("custom: requires the application loop")
	}
	m := newCustomModule(ctx, def)
	m.icon = barview.Icon(def.Icon())
	m.btn = newBarButton(ctx, m.icon, formatCustomLabel(def, parsedOutput{}))
	m.life, m.stop = context.WithCancel(ctx.Life())
	initial := ""
	if ctx.CustomUpdates != nil {
		if last, ok := ctx.CustomUpdates.register(m); ok {
			initial = last
		}
	}
	go m.deliver(initial)
	if def.Command != nil {
		if err := m.followCommand(*def.Command); err != nil {
			m.stop()
			return nil, fmt.Errorf("custom %s: %w", def.Id, err)
		}
	}
	return m, nil
}

// followCommand shares the definition's command across the bars: a watch
// command's lines, or its output at the start and on the interval.
func (m *customModule) followCommand(command string) error {
	spec := samplerSpec[customSample]{
		key:  configKey(config.CustomModule(m.def.Id), m.ctx.Config),
		same: func(a, b customSample) bool { return a == b },
	}
	if m.def.Mode == config.ExecutionModeWatch {
		var latest atomic.Pointer[customSample]
		spec.source = func(life context.Context, spawn func(func()), fire func(), _ func(time.Duration) time.Duration) error {
			spawn(func() {
				m.supervise(life, command, func(s customSample) {
					latest.Store(&s)
					fire()
				})
			})
			return nil
		}
		spec.sample = func() (customSample, bool) {
			s := latest.Load()
			if s == nil {
				return customSample{}, false
			}
			return *s, true
		}
	} else {
		var running context.Context
		spec.sample = func() (customSample, bool) { return m.commandOutput(running, command) }
		grid := pollGrid(intconv.Duration(m.def.IntervalMs, time.Millisecond), m.ctx.Clock.Now)
		spec.source = func(life context.Context, spawn func(func()), fire func(), pace func(time.Duration) time.Duration) error {
			running = life
			if m.def.IntervalMs > 0 {
				return grid(life, spawn, fire, pace)
			}
			spawn(fire)
			return nil
		}
	}
	return joinSampler(m.life, m.ctx.Polls, spec, m.take)
}

// runCommand is the command through sh -c, replacing any
// command still in flight.
func (m *customModule) runCommand(command string) {
	ctx, cancel := context.WithCancel(m.life)
	m.mu.Lock()
	if m.command != nil {
		m.command()
	}
	m.command = cancel
	m.mu.Unlock()
	go func() {
		defer cancel()
		if s, ok := m.commandOutput(ctx, command); ok {
			m.take(s)
		}
	}()
}

// commandOutput runs the command within config.CustomCommandTimeout; its trimmed stdout is
// the module's output, and a command that could not run or timed out
// gives its failure instead. One canceled with parent gives nothing.
func (m *customModule) commandOutput(parent context.Context, command string) (customSample, bool) {
	ctx, cancel := context.WithTimeout(parent, config.CustomCommandTimeout)
	defer cancel()
	cmd := spawn.Owned(ctx, command)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return m.failed(shelllocale.T("bar-custom-command-timed-out"), fmt.Errorf("timed out after %s", config.CustomCommandTimeout)), true
		case ctx.Err() != nil:
			return customSample{}, false
		case !exitedWithOutput(err):
			return m.failed(shelllocale.T("bar-custom-command-failed"), err), true
		}
	}
	return customSample{output: strings.TrimSpace(strings.ToValidUTF8(out.String(), "�"))}, true
}

// failed logs err as the command's failure and is the sample showing
// message.
func (m *customModule) failed(message string, err error) customSample {
	log.Printf("custom %s: command: %v", m.def.Id, err)
	return customSample{failure: message}
}

// exitedWithOutput reports a command that ran and exited nonzero: its
// stdout still counts.
func exitedWithOutput(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit)
}

// supervise: each stdout line of the running
// command is an output; on exit the restart policy decides, after
// restart-interval-ms, whether it runs again.
func (m *customModule) supervise(ctx context.Context, command string, sample func(customSample)) {
	delay := intconv.Duration(m.def.RestartIntervalMs, time.Millisecond)
	for {
		exitErr, ran := m.watchOnce(ctx, command, sample)
		if !ran || ctx.Err() != nil {
			return
		}
		switch m.def.RestartPolicy {
		case config.RestartPolicyOnExit:
		case config.RestartPolicyOnFailure:
			if exitErr == nil {
				return
			}
		default:
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

// watchOnce runs the command once, streaming its lines as outputs; ran is
// false when it could not start, which it hands sample as the failure.
func (m *customModule) watchOnce(ctx context.Context, command string, sample func(customSample)) (exitErr error, ran bool) {
	cmd := spawn.Owned(ctx, command)
	stdout, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		if ctx.Err() == nil {
			sample(m.failed(shelllocale.T("bar-custom-command-failed"), fmt.Errorf("start watch command: %w", err)))
		}
		return nil, false
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	for scanner.Scan() {
		sample(customSample{output: scanner.Text()})
	}
	return cmd.Wait(), true
}

// followAction is the on-action hook: after a shell
// binding, the on-action command runs and its output applies; scrolls
// debounce it by 50ms.
func (m *customModule) followAction(action config.ClickAction, input bindingInput) {
	if action.Kind != config.ClickShell || m.def.OnAction == nil {
		return
	}
	onAction := *m.def.OnAction
	if input == inputPress {
		m.runCommand(onAction)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.scroll != nil {
		m.scroll.Stop()
	}
	m.scroll = time.AfterFunc(customScrollWait, func() {
		if m.life.Err() == nil {
			m.runCommand(onAction)
		}
	})
}

// take shows one run of the command: its output, or its failure.
func (m *customModule) take(s customSample) {
	if s.failure != "" {
		m.fail(s.failure)
		return
	}
	m.deliver(s.output)
}

// deliver takes one output on the producing goroutine: an output equal to the
// last shown costs a compare, any other is parsed and rendered here and
// reaches the loop latest-only.
func (m *customModule) deliver(output string) {
	m.mu.Lock()
	same := m.hasRaw && m.lastRaw == output && !m.failing
	m.lastRaw, m.hasRaw, m.failing = output, true, false
	m.mu.Unlock()
	if same {
		return
	}
	m.views.Give(m.view(output))
}

// fail shows the last output marked failed with message, shown even when
// hide-if-empty would hide that output: the next output clears it.
func (m *customModule) fail(message string) {
	m.mu.Lock()
	last := m.lastRaw
	m.failing = true
	m.mu.Unlock()
	v := m.view(last)
	v.failure, v.visible = message, true
	m.views.Give(v)
}

// customView is what one output shows.
type customView struct {
	label     string
	icon      string
	tooltip   string
	visible   bool
	colors    config.ThresholdColors
	hasColors bool
	classes   []string
	failure   string
}

func (m *customModule) view(output string) customView {
	if m.ctx.CustomUpdates != nil && output != "" {
		m.ctx.CustomUpdates.remember(m.def.Id, output)
	}
	p := parseCustomOutput(output)
	v := customView{
		label:   formatCustomLabel(m.def, p),
		visible: !shouldHideCustom(p.raw, m.def.HideIfEmpty),
		classes: resolveCustomClasses(m.def, p),
	}
	if m.icon != nil {
		v.icon = resolveCustomIcon(m.def, p)
	}
	if tip, ok := formatCustomTooltip(m.def, p); ok {
		v.tooltip = tip
	}
	v.colors, v.hasColors = resolveCustomColors(m.def, p)
	return v
}

func (m *customModule) apply(output string) { m.show(m.view(output)) }

func (m *customModule) show(v customView) {
	btn := m.btn
	btn.SetLabel(v.label)
	if m.icon != nil {
		m.icon.SetThemeName(v.icon)
	}
	btn.SetDescription(v.tooltip)
	btn.SetFailure(v.failure)
	btn.SetVisible(v.visible)
	if v.hasColors {
		btn.SetThresholds(v.colors)
	}
	if !slices.Equal(v.classes, m.classes) {
		btn.RemoveClass(m.classes...)
		btn.AddClass(v.classes...)
		m.classes = v.classes
	}
}

func (m *customModule) Root() widget.Widget { return m.btn }

func (m *customModule) button() *barButton { return m.btn }

// Stop ends the commands and the update registration.
func (m *customModule) Stop() {
	if m.stop != nil {
		m.stop()
	}
	if m.ctx.CustomUpdates != nil {
		m.ctx.CustomUpdates.unregister(m)
	}
}

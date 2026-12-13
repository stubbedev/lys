package settings

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/settings/internal/locale"
)

const customModulesPath = "modules.custom"

var (
	customForm  = formOf(config.DefaultsCustomModuleDefinition())
	customCards = customCardSpec()
)

func listOf(spec func(k *kit) listSpec) func(k *kit, s slot, _ config.FieldMeta) control {
	return func(k *kit, s slot, _ config.FieldMeta) control { return newListEditor(k, s, spec(k)) }
}

// customItemKeys are a custom module definition's keys, as its Bar Item
// parts name them.
func customItemKeys(f itemForm[config.CustomModuleDefinition]) barItemKeys {
	return barItemKeys{
		has: func(key string) bool {
			_, ok := config.ItemField[config.CustomModuleDefinition](key)
			return ok
		},
		label: f.label,
	}
}

func customCardSpec() cardSpec {
	f := customForm
	fields := []cardField{
		filled(f.group("settings-custom-bar", []string{"id"}, func(k *kit, slots []slot) control {
			module := func() (config.BarModule, bool) {
				id := slots[0].text()
				return config.CustomModule(id), id != ""
			}
			return newBarItemHead(k, module, barItemPreview(k, module))
		})),
		filled(f.field("command")),
		f.group("settings-custom-run", []string{"command"}, func(k *kit, slots []slot) control { return newCommandRun(k, slots[0], "settings-custom-run-empty") }),
		f.field("mode"),
		f.field("interval-ms"),
		f.field("restart-policy"),
		f.field("restart-interval-ms"),
		filled(f.field("format")),
		filled(f.field("tooltip-format")),
		f.field("hide-if-empty"),
		f.with("icon-name", iconEditorOf),
		filled(f.with("icon-names", listOf(iconListSpec))),
		filled(f.with("icon-map", listOf(func(*kit) listSpec { return iconMapSpec() }))),
	}
	for _, p := range barItemSectionParts(customItemKeys(f), func(host) []actionChoice { return nil }) {
		fields = append(fields, p.cardField(f))
	}
	id := f.identity("id")
	id.unique = true
	return cardSpec{
		identity: id,
		fields: append(fields,
			filled(f.field("on-action")),
			filled(f.field("class-format")),
		),
		blank:      func() map[string]any { return map[string]any{"id": ""} },
		keep:       keyed("id"),
		addKey:     "settings-custom-add",
		searchable: true,
		collapsed:  true,
	}
}

func beyondCards(v any, edited []string) []string {
	items, _ := v.([]any)
	beyond := map[string]bool{}
	for _, it := range items {
		m, _ := it.(map[string]any)
		for key, value := range m {
			if value != nil && !slices.Contains(edited, key) {
				beyond[key] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(beyond))
}

type customModulesEditor struct {
	*widget.Box
	slot   slot
	edited []string
	cards  *cardList
	notice *widget.Label
	raw    *yamlEditor
	toggle *modeToggle
}

var customModulesRow rowOpt = func(r *rowSpec) {
	r.fullWidth = true
	r.editor = func(k *kit, s slot, _ config.FieldMeta) control { return newCustomModulesEditor(k, s) }
}

func newCustomModulesEditor(k *kit, s slot) *customModulesEditor {
	e := &customModulesEditor{Box: gapBox(widget.Column), slot: s, edited: customCards.editedKeys()}
	e.cards = newCardList(k, s, customCards)
	e.notice = k.note("")
	e.raw = newYAMLEditor(k, s, "custom")
	e.toggle = k.textModeToggle(func(bool) { e.refresh() })
	e.Append(e.notice, false)
	e.Append(e.cards, false)
	e.AppendAligned(e.toggle, false, widget.AlignStart)
	e.Append(e.raw, false)
	e.refresh()
	return e
}

func (e *customModulesEditor) dirtyBadge() *widget.Badge { return e.raw.dirtyBadge() }

func (e *customModulesEditor) refresh() {
	t := locale.T()
	beyond := beyondCards(e.slot.get(), e.edited)
	e.notice.SetVisible(len(beyond) > 0)
	e.notice.SetText(t.Get("settings-custom-handwritten", i18n.Str("keys", strings.Join(beyond, ", "))))
	e.toggle.SetVisible(len(beyond) == 0)
	e.raw.SetVisible(len(beyond) > 0 || e.toggle.isOn())
	e.cards.refresh()
	e.raw.refresh()
}

type commandOutcome struct {
	output string
	err    error
}

func runCustomCommand(command string) commandOutcome {
	ctx, cancel := context.WithTimeout(context.Background(), config.CustomCommandTimeout)
	defer cancel()
	cmd := spawn.Owned(ctx, command)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return commandOutcome{output: strings.TrimSpace(out.String()), err: fmt.Errorf("run %q: %w", command, err)}
	}
	return commandOutcome{output: strings.TrimSpace(out.String())}
}

type commandRun struct {
	*widget.Box
	k        *kit
	command  slot
	emptyKey string
	output   *widget.Label
	problem  *inlineState
	runs     int
}

func newCommandRun(k *kit, command slot, emptyKey string) *commandRun {
	c := &commandRun{Box: gapBox(widget.Column), k: k, command: command, emptyKey: emptyKey}
	c.output = k.note("", "format-preview")
	c.output.SetVisible(false)
	c.problem = k.inlineState()
	c.AppendAligned(k.secondaryButton(locale.T().Get("settings-custom-run-once"), c.run), false, widget.AlignStart)
	c.Append(c.output, false)
	c.Append(c.problem, false)
	return c
}

func (c *commandRun) run() {
	t := locale.T()
	c.problem.Clear()
	c.output.SetVisible(true)
	command := c.command.text()
	if command == "" {
		c.output.SetText(t.Get("settings-custom-run-no-command"))
		return
	}
	c.runs++
	asked := c.runs
	c.output.SetText(t.Get("settings-custom-running"))
	async(c.k, func() commandOutcome { return runCustomCommand(command) }, func(o commandOutcome) {
		if asked != c.runs {
			return
		}
		c.output.SetVisible(o.err == nil)
		c.output.SetText(o.message(c.emptyKey))
		c.problem.Result(t.Get("settings-custom-run-failed"), o.err)
	})
}

// message is what a run that went through printed, or emptyKey's text
// for nothing.
func (o commandOutcome) message(emptyKey string) string {
	if o.output == "" {
		return locale.T().Get(emptyKey)
	}
	return locale.T().Get("settings-custom-run-output", i18n.Str("output", o.output))
}

func (c *commandRun) refresh() {}

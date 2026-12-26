package settings

import (
	"cmp"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc/wmschema"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	choiceListPx    = 320
	checkMark       = "✓ "
	listBrowsers    = "browser"
	listFileManager = "file-manager"
	listSSHClients  = "ssh-client"
	listSoundNames  = "sound-name"
	listTimeZones   = "time-zone"
	listMonitors    = "Monitor"
)

func hostLists(h host, clock widgets.Clock) map[string]lister {
	x := sync.OnceValue(h.xkb)
	return map[string]lister{
		listMonitors:          h.outputs,
		"OsdMonitor":          h.outputs,
		"PopupMonitor":        h.outputs,
		"ReplayOutput":        h.outputs,
		"IconTheme":           h.iconThemes,
		wmschema.IconTheme:    h.iconThemes,
		"CursorTheme":         h.cursorThemes,
		"Program":             h.programs,
		listBrowsers:          h.browsers,
		listFileManager:       h.fileManagers,
		listSSHClients:        h.sshClients,
		listSpellDictionaries: h.spellDictionaries,
		listSoundNames:        h.soundNames,
		listTimeZones:         func() []choice { return h.timeZones(clock.Now()) },
		listMediaPlayers:      mediaPlayers,
		"NetInterface":        h.interfaces,
		"TempSensor":          h.sensors,
		"AudioSource":         audioSources,
		"PamService":          h.pamServices,
		wmschema.DRMDevice:    h.drmDevices,
		wmschema.Layout:       func() []choice { return x().layouts },
		wmschema.Variant:      func() []choice { return x().variants },
		wmschema.Options:      func() []choice { return x().options },
		wmschema.Model:        func() []choice { return x().models },
		wmschema.Rules:        func() []choice { return x().rules },
		listLayoutNames:       func() []choice { return layoutNames(x()) },
		listXKBSource:         func() []choice { return xkbSources(x()) },
	}
}

var bitwardenServers = []string{"bitwarden.com", "bitwarden.eu"}

var strftimePresets = []string{"%H:%M", "%H:%M:%S", "%I:%M %p", "%a %d %b", "%A, %B %d", "%Y-%m-%d", "%d/%m/%Y", "%Y-%m-%d_%H-%M-%S"}

func fixed(values ...string) lister {
	return func() []choice {
		out := make([]choice, 0, len(values))
		for _, v := range values {
			out = append(out, choice{value: v, label: v})
		}
		return out
	}
}

// shellDefault is the default text of the command field at path, "" for
// none.
func shellDefault(path string) string {
	v, err := config.DefaultValue(path)
	if err != nil {
		return ""
	}
	return valueText(config.Plain(v))
}

// commandChoices are what a command field offers besides a command of
// the user's: its default, named by the built-in power action it runs,
// or as lys's default when it runs a command line.
func commandChoices(path string) []actionChoice {
	d := shellDefault(path)
	if d == "" {
		return nil
	}
	return []actionChoice{{key: defaultCommandKey(d), command: d}}
}

func defaultCommandKey(command string) string {
	if c, err := config.ParsePowerCommand(command); err == nil {
		if b, ok := c.Builtin(); ok {
			return powerBuiltinKey(b)
		}
	}
	return "settings-command-default"
}

func powerBuiltinKey(b config.PowerBuiltin) string { return "settings-command-builtin-" + b.String() }

func commandsFor(path string) []choice {
	presets := commandChoices(path)
	out := make([]choice, len(presets))
	for i, p := range presets {
		out[i] = choice{value: p.command, label: p.label(), group: p.command}
	}
	return out
}

func semanticEditor(k *kit, s valuePlace, path string, meta config.FieldMeta) (control, bool) {
	if meta.Kind != config.FieldText {
		return nil, false
	}
	switch meta.Type {
	case "StrftimeFormat":
		return newLabelBuilder(k, slotOf[string](s), meta.Optional, strftimeParts()), true
	case "Secret":
		return newSecretEditor(k, slotOf[string](s), meta.Optional), true
	case "Directory":
		return newFolderEditor(k, slotOf[string](s)), true
	case "Command":
		if len(meta.Placeholders) > 0 {
			return newLabelBuilder(k, slotOf[string](s), meta.Optional, placeholderFormat(meta.Placeholders)), true
		}
		return newChoiceEditor(k, slotOf[string](s), choiceSpec{list: fixedChoices(commandsFor(path)), free: true, unset: optionalUnset(meta.Optional), browse: (*kit).appCommandButton}), true
	case "BitwardenServer":
		return newChoiceEditor(k, slotOf[string](s), choiceSpec{list: fixed(bitwardenServers...), free: true}), true
	case "IdleTimeout":
		return newIdleTimes(k, idleTimeSlot(s)), true
	case wmschema.Color:
		return wmColorEditor(k, slotOf[string](s), meta.Optional), true
	case wmschema.FontFile:
		return newWMFontEditor(k, slotOf[string](s)), true
	case wmschema.Chord:
		return newChordEditor(k, slotOf[string](s)), true
	case wmschema.Command:
		return newChoiceEditor(k, slotOf[string](s), choiceSpec{list: k.appCommands, unset: optionalUnset(meta.Optional)}), true
	case wmschema.Action:
		f, _ := k.wm.fieldOf(path)
		return newWMActionEditor(k, slotOf[string](s), f.Actions), true
	}
	if len(meta.Placeholders) > 0 && meta.Markup {
		f := placeholderFormat(meta.Placeholders)
		f.markup = true
		return newFormatEditor(k, slotOf[string](s), meta.Optional, f), true
	}
	if len(meta.Placeholders) > 0 {
		return newLabelBuilder(k, slotOf[string](s), meta.Optional, placeholderFormat(meta.Placeholders)), true
	}
	list, ok := k.lists[meta.Type]
	if !ok {
		return nil, false
	}
	spec := choiceSpec{list: list, special: meta.Variants, unset: optionalUnset(meta.Optional)}
	switch meta.Type {
	case wmschema.Layout, wmschema.Options:
		spec.expand, spec.known = toggleList, allListed
	case wmschema.Variant:
		layouts := func() []string { return splitList(wmSibling(k, path, "layout")) }
		spec.expand, spec.known = variantChoices(layouts), variantsListed(layouts)
	case "Program":
		spec.known = func(current string, items []choice) bool {
			return strings.Contains(current, "/") || hasValue(items, current)
		}
	case "AudioSource":
		return audioSourceEditor(k, slotOf[string](s), spec), true
	}
	return newChoiceEditor(k, slotOf[string](s), spec), true
}

func wmSibling(k *kit, path, key string) string {
	if k.wm == nil {
		return ""
	}
	keys := wmPath(path)
	keys[len(keys)-1] = key
	return slotAt[string](k.wm, strings.Join(keys, ".")).shown()
}

func programRow(list string) rowOpt {
	return withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
		return newChoiceEditor(k, slotOf[string](s), choiceSpec{list: k.lists[list], special: meta.Variants, free: true, unset: optionalUnset(meta.Optional), browse: (*kit).appCommandButton})
	})
}

var (
	browserRow     = programRow(listBrowsers)
	fileManagerRow = programRow(listFileManager)
	sshClientRow   = programRow(listSSHClients)
)

// screenReaders are the screen readers lys-login's greeter can start,
// by program, each named as its makers name it.
var screenReaders = []choice{{value: "orca", label: "Orca"}}

// screenReaderRow is the greeter's screen reader: the installed ones
// listed, each read by its name, and a program no list holds marked as
// not found.
var screenReaderRow = withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
	installed := func() []choice {
		programs := k.lists["Program"]()
		return slices.DeleteFunc(slices.Clone(screenReaders), func(c choice) bool { return !hasValue(programs, c.value) })
	}
	return newChoiceEditor(k, namedValues(slotOf[string](s), screenReaders), choiceSpec{
		list:  installed,
		unset: optionalUnset(meta.Optional),
		known: func(current string, items []choice) bool {
			return strings.Contains(current, "/") || slices.ContainsFunc(items, func(c choice) bool { return c.label == current })
		},
	})
})

// namedValues is s as a field reads and types it: a value names lists
// by its name, which the field writes back as the value.
func namedValues(s slot[string], names []choice) slot[string] {
	return mapped(s, func(v string) (string, error) {
		if i := slices.IndexFunc(names, func(c choice) bool { return c.value == v }); i >= 0 {
			return names[i].label, nil
		}
		return v, nil
	}, func(text string) (string, error) {
		if i := slices.IndexFunc(names, func(c choice) bool { return c.label == text }); i >= 0 {
			return names[i].value, nil
		}
		return text, nil
	})
}

type choiceSpec struct {
	list    lister
	special []string
	expand  func(current string, items []choice) []choice
	known   func(current string, items []choice) bool
	browse  func(k *kit, pick func(string)) *widget.Button
	free    bool
	unset   unsetValue
}

// unsetValue is what a choice's empty value means: nothing, for a value
// that must be set, the default, the value it inherits, or that none is
// chosen, for a value whose empty turns its feature off.
type unsetValue uint8

const (
	unsetRefused unsetValue = iota
	unsetDefault
	unsetInherited
	unsetNone
)

// optionalUnset is the empty value of a field optional or not, which
// then reads as its default.
func optionalUnset(optional bool) unsetValue {
	if optional {
		return unsetDefault
	}
	return unsetRefused
}

// label is what the empty value reads.
func (u unsetValue) label() string {
	switch u {
	case unsetInherited:
		return locale.T().Get("settings-inherited")
	case unsetNone:
		return locale.T().Get("settings-choice-none")
	}
	return specialLabel("")
}

// choiceEditor is a text field offering choices: lys-ui's combobox
// entry, whose text is the value, typed, or picked from the searchable
// list its chevron opens, the special values first. A value no list
// holds is offered under its own heading and marked by the unknown badge
// beside the field, unless the field is free text.
type choiceEditor struct {
	onBox
	k       *kit
	slot    slot[string]
	spec    choiceSpec
	combo   *widget.ComboboxEntry
	entry   *text
	unknown *widget.Badge
	items   []choice
	listed  bool
}

// specialKeys are the messages naming the special values a text type
// takes besides its open set, each one config's semantic types declare.
var specialKeys = map[string]string{
	"":                         "settings-choice-default",
	config.Automatic:           "settings-choice-auto",
	config.PrimaryMonitor:      "settings-choice-primary",
	config.ReplayOutputFocused: "settings-choice-focused",
}

// specialLabel is how special value v reads; a value with no message is
// a bug in specialKeys, never shown raw.
func specialLabel(v string) string {
	key, ok := specialKeys[v]
	if !ok {
		log.Panicf("settings: the special value %q has no label", v)
	}
	return locale.T().Get(key)
}

// specialsByLabel is s as a choice's field reads and types it: a special
// value (auto, primary) by its label, which the field writes back as the
// value.
func specialsByLabel(s slot[string], specials []string) slot[string] {
	return mapped(s, func(v string) (string, error) {
		if v != "" && slices.Contains(specials, v) {
			return specialLabel(v), nil
		}
		return v, nil
	}, func(text string) (string, error) {
		for _, sp := range specials {
			if sp != "" && text == specialLabel(sp) {
				return sp, nil
			}
		}
		return text, nil
	})
}

func newChoiceEditor(k *kit, s slot[string], spec choiceSpec) *choiceEditor {
	c := &choiceEditor{k: k, slot: s, spec: spec, combo: widget.NewComboboxEntry(widget.TextFace{Font: k.face, Px: k.textPx()}), unknown: k.unknownBadge()}
	c.root = rootBox{gapBox(widget.Row), owned{c}}
	c.combo.Entry().SetTextWidth(widget.GTKTextWidth())
	c.combo.SetSearchPlaceholder(locale.T().Get("settings-choice-search"))
	c.combo.OnPick = c.pick
	c.entry = bindText(k, c.combo.Entry(), specialsByLabel(s, spec.special), spec.unset != unsetRefused)
	switch {
	case slices.Contains(spec.special, ""):
		c.combo.SetEmpty(spec.unset.label())
	case spec.unset != unsetRefused:
		c.combo.Entry().SetEmptyValue(spec.unset.label())
	}
	committed := c.entry.root.OnActivate
	c.entry.root.OnActivate = func(text string) {
		committed(text)
		c.refreshUnknown()
	}
	if spec.browse != nil {
		c.combo.SetAction(spec.browse(k, c.pick))
	}
	c.root.AppendAligned(c.unknown, false, widget.AlignCenter)
	c.root.AppendAligned(c.combo, true, widget.AlignCenter)
	c.refresh()
	async(k, spec.list, c.setItems)
	return c
}

// columnField makes the editor a field of the control column: its
// combobox takes the column's width beside the unknown badge.
func (c *choiceEditor) columnField() {}

// unknownToTitle hands the unknown badge to place, out of the editor's
// own line: a row sets it on its title line, where it leaves the
// combobox and the row's description their width.
func (c *choiceEditor) unknownToTitle(place func(widget.Widget)) {
	moveUnknown(c.root.Box, c.unknown, place)
}

func (c *choiceEditor) dirtyBadge() *widget.Badge { return c.entry.badge }

func (c *choiceEditor) setItems(items []choice) {
	c.items, c.listed = items, true
	c.refreshUnknown()
}

func (c *choiceEditor) refresh() {
	c.entry.refresh()
	c.refreshUnknown()
}

func (c *choiceEditor) isKnown(current string) bool {
	switch {
	case c.spec.free, current == "", slices.Contains(c.spec.special, current):
		return true
	case c.spec.known != nil:
		return c.spec.known(current, c.items)
	}
	return hasValue(c.items, current)
}

func hasValue(items []choice, v string) bool {
	return slices.ContainsFunc(items, func(it choice) bool { return it.value == v })
}

// refreshUnknown marks a value no list holds and offers the choices
// the value calls for.
func (c *choiceEditor) refreshUnknown() {
	current := c.slot.shown()
	unknown := c.listed && !c.isKnown(current)
	c.unknown.SetVisible(unknown)
	c.combo.SetOptions(c.options(current, unknown)...)
}

// options are the specials but the empty one, which the combobox lists
// itself, then the choices the current value calls for: the expanded
// ones, or the unknown value under its heading and the listed ones.
func (c *choiceEditor) options(current string, unknown bool) []widget.ComboboxOption[string] {
	var out []widget.ComboboxOption[string]
	add := func(group string, cs ...choice) {
		for _, o := range cs {
			out = append(out, widget.ComboboxOption[string]{Value: o.value, Label: o.label, Detail: choiceHint(o), Group: group})
		}
	}
	for _, v := range c.spec.special {
		if v != "" {
			add("", choice{value: v, label: specialLabel(v)})
		}
	}
	if c.spec.expand != nil {
		add("", c.spec.expand(current, c.items)...)
		return out
	}
	if unknown {
		add(locale.T().Get("settings-choice-unknown"), choice{value: current, label: current})
	}
	add("", c.items...)
	return out
}

func choiceHint(o choice) string {
	if o.group != "" {
		return o.group
	}
	if o.value != o.label {
		return o.value
	}
	return ""
}

func openChoicePicker(k *kit, anchor widget.Widget, opts []choice, pick func(string)) *searchPicker {
	byValue := make(map[string]choice, len(opts))
	names := make([]string, 0, len(opts))
	for _, o := range opts {
		if _, dup := byValue[o.value]; !dup {
			names, byValue[o.value] = append(names, o.value), o
		}
	}
	return openSearchPicker(k, anchor, names, pickerSpec{
		class: "choice-popover", placeholder: "settings-choice-search", maxH: choiceListPx,
		row:  func(k *kit, name string) widget.Widget { return choiceRow(k, byValue[name]) },
		text: func(name string) string { o := byValue[name]; return o.label + " " + choiceHint(o) },
	}, pick)
}

// choiceRow is a choice's row in a picker: its label, and its hint
// (a placeholder, a sample) a section's gap after it at the row's end.
func choiceRow(k *kit, o choice) *widget.Box {
	row := widget.NewBox(widget.Row, sectionGap(), 0)
	label := k.label(o.label, "choice-label")
	label.SetEllipsize(widget.EllipsizeEnd)
	row.AppendAligned(label, true, widget.AlignCenter)
	if hint := choiceHint(o); hint != "" {
		row.AppendAligned(k.label(hint, "choice-hint", css.Caption, css.DimLabel), false, widget.AlignCenter)
	}
	return row
}

// pick writes the value picked from the list or browsed for; a refused
// one stays in the field, marked unsaved.
func (c *choiceEditor) pick(v string) {
	write := func() error { return c.slot.set(v) }
	if c.spec.unset != unsetRefused && v == "" {
		write = c.slot.unset
	}
	if write() != nil {
		return
	}
	c.entry.badge.SetVisible(false)
	c.refresh()
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func toggleList(current string, items []choice) []choice {
	have := splitList(current)
	out := make([]choice, 0, len(items))
	for _, it := range items {
		next := slices.DeleteFunc(slices.Clone(have), func(v string) bool { return v == it.value })
		label := it.label
		if it.group != "" {
			label = it.group + ": " + label
		}
		if len(next) == len(have) {
			next = append(next, it.value)
		} else {
			label = checkMark + label
		}
		out = append(out, choice{value: strings.Join(next, ","), label: label, group: it.value})
	}
	return out
}

func allListed(current string, items []choice) bool {
	for _, v := range splitList(current) {
		if !hasValue(items, v) {
			return false
		}
	}
	return true
}

func joinTrimmed(items []string) string {
	for len(items) > 0 && items[len(items)-1] == "" {
		items = items[:len(items)-1]
	}
	return strings.Join(items, ",")
}

func variantChoices(layouts func() []string) func(current string, items []choice) []choice {
	return func(current string, items []choice) []choice {
		ls := layouts()
		have := splitList(current)
		var out []choice
		for i, layout := range ls {
			for _, it := range items {
				if it.group != layout {
					continue
				}
				next := make([]string, len(ls))
				copy(next, have)
				label := layout + ": " + it.label
				if next[i] == it.value {
					next[i], label = "", checkMark+label
				} else {
					next[i] = it.value
				}
				out = append(out, choice{value: joinTrimmed(next), label: label, group: layout + "(" + it.value + ")"})
			}
		}
		return out
	}
}

func variantsListed(layouts func() []string) func(current string, items []choice) bool {
	return func(current string, items []choice) bool {
		ls := layouts()
		for i, v := range splitList(current) {
			if v == "" {
				continue
			}
			if i >= len(ls) || !slices.ContainsFunc(items, func(it choice) bool { return it.group == ls[i] && it.value == v }) {
				return false
			}
		}
		return true
	}
}

type formatKind struct {
	insert     []choice
	presets    []string
	separators []string
	escapes    []string
	render     func(string) (string, error)
	// markup is a format whose rendered text is Pango markup, previewed
	// styled.
	markup bool
}

// label is s as a choice shows it: its sample, or that it is no valid
// format.
func (f formatKind) label(s string) string { return formatLabel(f.render, s) }

// formatLabel is s as render renders it, or that it is no valid format.
func formatLabel(render func(string) (string, error), s string) string {
	text, err := render(s)
	if err != nil {
		return locale.T().Get("settings-format-invalid")
	}
	return text
}

func placeholderFormat(ps []config.Placeholder) formatKind {
	t := locale.T()
	f := formatKind{separators: labelSeparators}
	for _, p := range ps {
		f.insert = append(f.insert, choice{value: p.Token, label: cmp.Or(t.Get(p.Key), p.Name), group: p.Token})
	}
	if launcherTemplate(ps) {
		samples := make(map[string]string, len(ps))
		for _, p := range ps {
			samples[p.Name] = p.Sample
		}
		f.render = func(s string) (string, error) { return launcher.Render(s, launcher.Values(samples)), nil }
		return f
	}
	f.render = func(s string) (string, error) {
		pairs := make([]string, 0, 4*len(ps))
		for _, p := range ps {
			pairs = append(pairs, p.Token, p.Sample, strings.ReplaceAll(p.Token, " ", ""), p.Sample)
		}
		return strings.NewReplacer(pairs...).Replace(s), nil
	}
	return f
}

// launcherTemplate reports whether ps are a launcher template's, each
// {name}, which the launcher renders with its optional [..] parts.
func launcherTemplate(ps []config.Placeholder) bool {
	return !slices.ContainsFunc(ps, func(p config.Placeholder) bool { return p.Token != "{"+p.Name+"}" })
}

func strftimeFormat() formatKind {
	return formatKind{presets: strftimePresets, render: func(s string) (string, error) {
		f, err := config.ParseStrftimeFormat(s)
		if err != nil {
			return "", err
		}
		return f.Format(formatSampleTime), nil
	}}
}

var timeParts = []struct{ directive, key string }{
	{"%A", "settings-time-weekday-long"},
	{"%a", "settings-time-weekday-short"},
	{"%d", "settings-time-day"},
	{"%-d", "settings-time-day-short"},
	{"%B", "settings-time-month-long"},
	{"%b", "settings-time-month-short"},
	{"%m", "settings-time-month-number"},
	{"%Y", "settings-time-year"},
	{"%y", "settings-time-year-short"},
	{"%H", "settings-time-hour-24"},
	{"%-H", "settings-time-hour-24-short"},
	{"%I", "settings-time-hour-12"},
	{"%-I", "settings-time-hour-12-short"},
	{"%M", "settings-time-minute"},
	{"%S", "settings-time-second"},
	{"%p", "settings-time-period"},
}

var timeSeparators = []string{" ", ":", ", ", "-", "/", ".", "_", " · "}

func strftimeParts() formatKind {
	f := strftimeFormat()
	f.separators = timeSeparators
	f.escapes = []string{"%%"}
	t := locale.T()
	for _, p := range timeParts {
		f.insert = append(f.insert, choice{value: p.directive, label: t.Get(p.key), group: f.label(p.directive)})
	}
	return f
}

// formatSampleTime is the moment a format's preview renders: the bar
// preview's, so the two never show different times.
var formatSampleTime = barview.SampleTime

// formatEditor is a format edited as text, its parts to insert behind
// the button after the entry and its sample under it. A Pango markup
// format, long with its tags, takes its line's width.
type formatEditor struct {
	onBox
	k       *kit
	slot    slot[string]
	kind    formatKind
	entry   *text
	open    *widget.Button
	preview *formatPreview
	picker  *searchPicker
}

func newFormatEditor(k *kit, s slot[string], optional bool, kind formatKind) *formatEditor {
	c := &formatEditor{k: k, slot: s, kind: kind, entry: newText(k, s, optional)}
	c.root = rootBox{widget.NewBox(widget.Column, widget.Current().Spacing/2, 0), owned{c}}
	icon, tip := symbolic.Plus, "settings-format-insert"
	if len(kind.insert) == 0 {
		icon, tip = symbolic.ChevronDown, "settings-format-presets"
	}
	c.open = k.pickerIconButton(icon, tip, c.show)
	c.preview = k.formatPreview()
	typed := c.entry.root.OnChanged
	c.entry.root.OnChanged = func(text string) {
		typed(text)
		c.showPreview(text)
	}
	line := gapBox(widget.Row)
	line.AppendAligned(c.entry.widget(), kind.markup, widget.AlignCenter)
	line.AppendAligned(c.open, false, widget.AlignCenter)
	c.root.Append(line, false)
	c.root.Append(c.preview.widget(), false)
	c.refresh()
	return c
}

func (c *formatEditor) dirtyBadge() *widget.Badge { return c.entry.badge }

func (c *formatEditor) refresh() {
	c.entry.refresh()
	c.showPreview(c.entry.root.Text())
}

func (c *formatEditor) showPreview(text string) {
	rendered, err := c.kind.render(text)
	if c.kind.markup {
		c.preview.showMarkup(rendered, err)
		return
	}
	c.preview.show(rendered, err)
}

// formatPreview is a format's sample under its entry: the format at the
// sample time, or, for one that does not parse, that it is no valid
// format, the error behind the disclosure.
type formatPreview struct {
	onBox
	sample *widget.Label
	// styled is the sample of a format rendering Pango markup.
	styled  *widget.RichLabel
	invalid *inlineState
}

func (k *kit) formatPreview() *formatPreview {
	p := &formatPreview{sample: k.label("", "format-preview", css.Caption, css.DimLabel), invalid: k.inlineState()}
	p.root = rootBox{widget.NewBox(widget.Column, 0, 0), owned{p}}
	p.sample.SetEllipsize(widget.EllipsizeEnd)
	p.styled = widget.NewRichLabel(widget.TextFace{Font: k.face, Px: k.textPx()}, "", 0)
	p.styled.AddClass("format-preview", css.Caption, css.DimLabel)
	p.styled.SetVisible(false)
	p.root.Append(p.sample, false)
	p.root.Append(p.styled, false)
	p.root.Append(p.invalid.widget(), false)
	return p
}

// show previews text, or the failure err when it is not nil.
func (p *formatPreview) show(text string, err error) {
	p.styled.SetVisible(false)
	p.sample.SetVisible(err == nil)
	p.invalid.Result(locale.T().Get("settings-format-invalid"), err)
	if err == nil {
		p.sample.SetText(locale.T().Get("settings-format-preview", i18n.Str("text", text)))
	}
}

// previewSlot stands for the sample in the preview's message while the
// message is split around it.
const previewSlot = "\x00"

// showMarkup previews markup, Pango markup, styled as the launcher
// renders it; markup that does not parse is the failure it previews,
// as err when it is not nil.
func (p *formatPreview) showMarkup(markup string, err error) {
	if err == nil {
		before, after, _ := strings.Cut(locale.T().Get("settings-format-preview", i18n.Str("text", previewSlot)), previewSlot)
		styled, ok := pango.Translate(pango.Escape(before) + markup + pango.Escape(after))
		if ok {
			p.sample.SetVisible(false)
			p.invalid.Clear()
			p.styled.SetMarkup(styled)
			p.styled.SetVisible(true)
			return
		}
		err = fmt.Errorf("settings: %q is no Pango markup", markup)
	}
	p.show("", err)
}

// Text is what the preview says: the sample, or the failure's summary.
func (p *formatPreview) Text() string {
	if p.sample.Visible() {
		return p.sample.Text()
	}
	return p.invalid.Text()
}

func (c *formatEditor) options() []choice {
	if len(c.kind.insert) > 0 {
		return c.kind.insert
	}
	out := make([]choice, 0, len(c.kind.presets)+1)
	if current := c.slot.shown(); current != "" && !slices.Contains(c.kind.presets, current) {
		out = append(out, choice{value: current, label: c.kind.label(current), group: current})
	}
	for _, p := range c.kind.presets {
		out = append(out, choice{value: p, label: c.kind.label(p), group: p})
	}
	return out
}

func (c *formatEditor) show() {
	if c.k.pickers != nil {
		c.picker = openChoicePicker(c.k, c.open, c.options(), c.pick)
	}
}

func (c *formatEditor) pick(v string) {
	if len(c.kind.insert) > 0 {
		c.entry.root.Insert(v)
		v = c.entry.root.Text()
	}
	if c.entry.commit(v) {
		c.entry.badge.SetVisible(false)
	}
	c.refresh()
}

func newSecretEditor(k *kit, s slot[string], optional bool) *text {
	c := newText(k, s, optional)
	c.root.SetEcho(widget.EchoPassword)
	c.root.SetPlaceholder(locale.T().Get("settings-secret-placeholder"))
	return c
}

// wmPalette is every name a lys-wm colour takes, with its colour: lys-wm's
// built-in palette, the desktop accent, and the palette's own names over
// them.
func wmPalette(k *kit) map[string]render.Color {
	out := map[string]render.Color{}
	if k.wm == nil {
		return out
	}
	own := slotAt[map[string]any](k.wm, palettePath).shown()
	add := func(names map[string]any) {
		for name, v := range names {
			if c, ok := styling.ParseHex(valueText(v)); ok {
				out[name] = c
			}
		}
	}
	add(builtInAs[map[string]any](k.wm, palettePath))
	shell := k.palette()
	if c, ok := shell.Token(config.TokenAccent); ok {
		out[wmschema.AccentColor] = c
	}
	add(own)
	return out
}

// wmColorRGB is the colour a lys-wm colour value names: a hex, or a name
// of the palette.
func wmColorRGB(k *kit, value string) (render.Color, bool) {
	if c, ok := styling.ParseHex(value); ok {
		return c, true
	}
	c, ok := wmPalette(k)[value]
	return c, ok
}

func audioSources() []choice {
	sources, err := audioDaemonSources()
	if err != nil {
		log.Printf("settings: the audio sources: %v", err)
		return nil
	}
	out := make([]choice, 0, len(sources))
	for _, s := range sources {
		out = append(out, choice{value: s.Name, label: cmp.Or(s.Description, s.Name)})
	}
	return out
}

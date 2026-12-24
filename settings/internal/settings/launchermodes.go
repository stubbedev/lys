package settings

import (
	"maps"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	launcherModesPath        = "launcher.modes"
	launcherDisplayNamesPath = "launcher.display-names"
)

// launcherModeOptions are the modes with options of their own, each with
// the modes those options also serve and its rows.
var launcherModeOptions = []struct {
	modes []string
	rows  []rowSpec
}{
	{[]string{config.LauncherModeDrun}, []rowSpec{
		field("launcher.drun.categories", desktopCategoriesRow),
		field("launcher.drun.exclude-categories", desktopCategoriesRow),
		field("launcher.drun.match-fields", enumList),
		field("launcher.drun.display-format", stackedRow),
		field("launcher.drun.show-actions"),
		field("launcher.drun.url-launcher", browserRow, stackedRow),
	}},
	{[]string{config.LauncherModeRun}, fields("launcher.run.run-command", "launcher.run.shell-command", "launcher.run.list-command")},
	{[]string{config.LauncherModeWindow, config.LauncherModeWindowCD}, []rowSpec{
		field("launcher.window.format", stackedRow),
		field("launcher.window.match-fields", enumList),
		field("launcher.window.hide-active"),
		field("launcher.window.close-on-delete"),
	}},
	{[]string{config.LauncherModeSSH}, []rowSpec{
		field("launcher.ssh.client", sshClientRow, stackedRow),
		field("launcher.ssh.command"),
		field("launcher.ssh.parse-hosts"),
		field("launcher.ssh.parse-known-hosts"),
	}},
	{[]string{config.LauncherModeFileBrowser, config.LauncherModeRecursiveBrowser}, []rowSpec{
		field("launcher.filebrowser.directory"),
		field("launcher.filebrowser.sorting-method"),
		field("launcher.filebrowser.directories-first"),
		field("launcher.filebrowser.show-hidden"),
		field("launcher.filebrowser.command", fileManagerRow, stackedRow),
	}},
	{[]string{config.LauncherModeCombi}, []rowSpec{
		field("launcher.combi.modes", launcherModesRow),
		field("launcher.combi.display-format", stackedRow),
		field("launcher.combi.files"),
	}},
}

// launcherModeListRow is every mode the launcher can open, each turned on
// and ordered in launcher.modes, over the selected one's name in
// launcher.display-names and its own options.
func launcherModeListRow() rowSpec {
	var nested []rowSpec
	for _, o := range launcherModeOptions {
		nested = append(nested, o.rows...)
	}
	return field(launcherModesPath, withKey("settings-launcher-mode-list"), func(r *rowSpec) {
		r.fullWidth = true
		r.also = []string{launcherDisplayNamesPath}
		r.nested = nested
		r.editor = func(k *kit, s slot, _ config.FieldMeta) control {
			return newLauncherModeList(k, s, k.store.slot(launcherDisplayNamesPath))
		}
	})
}

// launcherModeList is the modes, then the selected one's name and
// options under them across the card's width. A mode's options are built
// the first time its mode shows, so the page holds the others as places.
type launcherModeList struct {
	*widget.Box
	k        *kit
	modes    slot
	names    slot
	selected string
	list     *widget.ItemGroup
	options  *widget.Box
	title    *settingRow
	name     *widget.Entry
	state    *cardState
	groups   [][]*fieldRow
	built    []bool
	rows     []*fieldRow
	syncing  bool
}

func newLauncherModeList(k *kit, modes, names slot) *launcherModeList {
	t := locale.T()
	c := &launcherModeList{Box: widget.NewBox(widget.Column, sectionGap(), 0), k: k, modes: modes, names: names}
	c.list = widget.NewItemGroup()
	c.list.AddClass("launcher-mode-list")
	c.options = gapBox(widget.Column)
	c.options.AddClass("launcher-mode-pane")
	c.title = k.row("", "")
	c.title.SetTitleClass(css.H4, true)
	c.name = k.entry()
	c.name.SetAccessibleName(t.Get("settings-launcher-mode-display-name"))
	c.name.OnChanged = func(text string) {
		if !c.syncing {
			c.rename(text)
		}
	}
	nameRow := k.row(t.Get("settings-launcher-mode-display-name"), "").withControl(c.name)
	c.state = k.cardState()
	c.options.Append(c.title, false)
	c.options.Append(nameRow, false)
	c.options.Append(c.state.lone(), false)
	c.groups = make([][]*fieldRow, len(launcherModeOptions))
	c.built = make([]bool, len(launcherModeOptions))
	c.Append(c.list, false)
	c.Append(c.options, false)
	c.refresh()
	return c
}

func (c *launcherModeList) nestedRows() []*fieldRow { return c.rows }

// nestedSpecs are the rows of every mode's options, in the order the
// page numbers them.
func (c *launcherModeList) nestedSpecs() []rowSpec {
	var out []rowSpec
	for _, o := range launcherModeOptions {
		out = append(out, o.rows...)
	}
	return out
}

func (c *launcherModeList) showsNested() bool { return true }

// buildNested builds the options of the mode the i-th of nestedSpecs
// belongs to, shows that mode and returns the row.
func (c *launcherModeList) buildNested(i int) *fieldRow {
	at := 0
	for g, o := range launcherModeOptions {
		if i < at+len(o.rows) {
			c.selected = o.modes[0]
			c.build(g)
			c.refresh()
			return c.groups[g][i-at]
		}
		at += len(o.rows)
	}
	return nil
}

// build builds the modes of the g-th group's options the first time one
// of them shows.
func (c *launcherModeList) build(g int) {
	if c.built[g] {
		return
	}
	rows := make([]*fieldRow, len(launcherModeOptions[g].rows))
	for i, rs := range launcherModeOptions[g].rows {
		rows[i] = newFieldRow(c.k, c.k.store, rs)
	}
	c.groups[g], c.built[g] = rows, true
	for _, row := range rows {
		c.options.Append(row, false)
		c.rows = append(c.rows, row)
	}
}

// groupOf is the group of options the mode shows, -1 for a mode with
// none.
func groupOf(mode string) int {
	for i, o := range launcherModeOptions {
		if slices.Contains(o.modes, mode) {
			return i
		}
	}
	return -1
}

// showNested selects the mode whose options row is.
func (c *launcherModeList) showNested(row *fieldRow) {
	for i := range launcherModeOptions {
		if c.built[i] && slices.Contains(c.groups[i], row) {
			c.selected = launcherModeOptions[i].modes[0]
			c.refresh()
			return
		}
	}
}

// launcherModeEntry is one mode the list shows.
type launcherModeEntry struct {
	choice
	on bool
}

// entries are the modes turned on, in their order, then the rest as the
// launcher lists them; a mode launcher.modes names that is neither a
// built-in nor a script is kept, marked as unknown.
func (c *launcherModeList) entries() []launcherModeEntry {
	known := launcherModes(c.k)()
	on := stringsOf(c.modes.get())
	out := make([]launcherModeEntry, 0, len(known)+len(on))
	for _, m := range on {
		out = append(out, launcherModeEntry{listedChoice(known, m), true})
	}
	for _, o := range known {
		if !slices.Contains(on, o.value) {
			out = append(out, launcherModeEntry{o, false})
		}
	}
	return out
}

func (c *launcherModeList) displayNames() map[string]any {
	names, _ := c.names.get().(map[string]any)
	return maps.Clone(names)
}

func (c *launcherModeList) refresh() {
	entries := c.refreshList()
	at := slices.IndexFunc(entries, func(e launcherModeEntry) bool { return e.value == c.selected })
	if at < 0 {
		at, c.selected = 0, entries[0].value
		entries = c.refreshList()
	}
	if g := groupOf(c.selected); g >= 0 {
		c.build(g)
	}
	c.title.SetTitle(entries[at].label)
	c.syncing = true
	name, _ := c.displayNames()[c.selected].(string)
	if c.name.Text() != name {
		c.name.SetText(name)
	}
	c.syncing = false
	c.name.SetPlaceholder(c.selected)
	shown := false
	for i, o := range launcherModeOptions {
		if !c.built[i] {
			continue
		}
		mine := slices.Contains(o.modes, c.selected)
		shown = shown || mine
		for _, row := range c.groups[i] {
			row.SetVisible(mine)
			row.refresh()
		}
	}
	if shown {
		c.state.Clear()
	} else {
		c.state.Empty(symbolic.Settings, locale.T().Get("settings-launcher-mode-no-options"))
	}
}

// modeRow is mode e's row: activating it selects the mode, its moves
// stand ahead of its switch, which ends on the control edge as every
// switch of the card does.
func (c *launcherModeList) modeRow(e launcherModeEntry, names map[string]any, on []string) *settingRow {
	t := locale.T()
	detail := e.group
	if e.group == e.value {
		detail = ""
	}
	if name, _ := names[e.value].(string); name != "" {
		detail = t.Get("settings-launcher-mode-shown-as", i18n.Str("name", name))
	}
	row := c.k.row(e.label, detail)
	row.AddClass("launcher-mode")
	row.SetLines(0, rowDescriptionLines)
	if e.value == c.selected {
		row.SetVariant(widget.ItemMuted)
	}
	row.opens(func() {
		c.selected = e.value
		c.refresh()
	})
	sw := widget.NewSwitch(e.on)
	sw.SetAccessibleName(e.label)
	sw.SetEnabled(!e.on || len(on) > 1)
	sw.OnChanged = func(turnOn bool) { c.turn(e.value, turnOn) }
	at := slices.Index(on, e.value)
	up, down := c.k.moveButtons(func(by int) { c.move(e.value, by) })
	up.SetEnabled(e.on && at > 0)
	down.SetEnabled(e.on && at < len(on)-1)
	return row.withActions(up, down).withControl(sw)
}

func (c *launcherModeList) writeModes(modes []string) {
	out := make([]any, len(modes))
	for i, m := range modes {
		out[i] = m
	}
	_ = c.modes.set(out)
	c.refresh()
}

// turn adds mode to the end of the tabs, or takes it off them; the last
// mode stays, as the launcher refuses to open with none.
func (c *launcherModeList) turn(mode string, on bool) {
	modes := slices.DeleteFunc(stringsOf(c.modes.get()), func(m string) bool { return m == mode })
	if on {
		modes = append(modes, mode)
	}
	c.selected = mode
	c.writeModes(modes)
}

func (c *launcherModeList) move(mode string, delta int) {
	modes := stringsOf(c.modes.get())
	i := slices.Index(modes, mode)
	j := i + delta
	if i < 0 || j < 0 || j >= len(modes) {
		return
	}
	modes[i], modes[j] = modes[j], modes[i]
	c.writeModes(modes)
}

// rename gives the selected mode the name the launcher shows it by; an
// empty one takes it off launcher.display-names.
func (c *launcherModeList) rename(name string) {
	names := c.displayNames()
	if names == nil {
		names = map[string]any{}
	}
	if name == "" {
		delete(names, c.selected)
	} else {
		names[c.selected] = name
	}
	if c.names.set(names) == nil {
		c.refreshList()
	}
}

// refreshList redraws the modes alone, so typing a name keeps its field,
// and returns them.
func (c *launcherModeList) refreshList() []launcherModeEntry {
	names := c.displayNames()
	on := stringsOf(c.modes.get())
	entries := c.entries()
	c.list.Clear()
	for _, e := range entries {
		c.list.Append(c.modeRow(e, names, on))
	}
	return entries
}

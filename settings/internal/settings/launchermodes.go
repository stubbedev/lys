package settings

import (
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
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newLauncherModeList(k, slotOf[[]string](s), textsOf(k.store.place(launcherDisplayNamesPath)))
		}
	})
}

// launcherModeList is the modes, then the selected one's name and
// options under them across the card's width. A mode's options are built
// the first time its mode shows, so the page holds the others as places.
type launcherModeList struct {
	onBox
	k        *kit
	modes    slot[[]string]
	names    slot[map[string]string]
	selected string
	// picked is whether the user selected that mode, which then stays so while
	// it is listed; until then it is the first.
	picked  bool
	list    *widget.ItemGroup
	options *widget.Box
	title   *settingRow
	name    *widget.Entry
	state   *cardState
	groups  [][]*fieldRow
	built   []bool
	rows    []*fieldRow
	// listed are the rows of the modes the list shows, by mode, and order
	// the modes as they stand.
	listed map[string]*launcherModeRow
	order  []string
	// held is what the list's row reads, which the options built later are
	// read for.
	held    []reads
	syncing bool
}

// launcherModeRow is a mode's row in the list, with the controls that say
// whether it is on and where it can move.
type launcherModeRow struct {
	row      *settingRow
	sw       *widget.Switch
	up, down *widget.Button
}

func newLauncherModeList(k *kit, modes slot[[]string], names slot[map[string]string]) *launcherModeList {
	t := locale.T()
	c := &launcherModeList{k: k, modes: modes, names: names, listed: map[string]*launcherModeRow{}, held: k.store.log.held()}
	c.root = rootBox{widget.NewBox(widget.Column, sectionGap(), 0), owned{c}}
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
	c.root.Append(c.list, false)
	c.root.Append(c.options, false)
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
			c.build(g)
			c.pick(o.modes[0])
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
	c.k.store.log.within(c.held, func() {
		for i, rs := range launcherModeOptions[g].rows {
			rows[i] = newFieldRow(c.k, c.k.store, rs)
		}
	})
	c.groups[g], c.built[g] = rows, true
	for _, row := range rows {
		c.options.Append(row.widget(), false)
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
			c.pick(launcherModeOptions[i].modes[0])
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
	on := c.modes.shown()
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

// pick selects mode for the user.
func (c *launcherModeList) pick(mode string) {
	c.selected, c.picked = mode, true
	c.refresh()
}

func (c *launcherModeList) refresh() {
	entries := c.entries()
	at := slices.IndexFunc(entries, func(e launcherModeEntry) bool { return e.value == c.selected })
	if !c.picked || at < 0 {
		at, c.selected, c.picked = 0, entries[0].value, false
	}
	c.showList(entries)
	if g := groupOf(c.selected); g >= 0 {
		c.build(g)
	}
	c.title.SetTitle(entries[at].label)
	c.syncing = true
	name := c.names.shown()[c.selected]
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
			row.root.SetVisible(mine)
			row.refresh()
		}
	}
	if shown {
		c.state.Clear()
	} else {
		c.state.Empty(symbolic.Settings, locale.T().Get("settings-launcher-mode-no-options"))
	}
}

// modeRow is mode's row: activating it selects the mode, its moves
// stand ahead of its switch, which ends on the control edge as every
// switch of the card does.
func (c *launcherModeList) modeRow(mode string) *launcherModeRow {
	r := &launcherModeRow{row: c.k.row("", ""), sw: widget.NewSwitch(false)}
	r.row.AddClass("launcher-mode")
	r.row.SetLines(0, rowDescriptionLines)
	r.row.opens(func() { c.pick(mode) })
	r.sw.OnChanged = func(on bool) {
		if !c.syncing {
			c.turn(mode, on)
		}
	}
	r.up, r.down = c.k.moveButtons(func(by int) { c.move(mode, by) })
	r.row.withActions(r.up, r.down).withControl(r.sw)
	return r
}

// showMode has e's row read e, the modes in on turned on in that order.
func (c *launcherModeList) showMode(r *launcherModeRow, e launcherModeEntry, name string, on []string) {
	detail := e.group
	if e.group == e.value {
		detail = ""
	}
	if name != "" {
		detail = locale.T().Get("settings-launcher-mode-shown-as", i18n.Str("name", name))
	}
	r.row.SetTitle(e.label)
	r.row.SetDescription(detail)
	variant := widget.ItemDefault
	if e.value == c.selected {
		variant = widget.ItemMuted
	}
	r.row.SetVariant(variant)
	r.sw.SetAccessibleName(e.label)
	r.sw.SetOn(e.on)
	r.sw.SetEnabled(!e.on || len(on) > 1)
	at := slices.Index(on, e.value)
	r.up.SetEnabled(e.on && at > 0)
	r.down.SetEnabled(e.on && at < len(on)-1)
}

// turn adds mode to the end of the tabs, or takes it off them; the last
// mode stays, as the launcher refuses to open with none.
func (c *launcherModeList) turn(mode string, on bool) {
	c.selected, c.picked = mode, true
	c.modes.change(c, func(modes []string) []string {
		modes = slices.DeleteFunc(modes, func(m string) bool { return m == mode })
		if on {
			modes = append(modes, mode)
		}
		return modes
	})
	c.refresh()
}

func (c *launcherModeList) move(mode string, delta int) {
	c.picked = true
	c.modes.change(c, func(modes []string) []string {
		i := slices.Index(modes, mode)
		if j := i + delta; i >= 0 && j >= 0 && j < len(modes) {
			modes[i], modes[j] = modes[j], modes[i]
		}
		return modes
	})
	c.refresh()
}

// rename gives the selected mode the name the launcher shows it by; an
// empty one takes it off launcher.display-names.
func (c *launcherModeList) rename(name string) {
	c.picked = true
	c.names.change(c, func(names map[string]string) map[string]string {
		if name != "" {
			return withText(names, c.selected, name)
		}
		delete(names, c.selected)
		return names
	})
	c.showList(c.entries())
}

// showList shows entries in the list alone, so typing a name keeps its
// field: each mode keeps its row.
func (c *launcherModeList) showList(entries []launcherModeEntry) {
	names, on := c.names.shown(), c.modes.shown()
	listed := make(map[string]*launcherModeRow, len(entries))
	order := make([]string, len(entries))
	rows := make([]widget.Widget, len(entries))
	c.syncing = true
	for i, e := range entries {
		row, ok := c.listed[e.value]
		if !ok {
			row = c.modeRow(e.value)
		}
		c.showMode(row, e, names[e.value], on)
		listed[e.value], order[i], rows[i] = row, e.value, row.row.widget()
	}
	c.syncing = false
	c.listed = listed
	if !slices.Equal(order, c.order) {
		c.order = order
		c.list.SetItems(rows...)
	}
}

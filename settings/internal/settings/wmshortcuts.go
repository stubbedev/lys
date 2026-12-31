package settings

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const leaveModeKey = "Escape"

func enterModeAction(name string) string { return wmipc.ActionSubmap + " " + name }

// shortcuts are lys-wm's binds and its modes (submaps), each a list of binds
// by name, as one value the mode edits change together. below are the modes
// the config under the overrides defines: an override can only cover one, so
// one of theirs that is dropped is written as null, which lys-wm reads as a
// mode with no binds and the table as no mode.
type shortcuts struct {
	binds []map[string]any
	modes map[string][]map[string]any
	below []string
}

// decodeModes are the binds of each mode v holds, nil for one covered by
// null.
func decodeModes(v any) (map[string][]map[string]any, error) {
	held, err := readAs[map[string]any](v)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]map[string]any, len(held))
	for name, binds := range held {
		if out[name], err = readAs[[]map[string]any](binds); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return out, nil
}

// encodeModes is modes as lys-wm's config holds them.
func encodeModes(modes map[string][]map[string]any) any {
	out := make(map[string]any, len(modes))
	for name, binds := range modes {
		out[name] = nil
		if binds != nil {
			out[name] = plainOf(binds)
		}
	}
	return out
}

func (s shortcuts) names() []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(s.modes)) {
		if s.modes[name] != nil {
			out = append(out, name)
		}
	}
	return out
}

func (s shortcuts) drop(name string) {
	if slices.Contains(s.below, name) {
		s.modes[name] = nil
		return
	}
	delete(s.modes, name)
}

// parseModeName is text as the name of a new mode beside taken: neither the
// reset lys-wm's submap action leaves every mode with nor a name already
// taken; lys-wm's own check says what else it refuses. A name it refuses
// is "" beside the sentence saying why.
func parseModeName(text string, taken []string) (name, problem string) {
	t := locale.T()
	name = strings.TrimSpace(text)
	switch {
	case name == "":
		return "", t.Get("wm-mode-name-missing")
	case name == wmipc.SubmapReset:
		return "", t.Get("wm-mode-name-reset", i18n.Str("name", name))
	case slices.Contains(taken, name):
		return "", t.Get("wm-mode-name-taken", i18n.Str("name", name))
	}
	return name, ""
}

// entersMode reports whether item is a bind entering the mode name.
func entersMode(item map[string]any, name string) bool {
	a := splitAction(bindAction(item))
	return a.name == wmipc.ActionSubmap && len(a.args) == 1 && a.args[0] == name
}

// eachList is every list of binds: the binds, then each mode's in name order.
func (s shortcuts) eachList(edit func(items []map[string]any) []map[string]any) shortcuts {
	out := shortcuts{binds: edit(s.binds), modes: make(map[string][]map[string]any, len(s.modes)), below: s.below}
	for name, items := range s.modes {
		out.modes[name] = nil
		if items != nil {
			out.modes[name] = edit(items)
		}
	}
	return out
}

// withMode is s with a mode name, left by Escape, entered by chord.
func (s shortcuts) withMode(name, chord string) shortcuts {
	out := s.eachList(slices.Clone[[]map[string]any])
	out.modes[name] = []map[string]any{{chordKey: leaveModeKey, actionKey: enterModeAction(wmipc.SubmapReset)}}
	out.binds = append(out.binds, map[string]any{chordKey: chord, actionKey: enterModeAction(name)})
	return out
}

// renamed is s with the mode from named to, every bind entering it entering
// it under that name, each bind otherwise as it was.
func (s shortcuts) renamed(from, to string) shortcuts {
	out := s.eachList(func(items []map[string]any) []map[string]any {
		next := slices.Clone(items)
		for i, it := range next {
			if !entersMode(it, from) {
				continue
			}
			m := maps.Clone(it)
			m[actionKey] = enterModeAction(to)
			next[i] = m
		}
		return next
	})
	out.modes[to] = out.modes[from]
	out.drop(from)
	return out
}

// without is s without the mode name and the binds that enter it.
func (s shortcuts) without(name string) shortcuts {
	out := s.eachList(func(items []map[string]any) []map[string]any {
		return slices.DeleteFunc(slices.Clone(items), func(it map[string]any) bool { return entersMode(it, name) })
	})
	out.drop(name)
	return out
}

// edits are the writes taking was to s: one per key that changed.
func (s shortcuts) edits(was shortcuts) []wmconfig.Edit {
	var out []wmconfig.Edit
	if !reflect.DeepEqual(s.binds, was.binds) {
		out = append(out, wmconfig.Edit{Path: []string{bindsKey}, Value: plainOf(s.binds)})
	}
	if !reflect.DeepEqual(s.modes, was.modes) {
		out = append(out, wmconfig.Edit{Path: []string{submapsKey}, Value: encodeModes(s.modes)})
	}
	return out
}

// wmShortcutsRow is the shortcut table: lys-wm's binds filed by what they do,
// then each mode as a group of its own binds under its name and the chord
// that enters it.
func wmShortcutsRow() rowSpec {
	return wmField(bindsKey, func(r *rowSpec) {
		r.fullWidth = true
		r.also = []string{submapsKey}
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newShortcutTable(k, slotOf[[]map[string]any](s))
		}
	})
}

type shortcutTable struct {
	onBox
	k      *kit
	binds  slot[[]map[string]any]
	modes  slot[map[string][]map[string]any]
	names  *bindNames
	inMode *bindNames
	filter *widget.SearchEntry
	main   *cardList
	groups *widget.Box
	shown  []string
	group  []*modeGroup
	kept   widgets.Kept[string, *modeGroup]
	add    *widget.Button
	adding *modeForm
	// problem says why the last mode deletion did not land.
	problem *inlineState
}

func newShortcutTable(k *kit, binds slot[[]map[string]any]) *shortcutTable {
	t := locale.T()
	actions := func(list string) []wmconfig.Action {
		f, _ := k.wm.fieldOf(list + "." + wmconfig.Each + "." + actionKey)
		return f.Actions
	}
	modeActions, _ := k.wm.schema.Field([]string{submapsKey, wmconfig.Each, wmconfig.Each, actionKey})
	tb := &shortcutTable{
		k: k, binds: binds, modes: codedSlot(k.wm.place(submapsKey), decodeModes, encodeModes),
		names: &bindNames{actions: actions(bindsKey)}, inMode: &bindNames{actions: modeActions.Actions},
	}
	tb.root = rootBox{gapBox(widget.Column), owned{tb}}
	tb.filter = widget.NewSearchEntry(widget.TextFace{Font: k.face, Px: k.textPx()}, t.Get("wm-binds-search"))
	tb.filter.SetDelay(0)
	tb.filter.OnSearchChanged = func(string) { tb.applyFilter() }
	tb.root.Append(tb.filter, false)
	main := tb.bindCards(tb.names, []string{bindsKey, wmconfig.Each}, k.wm.checkItems(bindsKey), func() []clashOwner { return submapOwners(k.wm, tb.inMode) })
	main.group = tb.names.group
	main.resetKey = "wm-binds-reset"
	main.reset = newBindDefaults(builtInAs[[]map[string]any](k.wm, bindsKey)).of
	main.addKey = "settings-binds-add"
	tb.main = newCardList(k, binds, main)
	tb.root.Append(tb.main.widget(), false)
	tb.groups = gapBox(widget.Column)
	tb.root.Append(tb.groups, false)
	tb.adding = newAddModeForm(k, tb.addMode, func() { tb.showAdding(false) })
	tb.root.Append(tb.adding.widget(), false)
	tb.add = k.listAddButton("wm-mode-add", func() { tb.showAdding(true) })
	tb.root.AppendAligned(tb.add, false, widget.AlignStart)
	tb.problem = k.inlineState()
	tb.root.Append(tb.problem.widget(), false)
	tb.showAdding(false)
	tb.buildModes()
	k.withInstalledApps(func(ix installedApps) {
		launches := launchNames(ix)
		tb.names.launches, tb.inMode.launches = launches, launches
		tb.main.retitleAll()
		for _, g := range tb.group {
			g.list.retitleAll()
		}
		tb.applyFilter()
	})
	return tb
}

// bindCards is the card list of a list of binds whose items' schema is at
// item: titled by what each does, found by the table's search, its chords
// checked against others too.
func (tb *shortcutTable) bindCards(names *bindNames, item []string, check func([]map[string]any) func() error, others func() []clashOwner) cardSpec {
	return cardSpec{
		check:       check,
		title:       func(item map[string]any, _ int) string { return names.bindLabel(item) },
		fields:      wmItemFields(tb.k.wm, wmObject(item, bindsKey)),
		blank:       func() map[string]any { return map[string]any{} },
		search:      names.searchText,
		filter:      tb.filter,
		collapsed:   true,
		aside:       func(k *kit) cardAside { return newBindAside(k, names) },
		clashKey:    chordKey,
		clashOthers: others,
		keep:        keyed(chordKey),
	}
}

func (tb *shortcutTable) current() (shortcuts, error) {
	binds, bindsErr := tb.binds.get()
	modes, modesErr := tb.modes.get()
	below, belowErr := decodeModes(tb.k.wm.baseValue(submapsKey))
	return shortcuts{binds: binds, modes: modes, below: slices.Sorted(maps.Keys(below))}, errors.Join(bindsErr, modesErr, belowErr)
}

// shownModes are the names of the modes stored, none while the shortcuts
// cannot be read, which the row says.
func (tb *shortcutTable) shownModes() []string {
	now, err := tb.current()
	if err != nil {
		tb.binds.unread(err)
		return nil
	}
	return now.names()
}

// apply writes what edit makes of the shortcuts stored once lys-wm would
// take it, else says in problem why it would not; done runs once it is
// written.
func (tb *shortcutTable) apply(edit func(now shortcuts) shortcuts, problem *inlineState, done func()) {
	now, err := tb.current()
	if err != nil {
		problem.Error(locale.T().Get("wm-mode-not-saved"), err, nil)
		return
	}
	edits := edit(now).edits(now)
	if len(edits) == 0 {
		done()
		return
	}
	t := locale.T()
	async(tb.k, tb.k.wm.checkEdits(edits...), func(err error) {
		if err != nil {
			problem.Error(t.Get("wm-mode-refused"), err, nil)
			return
		}
		problem.Clear()
		tb.k.wm.edit(edits...)
		done()
		tb.refresh()
	})
}

func (tb *shortcutTable) showAdding(open bool) {
	tb.adding.reset("")
	tb.adding.root.SetVisible(open)
	tb.add.SetVisible(!open)
}

// owners are the chords every bind and every mode's binds hold.
func (tb *shortcutTable) owners() []clashOwner {
	return append(bindOwners(tb.binds.shown(), tb.names, ""), submapOwners(tb.k.wm, tb.inMode)...)
}

func (tb *shortcutTable) addMode(text, chord string) {
	name, problem := parseModeName(text, tb.shownModes())
	if problem != "" {
		tb.adding.fail(problem)
		return
	}
	if chord == "" {
		tb.adding.fail(locale.T().Get("wm-mode-chord-missing"))
		return
	}
	if owner, clashes := clashWith(chord, tb.owners()); clashes {
		tb.adding.fail(clashText(chord, owner.owner()))
		return
	}
	tb.apply(func(now shortcuts) shortcuts { return now.withMode(name, chord) }, tb.adding.problem, func() { tb.showAdding(false) })
}

func (tb *shortcutTable) renameMode(g *modeGroup, text string) {
	if strings.TrimSpace(text) == g.name {
		g.showRenaming(false)
		return
	}
	name, problem := parseModeName(text, tb.shownModes())
	if problem != "" {
		g.form.fail(problem)
		return
	}
	tb.apply(func(now shortcuts) shortcuts { return now.renamed(g.name, name) }, g.form.problem, func() { g.showRenaming(false) })
}

func (tb *shortcutTable) deleteMode(name string) {
	err := tb.k.confirm("delete mode "+name, "wm-mode-delete", func() {
		tb.apply(func(now shortcuts) shortcuts { return now.without(name) }, tb.problem, func() {})
	}, i18n.Str("mode", name))
	if err != nil {
		tb.problem.Error(locale.T().Get("wm-mode-delete-failed"), err, nil)
	}
}

// buildModes shows a group per mode stored, in name order.
func (tb *shortcutTable) buildModes() {
	tb.shown = tb.shownModes()
	tb.group = make([]*modeGroup, len(tb.shown))
	roots := make([]widget.Widget, len(tb.shown))
	for i, name := range tb.shown {
		g := tb.kept.Part(name, func() *modeGroup { return newModeGroup(tb, name) })
		g.refresh()
		tb.group[i], roots[i] = g, g.root
	}
	tb.kept.Settle()
	tb.groups.SetChildren(roots...)
	tb.applyFilter()
}

func (tb *shortcutTable) refresh() {
	tb.main.refresh()
	if !slices.Equal(tb.shownModes(), tb.shown) {
		tb.buildModes()
		return
	}
	for _, g := range tb.group {
		g.refresh()
	}
	tb.applyFilter()
}

// discardDraft drops the draft of the binds and of every mode's binds, as
// the row's reset puts them all back.
func (tb *shortcutTable) discardDraft() {
	tb.main.discardDraft()
	for _, g := range tb.group {
		g.list.discardDraft()
	}
}

// applyFilter narrows every list to the binds the search finds, and shows a
// mode while the search is empty or finds one of its binds; the modes'
// box shows only while one of them does, so an empty one adds no gap.
func (tb *shortcutTable) applyFilter() {
	tb.main.applyFilter()
	searching := strings.TrimSpace(tb.filter.Text()) != ""
	shown := false
	for _, g := range tb.group {
		g.list.applyFilter()
		g.root.SetVisible(!searching || g.list.anyShown())
		shown = shown || g.root.Visible()
	}
	tb.groups.SetVisible(shown)
}

// modeGroup is one mode in the table: its name, the chord entering it, its
// rename and delete, and its binds. Its header ends where its cards'
// headers end, so the chord entering it ends where its binds' do.
type modeGroup struct {
	tb     *shortcutTable
	name   string
	root   *widget.Box
	header *widget.Box
	enter  *actionChord
	none   *widget.Label
	form   *modeForm
	list   *cardList
}

func newModeGroup(tb *shortcutTable, name string) *modeGroup {
	t := locale.T()
	k := tb.k
	g := &modeGroup{tb: tb, name: name, root: gapBox(widget.Column), header: gapBox(widget.Row)}
	g.root.AddClass("card-group", "wm-mode")
	title := t.Get("wm-mode", i18n.Str("mode", name))
	heading := k.label(title, "card-group-title", css.Heading)
	heading.SetHAlign(widget.AlignStart)
	g.header.AppendAligned(heading, true, widget.AlignCenter)
	g.enter = newActionChord(k, tb.binds, tb.names, enterModeAction(name), t.Get("wm-mode-enter", i18n.Str("mode", name)))
	g.header.AppendAligned(g.enter.recorder, false, widget.AlignCenter)
	g.header.AppendAligned(k.iconButton(symbolic.Pencil, "wm-mode-rename", func() { g.showRenaming(true) }), false, widget.AlignCenter)
	g.header.AppendAligned(k.removeButton("wm-mode-delete-button", func() { tb.deleteMode(name) }), false, widget.AlignCenter)
	g.header.SetPadding(render.Insets{Right: hairline + cardInsets().Right})
	g.root.Append(g.header, false)
	g.form = newRenameModeForm(k, func(text string) { tb.renameMode(g, text) }, func() { g.showRenaming(false) })
	g.form.root.SetVisible(false)
	g.root.Append(g.form.widget(), false)
	g.none = wrapped(k.label(t.Get("wm-mode-unreachable"), css.Caption, css.Warning))
	g.root.Append(g.none, false)
	g.root.Append(g.enter.clash, false)
	spec := tb.bindCards(tb.inMode, []string{submapsKey, wmconfig.Each, wmconfig.Each}, func(items []map[string]any) func() error {
		modes, err := tb.modes.get()
		if err != nil {
			return func() error { return err }
		}
		if modes == nil {
			modes = map[string][]map[string]any{}
		}
		modes[name] = items
		return k.wm.checker(submapsKey)(encodeModes(modes))
	}, func() []clashOwner { return bindOwners(tb.binds.shown(), tb.names, "") })
	spec.search = func(item map[string]any) string { return tb.inMode.searchText(item) + " " + title }
	g.list = newCardList(k, slotOf[[]map[string]any](nestedPlace(k.wm.place(submapsKey), []string{name})), spec)
	g.root.Append(g.list.widget(), false)
	return g
}

func (g *modeGroup) showRenaming(open bool) {
	g.form.reset(g.name)
	g.form.root.SetVisible(open)
	g.header.SetVisible(!open)
}

func (g *modeGroup) refresh() {
	g.list.refresh()
	g.enter.refresh(g.tb.binds)
	g.none.SetVisible(!slices.ContainsFunc(g.tb.binds.shown(), func(it map[string]any) bool { return entersMode(it, g.name) }))
}

// modeForm asks for a mode's name, and with a chord for the chord entering
// it, saying below why what it was given cannot be taken.
type modeForm struct {
	onBox
	name    *widget.Entry
	chord   *widget.ShortcutRecorder
	problem *inlineState
}

// newAddModeForm is the form adding a mode: its name and the chord
// entering it.
func newAddModeForm(k *kit, onConfirm func(name, chord string), onCancel func()) *modeForm {
	f := &modeForm{chord: k.wmChordRecorder(locale.T().Get("wm-mode-chord"))}
	f.build(k, "wm-mode-add-confirm", func() { onConfirm(f.name.Text(), recorderChord(f.chord)) }, onCancel)
	return f
}

// newRenameModeForm is the form renaming a mode: its new name.
func newRenameModeForm(k *kit, onConfirm func(name string), onCancel func()) *modeForm {
	f := &modeForm{}
	f.build(k, "wm-mode-rename-confirm", func() { onConfirm(f.name.Text()) }, onCancel)
	return f
}

func (f *modeForm) build(k *kit, confirmKey string, confirm, onCancel func()) {
	t := locale.T()
	f.root = rootBox{gapBox(widget.Column), owned{f}}
	row := gapBox(widget.Row)
	row.AppendAligned(k.label(t.Get("wm-mode-name"), css.CaptionHeading, css.DimLabel), false, widget.AlignCenter)
	f.name = k.entry()
	f.name.SetPlaceholder(t.Get("wm-mode-name-placeholder"))
	f.name.SetAccessibleName(t.Get("wm-mode-name"))
	row.AppendAligned(f.name, true, widget.AlignCenter)
	f.name.OnActivate = func(string) { confirm() }
	if f.chord != nil {
		row.AppendAligned(f.chord, false, widget.AlignCenter)
	}
	row.AppendAligned(k.primaryButton(t.Get(confirmKey), confirm), false, widget.AlignCenter)
	row.AppendAligned(k.cancelButton(onCancel), false, widget.AlignCenter)
	f.root.Append(row, false)
	f.problem = k.inlineState()
	f.root.Append(f.problem.widget(), false)
}

func (f *modeForm) reset(name string) {
	f.name.SetText(name)
	if f.chord != nil {
		f.chord.SetAccel("")
	}
	f.problem.Clear()
}

// fail says problem, a sentence saying why the form cannot be applied.
func (f *modeForm) fail(problem string) { f.problem.Error(problem, nil, nil) }

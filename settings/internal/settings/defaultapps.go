package settings

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	defaultAppsID  = "default-apps"
	fileTypesShown = 40
	terminalPath   = "launcher.terminal"
	terminalIcon   = symbolic.Terminal
	appTileIconPx  = 32
	appTileW       = 168
)

type appCategory struct {
	key   string
	types []string
}

var appCategories = []appCategory{
	{"settings-default-web", []string{"x-scheme-handler/https", "x-scheme-handler/http", mediatype.HTML}},
	{"settings-default-mail", []string{mediatype.MailtoLink}},
	{"settings-default-calendar", []string{mediatype.Calendar}},
	{"settings-default-contacts", []string{mediatype.VCard}},
	{"settings-default-music", []string{mediatype.MP3, mediatype.FLAC, mediatype.Ogg}},
	{"settings-default-video", []string{mediatype.MP4, mediatype.Matroska, mediatype.WebM}},
	{"settings-default-images", []string{mediatype.PNG, mediatype.JPEG, mediatype.WebP}},
	{"settings-default-pdf", []string{mediatype.PDF}},
	{"settings-default-text", []string{mediatype.Text}},
	{"settings-default-files", []string{mediatype.Directory}},
}

func defaultAppsPage(*config.Config) pageSpec {
	return pageSpec{
		id: defaultAppsID, navKey: "settings-nav-default-apps", icon: symbolic.AppWindow,
		header:   "settings-page-default-apps",
		sections: []sectionSpec{{title: "settings-section-removable-drives", rows: fields("drives.automount")}},
		footer:   defaultAppsFooter,
		panel:    []panelSetting{{terminalPath, "settings-default-terminal", "settings-section-default-categories"}},
	}
}

type appScanner func(dirs, locales []string) []desktopentry.App

type appIndex struct {
	all    []desktopentry.App
	byType map[string][]desktopentry.App
	types  []string
	// desktops are the current desktops, which decide the apps shown.
	desktops []string
	resolve  opener.Resolver
	user     desktopentry.UserAssociations
	names    map[string]string
}

func indexApps(scan appScanner, env xdg.Env, locales []string, db *mime.Database) appIndex {
	describe := mimeDescriber(db)
	all := scan(desktopentry.ApplicationDirs(env), locales)
	ix := appIndex{byType: map[string][]desktopentry.App{}, names: map[string]string{}, desktops: desktopentry.CurrentDesktops(env)}
	for _, a := range all {
		if !a.ShouldShow(ix.desktops) && len(a.MimeTypes()) == 0 {
			continue
		}
		ix.all = append(ix.all, a)
		for _, t := range a.MimeTypes() {
			ix.byType[t] = append(ix.byType[t], a)
		}
	}
	for t := range ix.byType {
		ix.types = append(ix.types, t)
		ix.names[t] = cmp.Or(describe(t), t)
	}
	ix.resolve = opener.NewResolver(env, db, ix.all)
	slices.SortFunc(ix.types, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.ToLower(ix.names[a]), strings.ToLower(ix.names[b])), cmp.Compare(a, b))
	})
	return ix
}

func mimeDescriber(db *mime.Database) func(string) string {
	var langs []string
	for _, l := range locale.T().Languages() {
		langs = append(langs, l.String())
	}
	return func(mimeType string) string { return db.CommentIn(mimeType, langs) }
}

func (ix appIndex) candidates(types []string) []desktopentry.App {
	var out []desktopentry.App
	for _, t := range types {
		for _, a := range ix.resolve.Associated(t) {
			if !slices.ContainsFunc(out, func(b desktopentry.App) bool { return b.ID == a.ID }) {
				out = append(out, a)
			}
		}
	}
	slices.SortFunc(out, byDisplayName)
	return out
}

func (ix appIndex) terminals() []desktopentry.App {
	var out []desktopentry.App
	for _, a := range ix.all {
		if _, runs := execProgram(a.Exec()); runs && a.ShouldShow(ix.desktops) && isTerminal(a) {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, byDisplayName)
	return out
}

func (ix appIndex) current(mimeType string) string {
	if a, ok := ix.resolve.Default(mimeType); ok {
		return a.ID
	}
	return ""
}

func (ix appIndex) currentOf(types []string) (id string, mixed bool) {
	id = ix.current(types[0])
	for _, t := range types[1:] {
		if ix.current(t) != id {
			return "", true
		}
	}
	return id, false
}

type defaultApps struct {
	onBox
	k       *kit
	ix      appIndex
	cats    *widget.Box
	types   *widget.ItemGroup
	shown   []widget.Widget
	filter  *widget.SearchEntry
	problem *inlineState
	// indexed says the apps are read, which the tiles wait for.
	indexed  bool
	tiles    []*appTile
	terminal *appTile
	// heading holds the types' filter, over the rows, and more says that
	// more types match than are listed.
	heading, more widget.Widget
	rows          *widgets.KeptRows[string, string]
	icons         *dropdownIcons[string]
}

type defaultsWriter interface {
	setDefaults(r opener.Resolver, id string, types []string) error
	resetDefaults(r opener.Resolver, types []string) error
}

// portalDefaults writes defaults along with the choices the portal
// remembers in the permission store on the session bus dial reaches.
type portalDefaults struct {
	dial func() (*dbus.Conn, error)
}

func (p portalDefaults) setDefaults(r opener.Resolver, id string, types []string) error {
	return p.withChoices(func(ctx context.Context, s permissions.Store) error {
		return r.SetDefaults(ctx, s, id, types, permissions.HostApp)
	})
}

func (p portalDefaults) resetDefaults(r opener.Resolver, types []string) error {
	return p.withChoices(func(ctx context.Context, s permissions.Store) error { return r.ResetDefaults(ctx, s, types) })
}

func (p portalDefaults) withChoices(write func(context.Context, permissions.Store) error) error {
	conn, err := p.dial()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
	defer cancel()
	return write(ctx, permissions.Store{Conn: conn})
}

type indexedApps struct {
	ix  appIndex
	err error
}

func withUserAssociations(ix appIndex) indexedApps {
	user, err := desktopentry.ReadUserAssociations()
	ix.user = user
	return indexedApps{ix, err}
}

func defaultAppsFooter(k *kit) widget.Widget {
	d := &defaultApps{k: k, icons: newDropdownIcons(appIconRow)}
	d.rows = widgets.NewKeptRows(func(mimeType string) string { return mimeType }, d.chooser)
	d.root = rootBox{sectionStack(), owned{d}}
	d.problem = k.inlineState()
	d.root.Append(d.problem.widget(), false)
	d.cats = gapBox(widget.Column)
	d.root.Append(newSection(k, "settings-section-default-categories", d.cats), false)
	d.filter = widget.NewSearchEntry(widget.TextFace{Font: k.face, Px: k.textPx()}, locale.T().Get("settings-default-types-filter"))
	d.filter.SetDelay(0)
	d.filter.OnSearchChanged = func(string) { d.showTypes() }
	d.heading = newInsetRow(d.filter).widget()
	d.more = newInsetRow(k.note(locale.T().Get("settings-default-types-more"))).widget()
	d.types = widget.NewItemGroup(d.heading)
	d.root.Append(newSection(k, "settings-section-default-types", d.types), false)
	async(k, func() indexedApps {
		return withUserAssociations(indexApps(k.scanApps, k.env, k.host.entryLocales(), k.mime))
	}, d.reread)
	return d.widget()
}

func (d *defaultApps) fail(err error) {
	d.problem.Result(locale.T().Get("settings-default-apps-failed"), err)
}

func (d *defaultApps) reread(r indexedApps) {
	d.fail(r.err)
	d.show(r.ix)
}

func (d *defaultApps) write(change func(opener.Resolver) error) {
	ix := d.ix
	async(d.k, func() indexedApps {
		if err := change(ix.resolve); err != nil {
			return indexedApps{ix, err}
		}
		ix.resolve = opener.NewResolver(d.k.env, d.k.mime, ix.all)
		return withUserAssociations(ix)
	}, d.reread)
}

func (d *defaultApps) show(ix appIndex) {
	d.ix = ix
	if !d.indexed {
		d.indexed = true
		d.layTiles()
	}
	for i, c := range appCategories {
		d.tiles[i].show(d.categoryDefault(c.types))
	}
	d.configChanged()
	d.showTypes()
}

func (d *defaultApps) layTiles() {
	t := locale.T()
	tiles := widget.NewWrapBox(choiceCardGap, choiceCardGap, widget.JustifyEqual)
	tiles.AddClass("default-app-tiles")
	for _, c := range appCategories {
		tile := d.tile(t.Get(c.key))
		d.tiles = append(d.tiles, tile)
		tiles.Append(tile.widget())
	}
	if d.k.parts.shell {
		d.terminal = d.tile(t.Get("settings-default-terminal"))
		tiles.Append(d.terminal.widget())
	}
	d.cats.Append(newInsetRow(tiles).widget(), false)
}

// configChanged shows the terminal the config names now.
func (d *defaultApps) configChanged() {
	if d.terminal != nil {
		d.terminal.show(d.terminalDefault())
	}
}

// appTile is what opens with an app: its title over the app, reset below
// while the app is the user's own choice.
type appTile struct {
	onBox
	button *widget.Button
	icon   *widget.Icon
	title  *widget.Label
	app    *widget.Label
	reset  *widget.Button
	shown  shownDefault
}

// shownDefault is what a tile shows as the default: the app's icon ("" for
// the fallback) and its name, or the words standing in for one, what picks
// another, nil where there is none, and what goes back to the system's, nil
// where that is it.
type shownDefault struct {
	icon, name string
	pick       func(anchor widget.Widget)
	reset      func()
}

func (d *defaultApps) tile(title string) *appTile {
	th := widget.Current()
	face := widget.NewBox(widget.Column, th.Spacing/2, 0)
	face.SetPadding(render.Insets{Top: th.Spacing, Bottom: th.Spacing, Left: th.Padding, Right: th.Padding})
	tile := &appTile{icon: widget.NewThemeIcon(symbolic.NoApp, appTileIconPx), title: d.k.label(title), app: d.k.label("", css.Caption, css.DimLabel)}
	tile.root = rootBox{widget.NewBox(widget.Column, th.Spacing/2, 0), owned{tile}}
	face.AppendAligned(tile.icon, false, widget.AlignCenter)
	for _, l := range []*widget.Label{tile.title, tile.app} {
		l.SetEllipsize(widget.EllipsizeEnd)
		face.AppendAligned(l, false, widget.AlignCenter)
	}
	tile.button = d.k.roleButton(roleTile, face, func() {
		if d.k.pickers != nil {
			tile.shown.pick(tile.button)
		}
	})
	tile.button.SetSizeRequest(appTileW, -1)
	tile.button.SetAccessibleName(title)
	tile.root.Append(tile.button, false)
	tile.reset = d.resetFor(title, func() { tile.shown.reset() })
	tile.root.AppendAligned(tile.reset, false, widget.AlignCenter)
	return tile
}

func (a *appTile) show(now shownDefault) {
	a.shown = now
	a.icon.SetThemeName(cmp.Or(now.icon, symbolic.NoApp))
	a.app.SetText(now.name)
	a.button.SetTooltip(now.name)
	a.button.SetEnabled(now.pick != nil)
	a.reset.SetVisible(now.reset != nil)
}

func (d *defaultApps) resetFor(title string, reset func()) *widget.Button {
	b := d.k.resetButton("settings-default-reset-tooltip", reset).button
	b.SetAccessibleName(locale.T().Get("settings-default-reset-named", i18n.Str("name", title)))
	return b
}

func (d *defaultApps) typesReset(types []string) func() {
	if !d.ix.user.Overrides(types) {
		return nil
	}
	return func() { d.reset(types) }
}

func (d *defaultApps) reset(types []string) {
	d.write(func(r opener.Resolver) error { return d.k.defaults.resetDefaults(r, types) })
}

func (d *defaultApps) categoryDefault(types []string) shownDefault {
	t := locale.T()
	shown := shownDefault{reset: d.typesReset(types)}
	apps := d.ix.candidates(types)
	if len(apps) == 0 {
		shown.name = t.Get("settings-default-none")
		return shown
	}
	shown.pick = func(anchor widget.Widget) {
		openAppPicker(d.k, anchor, apps, func(a desktopentry.App) {
			d.write(func(r opener.Resolver) error { return d.k.defaults.setDefaults(r, a.ID, types) })
		})
	}
	current, mixed := d.ix.currentOf(types)
	i := slices.IndexFunc(apps, func(a desktopentry.App) bool { return a.ID == current })
	switch {
	case mixed:
		shown.name = t.Get("settings-default-mixed")
	case i < 0:
		shown.name = t.Get("settings-default-unset")
	default:
		shown.icon, shown.name = apps[i].Icon(), apps[i].DisplayName()
	}
	return shown
}

func (d *defaultApps) terminalDefault() shownDefault {
	current := d.k.store.config(terminalPath).Launcher.Terminal
	shown := shownDefault{icon: terminalIcon, name: cmp.Or(current, locale.T().Get("settings-default-terminal-auto"))}
	if !d.k.store.isDefault(terminalPath) {
		shown.reset = func() {
			d.fail(d.k.store.reset(terminalPath))
			d.configChanged()
		}
	}
	apps := d.ix.terminals()
	if len(apps) > 0 {
		shown.pick = func(anchor widget.Widget) {
			openAppPicker(d.k, anchor, apps, func(a desktopentry.App) {
				program, ok := execProgram(a.Exec())
				if !ok {
					d.fail(fmt.Errorf("settings: %s names no program to run", a.ID))
					return
				}
				d.fail(d.k.store.set(terminalPath, program))
				d.configChanged()
			})
		}
	}
	for _, a := range apps {
		if program, ok := execProgram(a.Exec()); ok && program == current {
			shown.icon, shown.name = cmp.Or(a.Icon(), terminalIcon), a.DisplayName()
			break
		}
	}
	return shown
}

func (d *defaultApps) showTypes() {
	filter := newWordFilter(d.filter.Text())
	var types []string
	more := false
	for _, mimeType := range d.ix.types {
		if !filter.matches(mimeType, d.ix.names[mimeType]) {
			continue
		}
		if len(types) == fileTypesShown {
			more = true
			break
		}
		types = append(types, mimeType)
	}
	d.shown = d.rows.Of(types)
	if more {
		d.shown = append(d.shown, d.more)
	}
	d.types.SetItems(append([]widget.Widget{d.heading}, d.shown...)...)
}

// chooser is the row of a file type: a dropdown of the apps that open it, or
// that there is none.
func (d *defaultApps) chooser(mimeType string) widgets.KeptRow[string] {
	title, types := d.ix.names[mimeType], []string{mimeType}
	row := d.k.row(title, "")
	row.AddClass("default-app")
	reset := d.resetFor(title, func() { d.reset(types) })
	row.withActions(reset)
	dd := widget.NewDropdownRows(widget.TextFace{Font: d.k.face, Px: d.k.textPx()}, nil, -1)
	dd.SetAccessibleName(title)
	row.withControl(dd)
	// ids are the apps of the dropdown's rows, "" for one that is none.
	var ids []string
	dd.OnSelect = func(i int) {
		if id := ids[i]; id != "" {
			d.write(func(r opener.Resolver) error { return d.k.defaults.setDefaults(r, id, types) })
		}
	}
	return widgets.KeptRow[string]{Root: row, Show: func(string) {
		reset.SetVisible(d.ix.user.Overrides(types))
		var rows []widget.DropdownRow
		var selected int
		rows, ids, selected = d.typeChoices(types)
		dd.SetVisible(len(rows) > 0)
		if len(rows) == 0 {
			row.SetDescription(locale.T().Get("settings-default-none"))
			return
		}
		row.SetDescription("")
		dd.SetRows(rows, selected)
	}}
}

// typeChoices are the rows a dropdown chooses the app of types among, the app
// of each and the one selected; none where no app opens them.
func (d *defaultApps) typeChoices(types []string) (rows []widget.DropdownRow, ids []string, selected int) {
	apps := d.ix.candidates(types)
	if len(apps) == 0 {
		return nil, nil, -1
	}
	if current, _ := d.ix.currentOf(types); !slices.ContainsFunc(apps, func(a desktopentry.App) bool { return a.ID == current }) {
		rows, ids = append(rows, widget.DropdownRow{Label: locale.T().Get("settings-default-unset")}), append(ids, "")
	} else {
		selected = slices.IndexFunc(apps, func(a desktopentry.App) bool { return a.ID == current })
	}
	for _, a := range apps {
		rows, ids = append(rows, widget.DropdownRow{Label: a.DisplayName(), Leading: d.icons.of(a.Icon())}), append(ids, a.ID)
	}
	return rows, ids, selected
}

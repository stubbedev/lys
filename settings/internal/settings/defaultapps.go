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
	d := &defaultApps{k: k}
	d.root = rootBox{sectionStack(), owned{d}}
	d.problem = k.inlineState()
	d.root.Append(d.problem.widget(), false)
	d.cats = gapBox(widget.Column)
	d.root.Append(newSection(k, "settings-section-default-categories", d.cats), false)
	d.filter = widget.NewSearchEntry(widget.TextFace{Font: k.face, Px: k.textPx()}, locale.T().Get("settings-default-types-filter"))
	d.filter.SetDelay(0)
	d.filter.OnSearchChanged = func(string) { d.showTypes() }
	d.types = widget.NewItemGroup(newInsetRow(d.filter).widget())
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
	d.cats.Clear()
	tiles := widget.NewWrapBox(choiceCardGap, choiceCardGap, widget.JustifyEqual)
	tiles.AddClass("default-app-tiles")
	t := locale.T()
	for _, c := range appCategories {
		tiles.Append(d.categoryTile(t.Get(c.key), c.types).widget())
	}
	if d.k.parts.shell {
		tiles.Append(d.terminalTile().widget())
	}
	d.cats.Append(newInsetRow(tiles).widget(), false)
	d.showTypes()
}

type appTile struct {
	onBox
	button *widget.Button
	title  *widget.Label
	app    *widget.Label
}

// shownApp is the app a tile shows as the default: its icon ("" for
// the fallback) and its name, or the words standing in for one.
type shownApp struct{ icon, name string }

func (d *defaultApps) tile(title string, shown shownApp, pick func(anchor widget.Widget), reset func()) *appTile {
	icon, app := shown.icon, shown.name
	th := widget.Current()
	face := widget.NewBox(widget.Column, th.Spacing/2, 0)
	face.SetPadding(render.Insets{Top: th.Spacing, Bottom: th.Spacing, Left: th.Padding, Right: th.Padding})
	face.AppendAligned(widget.NewThemeIcon(cmp.Or(icon, symbolic.NoApp), appTileIconPx), false, widget.AlignCenter)
	tile := &appTile{title: d.k.label(title), app: d.k.label(app, css.Caption, css.DimLabel)}
	tile.root = rootBox{widget.NewBox(widget.Column, th.Spacing/2, 0), owned{tile}}
	for _, l := range []*widget.Label{tile.title, tile.app} {
		l.SetEllipsize(widget.EllipsizeEnd)
		face.AppendAligned(l, false, widget.AlignCenter)
	}
	tile.button = d.k.roleButton(roleTile, face, nil)
	tile.button.SetSizeRequest(appTileW, -1)
	tile.button.SetAccessibleName(title)
	tile.button.SetTooltip(app)
	if pick == nil {
		tile.button.SetEnabled(false)
	} else {
		tile.button.OnClick = func() {
			if d.k.pickers != nil {
				pick(tile.button)
			}
		}
	}
	tile.root.Append(tile.button, false)
	if reset != nil {
		tile.root.AppendAligned(d.resetFor(title, reset), false, widget.AlignCenter)
	}
	return tile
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
	return func() { d.write(func(r opener.Resolver) error { return d.k.defaults.resetDefaults(r, types) }) }
}

func (d *defaultApps) categoryTile(title string, types []string) *appTile {
	t := locale.T()
	reset := d.typesReset(types)
	apps := d.ix.candidates(types)
	if len(apps) == 0 {
		return d.tile(title, shownApp{"", t.Get("settings-default-none")}, nil, reset)
	}
	pick := func(anchor widget.Widget) {
		openAppPicker(d.k, anchor, apps, func(a desktopentry.App) {
			d.write(func(r opener.Resolver) error { return d.k.defaults.setDefaults(r, a.ID, types) })
		})
	}
	current, mixed := d.ix.currentOf(types)
	i := slices.IndexFunc(apps, func(a desktopentry.App) bool { return a.ID == current })
	switch {
	case mixed:
		return d.tile(title, shownApp{"", t.Get("settings-default-mixed")}, pick, reset)
	case i < 0:
		return d.tile(title, shownApp{"", t.Get("settings-default-unset")}, pick, reset)
	}
	return d.tile(title, shownApp{apps[i].Icon(), apps[i].DisplayName()}, pick, reset)
}

func (d *defaultApps) terminalTile() *appTile {
	t := locale.T()
	title := t.Get("settings-default-terminal")
	current := d.k.store.svc.Config().Launcher.Terminal
	var reset func()
	if !d.k.store.isDefault(terminalPath) {
		reset = func() {
			d.fail(d.k.store.reset(terminalPath))
			d.show(d.ix)
		}
	}
	apps := d.ix.terminals()
	var pick func(anchor widget.Widget)
	if len(apps) > 0 {
		pick = func(anchor widget.Widget) {
			openAppPicker(d.k, anchor, apps, func(a desktopentry.App) {
				program, ok := execProgram(a.Exec())
				if !ok {
					d.fail(fmt.Errorf("settings: %s names no program to run", a.ID))
					return
				}
				d.fail(d.k.store.set(terminalPath, program))
				d.show(d.ix)
			})
		}
	}
	if current == "" {
		return d.tile(title, shownApp{terminalIcon, t.Get("settings-default-terminal-auto")}, pick, reset)
	}
	for _, a := range apps {
		if program, ok := execProgram(a.Exec()); ok && program == current {
			return d.tile(title, shownApp{cmp.Or(a.Icon(), terminalIcon), a.DisplayName()}, pick, reset)
		}
	}
	return d.tile(title, shownApp{terminalIcon, current}, pick, reset)
}

func (d *defaultApps) showTypes() {
	for _, w := range d.shown {
		d.types.Remove(w)
	}
	d.shown = d.shown[:0]
	filter := newWordFilter(d.filter.Text())
	for _, mimeType := range d.ix.types {
		name := d.ix.names[mimeType]
		if !filter.matches(mimeType, name) {
			continue
		}
		if len(d.shown) == fileTypesShown {
			d.showType(newInsetRow(d.k.note(locale.T().Get("settings-default-types-more"))).widget())
			break
		}
		d.showType(d.chooser(name, []string{mimeType}))
	}
}

func (d *defaultApps) showType(w widget.Widget) {
	d.types.Append(w)
	d.shown = append(d.shown, w)
}

func (d *defaultApps) chooser(title string, types []string) widget.Widget {
	apps := d.ix.candidates(types)
	row := d.k.row(title, "")
	row.AddClass("default-app")
	if reset := d.typesReset(types); reset != nil {
		row.withActions(d.resetFor(title, reset))
	}
	if len(apps) == 0 {
		row.SetDescription(locale.T().Get("settings-default-none"))
		return row
	}
	current, mixed := d.ix.currentOf(types)
	items := make([]widget.DropdownRow, 0, len(apps)+1)
	selected := 0
	switch {
	case mixed:
		items = append(items, widget.DropdownRow{Label: locale.T().Get("settings-default-mixed")})
	case !slices.ContainsFunc(apps, func(a desktopentry.App) bool { return a.ID == current }):
		items = append(items, widget.DropdownRow{Label: locale.T().Get("settings-default-unset")})
	}
	for _, a := range apps {
		if a.ID == current {
			selected = len(items)
		}
		items = append(items, widget.DropdownRow{Label: a.DisplayName(), Leading: appIconRow(a.Icon())})
	}
	offset := len(items) - len(apps)
	dd := widget.NewDropdownRows(widget.TextFace{Font: d.k.face, Px: d.k.textPx()}, items, selected)
	dd.SetAccessibleName(title)
	dd.OnSelect = func(i int) {
		if i < offset {
			return
		}
		id := apps[i-offset].ID
		d.write(func(r opener.Resolver) error { return d.k.defaults.setDefaults(r, id, types) })
	}
	return row.withControl(dd)
}

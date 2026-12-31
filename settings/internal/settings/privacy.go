package settings

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

var windowsPerRow = rangeSpec{
	axis:  linearAxis(1, 12, 1),
	unit:  "settings-range-windows",
	names: [2]string{"settings-share-picker-windows-min-per-row", "settings-share-picker-windows-max-per-row"},
}

func privacyPage(*config.Config) pageSpec {
	return pageSpec{
		id: settingspage.PrivacyID, navKey: "settings-nav-privacy", icon: symbolic.Eye,
		header: "settings-page-privacy",
		sections: []sectionSpec{
			{title: "settings-section-screen-share", rows: []rowSpec{field("portal.screen-cast.reminder-days", durationChips(inDays, after(7*day), after(30*day), after(90*day), zeroAs(never)))}},
			{title: "settings-section-share-picker", lead: sharePickerTry, rows: []rowSpec{
				field("share-picker.default-page", pictureChoice(sharePickerPagePictures)),
				field("share-picker.hide-token-restore", invertedSwitch("settings-share-picker-offer-restore")),
			}},
			{title: "settings-section-share-picker-layout", advanced: true, rows: []rowSpec{
				field("share-picker.width", sizeBase(config.SharePickerWidthBaseRem)),
				field("share-picker.height", sizeBase(config.SharePickerHeightBaseRem)),
				field("share-picker.widget-size", sizeBase(config.SharePickerWidgetBaseRem)),
				field("share-picker.resize-size", countChips(inVideoLines, 360, 480, 720, 1080)),
			}},
			{title: "settings-section-share-picker-windows", advanced: true, rows: []rowSpec{
				field("share-picker.windows-spacing", sizeBase(config.SharePickerWindowsSpacingBaseRem)),
				rangeRow("share-picker.windows-min-per-row", "share-picker.windows-max-per-row", "settings-share-picker-windows-per-row", windowsPerRow),
			}},
			{title: "settings-section-share-picker-outputs", advanced: true, rows: []rowSpec{
				field("share-picker.outputs-spacing", sizeBase(config.SharePickerOutputsSpacingBaseRem)),
				field("share-picker.outputs-show-label"), field("share-picker.outputs-respect-scaling"),
			}},
			{title: "settings-section-lockdown", rows: fields("portal.lockdown.disable-camera", "portal.lockdown.disable-microphone",
				"portal.lockdown.disable-location", "portal.lockdown.disable-sound-output", "portal.lockdown.disable-printing",
				"portal.lockdown.disable-save-to-disk", "portal.lockdown.disable-application-handlers")},
			{title: "settings-section-app-launchers", rows: []rowSpec{field("portal.dynamic-launcher.install-token-apps", hintedList("settings-portal-installer-placeholder"))}},
			{title: "settings-section-clipboard", rows: fields("clipboard.persist", "clipboard.history-mib", "clipboard.pinned-mib")},
		},
		footer:   grantsFooter,
		related:  linksTo(privacyLinks...),
		animates: "animations.share-picker",
	}
}

// previewSharePicker shows lys-shell's share picker, whose answer shares
// nothing.
func previewSharePicker(dial func() (*dbus.Conn, error)) error {
	return askShell(dial, func(ctx context.Context, conn *dbus.Conn) error {
		return sharepickeripc.NewClient(conn).Preview(ctx)
	})
}

// sharePickerTry is the share picker card's first row, opening the
// picker as an app sharing the screen would.
func sharePickerTry(k *kit) rowPart {
	try := newTryButton(k, "settings-share-picker-open", k.previewPicker)
	return k.keyRow("settings-share-picker-preview").withControl(try.widget())
}

type grantStore interface {
	List(ctx context.Context) ([]permissions.App, error)
	Revoke(ctx context.Context, app string, table permissions.Table, id string) (int, error)
	Set(ctx context.Context, app string, table permissions.Table, id string, perms []string) error
	Watch(ctx context.Context, changed func(), failed func(error)) (*dbusx.Watch, error)
}

const grantsTimeout = 5 * time.Second

var (
	switchedTables   = []permissions.Table{permissions.Background, permissions.Notifications}
	readOnlyTables   = []permissions.Table{permissions.GameMode, permissions.Realtime}
	permissionYes    = []string{"yes"}
	permissionNo     = []string{"no"}
	grantsByResource = 0
	grantsByApp      = 1
)

func openGrants() (grantStore, func(), error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, nil, fmt.Errorf("connect to the session bus: %w", err)
	}
	return permissions.Store{Conn: conn, ShortcutsPath: permissions.ShortcutsPath()}, func() { _ = conn.Close() }, nil
}

func withStore[T any](store grantStore, fn func(context.Context, grantStore) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(context.Background(), grantsTimeout)
	defer cancel()
	return fn(ctx, store)
}

type grantsListing struct {
	apps []permissions.App
	err  error
}

type grantsList struct {
	onBox
	k         *kit
	store     grantStore
	release   func()
	watch     *dbusx.Watch
	rows      *widget.ItemGroup
	heads     *widgets.KeptRows[grantHeadShape, grantHead]
	grants    *widgets.KeptRows[grantShape, grantLine]
	state     *cardState
	view      *choicePick
	apps      []permissions.App
	installed installedApps
	opened    map[privacyResource]bool
	inUse     *inUseStrip
	// failedKey and failure are the change to a grant that failed last,
	// shown with the next render.
	failedKey string
	failure   error
	// unreadable is why the grants cannot be listed, nil while they can.
	unreadable error
}

// unidentifiedApp is the app ID xdg-desktop-portal records for a caller
// whose ID it could not read.
const unidentifiedApp = "[Invalid UTF-8]"

var privacyLinks = []pageLink{
	{"lock", "settings-privacy-link-lock-detail"},
	{"launcher-modes", "settings-privacy-link-launcher-detail"},
	{string(config.ModuleMedia), "settings-privacy-link-media-detail"},
}

func grantsFooter(k *kit) widget.Widget {
	t := locale.T()
	l := &grantsList{k: k, rows: widget.NewItemGroup(), state: k.cardState(), opened: map[privacyResource]bool{}}
	l.heads, l.grants = widgets.NewKeptRows(grantHead.shape, l.headRow), widgets.NewKeptRows(grantLine.shape, l.grantRow)
	l.root = rootBox{sectionStack(), owned{l}}
	l.view = newChoicePick(k, []string{t.Get("settings-privacy-by-permission"), t.Get("settings-privacy-by-app")}, grantsByResource)
	l.view.SetAccessibleName(t.Get("settings-privacy-view"))
	l.view.OnSelect = func(int) { l.render() }
	l.inUse = newInUseStrip(l)
	l.root.Append(l.inUse.widget(), false)
	body := widget.NewItemGroup(k.row(t.Get("settings-privacy-view"), "").withControl(l.view), l.rows)
	l.root.Append(newSection(k, "settings-section-app-permissions", body), false)
	k.withInstalledApps(func(ix installedApps) {
		l.installed = ix
		l.render()
		l.inUse.render()
	})
	store, release, err := k.grants()
	if err != nil {
		l.unreadable = err
		l.render()
		return l.widget()
	}
	l.store, l.release = store, release
	watch, err := store.Watch(context.Background(), func() { k.invoke(l.reload) }, func(err error) {
		log.Printf("settings: a permission store signal: %v", err)
	})
	if err != nil {
		log.Printf("settings: follow the permission store: %v", err)
	}
	l.watch = watch
	l.reload()
	return l.widget()
}

func (l *grantsList) close() {
	l.inUse.close()
	if l.watch != nil {
		if err := l.watch.Stop(); err != nil {
			log.Printf("settings: stop following the permission store: %v", err)
		}
		l.watch = nil
	}
	if l.release != nil {
		l.release()
		l.release = nil
	}
	l.store = nil
}

func (l *grantsList) reload() {
	if l.store == nil {
		return
	}
	store := l.store
	async(l.k, func() grantsListing {
		apps, err := withStore(store, func(ctx context.Context, s grantStore) ([]permissions.App, error) { return s.List(ctx) })
		return grantsListing{apps, err}
	}, func(r grantsListing) {
		l.apps, l.unreadable = r.apps, r.err
		if r.err != nil {
			log.Printf("settings: list the apps' grants: %v", r.err)
		}
		l.render()
	})
}

func (l *grantsList) render() {
	t := locale.T()
	var heads []grantHead
	switch {
	case l.unreadable != nil:
		l.state.Unavailable(symbolic.ShieldCheck, t.Get("settings-privacy-unavailable"), l.unreadable)
	case l.failure == nil && len(l.apps) == 0:
		l.state.Empty(symbolic.ShieldCheck, t.Get("settings-privacy-none"))
	default:
		if l.failure != nil {
			l.state.Error(t.Get(l.failedKey), l.failure, nil)
			l.failure = nil
		} else {
			l.state.Clear()
		}
		heads = l.byApp()
		if l.view.Selected() == grantsByResource {
			heads = l.byResource()
		}
	}
	l.show(heads)
}

// show lists the grants under heads.
func (l *grantsList) show(heads []grantHead) {
	var lines []grantLine
	for _, h := range heads {
		lines = append(lines, h.grants...)
	}
	grants := l.grants.Of(lines)
	rows := []widget.Widget{l.state.widget()}
	for i, row := range l.heads.Of(heads) {
		n := len(heads[i].grants)
		rows = append(append(rows, row), grants[:n]...)
		grants = grants[n:]
	}
	l.rows.SetItems(rows...)
}

// grantHead heads the grants of an app or of a resource, which folds: the
// grants listed under it are those it shows.
type grantHead struct {
	grantHeadShape
	title, detail string
	open          bool
	grants        []grantLine
}

// grantHeadShape is what a heading is built of: the app it is for, or the
// resource.
type grantHeadShape struct {
	app, icon string
	resource  privacyResource
	folds     bool
}

func (h grantHead) shape() grantHeadShape { return h.grantHeadShape }

// grantLine is a grant as its row shows it, led by icon unless that is "".
type grantLine struct {
	app, title, icon string
	grant            permissions.Grant
}

// grantShape is what the row of a grant is built of.
type grantShape struct {
	app, icon, id string
	table         permissions.Table
}

func (g grantLine) shape() grantShape { return grantShape{g.app, g.icon, g.grant.ID, g.grant.Table} }

func (l *grantsList) byApp() []grantHead {
	heads := make([]grantHead, len(l.apps))
	for i, app := range l.apps {
		h := grantHead{app: app.ID, icon: l.appIcon(app.ID), title: l.appTitle(app.ID)}
		if h.title != app.ID && app.ID != unidentifiedApp {
			h.detail = app.ID
		}
		for _, g := range app.Grants {
			h.grants = append(h.grants, grantLine{app: app.ID, title: i18n.Detail(locale.T().Get("settings-privacy-table-"+string(g.Table)), g.ID), grant: g})
		}
		heads[i] = h
	}
	return heads
}

func (l *grantsList) byResource() []grantHead {
	t := locale.T()
	var heads []grantHead
	for _, r := range privacyResources {
		held := resourceGrants(l.apps, r)
		if len(held) == 0 && !r.core {
			continue
		}
		h := grantHead{
			resource: r, icon: r.icon, folds: len(held) > 0,
			title: t.Get(r.key), detail: t.Get("settings-privacy-resource-apps", i18n.Int("count", countApps(held))),
			open: l.opened[r],
		}
		if h.folds && h.open {
			for _, g := range held {
				h.grants = append(h.grants, grantLine{app: g.app, title: l.appTitle(g.app), icon: l.appIcon(g.app), grant: g.grant})
			}
		}
		heads = append(heads, h)
	}
	return heads
}

func (l *grantsList) headRow(h grantHead) widgets.KeptRow[grantHead] {
	row := l.k.row("", "")
	row.AddClass("settings-privacy-app")
	if h.resource == (privacyResource{}) {
		row.SetMedia(widget.NewThemeIcon(h.icon, l.k.px(appIconPx)), widget.MediaBare)
	} else {
		row.SetMedia(l.k.icon(h.icon), widget.MediaTile)
	}
	describe := func(h grantHead) {
		row.SetTitle(h.title)
		row.SetDescription(h.detail)
	}
	if !h.folds {
		return widgets.KeptRow[grantHead]{Root: row, Show: describe}
	}
	r := h.resource
	fold := l.k.rowDisclosure(row, h.open, func(open bool) {
		if open != l.opened[r] {
			l.opened[r] = open
			l.render()
		}
	})
	return widgets.KeptRow[grantHead]{Root: row, Show: func(h grantHead) {
		describe(h)
		fold.setOpen(h.open)
	}}
}

// appTitle names the app an ID stands for: its installed name, the apps
// outside a sandbox for the empty ID, or the ID itself.
func (l *grantsList) appTitle(id string) string {
	t := locale.T()
	switch id {
	case "":
		return t.Get("settings-privacy-host-apps")
	case unidentifiedApp:
		return t.Get("settings-privacy-unknown-app")
	}
	if a, ok := l.installed.byID[id]; ok && a.DisplayName() != "" {
		return a.DisplayName()
	}
	return id
}

func (l *grantsList) appIcon(id string) string {
	if a, ok := l.installed.byID[id]; ok && a.Icon() != "" {
		return a.Icon()
	}
	return symbolic.NoApp
}

func (l *grantsList) grantRow(line grantLine) widgets.KeptRow[grantLine] {
	t := locale.T()
	app, g := line.app, line.grant
	row := l.k.row("", "")
	row.AddClass("settings-privacy-grant")
	if line.icon != "" {
		row.SetMedia(widget.NewThemeIcon(line.icon, l.k.px(appIconPx)), widget.MediaBare)
	}
	describe := func(line grantLine) {
		row.SetTitle(line.title)
		row.SetDescription(grantWords(line.grant))
	}
	switch {
	case slices.Contains(readOnlyTables, g.Table):
		row.withControl(l.k.label(t.Get("settings-privacy-read-only"), css.Caption, css.DimLabel))
		return widgets.KeptRow[grantLine]{Root: row, Show: describe}
	case slices.Contains(switchedTables, g.Table):
		sw := widget.NewSwitch(false)
		sw.SetAccessibleName(app + " " + t.Get("settings-privacy-table-"+string(g.Table)))
		sw.OnChanged = func(on bool) {
			perms := permissionNo
			if on {
				perms = permissionYes
			}
			l.act(func(ctx context.Context, s grantStore) error { return s.Set(ctx, app, g.Table, g.ID, perms) }, "settings-privacy-set-failed")
		}
		row.withControl(sw)
		return widgets.KeptRow[grantLine]{Root: row, Show: func(line grantLine) {
			describe(line)
			showOn(sw, slices.Contains(strings.Split(line.grant.Value, ","), "yes"))
		}}
	}
	var revoke *widget.Button
	revoke = l.k.removeButton("settings-privacy-revoke", func() { l.confirmRevoke(revoke, app, g) })
	row.withControl(revoke)
	return widgets.KeptRow[grantLine]{Root: row, Show: func(line grantLine) {
		describe(line)
		revoke.SetEnabled(true)
	}}
}

// confirmRevoke asks before revoking app's grant g, revoke going inert
// while the revocation is on its way.
func (l *grantsList) confirmRevoke(revoke *widget.Button, app string, g permissions.Grant) {
	what := fmt.Sprintf("revoke the %s grant %s of %q", g.Table, g.ID, app)
	err := l.k.confirm(what, "settings-privacy-revoke-grant", func() {
		revoke.SetEnabled(false)
		l.act(func(ctx context.Context, s grantStore) error {
			_, err := s.Revoke(ctx, app, g.Table, g.ID)
			return err
		}, "settings-privacy-revoke-failed")
	}, i18n.Str("app", l.appTitle(app)), i18n.Str("permission", locale.T().Get("settings-privacy-table-"+string(g.Table))))
	if err != nil {
		l.failedKey, l.failure = "settings-privacy-revoke-failed", err
		l.render()
	}
}

func grantWords(g permissions.Grant) string {
	if g.Table == permissions.Shortcuts {
		return g.Value
	}
	t := locale.T()
	tokens := strings.Split(g.Value, ",")
	words := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if at, err := strconv.ParseInt(token, 10, 64); err == nil && g.Table == permissions.Location {
			words = append(words, t.Get("settings-privacy-last-used", i18n.Str("date", t.Date(time.Unix(at, 0)))))
			continue
		}
		words = append(words, t.Get("settings-privacy-value", i18n.Str("value", strings.ToLower(token))))
	}
	return strings.Join(words, ", ")
}

func (l *grantsList) act(change func(context.Context, grantStore) error, failedKey string) {
	store := l.store
	async(l.k, func() error {
		_, err := withStore(store, func(ctx context.Context, s grantStore) (struct{}, error) { return struct{}{}, change(ctx, s) })
		return err
	}, func(err error) {
		if err != nil {
			log.Printf("settings: change a grant: %v", err)
			l.failedKey, l.failure = failedKey, err
		}
		l.reload()
	})
}

func wrapped(l *widget.Label) *widget.Label {
	l.SetWrap(true)
	return l
}

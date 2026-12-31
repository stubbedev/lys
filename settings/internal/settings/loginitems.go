package settings

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/nixstore"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/systemd1"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	loginItemsID      = "login-items"
	autostartDirName  = "autostart"
	desktopSuffix     = ".desktop"
	keyHidden         = "Hidden"
	keySkip           = "X-systemd-skip"
	loginItemsTimeout = 5 * time.Second
	statusDotPx       = 8
)

var sessionTargets = []string{"graphical-session.target", "lys-wm-session.target"}

func loginItemsPage(*config.Config) pageSpec {
	return pageSpec{
		id: loginItemsID, navKey: "settings-nav-login-items", icon: symbolic.Power,
		header:   "settings-page-login-items",
		lead:     loginItemsLead,
		sections: []sectionSpec{{title: "settings-section-login-commands", advanced: true, rows: []rowSpec{wmField("autostart", commandList)}}},
	}
}

type autostartDirs struct {
	user   string
	system []string
}

func (h host) autostartDirs() (autostartDirs, error) {
	config, err := h.configHome()
	if err != nil {
		return autostartDirs{}, fmt.Errorf("find the user's autostart directory: %w", err)
	}
	system := h.env.ConfigDirs()
	d := autostartDirs{user: filepath.Join(config, autostartDirName), system: make([]string, len(system))}
	for i, dir := range system {
		d.system[i] = filepath.Join(dir, autostartDirName)
	}
	return d, nil
}

// autostart is the autostart entries on files: the user's, which the
// page writes, over the system's, their names read for locales.
type autostart struct {
	files   hostFiles
	dirs    autostartDirs
	locales []string
}

func (h host) autostart() (autostart, error) {
	d, err := h.autostartDirs()
	if err != nil {
		return autostart{}, err
	}
	return autostart{files: h.files, dirs: d, locales: h.entryLocales()}, nil
}

type autostartEntry struct {
	id, name, icon string
	user, system   string
	enabled        bool
}

func (e autostartEntry) removable() bool { return e.user != "" && e.system == "" }

func (a autostart) read(desktops []string) ([]autostartEntry, error) {
	byID := map[string]*autostartEntry{}
	var order []string
	scan := func(dir string, user bool) error {
		files, err := a.files.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the autostart directory %s: %w", dir, err)
		}
		for _, f := range files {
			id := f.Name()
			if f.IsDir() || !strings.HasSuffix(id, desktopSuffix) {
				continue
			}
			e, seen := byID[id]
			if !seen {
				e = &autostartEntry{id: id}
				byID[id] = e
				order = append(order, id)
			}
			path := filepath.Join(dir, id)
			switch {
			case user:
				e.user = path
			case e.system == "":
				e.system = path
			}
		}
		return nil
	}
	if err := scan(a.dirs.user, true); err != nil {
		return nil, err
	}
	for _, dir := range a.dirs.system {
		if err := scan(dir, false); err != nil {
			return nil, err
		}
	}
	out := make([]autostartEntry, 0, len(order))
	for _, id := range order {
		e := byID[id]
		path := cmp.Or(e.user, e.system)
		data, err := a.files.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read the autostart entry %s: %w", path, err)
		}
		kf, err := desktopentry.ParseKeyFile(data, a.locales)
		if err != nil {
			return nil, fmt.Errorf("read the autostart entry %s: %w", path, err)
		}
		e.name, _ = kf.LocaleString(desktopentry.DesktopGroup, "Name")
		e.name = cmp.Or(e.name, strings.TrimSuffix(id, desktopSuffix))
		e.icon, _ = kf.String(desktopentry.DesktopGroup, "Icon")
		e.enabled = !kf.Bool(desktopentry.DesktopGroup, keyHidden) && !kf.Bool(desktopentry.DesktopGroup, keySkip) && kf.ShownIn(desktops)
		out = append(out, *e)
	}
	slices.SortStableFunc(out, func(a, b autostartEntry) int { return cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name)) })
	return out, nil
}

func (a autostart) set(e autostartEntry, on bool) error {
	source := cmp.Or(e.user, e.system)
	data, err := a.files.ReadFile(source)
	if err != nil {
		return fmt.Errorf("read the autostart entry %s: %w", source, err)
	}
	data = desktopentry.SetKey(data, desktopentry.DesktopGroup, keyHidden, strconv.FormatBool(!on))
	return a.writeUserEntry(e.id, data)
}

func (a autostart) writeUserEntry(id string, data []byte) error {
	if err := a.files.MkdirAll(a.dirs.user, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", a.dirs.user, err)
	}
	path := filepath.Join(a.dirs.user, id)
	if err := a.files.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write the autostart entry %s: %w", path, err)
	}
	return nil
}

func (a autostart) add(app desktopentry.App) error {
	data, err := a.files.ReadFile(app.Path)
	if err != nil {
		return fmt.Errorf("read the desktop entry %s: %w", app.Path, err)
	}
	return a.writeUserEntry(filepath.Base(app.ID), data)
}

func (a autostart) remove(e autostartEntry) error {
	if !e.removable() {
		return fmt.Errorf("the autostart entry %s is the system's, not yours to remove", e.id)
	}
	if err := a.files.Remove(e.user); err != nil {
		return fmt.Errorf("remove the autostart entry %s: %w", e.user, err)
	}
	return nil
}

type userUnit struct {
	name, description, active, fileState, path string
}

type unitStatus int

const (
	unitStopped unitStatus = iota
	unitRunning
	unitChanging
	unitFailed
)

func (u userUnit) status() unitStatus {
	switch u.active {
	case "active":
		return unitRunning
	case "activating", "deactivating", "reloading":
		return unitChanging
	case "failed":
		return unitFailed
	}
	return unitStopped
}

func (s unitStatus) color(th *widget.Theme) render.Color {
	switch s {
	case unitRunning:
		return th.SuccessColor()
	case unitChanging:
		return th.WarningColor()
	case unitFailed:
		return th.ErrorColor()
	case unitStopped:
	}
	return th.TextMuted
}

func statusDot(status unitStatus, words string) *widget.DrawingArea {
	dot := widget.NewDrawingArea(statusDotPx, statusDotPx)
	dot.AddClass("login-item-status")
	dot.SetAccessibleName(words)
	dot.OnDraw = func(cv *render.Canvas, r render.Rect) {
		cv.RoundedRect(r, statusDotPx/2, status.color(widget.Current()))
	}
	return dot
}

func (u userUnit) nix() bool { return nixstore.Holds(u.path) }

func (u userUnit) switchable() bool {
	return !u.nix() && (u.fileState == "enabled" || u.fileState == "disabled")
}

type userManager interface {
	units(ctx context.Context) ([]userUnit, error)
	setEnabled(ctx context.Context, name string, on bool) error
}

type systemdUser struct {
	conn    *dbus.Conn
	resolve func(string) (string, error)
}

func (s systemdUser) manager() dbus.BusObject { return s.conn.Object(systemd1.BusName, systemd1.Path) }

func (s systemdUser) units(ctx context.Context) ([]userUnit, error) {
	var names []string
	for _, target := range sessionTargets {
		var path dbus.ObjectPath
		if err := s.manager().CallWithContext(ctx, systemd1.ManagerInterface+".LoadUnit", 0, target).Store(&path); err != nil {
			return nil, fmt.Errorf("load %s: %w", target, err)
		}
		wants, err := dbusx.Get[[]string](ctx, s.conn.Object(systemd1.BusName, path), systemd1.UnitInterface, "Wants")
		if err != nil {
			return nil, fmt.Errorf("read what %s wants: %w", target, err)
		}
		for _, w := range wants {
			if strings.HasSuffix(w, ".service") && !slices.Contains(names, w) {
				names = append(names, w)
			}
		}
	}
	slices.Sort(names)
	if len(names) == 0 {
		return nil, nil
	}
	var files []struct {
		Path  string
		State string
	}
	if err := s.manager().CallWithContext(ctx, systemd1.ManagerInterface+".ListUnitFilesByPatterns", 0, []string{}, names).Store(&files); err != nil {
		return nil, fmt.Errorf("list the unit files of %v: %w", names, err)
	}
	var listed []systemd1.ListedUnit
	if err := s.manager().CallWithContext(ctx, systemd1.ManagerInterface+".ListUnitsByNames", 0, names).Store(&listed); err != nil {
		return nil, fmt.Errorf("list the units %v: %w", names, err)
	}
	out := make([]userUnit, len(names))
	for i, n := range names {
		out[i] = userUnit{name: n, active: "inactive"}
	}
	at := func(name string) *userUnit {
		i, ok := slices.BinarySearch(names, name)
		if !ok {
			return nil
		}
		return &out[i]
	}
	for _, f := range files {
		if u := at(filepath.Base(f.Path)); u != nil {
			u.fileState, u.path = f.State, f.Path
			if resolved, err := s.resolve(f.Path); err == nil {
				u.path = resolved
			}
		}
	}
	for _, l := range listed {
		if u := at(l.Name); u != nil {
			u.description, u.active = l.Description, l.Active
		}
	}
	return out, nil
}

func (s systemdUser) setEnabled(ctx context.Context, name string, on bool) error {
	var call *dbus.Call
	if on {
		call = s.manager().CallWithContext(ctx, systemd1.ManagerInterface+".EnableUnitFiles", 0, []string{name}, false, true)
	} else {
		call = s.manager().CallWithContext(ctx, systemd1.ManagerInterface+".DisableUnitFiles", 0, []string{name}, false)
	}
	if call.Err != nil {
		return fmt.Errorf("turn %s %s: %w", name, map[bool]string{true: "on", false: "off"}[on], call.Err)
	}
	if err := s.manager().CallWithContext(ctx, systemd1.ManagerInterface+".Reload", 0).Err; err != nil {
		return fmt.Errorf("reload the user manager after %s: %w", name, err)
	}
	return nil
}

func openUserManager() (userManager, func(), error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, nil, fmt.Errorf("connect to the session bus: %w", err)
	}
	return systemdUser{conn: conn, resolve: filepath.EvalSymlinks}, func() { _ = conn.Close() }, nil
}

func withUserManager[T any](open func() (userManager, func(), error), fn func(context.Context, userManager) (T, error)) (T, error) {
	var zero T
	m, closeManager, err := open()
	if err != nil {
		return zero, err
	}
	defer closeManager()
	ctx, cancel := context.WithTimeout(context.Background(), loginItemsTimeout)
	defer cancel()
	return fn(ctx, m)
}

type loginItems struct {
	onBox
	k         *kit
	autostart autostart
	desktops  []string
	apps      *widget.ItemGroup
	appsState *cardState
	appRows   *widgets.KeptRows[autostartShape, autostartEntry]
	// add is the apps card's last row: the list's end, saying the list
	// is empty while it is, and Add app. Nil where the autostart
	// directories cannot be named.
	add           *insetRow
	end           listEnd
	services      *widget.ItemGroup
	servicesState *cardState
	serviceRows   *widgets.KeptRows[unitShape, userUnit]
	filter        *widget.SearchEntry
	filterRow     *insetRow
	listing       unitsListing
	problem       *inlineState
}

func loginItemsLead(k *kit) widget.Widget {
	l := &loginItems{k: k, desktops: desktopentry.CurrentDesktops(k.env)}
	l.root = rootBox{sectionStack(), owned{l}}
	l.appRows, l.serviceRows = widgets.NewKeptRows(autostartEntry.shape, l.appRow), widgets.NewKeptRows(userUnit.shape, l.serviceRow)
	l.problem = k.inlineState()
	l.root.Append(l.problem.widget(), false)
	l.apps, l.appsState = widget.NewItemGroup(), k.cardState()
	l.root.Append(newSection(k, "settings-section-login-apps", l.apps), false)
	l.filter = widget.NewSearchEntry(widget.TextFace{Font: k.face, Px: k.textPx()}, locale.T().Get("settings-login-services-filter"))
	l.filter.SetDelay(0)
	l.filter.OnSearchChanged = func(string) { l.showServices(l.listing) }
	l.filterRow = newInsetRow(l.filter)
	l.filterRow.root.SetVisible(false)
	l.services, l.servicesState = widget.NewItemGroup(), k.cardState()
	services := gapBox(widget.Column)
	services.Append(l.filterRow.widget(), false)
	services.Append(l.services, false)
	l.root.Append(newSection(k, "settings-section-login-services", services), false)
	l.openApps()
	l.loadServices()
	return l.widget()
}

func (l *loginItems) openApps() {
	a, err := l.k.host.autostart()
	if err != nil {
		l.showApps(autostartListing{err: err})
		return
	}
	l.autostart = a
	end := gapBox(widget.Column)
	l.end = l.k.listEnd(end, "settings-login-apps-none", "settings-login-apps-add", func() { l.pickApp(l.end.add) })
	l.add = newInsetAction(end)
	l.loadApps()
}

func (l *loginItems) fail(err error) {
	if err == nil {
		l.problem.Clear()
		return
	}
	l.problem.Error(locale.T().Get("settings-login-apps-failed"), err, nil)
}

type autostartListing struct {
	entries []autostartEntry
	err     error
}

func (l *loginItems) loadApps() {
	async(l.k, func() autostartListing {
		entries, err := l.autostart.read(l.desktops)
		return autostartListing{entries, err}
	}, l.showApps)
}

func (l *loginItems) showApps(r autostartListing) {
	t := locale.T()
	if r.err != nil {
		l.appsState.Unavailable(symbolic.Power, t.Get("settings-login-apps-unreadable"), r.err)
	} else {
		l.appsState.Clear()
	}
	rows := underState(l.appsState, l.appRows.Of(r.entries))
	if l.add != nil {
		l.end.empty.SetVisible(r.err == nil && len(r.entries) == 0)
		rows = append(rows, l.add.widget())
	}
	l.apps.SetItems(rows...)
}

func (l *loginItems) itemRow(icon, name, detail string) *settingRow {
	row := l.k.row(name, detail)
	row.AddClass("login-item")
	if icon != "" {
		row.SetMedia(l.k.icon(icon, "login-item-icon"), widget.MediaTile)
	}
	return row
}

// autostartShape is what the row of an autostart entry is built of.
type autostartShape struct {
	id, icon  string
	removable bool
}

func (e autostartEntry) shape() autostartShape { return autostartShape{e.id, e.icon, e.removable()} }

func (l *loginItems) appRow(e autostartEntry) widgets.KeptRow[autostartEntry] {
	t := locale.T()
	row := l.itemRow(e.icon, "", "")
	if e.removable() {
		row.AddAction(l.k.removeButton("settings-login-apps-remove", func() { l.confirmRemove(e) }))
	}
	sw := widget.NewSwitch(false)
	sw.OnChanged = func(on bool) { l.act(func() error { return l.autostart.set(e, on) }) }
	row.withControl(sw)
	return widgets.KeptRow[autostartEntry]{Root: row, Show: func(now autostartEntry) {
		e = now
		detail := t.Get("settings-login-apps-system")
		if e.user != "" {
			detail = t.Get("settings-login-apps-user")
		}
		row.SetTitle(e.name)
		row.SetDescription(detail)
		sw.SetAccessibleName(e.name)
		showOn(sw, e.enabled)
	}}
}

// confirmRemove asks before removing e, which deletes its file.
func (l *loginItems) confirmRemove(e autostartEntry) {
	err := l.k.confirm("remove the login item "+e.name, "settings-login-apps-delete", func() {
		l.act(func() error { return l.autostart.remove(e) })
	}, i18n.Str("name", e.name))
	if err != nil {
		l.fail(err)
	}
}

func (l *loginItems) act(change func() error) {
	async(l.k, change, func(err error) {
		l.fail(err)
		l.loadApps()
	})
}

func (l *loginItems) pickApp(anchor widget.Widget) {
	l.k.withInstalledApps(func(ix installedApps) {
		openAppPicker(l.k, anchor, ix.shown, func(app desktopentry.App) {
			l.act(func() error { return l.autostart.add(app) })
		})
	})
}

type unitsListing struct {
	units []userUnit
	err   error
}

func (l *loginItems) loadServices() {
	async(l.k, func() unitsListing {
		units, err := withUserManager(l.k.userManager, func(ctx context.Context, m userManager) ([]userUnit, error) { return m.units(ctx) })
		return unitsListing{units, err}
	}, l.showServices)
}

func (l *loginItems) showServices(r unitsListing) {
	t := locale.T()
	l.listing = r
	l.filterRow.root.SetVisible(r.err == nil && len(r.units) > 0)
	filter := newWordFilter(l.filter.Text())
	shown := make([]widget.Widget, 0, len(r.units))
	for i, row := range l.serviceRows.Of(r.units) {
		if filter.matches(r.units[i].name, r.units[i].description) {
			shown = append(shown, row)
		}
	}
	l.services.SetItems(underState(l.servicesState, shown)...)
	switch {
	case r.err != nil:
		l.servicesState.Unavailable(symbolic.Settings, t.Get("settings-login-services-unavailable"), r.err)
	case len(r.units) == 0:
		l.servicesState.Empty(symbolic.Settings, t.Get("settings-login-services-none"))
	case len(shown) == 0:
		l.servicesState.Empty(symbolic.Search, t.Get("settings-login-services-no-match"))
	default:
		l.servicesState.Clear()
	}
}

// unitShape is what the row of a user unit is built of.
type unitShape struct {
	name, active    string
	nix, switchable bool
}

func (u userUnit) shape() unitShape { return unitShape{u.name, u.active, u.nix(), u.switchable()} }

func (l *loginItems) serviceRow(u userUnit) widgets.KeptRow[userUnit] {
	t := locale.T()
	status := t.Get("settings-login-services-status", i18n.Str("active", u.active))
	row := l.itemRow("", "", "")
	row.SetMedia(statusDot(u.status(), status), widget.MediaTile)
	if u.active == "failed" {
		failed := l.k.badge(t.Get("settings-login-services-failed"), css.Error)
		failed.SetVariant(widget.BadgeDestructive)
		failed.SetTooltip(t.Attr("settings-login-services-failed", "description"))
		row.AddAction(failed)
	}
	if u.nix() {
		lock := l.k.icon(symbolic.Lock, "login-item-managed")
		lock.SetTooltip(t.Get("settings-login-services-nix"))
		lock.SetAccessibleName(t.Get("settings-login-services-nix"))
		row.AddAction(lock)
	}
	describe := func(u userUnit) {
		file := t.Get("settings-login-services-file", i18n.Str("file", cmp.Or(u.fileState, "-")))
		row.SetTitle(cmp.Or(u.description, u.name))
		row.SetDescription(i18n.Detail(u.name, t.Get("settings-login-services-state", i18n.Str("status", status), i18n.Str("file", file))))
	}
	if !u.switchable() {
		return widgets.KeptRow[userUnit]{Root: row, Show: describe}
	}
	sw := widget.NewSwitch(false)
	sw.SetAccessibleName(u.name)
	sw.OnChanged = func(on bool) { l.enable(u.name, on) }
	row.withControl(sw)
	return widgets.KeptRow[userUnit]{Root: row, Show: func(u userUnit) {
		describe(u)
		showOn(sw, u.fileState == "enabled")
	}}
}

// enable has the user unit named name start at login, or not.
func (l *loginItems) enable(name string, on bool) {
	async(l.k, func() error {
		_, err := withUserManager(l.k.userManager, func(ctx context.Context, m userManager) (struct{}, error) {
			return struct{}{}, m.setEnabled(ctx, name, on)
		})
		return err
	}, func(err error) {
		l.fail(err)
		l.loadServices()
	})
}

func commandList(r *rowSpec) {
	r.fullWidth = true
	r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
		spec := stringListSpec()
		spec.pick = func(anchor widget.Widget, choose func(string)) {
			programs := k.host.programs()
			names := make([]string, len(programs))
			for i, p := range programs {
				names[i] = p.value
			}
			openSearchPicker(k, anchor, names, pickerSpec{
				class: "choice-popover", placeholder: "settings-choice-search", maxH: choiceListPx,
				row: func(k *kit, name string) widget.Widget { return k.label(name) },
			}, choose)
		}
		return newListEditor(k, slotOf[[]string](s), spec)
	}
}

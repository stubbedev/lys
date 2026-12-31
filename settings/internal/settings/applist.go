package settings

import (
	"slices"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/ui/widget"
)

// appListSpec is what an app list edits: the apps its config names and
// the controls each app's row holds.
type appListSpec struct {
	// addKey labels the add button.
	addKey string
	// emptyKey says the list names no app.
	emptyKey string
	// rowClass is each row's class.
	rowClass string
	// extra, when set, sits beside the add button: another way to add.
	extra widget.Widget
	// stored is every app the config names, in the config's order.
	stored func() []string
	// controls are app's row's controls in list, between its face and its
	// remove button.
	controls func(list *appList, app string) []widget.Widget
	// show sets the rows' controls to what the config holds.
	show func(rows []string)
	// drop takes app out of the config, returning what puts it back as it
	// was.
	drop func(app string) (restore func())
}

// appList is a list of apps, one row per app: its face, its controls and
// its remove button, and the list's end, its add button picking an
// installed app. An app
// added keeps its row, though the config does not name it yet, until it
// is removed.
type appList struct {
	onBox
	k       *kit
	spec    appListSpec
	apps    installedApps
	pending []string
	rows    []string
	list    *widget.Box
	kept    *widgets.KeptRows[appRowShape, appRowShape]
	end     listEnd
	// syncing is set while show sets the controls, so their handlers
	// write nothing.
	syncing bool
}

// appRowShape is what an app's row is built of: the app, and how it reads
// once it is installed.
type appRowShape struct {
	app, name, icon string
	installed       bool
}

func (c *appList) shape(app string) appRowShape {
	a, ok := c.apps.byID[app]
	if !ok {
		return appRowShape{app: app}
	}
	return appRowShape{app, a.DisplayName(), a.Icon(), true}
}

func newAppList(k *kit, spec appListSpec) *appList {
	c := &appList{k: k, spec: spec, list: gapBox(widget.Column)}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.list.SetLazy(true)
	c.kept = widgets.WholeRows(func(of appRowShape) widget.Widget {
		return widget.NewDeferred(func() widget.Widget { return c.row(of.app) })
	})
	c.root.Append(c.list, false)
	var beside []widget.Widget
	if spec.extra != nil {
		beside = append(beside, spec.extra)
	}
	c.end = k.listEnd(c.root.Box, spec.emptyKey, spec.addKey, c.pickApp, beside...)
	k.withInstalledApps(func(ix installedApps) {
		c.apps = ix
		c.rebuild()
	})
	c.rebuild()
	return c
}

// named is every app the config names or that was added here, those
// with a row first in their rows' order, then the rest as added, then as
// the config names them.
func (c *appList) named() []string {
	all := slices.Concat(c.pending, c.spec.stored())
	out := slices.DeleteFunc(slices.Clone(c.rows), func(app string) bool { return !slices.Contains(all, app) })
	for _, app := range all {
		if !slices.Contains(out, app) {
			out = append(out, app)
		}
	}
	return out
}

// pickApp offers the installed apps the list does not name yet.
func (c *appList) pickApp() {
	named := c.named()
	apps := slices.DeleteFunc(slices.Clone(c.apps.shown), func(a desktopentry.App) bool { return slices.Contains(named, a.AppID()) })
	openAppPicker(c.k, c.end.add, apps, func(a desktopentry.App) { c.addApp(a.AppID()) })
}

// addApp gives app a row, unless it has one.
func (c *appList) addApp(app string) {
	if slices.Contains(c.named(), app) {
		return
	}
	c.keep(app)
	c.rebuild()
}

// keep holds app's row while the config does not name it.
func (c *appList) keep(app string) {
	if !slices.Contains(c.pending, app) {
		c.pending = append(c.pending, app)
	}
}

// remove takes app's row away and app out of the config, its Undo
// putting both back.
func (c *appList) remove(app string) {
	at := slices.Index(c.rows, app)
	c.pending = slices.DeleteFunc(c.pending, func(p string) bool { return p == app })
	restore := c.spec.drop(app)
	c.rebuild()
	c.k.offerUndo(c.name(app), func() {
		restore()
		c.keep(app)
		c.rows = insertAt(slices.DeleteFunc(slices.Clone(c.rows), func(r string) bool { return r == app }), at, app)
		c.rebuild()
	})
}

// name is what app is called: its installed app's name, else its id.
func (c *appList) name(app string) string {
	if a, ok := c.apps.byID[app]; ok && a.DisplayName() != "" {
		return a.DisplayName()
	}
	return app
}

func (c *appList) face(app string) *widget.Box {
	if a, ok := c.apps.byID[app]; ok {
		return installedFace(c.k, a)
	}
	return appFace(c.k, "", app, app)
}

// row is app's row, built when a layout's reach meets its place in the list.
func (c *appList) row(app string) widget.Widget {
	row := gapBox(widget.Row)
	row.AddClass(c.spec.rowClass)
	row.AppendAligned(c.face(app), true, widget.AlignCenter)
	for _, w := range c.spec.controls(c, app) {
		row.AppendAligned(w, false, widget.AlignCenter)
	}
	row.AppendAligned(c.k.removeButton("settings-list-remove", func() { c.remove(app) }), false, widget.AlignCenter)
	c.syncing = true
	c.spec.show([]string{app})
	c.syncing = false
	return row
}

// rebuild lists the apps named now, those listed before in the rows they had.
func (c *appList) rebuild() {
	c.rows = c.named()
	c.end.show(len(c.rows))
	shapes := make([]appRowShape, len(c.rows))
	for i, app := range c.rows {
		shapes[i] = c.shape(app)
	}
	c.list.SetChildren(c.kept.Of(shapes)...)
	c.refresh()
}

func (c *appList) refresh() {
	if !slices.Equal(c.named(), c.rows) {
		c.rebuild()
		return
	}
	c.syncing = true
	defer func() { c.syncing = false }()
	c.spec.show(c.rows)
}

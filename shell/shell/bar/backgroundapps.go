package bar

import (
	"context"
	"errors"
	"log"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/backgroundapps"
	"github.com/stubbedev/lys/ui/widget"
)

// backgroundAppSource is the portal's background apps
// (*backgroundapps.Apps).
type backgroundAppSource interface {
	List() []backgroundapps.App
	Subscribe() (<-chan struct{}, func())
	Stop(ctx context.Context, instance backgroundapps.InstanceID) error
}

// startBackgroundApps follows the background monitor on the shell's
// session bus for every bar, leaving ctx.BackgroundApps nil without a
// bus; the returned func stops following.
func startBackgroundApps(ctx *ModuleContext, conn *dbus.Conn) func() {
	if conn == nil {
		return func() {}
	}
	apps, err := backgroundapps.Follow(conn, opener.Describer(ctx.Apps.Wait))
	if err != nil {
		log.Printf("background-apps: %v", err)
		return func() {}
	}
	ctx.BackgroundApps = apps
	return apps.Close
}

var errBackgroundAppsNoService = errors.New("background-apps: requires the session bus")

// newBackgroundApps is the background apps indicator: shown while a
// sandboxed app runs without a window, the number of them beside its
// icon under label-show.
func newBackgroundApps(ctx ModuleContext) (Module, error) {
	src := ctx.BackgroundApps
	if src == nil {
		return nil, errBackgroundAppsNoService
	}
	cfg := ctx.Config.BackgroundApps
	return newCountIndicator(ctx, cfg.IconView(), func() int { return len(src.List()) }, src.Subscribe), nil
}

// backgroundAppsView is the background apps dropdown: a row per app,
// its name and icon over its status message, with a button that stops
// it; or the empty state.
type backgroundAppsView struct {
	ctx  ModuleContext
	src  backgroundAppSource
	font render.Font
	px   float64

	*widget.Box
	pages *widget.Stack
	list  *widget.ItemGroup
	rows  *widgets.KeptRows[backgroundapps.App, backgroundapps.App]
	stops *stopButtons[backgroundapps.InstanceID]

	*openFollow
}

func backgroundAppsDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	v := &backgroundAppsView{ctx: ctx, src: ctx.BackgroundApps, font: font, px: px}
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.stops = newStopButtons[backgroundapps.InstanceID](ctx, "background-apps", "background-apps-stop", v.rebuild)
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "background-apps-dropdown")
	icon := ctx.Config.BackgroundApps.Icon
	v.Append(dropdownHeader(font, icon, shelllocale.T("dropdown-background-apps-title")), false)
	card, list := itemCard()
	card.AddClass("background-apps-dropdown-list")
	v.list = list
	v.rows = widgets.NewKeptRows(backgroundAppKey, v.row)
	v.pages = pageStack()
	v.pages.Add("apps", growingScroll(scrolledCard(card, "")))
	v.pages.Add("empty", widgets.EmptyState(widget.TextFace{Font: font, Px: px}, icon, shelllocale.T("dropdown-background-apps-empty"), ""))
	content := dropdownContent()
	content.Append(v.pages, true)
	v.Append(content, true)
	return v
}

// rebuild lists the apps running in the background now.
func (v *backgroundAppsView) rebuild() {
	var apps []backgroundapps.App
	if v.src != nil {
		apps = v.src.List()
	}
	v.list.SetItems(v.rows.Of(apps)...)
	if len(apps) == 0 {
		v.pages.Show("empty")
		return
	}
	v.pages.Show("apps")
}

// backgroundAppKey is a without its status message, which its row sets
// in place.
func backgroundAppKey(a backgroundapps.App) backgroundapps.App {
	a.Message = ""
	return a
}

// row is one app: its icon, its name over its status message, and Stop.
func (v *backgroundAppsView) row(a backgroundapps.App) widgets.KeptRow[backgroundapps.App] {
	row := widget.NewItem(v.font, a.Name, "")
	row.SetSmall(true)
	row.SetEllipsize(true)
	row.AddClass("background-apps-dropdown-row")
	var icon widget.Widget = widget.NewThemeIcon(symbolic.NoApp, itemIconPx)
	if named := v.ctx.fileIcons().AppIcon(a.Icon, itemIconPx); named != nil {
		icon = named
	}
	row.SetMedia(icon, widget.MediaTile)
	instance, name := a.Instance, a.Name
	stop := v.stops.button(shelllocale.T("dropdown-background-apps-stop"), instance,
		shelllocale.T("dropdown-background-apps-stop-failed", i18n.Str("app", name)),
		func(ctx context.Context) error { return v.src.Stop(ctx, instance) })
	row.AddAction(stop)
	return widgets.KeptRow[backgroundapps.App]{
		Root: widget.NewContextMenuFunc(v.font, row, func() []widget.MenuItem { return buttonItems(stop) }),
		Show: func(a backgroundapps.App) {
			row.SetDescription(a.Message)
			v.stops.follow(stop, instance)
		},
	}
}

func (v *backgroundAppsView) follow(life context.Context) {
	v.rebuild()
	if v.src == nil {
		return
	}
	followTicks(life, v.src.Subscribe, func() { v.ctx.Invoke(v.rebuild) })
}

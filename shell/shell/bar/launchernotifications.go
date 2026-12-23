package bar

import (
	"context"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/shell/notifyview"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
	"github.com/stubbedev/lys/shell/service/sni"
	"github.com/stubbedev/lys/shell/shell/notifyui"
)

// launcherNotifications is the notification history as the launcher's
// notifications source reads it, in the notification dropdown's words
// and icons; an action pressed from it runs as the dropdown's do.
type launcherNotifications struct {
	svc    *notifications.Service
	icons  config.IconSource
	minter notifyui.TokenMinter
}

func (n *launcherNotifications) History(context.Context) ([]search.HistoryNotification, error) {
	page, err := n.svc.Page(nil, notificationsipc.MaxPage)
	if err != nil {
		return nil, err
	}
	out := make([]search.HistoryNotification, len(page))
	for i, note := range page {
		body, ok := pango.PlainText(note.Body)
		if !ok {
			body = note.Body
		}
		h := search.HistoryNotification{
			ID: note.ID, App: notifyview.AppLabel(note.AppName), Summary: note.Summary, Body: body,
			Icon: launcherIconOf(notifyui.ResolveIcon(n.icons, note)),
		}
		_, h.Default = note.DefaultAction()
		for _, a := range notifyui.VisibleActions(note) {
			h.Actions = append(h.Actions, search.NotificationAction{Key: a.ID, Label: a.Label})
		}
		out[i] = h
	}
	return out, nil
}

// launcherIconOf is a notification's icon as a launcher row shows it.
func launcherIconOf(icon notifyview.Icon) engine.Icon {
	if icon.File != "" {
		return engine.IconFile(icon.File)
	}
	return engine.IconName(icon.Name)
}

func (n *launcherNotifications) Changes() (<-chan struct{}, func()) { return n.svc.HistoryChanges() }

func (n *launcherNotifications) Reach(ctx context.Context, id uint32) (notifications.Reach, error) {
	return n.svc.Reach(ctx, id)
}

// Invoke mints the activation token on the loop it is called on, then
// runs the action and dismisses the notification off it.
func (n *launcherNotifications) Invoke(id uint32, key string) {
	notifyui.WithActivationToken(n.minter, func(token string) {
		n.svc.Detach(func() { invokeAndDismiss(n.svc, id, key, token) })
	})
}

func (n *launcherNotifications) Dismiss(id uint32) { n.svc.Close(id, notifications.Dismissed) }

func (n *launcherNotifications) DismissAll() { n.svc.DismissAll() }

// launcherTray is the tray items and their menus as the launcher's tray
// source drives them: the items as the tray holds them, each activated
// at no position in particular, as `lys-shell systray activate` does.
type launcherTray struct {
	store *sni.Store
	tray  TrayService
}

func (t launcherTray) Items() []sni.Item { return t.store.Items() }

func (t launcherTray) Item(key string) (sni.Item, bool) { return t.store.Get(key) }

func (t launcherTray) MenuOpening(ctx context.Context, it sni.Item) error {
	return t.tray.MenuOpening(ctx, it)
}

func (t launcherTray) MenuLayout(ctx context.Context, it sni.Item) (sni.MenuItem, error) {
	return t.tray.MenuLayout(ctx, it)
}

func (t launcherTray) MenuClicked(ctx context.Context, it sni.Item, id int32) error {
	return t.tray.MenuClicked(ctx, it, id)
}

func (t launcherTray) WatchMenu(key string) (<-chan struct{}, func()) { return t.tray.WatchMenu(key) }

func (t launcherTray) Activate(ctx context.Context, it sni.Item) error {
	return t.tray.Activate(ctx, it, trayPoint{})
}

func (t launcherTray) SecondaryActivate(ctx context.Context, it sni.Item) error {
	return t.tray.SecondaryActivate(ctx, it, trayPoint{})
}

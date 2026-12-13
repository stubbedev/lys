package bar

import (
	"errors"
	"strconv"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/service/notifications"
)

// notificationLabel is the count, and nothing when there is none, which
// the bell's icon already says.
func notificationLabel(count int) string {
	if count == 0 {
		return ""
	}
	return strconv.Itoa(count)
}

// notificationIcon picks the icon: dnd wins, then the unread dot, then
// the resting bell.
func notificationIcon(cfg config.NotificationConfig, count int, dnd bool) config.IconChoice {
	if dnd {
		return config.IconChoice{Name: cfg.IconDnd, State: config.NotificationDnd}
	}
	if count > 0 {
		return config.IconChoice{Name: cfg.IconUnread, State: config.NotificationUnread}
	}
	return cfg.Icon().IconChoice
}

// notificationModule is the bell: count and dnd from the shared
// notification service.
type notificationModule struct {
	ctx  ModuleContext
	src  *notifications.Service
	btn  *barButton
	icon *widget.Icon
}

func newNotification(ctx ModuleContext) (Module, error) {
	m := &notificationModule{ctx: ctx, src: ctx.Notifications}
	if m.src == nil {
		return nil, errors.New("notifications: no notification service available")
	}
	m.icon = barview.Icon(ctx.Config.Notification.Icon())
	m.btn = newBarButton(ctx, m.icon, "")
	m.refresh()
	// Follow the service's change feed (subscribed before returning, so
	// no event after construction is missed). Headless construction
	// refreshes inline.
	events, stop := m.src.Subscribe()
	follow(m.ctx, events, stop, func(notifications.Event) { m.refresh() })
	return m, nil
}

// refresh applies the count and dnd state to label and icon.
func (m *notificationModule) refresh() {
	cfg := m.ctx.Config.Notification
	count := m.src.Count()
	dnd := m.src.DND()
	text := notificationLabel(count)
	m.btn.SetLabel(text)
	m.btn.ApplyThresholds(float64(count), cfg.Thresholds)
	if m.icon != nil {
		barview.ShowIcon(m.icon, notificationIcon(cfg, count, dnd))
	}
	m.btn.SetDescription(focusText(m.src.Focus()))
}

func (m *notificationModule) Root() widget.Widget { return m.btn }

func (m *notificationModule) button() *barButton { return m.btn }

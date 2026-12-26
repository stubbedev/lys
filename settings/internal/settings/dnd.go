package settings

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
	"github.com/stubbedev/lys/ui/widget"
)

type dndState notificationsipc.Focus

type dndStatus string

const (
	dndOff         dndStatus = "off"
	dndManual      dndStatus = "manual"
	dndUntil       dndStatus = "until"
	dndScheduled   dndStatus = "scheduled"
	dndSharing     dndStatus = "sharing"
	dndFullscreen  dndStatus = "fullscreen"
	dndHeldOn      dndStatus = "held-on"
	dndHeldOnOpen  dndStatus = "held-on-open"
	dndHeldOff     dndStatus = "held-off"
	dndHeldOffOpen dndStatus = "held-off-open"
)

func (s dndState) status() dndStatus {
	switch s.Reason {
	case notificationsipc.FocusOff:
		return dndOff
	case notificationsipc.FocusManual:
		return dndManual
	case notificationsipc.FocusUntil:
		return dndUntil
	case notificationsipc.FocusScheduled:
		return dndScheduled
	case notificationsipc.FocusSharing:
		return dndSharing
	case notificationsipc.FocusFullscreen:
		return dndFullscreen
	case notificationsipc.FocusOverride:
		switch {
		case s.On && s.Until.IsZero():
			return dndHeldOnOpen
		case s.On:
			return dndHeldOn
		case s.Until.IsZero():
			return dndHeldOffOpen
		}
		return dndHeldOff
	}
	panic(fmt.Sprintf("settings: do-not-disturb reason %s", s.Reason))
}

type dndControl = switchControl[dndState]

type shellDND struct {
	shellService
	client *notificationsipc.Client
}

func openDND(dial func() (*dbus.Conn, error)) (dndControl, error) {
	svc, err := openShellService(dial, notificationsipc.Address)
	if err != nil {
		return nil, err
	}
	return &shellDND{shellService: svc, client: notificationsipc.NewClient(svc.conn)}, nil
}

func dialSessionBus() (*dbus.Conn, error) {
	return dbusx.DialSession(context.Background(), dbusx.AnswerTimeout)
}

func (c *shellDND) read(ctx context.Context) (dndState, error) {
	status, err := c.client.Status(ctx)
	return dndState(status.Focus), err
}

func (c *shellDND) changes(ctx context.Context) (<-chan struct{}, error) {
	return c.ticks(ctx, "do-not-disturb")
}

func (c *shellDND) set(ctx context.Context, on bool) error {
	return c.client.SetDnd(ctx, on)
}

var dndSwitch = switchSpec[dndState]{
	open:        func(k *kit) (switchControl[dndState], error) { return k.dnd() },
	on:          func(s dndState) bool { return s.On },
	words:       func(k *kit, s dndState) (string, error) { return dndStatusText(k, s, k.clock.Now()) },
	label:       "settings-dnd-now",
	loading:     "settings-shell-asking",
	unavailable: "settings-dnd-unavailable",
	refused:     "settings-dnd-refused",
}

type dndPanel = shellSwitch[dndState]

func newDNDPanel(k *kit) *dndPanel { return newShellSwitch(k, dndSwitch) }

func notificationsLead(k *kit) widget.Widget {
	content := sectionStack()
	dnd := newDNDPanel(k)
	content.Append(newSection(k, "settings-section-dnd", widget.NewItemGroup(dnd.widget())), false)
	content.Append(tryLead("settings-test-notification", testNotification)(k), false)
	return closingOver(content, dnd.close).widget()
}

func dndStatusText(k *kit, st dndState, now time.Time) (string, error) {
	var at string
	var err error
	if !st.Until.IsZero() {
		at, err = shownTimeOfDay(k.host.timeLocale(), k.store, st.Until, now)
	}
	return locale.T().Get("settings-dnd-status", i18n.Str("status", string(st.status())), i18n.Str("time", at)), err
}

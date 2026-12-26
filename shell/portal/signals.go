package portal

import (
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// The signals of the portal interfaces, as their specifications name the
// arguments.
var (
	sessionClosed = dbusx.NewSignal[struct{}](SessionIface, "Closed")

	settingChanged = dbusx.NewSignal[settingChange](SettingsIface, "SettingChanged")

	runningApplicationsChanged = dbusx.NewSignal[struct{}](BackgroundIface, "RunningApplicationsChanged")

	notificationActionInvoked = dbusx.NewSignal[appActionInvocation](NotificationIface, "ActionInvoked")

	inhibitStateChanged = dbusx.NewSignal[inhibitState](InhibitIface, "StateChanged")

	selectionOwnerChanged = dbusx.NewSignal[sessionOptions](ClipboardIface, "SelectionOwnerChanged")
	selectionTransfer     = dbusx.NewSignal[selectionRequest](ClipboardIface, "SelectionTransfer")

	shortcutActivated   = dbusx.NewSignal[shortcutPress](GlobalShortcutsIface, "Activated")
	shortcutDeactivated = dbusx.NewSignal[shortcutPress](GlobalShortcutsIface, "Deactivated")
	shortcutsChanged    = dbusx.NewSignal[sessionShortcuts](GlobalShortcutsIface, "ShortcutsChanged")

	captureActivated    = dbusx.NewSignal[sessionOptions](InputCaptureIface, "Activated")
	captureDeactivated  = dbusx.NewSignal[sessionOptions](InputCaptureIface, "Deactivated")
	captureDisabled     = dbusx.NewSignal[sessionOptions](InputCaptureIface, "Disabled")
	captureZonesChanged = dbusx.NewSignal[sessionOptions](InputCaptureIface, "ZonesChanged")
)

type settingChange struct {
	Namespace string       `dbus:"namespace"`
	Key       string       `dbus:"key"`
	Value     dbus.Variant `dbus:"value"`
}

type appActionInvocation struct {
	AppID     string         `dbus:"app_id"`
	ID        string         `dbus:"id"`
	Action    string         `dbus:"action"`
	Parameter []dbus.Variant `dbus:"parameter"`
}

type inhibitState struct {
	Session dbus.ObjectPath `dbus:"session_handle"`
	State   Vardict         `dbus:"state"`
}

type sessionOptions struct {
	Session dbus.ObjectPath `dbus:"session_handle"`
	Options Vardict         `dbus:"options"`
}

type selectionRequest struct {
	Session  dbus.ObjectPath `dbus:"session_handle"`
	MimeType string          `dbus:"mime_type"`
	Serial   uint32          `dbus:"serial"`
}

type shortcutPress struct {
	Session   dbus.ObjectPath `dbus:"session_handle"`
	Shortcut  string          `dbus:"shortcut_id"`
	Timestamp uint64          `dbus:"timestamp"`
	Options   Vardict         `dbus:"options"`
}

type sessionShortcuts struct {
	Session   dbus.ObjectPath `dbus:"session_handle"`
	Shortcuts []shortcut      `dbus:"shortcuts"`
}

// announce emits sig from the object at path. A signal that does not go
// out is logged: no call is there to fail for it.
func announce[T any](conn *dbus.Conn, path dbus.ObjectPath, sig dbusx.Signal[T], carrying T) {
	if err := sig.Emit(conn, path, carrying); err != nil {
		warnf("%v", err)
	}
}

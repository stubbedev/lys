package bar

import (
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

func focusText(f notificationsipc.Focus) string {
	at := func(id string) string {
		return shelllocale.T(id, i18n.Str("time", shelllocale.Desktop().Time(f.Until)))
	}
	switch f.Reason {
	case notificationsipc.FocusManual:
		return shelllocale.T("notification-dnd-reason-manual")
	case notificationsipc.FocusUntil:
		return at("notification-dnd-reason-until")
	case notificationsipc.FocusOverride:
		if f.Until.IsZero() {
			return shelllocale.T("notification-dnd-reason-override-open")
		}
		return at("notification-dnd-reason-override")
	case notificationsipc.FocusScheduled:
		if f.Until.IsZero() {
			return shelllocale.T("notification-dnd-reason-scheduled-open")
		}
		return at("notification-dnd-reason-scheduled")
	case notificationsipc.FocusSharing:
		return shelllocale.T("notification-dnd-reason-sharing")
	case notificationsipc.FocusFullscreen:
		return shelllocale.T("notification-dnd-reason-fullscreen")
	}
	return ""
}

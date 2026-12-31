package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/shell/notifyview"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	mailSummaryPath = "modules.mail.notify-summary"
	mailBodyPath    = "modules.mail.notify-body"
)

// mailNotificationPreview is lys-shell's notification popup as a new
// message's notification shows it, its wording filled with the
// placeholders' samples, on the screen the Notifications page previews
// its popup on; with mail notifications off, that screen says so as an
// off surface's does.
func mailNotificationPreview(k *kit) widget.Widget {
	return newLivePreview(k, "settings-mail-notification-preview", []string{"modules.mail", "modules.notifications"}, previewDrawing{draw: drawMailNotification}).widget()
}

func drawMailNotification(k *kit, cfg *config.Config, font render.Font) widget.Widget {
	if !cfg.Mail.Notify {
		return offScreen(k, notificationPreviewScreenH, "settings-mail-notification-preview-off")
	}
	return notificationOnScreen(k, cfg, font, mailNotificationContent(cfg.Mail))
}

// mailNotificationContent is the notification lys-shell's mail service
// sends for a new message, the placeholders holding their samples: as
// the first account when there are accounts, the module otherwise.
func mailNotificationContent(m config.MailConfig) notifyview.Content {
	icon := m.IconName
	if len(m.Accounts) > 0 {
		icon = m.Accounts[0].ResolvedIcon()
	}
	return notifyview.Content{
		App:     shelllocale.Desktop().Get("notification-source-mail"),
		Icon:    notifyview.Icon{Name: icon},
		Urgency: fdnotify.UrgencyNormal,
		Summary: jinja.ReplaceVars(m.NotifySummary, config.PlaceholderSamples(mailSummaryPath)),
		Body:    jinja.ReplaceVars(m.NotifyBody, config.PlaceholderSamples(mailBodyPath)),
	}
}

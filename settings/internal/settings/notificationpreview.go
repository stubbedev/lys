package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/notifyview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const notificationPreviewScreenH = 240

// notificationPreview is lys-shell's notification popup on a small
// wallpaper, where popup-position puts it, showing the notification Send
// test notification sends.
func notificationPreview(k *kit) widget.Widget {
	return newLivePreview(k, "settings-notification-preview", []string{"modules.notifications"}, previewDrawing{draw: drawNotificationOnScreen}).widget()
}

func drawNotificationOnScreen(k *kit, cfg *config.Config, font render.Font) widget.Widget {
	if !cfg.Notification.Enabled {
		return offScreen(k, notificationPreviewScreenH, "settings-notification-preview-off")
	}
	return notificationOnScreen(k, cfg, font, testNotificationContent())
}

// notificationOnScreen is lys-shell's popup showing content on a small
// wallpaper, where popup-position puts it.
func notificationOnScreen(k *kit, cfg *config.Config, font render.Font, content notifyview.Content) widget.Widget {
	shown := wallpaperScreen(k, notificationPreviewScreenH)
	inset := widget.NewBox(widget.Column, 0, widget.Current().Padding)
	inset.Append(notifyview.Preview(notifyview.Env{Config: cfg, Font: font}, content, k.fileIcons), false)
	h, v := widgets.Placement(cfg.Notification.PopupPosition)
	shown.AppendAligned(inset, h, v)
	return overflowing(shown)
}

// testNotificationContent is the notification Send test notification
// sends, as sent at the zero time.
func testNotificationContent() notifyview.Content {
	t := locale.T()
	return notifyview.Content{
		App:     notificationSender(),
		Icon:    notifyview.Icon{Name: testNotificationIcon},
		Urgency: fdnotify.UrgencyNormal,
		Summary: t.Get("settings-test-notification-summary"),
		Body:    t.Get("settings-test-notification-body"),
	}
}

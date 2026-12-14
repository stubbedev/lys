package mail

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/desktop/i18n"

	"github.com/stubbedev/lys/shell/internal/desktopnotify"
	"github.com/stubbedev/lys/shell/service/notifications"
)

// DesktopNotifier shows mail notifications as lys-shell through the
// session's notification daemon.
type DesktopNotifier struct {
	Sender *desktopnotify.Sender
}

type offered struct {
	action Action
	key    string
	label  string
}

func offers(n Note) []offered {
	out := []offered{
		{ActionOpen, "default", i18n.T("mail-notification-open")},
		{ActionMarkRead, "mark-read", i18n.T("mail-mark-read")},
		{ActionArchive, "archive", i18n.T("mail-archive")},
	}
	if n.Lookable {
		out = append(out, offered{ActionLook, notifications.LookActionID, i18n.T("mail-notification-look")})
	}
	return out
}

// notice is n as lys-shell's mail notification.
func (n Note) notice() desktopnotify.Notice {
	return desktopnotify.Notice{AppName: i18n.T("notification-source-mail"), Summary: n.Summary, Body: n.Body, Icon: n.Icon}
}

// Tell posts n without actions.
func (d DesktopNotifier) Tell(ctx context.Context, n Note) error {
	_, err := d.Sender.Send(ctx, n.notice())
	return err
}

// Ask posts n with the open, mark-read and archive actions, and Quick
// Look when n is Lookable, and waits
// for the one pressed, ActionNone when it closed untouched or ctx ended.
func (d DesktopNotifier) Ask(ctx context.Context, n Note) (Reply, error) {
	offer := offers(n)
	actions := make([]desktopnotify.Action, len(offer))
	for i, o := range offer {
		actions[i] = desktopnotify.Action{Key: o.key, Label: o.label}
	}
	press, pressed, err := d.Sender.AskActivated(ctx, desktopnotify.Question{Notice: n.notice(), Actions: actions})
	if err != nil || !pressed {
		return Reply{}, err
	}
	for _, o := range offer {
		if o.key == press.Key {
			return Reply{Action: o.action, Token: press.Token}, nil
		}
	}
	return Reply{}, fmt.Errorf("the notification daemon pressed %q, which %q does not offer", press.Key, n.Summary)
}

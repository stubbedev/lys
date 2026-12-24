package mail

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/desktopnotify"
)

// errNotOffered is a key pressed that no new-mail notification offers.
var errNotOffered = errors.New("no mail notification offers the action")

type offered struct {
	action Action
	key    string
	label  string
}

// offers are the actions of note n, keyed as the daemon reports them.
func offers(n Note) []offered {
	out := []offered{
		{ActionOpen, notifymodel.DefaultActionID, shelllocale.T("mail-notification-open")},
		{ActionMarkRead, "mark-read", shelllocale.T("mail-mark-read")},
		{ActionArchive, "archive", shelllocale.T("mail-archive")},
	}
	if n.Lookable {
		out = append(out, offered{ActionLook, notifymodel.LookActionID, shelllocale.T("mail-notification-look")})
	}
	return out
}

// actionOf is the action key stands for in any new-mail notification.
func actionOf(key string) (Action, error) {
	for _, o := range offers(Note{Lookable: true}) {
		if o.key == key {
			return o.action, nil
		}
	}
	return 0, fmt.Errorf("%w: %q", errNotOffered, key)
}

// notice is n as lys-shell's mail notification.
func (n Note) notice() desktopnotify.Notice {
	return desktopnotify.Notice{AppName: shelllocale.T("notification-source-mail"), Summary: n.Summary, Body: n.Body, Icon: n.Icon, Ref: n.Ref}
}

// question is n with its actions.
func (n Note) question() desktopnotify.Question {
	offer := offers(n)
	actions := make([]desktopnotify.Action, len(offer))
	for i, o := range offer {
		actions[i] = desktopnotify.Action{Key: o.key, Label: o.label}
	}
	return desktopnotify.Question{Notice: n.notice(), Actions: actions}
}

// DesktopNotifier shows mail notifications as lys-shell through its own
// notification daemon, which answers every press from the note's Ref
// (notifications.Service.AnswerRefsWith), however late and across
// restarts: Offer posts and returns.
type DesktopNotifier struct {
	Sender *desktopnotify.Sender
}

// Tell posts n without actions.
func (d DesktopNotifier) Tell(ctx context.Context, n Note) error {
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	_, err := d.Sender.Send(call, n.notice())
	return err
}

// Offer posts n with its actions.
func (d DesktopNotifier) Offer(ctx context.Context, n Note) error {
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	_, err := d.Sender.Offer(call, n.question())
	return err
}

// WaitingNotifier shows mail notifications through another daemon,
// which knows nothing of a Ref: Offer waits up to answerWait for the
// press and hands it to Pressed, so a press after that, or after the
// shell restarted, goes unanswered.
type WaitingNotifier struct {
	DesktopNotifier
	Pressed func(ref, key, token string)
}

// Offer posts n with its actions and waits for the press.
func (w WaitingNotifier) Offer(ctx context.Context, n Note) error {
	waiting, cancel := context.WithTimeout(ctx, answerWait)
	defer cancel()
	answer, err := w.Sender.Ask(waiting, n.question())
	if err != nil {
		return err
	}
	if answer.Pressed {
		w.Pressed(n.Ref, answer.Key, answer.Token)
	}
	return nil
}

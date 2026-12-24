package search

import (
	"context"
	"errors"
	"strconv"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/notifications"
)

// HistoryNotification is a notification of the history as its row
// shows it, in the notification dropdown's words.
type HistoryNotification struct {
	ID uint32
	// App is the name it shows under; Body is its text, the markup
	// gone.
	App, Summary, Body string
	Icon               launcher.Icon
	// Default is whether it offers a default action.
	Default bool
	// Actions are its own buttons: the default action and the inline
	// reply left out.
	Actions []NotificationAction
}

// NotificationAction is one of a notification's own actions.
type NotificationAction struct{ Key, Label string }

// NotificationHistory is the notification history and what acts on it.
type NotificationHistory interface {
	// History is the notifications, newest first.
	History(ctx context.Context) ([]HistoryNotification, error)
	// Changes ticks after the history changed, until stop.
	Changes() (ticks <-chan struct{}, stop func())
	// Reach says how far the actions of notification id reach now.
	Reach(ctx context.Context, id uint32) (notifications.Reach, error)
	// Invoke runs notification id's action key on the UI loop, once the
	// panel has left the screen.
	Invoke(id uint32, key string)
	Dismiss(id uint32)
	DismissAll()
}

// notificationRecency is the rank the newest notification gets over the
// oldest: of two rows matching alike, the newer comes first.
const notificationRecency = 8

// Notifications offers the notification history from two typed
// letters, searched by app, summary and body, and Clear All
// Notifications. Its rows are kept between sessions until the history
// changes.
type Notifications struct{ history NotificationHistory }

// NewNotifications offers history.
func NewNotifications(history NotificationHistory) *Notifications {
	return &Notifications{history: history}
}

// Spec implements Provider.
func (*Notifications) Spec() Spec { return Spec{Section: SectionNotifications, MinQuery: 2} }

// Whole implements Whole: Load publishes the whole history once.
func (*Notifications) Whole() {}

// clearAllRow is the Clear All Notifications row.
type clearAllRow struct{}

// Load implements Loader: no rows for an empty history, or one that
// cannot be read, which is logged.
func (n *Notifications) Load(ctx context.Context, publish func([]Entry)) {
	list, err := n.history.History(ctx)
	if err != nil {
		logRead(ctx, "the notification history", err)
		return
	}
	if len(list) == 0 {
		publish(nil)
		return
	}
	entries := make([]Entry, 0, len(list)+1)
	for i, h := range list {
		title := h.Summary
		if title == "" {
			title = h.App
		}
		entries = append(entries, Entry{
			ID: "notification:" + strconv.FormatUint(uint64(h.ID), 10), Title: title, Subtitle: h.App, Keywords: h.Body,
			Icon: h.Icon, Rank: notificationRecency * (len(list) - i) / len(list), Data: h,
		})
	}
	entries = append(entries, Entry{
		ID: "notifications:clear-all", Learn: "notifications:clear-all", Title: shelllocale.T("launcher-notifications-clear-all"),
		Keywords: "notifications dismiss clear history", Icon: launcher.IconName(symbolic.BellOff), Data: clearAllRow{},
	})
	publish(entries)
}

// The targets gone since they were listed.
var (
	errNotificationGone   = errors.New("the notification is no longer in the history")
	errNotificationSender = errors.New("the app that sent the notification is gone")
)

// Actions implements Provider: a notification's default action, Copy
// Text, its own actions and Dismiss; Clear All behind a confirmation.
func (n *Notifications) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case HistoryNotification:
		var out []Action
		if d.Default {
			out = append(out, n.invoke(d, shelllocale.T("launcher-action-open-notification"), notifymodel.DefaultActionID))
		}
		out = append(out, Action{Title: shelllocale.T("launcher-action-copy-text"), Icon: symbolic.Copy, Run: func(context.Context) Outcome {
			return Copy{Text: notificationText(d)}
		}})
		for _, a := range d.Actions {
			out = append(out, n.invoke(d, a.Label, a.Key))
		}
		return append(out, Action{Title: shelllocale.T("launcher-action-dismiss"), Icon: symbolic.Close, Key: ActionKeyDelete, Run: func(ctx context.Context) Outcome {
			if r, err := n.history.Reach(ctx, d.ID); err == nil && r == notifications.ReachGone {
				return Failed{Summary: shelllocale.T("launcher-notification-gone"), Err: errNotificationGone}
			}
			n.history.Dismiss(d.ID)
			return Close{}
		}})
	case clearAllRow:
		return []Action{confirmed(Action{Title: e.Title, Icon: symbolic.BellOff, Run: func(context.Context) Outcome {
			n.history.DismissAll()
			return Close{}
		}})}
	}
	return nil
}

// invoke runs d's action key once the panel has left the screen, while
// the app that sent d can still answer it.
func (n *Notifications) invoke(d HistoryNotification, title, key string) Action {
	return Action{Title: title, Icon: symbolic.Bell, Run: func(ctx context.Context) Outcome {
		r, err := n.history.Reach(ctx, d.ID)
		switch {
		case err != nil:
			return failed(title, err)
		case r == notifications.ReachGone:
			return Failed{Summary: shelllocale.T("launcher-notification-gone"), Err: errNotificationGone}
		case r == notifications.ReachHistory:
			return Failed{Summary: shelllocale.T("launcher-notification-sender-gone", i18n.Str("app", d.App)), Err: errNotificationSender}
		}
		return CloseThen{Run: func() { n.history.Invoke(d.ID, key) }}
	}}
}

// notificationText is what Copy Text copies: the summary, and the body
// under it.
func notificationText(d HistoryNotification) string {
	switch {
	case d.Body == "":
		return d.Summary
	case d.Summary == "":
		return d.Body
	}
	return d.Summary + "\n" + d.Body
}

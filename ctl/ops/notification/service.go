package notification

import (
	"context"
	"iter"
	"slices"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/latest"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/desktopnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

// notifications is what the operations need of the notification service.
type notifications interface {
	// History is every notification, newest first, asked for in pages.
	History(ctx context.Context, page int) iter.Seq2[notificationsipc.Entry, error]
	// Incoming is each notification that arrives, until ctx ends.
	Incoming(context.Context) iter.Seq2[notificationsipc.Entry, error]
	Status(context.Context) (notificationsipc.Status, error)
	// Follow is the status now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[notificationsipc.Status, error]
	Dismiss(ctx context.Context, id uint32) error
	Clear(context.Context) error
	Invoke(ctx context.Context, id uint32, action string) error
	SetDnd(ctx context.Context, on bool) error
	ToggleDnd(context.Context) (bool, error)
	SetDndUntil(ctx context.Context, until time.Time) error
	// Offer posts a notification.
	Offer(context.Context, desktopnotify.Question) (uint32, error)
	// AskWhile posts one and waits until it is answered or closed; it is
	// withdrawn when ctx ends first.
	AskWhile(context.Context, desktopnotify.Question) (desktopnotify.Answer, error)
	Now() time.Time
}

func onNotifications1(c *dial.Connections) op.Service[notifications] {
	return dial.Session(c, dial.Identity{Name: locale.Key("notification-service"), Provider: identity.Name},
		func(conn *dbus.Conn) notifications {
			return service{Client: notificationsipc.NewClient(conn), Sender: desktopnotify.NewSender(conn)}
		})
}

// service is the notification service over Notifications1, and over
// org.freedesktop.Notifications to post.
type service struct {
	*notificationsipc.Client
	*desktopnotify.Sender
}

func (service) Now() time.Time { return time.Now() }

func (s service) Follow(ctx context.Context) iter.Seq2[notificationsipc.Status, error] {
	return latest.Of(ctx, s.Client.Follow)
}

// arrivals is how many notifications are asked for at once after a change,
// which more seldom come with.
const arrivals = 10

func (s service) Incoming(ctx context.Context) iter.Seq2[notificationsipc.Entry, error] {
	return func(yield func(notificationsipc.Entry, error) bool) {
		changes, stop, err := s.Changes(ctx)
		if err != nil {
			yield(notificationsipc.Entry{}, err)
			return
		}
		defer func() { _ = stop() }()
		var last notificationsipc.Key
		shown, err := s.List(ctx, last, 1)
		if err != nil {
			yield(notificationsipc.Entry{}, err)
			return
		}
		for _, e := range shown {
			last = e.Key()
		}
		for range changes {
			arrived, err := s.since(ctx, last)
			if err != nil {
				if ctx.Err() == nil {
					yield(notificationsipc.Entry{}, err)
				}
				return
			}
			for _, e := range slices.Backward(arrived) {
				if !yield(e, nil) {
					return
				}
				last = e.Key()
			}
		}
		if err := stop(); ctx.Err() == nil {
			yield(notificationsipc.Entry{}, err)
		}
	}
}

// since is what arrived after last, newest first.
func (s service) since(ctx context.Context, last notificationsipc.Key) ([]notificationsipc.Entry, error) {
	var arrived []notificationsipc.Entry
	for e, err := range s.History(ctx, arrivals) {
		if err != nil {
			return nil, err
		}
		if e.Key().Compare(last) <= 0 {
			break
		}
		arrived = append(arrived, e)
	}
	return arrived, nil
}

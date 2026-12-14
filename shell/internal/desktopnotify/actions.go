package desktopnotify

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Action is one notification button: Key is what Ask reports, Label
// what the daemon shows.
type Action = fdnotify.Action

// Press is a button the user pressed on a notification: its key, and
// the activation token the daemon minted from the press, "" when it
// sent none.
type Press struct {
	Key   string
	Token string
}

// outcome is what the daemon said of one notification: the key of the
// button pressed, that it closed, or the token minted from a press.
type outcome struct {
	id      uint32
	key     string
	pressed bool
	token   string
	granted bool
	said    dbus.Sequence
}

// Question is a notice with buttons: what it says, the buttons it
// offers, and how long it stays up: 0 leaves that to the daemon and a
// negative one never expires.
type Question struct {
	Notice
	Actions []Action
	Timeout time.Duration
}

// message is q as the daemon receives it.
func (q Question) message() fdnotify.Message {
	m := q.Notice.message()
	m.Actions, m.Timeout = q.Actions, q.Timeout
	return m
}

// Offer posts q and returns its id without waiting for the user: what
// is pressed on it is answered from its Ref by lys-shell's notification
// daemon, however late.
func (s *Sender) Offer(ctx context.Context, q Question) (uint32, error) {
	return s.send(ctx, q.message())
}

// asked is a notification Ask posted, whose daemon has answered
// Notify: what the daemon says after that reply is about it.
type asked struct {
	id           uint32
	summary      string
	posted       dbus.Sequence
	outcomes     <-chan outcome
	unreadable   <-chan error
	watch        *dbusx.Watch
	stopWatching context.CancelFunc
	// settled is the daemon having said the notification was answered
	// or closed.
	settled bool
	// token is what the daemon's ActivationToken, sent right before
	// the press it was minted from, carried.
	token string
}

// Ask posts a notification with buttons and waits for the user: the
// key of the button pressed, or ok=false when the notification closed
// or expired without one, or ctx ended first. Only what the
// daemon says after it answered Notify is about this notification: an
// id it used before may be the one it hands out again.
func (s *Sender) Ask(ctx context.Context, q Question) (key string, ok bool, err error) {
	p, ok, err := s.AskActivated(ctx, q)
	return p.Key, ok, err
}

// AskActivated is Ask that also reports the activation token the
// daemon minted from the press, so what the button opens can raise its
// window.
func (s *Sender) AskActivated(ctx context.Context, q Question) (Press, bool, error) {
	a, err := s.ask(ctx, q)
	if err != nil {
		return Press{}, false, err
	}
	key, ok, err := a.answer(ctx)
	if !ok {
		return Press{}, ok, err
	}
	return Press{Key: key, Token: a.token}, ok, err
}

// AskWhile is Ask for a question that stands only while ctx does: when
// ctx ends before the user answered, the notification is withdrawn, so
// no button outlives what it would have answered.
func (s *Sender) AskWhile(ctx context.Context, q Question) (key string, ok bool, err error) {
	a, err := s.ask(ctx, q)
	if err != nil {
		return "", false, err
	}
	return s.answerWhile(ctx, a)
}

// answerWhile is a's answer, waited for while ctx stands: a question
// ctx ended before the user answered or closed is withdrawn.
func (s *Sender) answerWhile(ctx context.Context, a *asked) (key string, ok bool, err error) {
	key, ok, err = a.answer(ctx)
	if err != nil || a.settled || ctx.Err() == nil {
		return key, ok, err
	}
	withdrawing, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	if err := fdnotify.Close(withdrawing, s.conn, a.id); err != nil {
		return "", false, fmt.Errorf("desktopnotify: withdraw %q: %w", a.summary, err)
	}
	return "", false, nil
}

// AskOnce is Ask on a session bus connection of its own, for a caller
// that keeps none: it waits up to q's timeout for the user, plus the
// time the daemon takes to answer.
func AskOnce(q Question) (key string, ok bool, err error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return "", false, fmt.Errorf("desktopnotify: session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), q.Timeout+sendTimeout)
	defer cancel()
	return NewSender(conn).Ask(ctx, q)
}

// ask posts the notification and returns once the daemon answered
// Notify; answer, which must follow, waits for the user.
func (s *Sender) ask(ctx context.Context, q Question) (*asked, error) {
	watching, stopWatching := context.WithCancel(ctx)
	outcomes, unreadable := make(chan outcome, 16), make(chan error, 1)
	tell := func(o outcome) {
		select {
		case outcomes <- o:
		case <-watching.Done():
		}
	}
	// Watching before sending, so the answer cannot race the id.
	watch, err := dbusx.WatchSignals(watching, s.conn, dbusx.FromOwner(fdnotify.Interface),
		func(err error) {
			select {
			case unreadable <- err:
			default:
			}
		},
		dbusx.On(fdnotify.ActivationToken, fdnotify.Path, func(grant fdnotify.TokenGrant, said dbus.Sequence) error {
			tell(outcome{id: grant.ID, token: grant.Token, granted: true, said: said})
			return nil
		}),
		dbusx.On(fdnotify.ActionInvoked, fdnotify.Path, func(invoked fdnotify.ActionInvocation, said dbus.Sequence) error {
			tell(outcome{id: invoked.ID, key: invoked.Key, pressed: true, said: said})
			return nil
		}),
		dbusx.On(fdnotify.NotificationClosed, fdnotify.Path, func(closure fdnotify.Closure, said dbus.Sequence) error {
			tell(outcome{id: closure.ID, said: said})
			return nil
		}))
	if err != nil {
		stopWatching()
		return nil, fmt.Errorf("desktopnotify: %w", err)
	}
	a := &asked{summary: q.Summary, outcomes: outcomes, unreadable: unreadable, watch: watch, stopWatching: stopWatching}
	p, err := fdnotify.Notify(ctx, s.conn, q.message())
	if err != nil {
		a.stop()
		return nil, fmt.Errorf("desktopnotify: %w", err)
	}
	a.id, a.posted = p.ID, p.Sequence
	return a, nil
}

// answer waits for the press or the close the daemon announces after
// its Notify reply, then stops watching.
func (q *asked) answer(ctx context.Context) (key string, ok bool, err error) {
	defer q.stop()
	for {
		select {
		case <-ctx.Done():
			return "", false, nil
		case <-q.watch.Done():
			return "", false, nil
		case err := <-q.unreadable:
			return "", false, fmt.Errorf("desktopnotify: %w", err)
		case o := <-q.outcomes:
			if o.id != q.id || o.said < q.posted {
				continue
			}
			if o.granted {
				q.token = o.token
				continue
			}
			q.settled = true
			return o.key, o.pressed, nil
		}
	}
}

func (q *asked) stop() {
	q.stopWatching()
	_ = q.watch.Stop()
}

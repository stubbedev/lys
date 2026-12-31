package agentsapi

import (
	"context"
	"errors"
	"slices"
)

// State is what a session is in, as a list of sessions tells it.
type State uint8

// The states. A session that waits for the user is in StateWaits though its
// turn runs.
const (
	StateIdle State = iota
	StateWorks
	StateWaits
	StateFailed
)

// Doing is what goes on in a session: whether a turn runs, what waits for the
// user, and whether they have it before them.
type Doing struct {
	Works    bool    `json:"works,omitempty"`
	Asks     []AskID `json:"asks,omitempty"`
	Attended bool    `json:"attended,omitempty"`
}

// Nothing reports that nothing goes on.
func (d Doing) Nothing() bool { return !d.Works && len(d.Asks) == 0 && !d.Attended }

// Activity is what goes on in the sessions at a cursor of AllSessions. It has
// none in which nothing does.
type Activity struct {
	Cursor   Cursor              `json:"cursor"`
	Sessions map[SessionID]Doing `json:"sessions"`
}

// Of is the state of s.
func (a *Activity) Of(s Session) State {
	switch doing := a.Sessions[s.ID]; {
	case len(doing.Asks) > 0:
		return StateWaits
	case doing.Works:
		return StateWorks
	case s.Failed != nil:
		return StateFailed
	}
	return StateIdle
}

// Apply brings a past e, an event of AllSessions. One that a has already does
// not change it.
func (a *Activity) Apply(e Event) {
	a.Cursor = e.Cursor
	doing := a.Sessions[e.Session]
	switch w := e.What.(type) {
	case SessionDeleted:
		doing = Doing{}
	case TurnChanged:
		doing.Works = true
	case TurnEnded:
		doing.Works = false
	case ApprovalAsked:
		doing.Asks = with(doing.Asks, w.Approval.ID)
	case FormAsked:
		doing.Asks = with(doing.Asks, w.Form.ID)
	case SecretAsked:
		doing.Asks = with(doing.Asks, w.Secret.ID)
	case AskClosed:
		doing.Asks = slices.DeleteFunc(slices.Clone(doing.Asks), func(id AskID) bool { return id == w.Ask })
	case AttentionChanged:
		doing.Attended = w.Attended
	default:
		return
	}
	if doing.Nothing() {
		delete(a.Sessions, e.Session)
		return
	}
	if a.Sessions == nil {
		a.Sessions = map[SessionID]Doing{}
	}
	a.Sessions[e.Session] = doing
}

func with(asks []AskID, id AskID) []AskID {
	if slices.Contains(asks, id) {
		return asks
	}
	return append(slices.Clip(asks), id)
}

// Watching is what Watch needs of the service.
type Watching interface {
	Activity(ctx context.Context, req None) (Activity, error)
	Events
}

// Watch tells of every session until ctx ends or the service is lost, and
// returns why. It begins with what goes on in them, as fresh, from which
// events then go on: whoever keeps sessions reads them anew at a fresh one, as
// those between are not told of. Called again after the cursor of the last
// event it goes on from there when it can.
func Watch(ctx context.Context, s Watching, after Cursor, fresh func(Activity) error, event func(Event) error) error {
	for {
		if after == (Cursor{}) {
			now, err := s.Activity(ctx, None{})
			if err != nil {
				return err
			}
			after = now.Cursor
			if err := fresh(now); err != nil {
				return err
			}
		}
		err := s.Follow(ctx, Follow{Topic: AllSessions, After: after}, func(e Event) error {
			after = e.Cursor
			return event(e)
		})
		if !errors.Is(err, ErrSnapshotNeeded) {
			return err
		}
		after = Cursor{}
	}
}

// TickFor is Watch from the start on, which ticks when what goes on begins to be
// followed, or is anew, and for what matters of the events then.
func TickFor(ctx context.Context, s Watching, tick func(), matters func(What) bool) error {
	return Watch(ctx, s, Cursor{}, func(Activity) error {
		tick()
		return nil
	}, func(e Event) error {
		if matters(e.What) {
			tick()
		}
		return nil
	})
}

// Ticks is follow as a feed of the ticks it calls for, of which one is pending at
// most. It closes when follow returns; stop ends it, and tells why it had ended
// by itself.
func Ticks(ctx context.Context, follow func(ctx context.Context, tick func()) error) (ticks <-chan struct{}, stop func() error) {
	ctx, cancel := context.WithCancel(ctx)
	feed, ended := make(chan struct{}, 1), make(chan struct{})
	var why error
	go func() {
		defer close(ended)
		defer close(feed)
		err := follow(ctx, func() {
			select {
			case feed <- struct{}{}:
			default:
			}
		})
		if ctx.Err() == nil {
			why = err
		}
	}()
	return feed, func() error {
		cancel()
		<-ended
		return why
	}
}

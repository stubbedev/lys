package lock

import (
	"context"
	"log"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/shell/lockview"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// eventSource tells the next event that has a time.
type eventSource interface {
	// Watch runs onChange with it on the loop, and again as it may be another,
	// until stop.
	Watch(onChange func(e lockview.Event, ok bool)) (stop func())
	// Again asks for the next one, as the last that was told has begun.
	Again()
}

// sessionEvents are the events of lys-calendar.
type sessionEvents struct {
	watches *busWatches
	now     func() time.Time
	again   chan struct{}
}

func newSessionEvents(watches *busWatches, now func() time.Time) *sessionEvents {
	return &sessionEvents{watches: watches, now: now, again: make(chan struct{}, 1)}
}

func (s *sessionEvents) Again() {
	select {
	case s.again <- struct{}{}:
	default:
	}
}

func (s *sessionEvents) Watch(onChange func(lockview.Event, bool)) (stop func()) {
	return s.watches.run("next event", dialSessionBus, func(ctx context.Context, conn *dbus.Conn) error {
		calendar := calendarapi.NewClient(conn)
		changes, unfollow, err := calendar.Changes(ctx)
		if err != nil {
			return err
		}
		defer func() {
			if err := unfollow(); err != nil {
				log.Printf("lock: next event: %v", err)
			}
		}()
		for {
			next, ok, err := s.next(ctx, calendar)
			if err != nil {
				return err
			}
			s.watches.post(ctx, func() { onChange(next, ok) })
			select {
			case <-ctx.Done():
				return nil
			case <-s.again:
			case _, open := <-changes:
				if !open {
					return nil
				}
			}
		}
	})
}

func (s *sessionEvents) next(ctx context.Context, calendar calendarapi.Client) (lockview.Event, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, controlTimeout)
	defer cancel()
	now := s.now()
	o, ok, err := calendar.Next(ctx, now)
	if err != nil || !ok {
		return lockview.Event{}, false, err
	}
	e := lockview.Event{Start: o.Start.In(now.Location()), Title: o.Summary}
	if o.Private {
		e.Title = ""
	}
	return e, true, nil
}

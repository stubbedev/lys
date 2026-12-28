package session

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// keptEvents is how many events of a topic a follower may fall behind, or
// be away for, without a new snapshot.
const keptEvents = 4096

// topic keeps the latest events of one topic and hands them to whoever
// follows it. A follower reads them at its own pace: a slow one holds up
// nothing, and one too slow is told that events are gone.
type topic struct {
	life string

	mu        sync.Mutex
	events    []agentsapi.Event
	seq       uint64
	news      chan struct{}
	closed    error
	followers int
}

func newTopic(life string) *topic { return &topic{life: life, news: make(chan struct{})} }

func (t *topic) cursor() agentsapi.Cursor {
	t.mu.Lock()
	defer t.mu.Unlock()
	return agentsapi.Cursor{Life: t.life, Seq: t.seq}
}

func (t *topic) publish(session agentsapi.SessionID, at time.Time, what agentsapi.What) agentsapi.Event {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.seq++
	e := agentsapi.Event{Cursor: agentsapi.Cursor{Life: t.life, Seq: t.seq}, Session: session, Time: at, What: what}
	if len(t.events) == 2*keptEvents {
		t.events = slices.Clone(t.events[keptEvents:])
	}
	t.events = append(t.events, e)
	t.wake()
	return e
}

func (t *topic) wake() {
	close(t.news)
	t.news = make(chan struct{})
}

// close ends every follower with why, once it has the events there are.
func (t *topic) close(why error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed == nil {
		t.closed = why
		t.wake()
	}
}

func (t *topic) followed() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.followers > 0
}

// after are the events past c; with none, news is closed when there are.
func (t *topic) after(c agentsapi.Cursor) (events []agentsapi.Event, news <-chan struct{}, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	gone := t.seq - uint64(len(t.events))
	if c.Life != t.life || c.Seq > t.seq || c.Seq < gone {
		return nil, nil, agentsapi.ErrSnapshotNeeded
	}
	if events = slices.Clone(t.events[c.Seq-gone:]); len(events) == 0 {
		return nil, t.news, t.closed
	}
	return events, nil, nil
}

func (t *topic) follow(ctx context.Context, from agentsapi.Cursor, deliver func(agentsapi.Event) error) error {
	t.mu.Lock()
	t.followers++
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		t.followers--
		t.mu.Unlock()
	}()
	if from == (agentsapi.Cursor{}) {
		from = t.cursor()
		if err := deliver(agentsapi.Event{Cursor: from, What: agentsapi.Following{}}); err != nil {
			return err
		}
	}
	for {
		events, news, err := t.after(from)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			select {
			case <-ctx.Done():
				return context.Cause(ctx)
			case <-news:
			}
		}
		for _, e := range events {
			if err := deliver(e); err != nil {
				return err
			}
			from = e.Cursor
		}
	}
}

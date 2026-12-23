package dialogqueueipc

import (
	"context"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
)

// questions are those being asked, by handle, and those taken back before
// the call that asks them ran: the bus delivers a Decide and its Dismiss in
// order, but each runs on a goroutine of its own.
type questions struct {
	mu   sync.Mutex
	open map[string]*question
}

type question struct {
	asked    bool
	taken    context.Context
	takeBack context.CancelFunc
}

func newQuestions() *questions { return &questions{open: map[string]*question{}} }

func (q *questions) at(handle string) (entry *question, fresh bool) {
	if entry := q.open[handle]; entry != nil {
		return entry, false
	}
	entry = &question{}
	entry.taken, entry.takeBack = context.WithCancel(context.Background())
	q.open[handle] = entry
	return entry, true
}

// ask is the context of the question at handle, which ends when it is taken
// back or answered. Asking what is being asked already is refused.
func (q *questions) ask(handle string) (ctx context.Context, answered func(), err error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	entry, _ := q.at(handle)
	if entry.asked {
		return nil, nil, dbusx.ErrBusy.Errorf("the question %s is being asked", handle)
	}
	entry.asked = true
	return entry.taken, func() {
		q.mu.Lock()
		defer q.mu.Unlock()
		entry.takeBack()
		delete(q.open, handle)
	}, nil
}

// takeBack ends the question at handle. One that is not being asked is
// either about to be, or answered: it is remembered for as long as the bus
// takes to deliver a call.
func (q *questions) takeBack(handle string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	entry, fresh := q.at(handle)
	entry.takeBack()
	if fresh {
		time.AfterFunc(dbusx.AnswerTimeout, func() { q.forget(handle, entry) })
	}
}

func (q *questions) forget(handle string, early *question) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !early.asked && q.open[handle] == early {
		delete(q.open, handle)
	}
}

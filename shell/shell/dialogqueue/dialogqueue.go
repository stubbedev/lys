// Package dialogqueue orders the requests one shell dialog surface
// serves: one shows at a time, and the rest wait their turn in arrival
// order instead of cancelling the one showing. A request dismissed
// before it reaches the queue never shows.
package dialogqueue

import "slices"

// entry is one waiting request.
type entry struct {
	handle string
	start  func()
	cancel func()
}

// earlyDismissals bounds the handles a Queue remembers as dismissed
// before their requests arrived.
const earlyDismissals = 64

// Queue is one surface's requests. Loop goroutine only. Handles are
// unique: no two requests, from any process, share one.
type Queue struct {
	showing bool
	handle  string
	waiting []entry
	// dismissed are the handles dismissed while no request of theirs
	// showed or waited, oldest first: a host does work off the loop
	// before it enqueues, so a request can come to the queue after the
	// dismissal its caller sent behind it.
	dismissed []string
}

// Enqueue shows the request for handle at once when nothing shows,
// else queues it: start shows it, cancel answers it cancelled without
// showing it (when it is dismissed while waiting, or was dismissed
// before it came).
func (q *Queue) Enqueue(handle string, start, cancel func()) {
	if i := slices.Index(q.dismissed, handle); i >= 0 {
		q.dismissed = slices.Delete(q.dismissed, i, i+1)
		cancel()
		return
	}
	if q.showing {
		q.waiting = append(q.waiting, entry{handle, start, cancel})
		return
	}
	q.showing, q.handle = true, handle
	start()
}

// Done marks the showing request answered and shows the next one.
func (q *Queue) Done() {
	q.showing, q.handle = false, ""
	if len(q.waiting) == 0 {
		return
	}
	next := q.waiting[0]
	q.waiting = slices.Delete(q.waiting, 0, 1)
	q.showing, q.handle = true, next.handle
	next.start()
}

// Showing reports whether handle names the request showing.
func (q *Queue) Showing(handle string) bool {
	return q.showing && handle != "" && q.handle == handle
}

// Dismiss drops a waiting request for handle, answering it cancelled;
// it reports whether handle is instead the one showing, which the
// caller takes down (and then calls Done). A handle neither showing nor
// waiting is remembered, so that its request, still on its way, is
// answered cancelled when it comes.
func (q *Queue) Dismiss(handle string) (showing bool) {
	if handle == "" {
		return false
	}
	if q.Showing(handle) {
		return true
	}
	for i, e := range q.waiting {
		if e.handle == handle {
			q.waiting = slices.Delete(q.waiting, i, i+1)
			e.cancel()
			return false
		}
	}
	if len(q.dismissed) == earlyDismissals {
		q.dismissed = slices.Delete(q.dismissed, 0, 1)
	}
	q.dismissed = append(q.dismissed, handle)
	return false
}

// CancelWaiting answers every waiting request cancelled, in arrival
// order, without showing it: the surface is going away.
func (q *Queue) CancelWaiting() {
	waiting := q.waiting
	q.waiting = nil
	for _, e := range waiting {
		e.cancel()
	}
}

// Len is the number of requests waiting behind the one showing.
func (q *Queue) Len() int { return len(q.waiting) }

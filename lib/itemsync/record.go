package itemsync

import "time"

// Record is what is known of one item. It has a Base, an Edit or both.
type Record struct {
	ID   ID
	Name Name
	// Ref is where the item is on the server, "" for one that is not there
	// or not known to be.
	Ref Ref
	// Base is what the server held when it was last heard of, nil together
	// with an empty Ref.
	Base *Revision
	// Edit is a change made here that the server has not confirmed.
	Edit *Edit
}

// Edit is a change to an item. A later one takes the place of an earlier,
// so an item has one at most.
type Edit struct {
	// Content is what the item is to hold, nil to delete it.
	Content *Content
	// Sent is what was last sent without an answer that tells what became
	// of it, nil when nothing was.
	Sent  *Sent
	State State
	// Due is when to send it, or when it was made for one that was not
	// tried yet.
	Due time.Time
	// Attempts is how often sending it failed, and Failure why the last
	// time.
	Attempts int
	Failure  string
}

// Sent is a change that was sent.
type Sent struct {
	// Content is what was sent, nil for a deletion.
	Content *Content
}

// State is what is to become of an Edit.
type State uint8

const (
	// Queued is an Edit that is sent when it is due.
	Queued State = iota
	// Refused is an Edit the server will not take. It stays as it is until
	// the user changes it, discards it or has it sent again.
	Refused
)

// Shown is what the item holds here, nil when it is deleted.
func (r Record) Shown() *Content {
	if r.Edit != nil {
		return r.Edit.Content
	}
	return &r.Base.Content
}

// stamp is the version of an item that the server has.
func (r Record) stamp() Stamp { return Stamp{Ref: r.Ref, ETag: r.Base.ETag, Name: r.Name} }

// dueIn is how long to wait before e is sent. One that was not tried
// waits for nothing, wherever the clock was set since.
func (e Edit) dueIn(now time.Time) time.Duration {
	if e.Attempts == 0 {
		return 0
	}
	return max(0, e.Due.Sub(now))
}

// unsettled reports an item that may exist on the server under a Ref that
// is not known.
func (r Record) unsettled() bool {
	return r.Base == nil && r.Edit.Sent != nil
}

// changed is r with content as what it is to hold, nil to delete it, and
// nil when there is nothing left to remember of the item.
func (r Record) changed(content *Content, now time.Time) *Record {
	e := Edit{Content: content, Due: now}
	if r.Edit != nil {
		e.Sent = r.Edit.Sent
	}
	if e.Sent == nil {
		if r.Base == nil && content == nil {
			return nil
		}
		if r.Base != nil && content != nil && *content == r.Base.Content {
			r.Edit = nil
			return &r
		}
	}
	r.Edit = &e
	return &r
}

// again is r with its change to be sent as if it never was.
func (r Record) again(now time.Time) Record {
	r.Edit = &Edit{Content: r.Edit.Content, Sent: r.Edit.Sent, Due: now}
	return r
}

// sending is r once what it is to hold is on its way.
func (r Record) sending() Record {
	e := *r.Edit
	e.Sent = &Sent{Content: e.Content}
	r.Edit = &e
	return r
}

// unsent is r once it is known that the server did not take what was
// sent, nil when there is nothing left to remember of the item.
func (r Record) unsent() *Record {
	e := *r.Edit
	e.Sent = nil
	if r.Base == nil && e.Content == nil {
		return nil
	}
	r.Edit = &e
	return &r
}

// refused is r once the server refused for good what was sent. A change
// made since is still to be sent.
func (r Record) refused(why error) *Record {
	sent := r.Edit.Sent.Content
	next := r.unsent()
	if next == nil || !equal(sent, next.Edit.Content) {
		return next
	}
	next.Edit.State, next.Edit.Failure = Refused, why.Error()
	return next
}

// postponed is r after an attempt that failed, to be sent again at due.
func (r Record) postponed(why error, due time.Time) Record {
	e := *r.Edit
	e.Attempts++
	e.Failure, e.Due = why.Error(), due
	r.Edit = &e
	return r
}

func equal(a, b *Content) bool {
	return a == b || a != nil && b != nil && *a == *b
}

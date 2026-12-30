package desk

import (
	"slices"
	"sync"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// EarlierMessages is how many messages before those that show are read at a
// time.
const EarlierMessages = 50

// Held is the state of a session, which the service's events change beside
// the loop of the client.
type Held struct {
	mu      sync.Mutex
	view    Seen
	earlier []agentsapi.Message
	// more is that there are messages before those in earlier.
	more    bool
	changed func()
}

// Set has the view stand as v does since what happened. In one that is read
// afresh, nil for what, others may be the first messages, so that those before
// them are read again.
func (h *Held) Set(v *agentsapi.View, what agentsapi.What) {
	now := v.Clone()
	h.change(func() {
		h.view = Seen{View: now}
		switch what := what.(type) {
		case nil:
			h.earlier = nil
		case agentsapi.MessagesDropped:
			h.earlier = slices.DeleteFunc(slices.Clone(h.earlier), func(m agentsapi.Message) bool { return m.ID >= what.From })
		}
	})
}

// GoAway tells that the service does not answer until it is set again.
func (h *Held) GoAway() { h.change(func() { h.view.Away = true }) }

func (h *Held) change(do func()) {
	h.mu.Lock()
	do()
	changed := h.changed
	h.mu.Unlock()
	if changed != nil {
		changed()
	}
}

// Watch has changed run each time the view does.
func (h *Held) Watch(changed func()) (stop func()) {
	set := func(fn func()) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.changed = fn
	}
	set(changed)
	return func() { set(nil) }
}

// Now is the session with the messages before it that were read.
func (h *Held) Now() Seen {
	h.mu.Lock()
	defer h.mu.Unlock()
	v := h.view
	if len(h.earlier) == 0 {
		return v
	}
	v.Messages, v.Earlier = slices.Concat(h.earlier, v.Messages), h.more
	return v
}

// Before asks for the messages before those that show, false without any.
func (h *Held) Before() (agentsapi.ListMessages, bool) {
	now := h.Now()
	if len(now.Messages) == 0 {
		return agentsapi.ListMessages{}, false
	}
	return agentsapi.ListMessages{Session: now.Session.ID, Before: now.Messages[0].ID, Limit: EarlierMessages}, true
}

// Precede puts the messages that were asked for before the others, if those
// still begin where they did.
func (h *Held) Precede(asked agentsapi.ListMessages, messages []agentsapi.Message) {
	if v := h.Now(); len(v.Messages) == 0 || v.Messages[0].ID != asked.Before {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.earlier, h.more = append(messages, h.earlier...), len(messages) == asked.Limit
}

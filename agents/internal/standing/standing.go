// Package standing keeps how the servers that a session starts stand, apart
// from the servers themselves: they can be looked at while one starts.
package standing

import (
	"maps"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// Standing is how one server stands.
type Standing struct {
	State agentsapi.ServerState
	// Problem is why it does not run, or what it cannot do.
	Problem string
	// Since is when it came to State, the zero time for one that has had no
	// other.
	Since time.Time
}

// Board has the standing of each server by its key.
type Board[Key comparable] struct {
	now     func() time.Time
	changed func()

	mu   sync.Mutex
	held map[Key]Standing
}

// New is a board on which all servers are idle. It calls changed after each
// change, within Set.
func New[Key comparable](now func() time.Time, changed func()) *Board[Key] {
	return &Board[Key]{now: now, changed: changed, held: map[Key]Standing{}}
}

// Set records how the server key stands. Its problem alone does not change
// since when it does.
func (b *Board[Key]) Set(key Key, state agentsapi.ServerState, problem string) {
	b.mu.Lock()
	before := b.of(key)
	next := Standing{State: state, Problem: problem, Since: before.Since}
	if state != before.State {
		next.Since = b.now().UTC()
	}
	b.held[key] = next
	b.mu.Unlock()
	if next != before {
		b.changed()
	}
}

// Of is how the server key stands.
func (b *Board[Key]) Of(key Key) Standing {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.of(key)
}

func (b *Board[Key]) of(key Key) Standing {
	if at, ok := b.held[key]; ok {
		return at
	}
	return Standing{State: agentsapi.ServerIdle}
}

// All are the servers that have had another state than idle.
func (b *Board[Key]) All() map[Key]Standing {
	b.mu.Lock()
	defer b.mu.Unlock()
	return maps.Clone(b.held)
}

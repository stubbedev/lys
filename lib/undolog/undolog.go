// Package undolog keeps what undoes the changes a program made, each by a
// token it handed out.
package undolog

import (
	"context"
	"math/rand/v2"
	"slices"
	"strconv"
	"sync"
)

// Step undoes a change, and gives what undoes that.
type Step func(context.Context) (Step, error)

// kept is how many changes can be undone.
const kept = 200

// Log is the changes that can be undone, the last of them only.
type Log[Token ~string] struct {
	mu    sync.Mutex
	next  uint64
	steps []undoable[Token]
}

// AnyStart is a random number for a program to count its tokens from, so that
// one of an earlier run is none of this one.
func AnyStart() uint64 {
	return rand.Uint64() //nolint:gosec // only another than before, not a secret
}

// From is a Log without changes that counts its tokens from first.
func From[Token ~string](first uint64) *Log[Token] { return &Log[Token]{next: first} }

type undoable[Token ~string] struct {
	token Token
	undo  Step
}

// Add is the token that undo is taken by.
func (l *Log[Token]) Add(undo Step) Token {
	l.mu.Lock()
	defer l.mu.Unlock()
	token := Token(strconv.FormatUint(l.next, 10))
	l.next++
	if len(l.steps) == kept {
		l.steps = slices.Delete(l.steps, 0, 1)
	}
	l.steps = append(l.steps, undoable[Token]{token, undo})
	return token
}

// Clear drops all changes: none of them can be undone any more.
func (l *Log[Token]) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.steps = nil
}

// Take is what undoes the change of a token, which it does not a second time.
func (l *Log[Token]) Take(token Token) (Step, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	at := slices.IndexFunc(l.steps, func(u undoable[Token]) bool { return u.token == token })
	if at < 0 {
		return nil, false
	}
	undo := l.steps[at].undo
	l.steps = slices.Delete(l.steps, at, at+1)
	return undo, true
}

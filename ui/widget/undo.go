// The edit history shared by the editable text widgets (Entry,
// TextArea): every content mutation records an edit on a bounded stack
// — Entry its whole state before and after, TextArea the range it
// replaced — consecutive typed runes coalesce into one entry GTK-style,
// and undo/redo restore the widget exactly as the edits left it.
// routeKey reaches it through Undoer.
package widget

import (
	"time"

	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/ui/anim"
)

// undoLimit caps the undo stack; pushing past it drops the oldest
// entry.
const undoLimit = 100

// undoIdleGap is the typing inactivity that closes a coalesced run:
// after this long without a keystroke the next typed rune starts a new
// undo entry.
const undoIdleGap = 1200 * time.Millisecond

// Undoer is an editable widget with an undo history. Undo restores the
// state before the most recent edit, Redo reapplies the most recently
// undone one; both report whether anything changed.
type Undoer interface {
	Undo() bool
	Redo() bool
}

// undoEdit is one reversible edit as a widget records it: noop reports
// an edit that changed nothing, then the edit followed by next as one,
// when next continues it (picks up where it left the widget).
type undoEdit[E any] interface {
	noop() bool
	then(next E) (E, bool)
}

// textSnapshot is one captured editable-widget state: comparable
// against another snapshot of the same widget.
type textSnapshot[T any] interface {
	same(T) bool
}

// stateEdit is an edit recorded as the whole state before and after
// it, for a widget small enough to copy on every edit (Entry).
type stateEdit[S textSnapshot[S]] struct {
	before, after S
}

func (e stateEdit[S]) noop() bool { return e.before.same(e.after) }

func (e stateEdit[S]) then(next stateEdit[S]) (stateEdit[S], bool) {
	if !e.after.same(next.before) {
		return e, false
	}
	return stateEdit[S]{before: e.before, after: next.after}, true
}

// undoChange is one history entry. Typing runs carry coalescing
// bookkeeping; one-shot edits (delete, paste, replace) leave it zero.
type undoChange[E undoEdit[E]] struct {
	edit   E
	typing bool      // open to further coalesced runes
	at     time.Time // clock time of the run's last rune
	last   rune      // the run's last rune, for the word-boundary break
}

// undoStack is the bounded, coalescing edit history of one widget.
type undoStack[E undoEdit[E]] struct {
	done   []undoChange[E]
	undone []undoChange[E]
}

// typedAt is when a rune typed into w lands on the clock of the host
// showing w; zero while no host shows it, and a run typed without a
// clock never times out.
func typedAt(w anim.Owner) time.Time {
	if c := w.AnimationClock(); c != nil {
		return c.Now()
	}
	return time.Time{}
}

// record adds a one-shot edit (delete, paste, replace). A no-op edit
// records nothing.
func (u *undoStack[E]) record(e E) {
	if e.noop() {
		return
	}
	u.push(undoChange[E]{edit: e})
}

// recordTyping adds one typed rune. It extends the open run on top of
// the stack when the rune continues it: same word class as the run's
// last rune — or a grapheme continuation of it (a combining mark
// completing a base rune, a skin-tone modifier, a ZWJ join: one
// cluster, one unit, #57) — within the idle gap, and the edit picks up
// where the run left the widget. Otherwise the rune opens a fresh run.
// Either way the redo history forks off.
func (u *undoStack[E]) recordTyping(e E, r rune, now time.Time) {
	if e.noop() {
		return
	}
	if n := len(u.done); n > 0 {
		top := &u.done[n-1]
		if top.typing && (text.IsWordRune(top.last) == text.IsWordRune(r) || text.ContinuesCluster(top.last, r)) && (now.IsZero() || now.Sub(top.at) <= undoIdleGap) {
			if run, ok := top.edit.then(e); ok {
				top.edit, top.last, top.at = run, r, now
				u.undone = nil
				return
			}
		}
	}
	u.push(undoChange[E]{edit: e, typing: true, at: now, last: r})
}

// push lands an entry, dropping any redo history — a new edit forks
// the timeline — and trimming the stack to undoLimit.
func (u *undoStack[E]) push(c undoChange[E]) {
	u.undone = nil
	u.done = append(u.done, c)
	if len(u.done) > undoLimit {
		u.done = u.done[1:]
	}
}

// undo reverts the most recent entry, reporting whether there was one;
// revert receives the edit to take back.
func (u *undoStack[E]) undo(revert func(E)) bool {
	if len(u.done) == 0 {
		return false
	}
	c := u.done[len(u.done)-1]
	u.done = u.done[:len(u.done)-1]
	u.undone = append(u.undone, c)
	revert(c.edit)
	return true
}

// redo reapplies the most recently undone entry, reporting whether
// there was one; apply receives the edit to make again.
func (u *undoStack[E]) redo(apply func(E)) bool {
	if len(u.undone) == 0 {
		return false
	}
	c := u.undone[len(u.undone)-1]
	u.undone = u.undone[:len(u.undone)-1]
	u.done = append(u.done, c)
	apply(c.edit)
	return true
}

// pending reports whether undo and redo each have an entry to take.
func (u *undoStack[E]) pending() (undo, redo bool) {
	return len(u.done) > 0, len(u.undone) > 0
}

// reset drops the whole history: an app-driven SetText is not an edit
// the user can back out of.
func (u *undoStack[E]) reset() {
	u.done = nil
	u.undone = nil
}

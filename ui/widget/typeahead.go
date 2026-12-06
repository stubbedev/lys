package widget

import (
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/ui/anim"
)

// typeAheadTimeout is how long a typed prefix survives after the last
// key before the type-ahead chain resets.
const typeAheadTimeout = time.Second

// typeAhead is a list's type-ahead chain (GTK combobox parity): a
// printable key jumps to the first row whose label starts with the
// typed prefix, case-insensitively, a repeated key cycles among the
// rows sharing it, and the chain resets after typeAheadTimeout idle.
// typed is the case-folded prefix, its buffer kept between chains, so
// a key allocates nothing.
type typeAhead struct {
	typed []byte
	idle  anim.Timer
}

func (t *typeAhead) bind(owner anim.Owner) { t.idle.Bind(owner, t.reset) }

func (t *typeAhead) reset() { t.typed = t.typed[:0] }

// next applies r to the chain over n rows, label(i) giving row i's
// label and whether it takes part, and returns the row to move to from
// current. A key that matches nothing reports false and leaves every
// bit of state alone, so it never fights the keys around it. Each
// accepted key restarts the idle timer.
func (t *typeAhead) next(r rune, current, n int, label func(i int) (string, bool)) (int, bool) {
	key := unicode.ToLower(r)
	if first, _ := prefixRows(t.typed, key, current, n, label); first >= 0 {
		t.typed = utf8.AppendRune(t.typed, key)
		t.idle.Restart(typeAheadTimeout)
		return first, true
	}
	first, after := prefixRows(nil, key, current, n, label)
	if first < 0 {
		return 0, false
	}
	target := first
	if len(t.typed) > 0 && after >= 0 {
		target = after
	}
	t.typed = utf8.AppendRune(t.typed[:0], key)
	t.idle.Restart(typeAheadTimeout)
	return target, true
}

// prefixRows finds, among n rows, the first whose taking-part label
// starts case-insensitively with typed and then key, and the first
// such row after current; -1 where there is none.
func prefixRows(typed []byte, key rune, current, n int, label func(i int) (string, bool)) (first, after int) {
	first, after = -1, -1
	for i := range n {
		l, ok := label(i)
		if !ok || !hasFoldedPrefix(l, typed, key) {
			continue
		}
		if first < 0 {
			first = i
		}
		if i > current {
			return first, i
		}
	}
	return first, after
}

// hasFoldedPrefix reports whether s, lowered rune by rune, starts with
// the lowered runes of typed followed by key.
func hasFoldedPrefix(s string, typed []byte, key rune) bool {
	for len(typed) > 0 {
		want, wn := utf8.DecodeRune(typed)
		got, gn := utf8.DecodeRuneInString(s)
		if gn == 0 || unicode.ToLower(got) != want {
			return false
		}
		typed, s = typed[wn:], s[gn:]
	}
	got, gn := utf8.DecodeRuneInString(s)
	return gn > 0 && unicode.ToLower(got) == key
}

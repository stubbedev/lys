// Package undone is what a window changed, to undo and to do again: each change
// is told of in a toast that takes it back too.
package undone

// change is one that is taken back by its token, told as text.
type change[T any] struct {
	text  string
	token T
	taken bool
}

// History is the changes of a window whose service undoes each by a token, T,
// that it gave for it.
type History[T any] struct {
	// Toast tells of a change, and has a button for undo.
	Toast func(text string, undo func())
	// Undo has the service undo the change of a token. It then calls either
	// done with the token that does it again, or failed, for which again tries
	// once more; neither where there is nothing to undo any more.
	Undo func(token T, done func(back T), failed func() (again func()))

	undos, redone []*change[T]
}

// Add remembers a change and tells of it.
func (h *History[T]) Add(text string, token T) {
	h.redone = nil
	h.did(text, token)
}

func (h *History[T]) did(text string, token T) {
	d := &change[T]{text: text, token: token}
	h.undos = append(h.undos, d)
	h.Toast(text, func() { h.take(d) })
}

func last[T any](list *[]*change[T]) (*change[T], bool) {
	for len(*list) > 0 {
		d := (*list)[len(*list)-1]
		*list = (*list)[:len(*list)-1]
		if !d.taken {
			return d, true
		}
	}
	return nil, false
}

// Back undoes the last change that is not yet.
func (h *History[T]) Back() {
	if d, ok := last(&h.undos); ok {
		h.take(d)
	}
}

func (h *History[T]) take(d *change[T]) {
	h.run(d, func(back T) { h.redone = append(h.redone, &change[T]{text: d.text, token: back}) })
}

// Forward does the change again that was undone last.
func (h *History[T]) Forward() {
	if d, ok := last(&h.redone); ok {
		h.run(d, func(back T) { h.did(d.text, back) })
	}
}

func (h *History[T]) run(d *change[T], then func(back T)) {
	if d.taken {
		return
	}
	d.taken = true
	h.Undo(d.token, then, func() func() {
		d.taken = false
		return func() { h.run(d, then) }
	})
}

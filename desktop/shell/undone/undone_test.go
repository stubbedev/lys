package undone

import (
	"slices"
	"testing"
)

type window struct {
	History[int]

	toasts []string
	undos  []func()
	asked  []int
	fails  bool
	gone   bool
	again  func()
}

func newWindow() *window {
	w := &window{}
	w.Toast = func(text string, undo func()) { w.toasts, w.undos = append(w.toasts, text), append(w.undos, undo) }
	w.Undo = func(token int, done func(int), failed func() func()) {
		w.asked = append(w.asked, token)
		switch {
		case w.fails:
			w.again = failed()
		case !w.gone:
			done(-token)
		}
	}
	return w
}

func TestChangesAreUndoneFromTheLastAndDoneAgain(t *testing.T) {
	w := newWindow()
	w.Add("one", 1)
	w.Add("two", 2)
	w.Back()
	w.Back()
	w.Back()
	w.Forward()
	w.Back()
	if want := []int{2, 1, -1, 1}; !slices.Equal(w.asked, want) {
		t.Errorf("asked for %v, want %v", w.asked, want)
	}
	if want := []string{"one", "two", "one"}; !slices.Equal(w.toasts, want) {
		t.Errorf("told of %q, want %q", w.toasts, want)
	}
	w.Add("three", 3)
	w.asked = nil
	w.Forward()
	if len(w.asked) != 0 {
		t.Errorf("a change after undoing leaves %v to do again", w.asked)
	}
}

func TestAToastUndoesItsOwnChangeOnce(t *testing.T) {
	w := newWindow()
	w.Add("one", 1)
	w.Add("two", 2)
	w.undos[0]()
	w.undos[0]()
	w.Back()
	w.Back()
	if want := []int{1, 2}; !slices.Equal(w.asked, want) {
		t.Errorf("asked for %v, want %v", w.asked, want)
	}
}

func TestAnUndoThatFailedIsTriedAgain(t *testing.T) {
	w := newWindow()
	w.Add("one", 1)
	w.fails = true
	w.Back()
	w.fails = false
	w.again()
	w.Forward()
	if want := []int{1, 1, -1}; !slices.Equal(w.asked, want) {
		t.Errorf("asked for %v, want %v", w.asked, want)
	}
	w = newWindow()
	w.gone = true
	w.Add("one", 1)
	w.Back()
	w.undos[0]()
	w.Forward()
	if want := []int{1}; !slices.Equal(w.asked, want) {
		t.Errorf("with nothing to undo it asked for %v, want %v", w.asked, want)
	}
}

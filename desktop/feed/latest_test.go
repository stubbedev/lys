package feed

import "testing"

func TestLatestKeepsOneCallPendingWithTheNewest(t *testing.T) {
	var posted []func()
	var shown []int
	l := NewLatest(func(fn func()) { posted = append(posted, fn) }, func(v int) { shown = append(shown, v) })
	for v := range 100 {
		l.Give(v)
	}
	if len(posted) != 1 {
		t.Fatalf("%d calls waiting on the loop, want 1", len(posted))
	}
	posted[0]()
	if len(shown) != 1 || shown[0] != 99 {
		t.Errorf("shown %v, want the newest alone", shown)
	}
	l.Give(100)
	if len(posted) != 2 {
		t.Fatal("a value after the call ran queued nothing")
	}
	posted[1]()
	if len(shown) != 2 || shown[1] != 100 {
		t.Errorf("shown %v, want 100 after 99", shown)
	}
}

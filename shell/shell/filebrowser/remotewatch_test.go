package filebrowser

import (
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestAPollHandsOverNamesUpToACapAndARescanPastIt(t *testing.T) {
	for _, c := range []struct {
		names  int
		events int
		rescan bool
	}{{0, 0, false}, {pollMaxNames, pollMaxNames, false}, {pollMaxNames + 1, 0, true}, {10 * pollMaxNames, 0, true}} {
		w := &pollWatch{dir: "/d", ticks: make(chan struct{}, 1)}
		names := make([]string, c.names)
		for i := range names {
			names[i] = strconv.Itoa(i)
		}
		w.note(names)
		w.note(names[:len(names)/2])
		if b := w.Take(); len(b.Events) != c.events || b.Rescan != c.rescan {
			t.Errorf("%d changed names: %d events and a rescan %v, want %d and %v", c.names, len(b.Events), b.Rescan, c.events, c.rescan)
		}
		if b := w.Take(); len(b.Events) != 0 || b.Rescan {
			t.Errorf("%d changed names are handed over twice: %+v", c.names, b)
		}
	}
}

func TestAPollLooksAtNoMoreNamesOnceItMustRescan(t *testing.T) {
	kept := func(n int) uint64 {
		names := make([]string, n)
		for i := range names {
			names[i] = strconv.Itoa(i)
		}
		w := &pollWatch{dir: "/d", ticks: make(chan struct{}, 1)}
		return testbuild.Allocated(func() { w.note(names) }).Bytes
	}
	const slack = 1024
	if small, large := kept(2*pollMaxNames), kept(40*pollMaxNames); large > small+slack {
		t.Errorf("noting %d names keeps %d bytes, %d names %d", 2*pollMaxNames, small, 40*pollMaxNames, large)
	}
}

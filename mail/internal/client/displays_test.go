package client

import (
	"fmt"
	"slices"
	"testing"
)

func shownAt(id int64) opened { return opened{path: fmt.Sprintf("/shelf/%d/m.eml", id)} }

func TestTheLastFewDisplaysAreKeptAndTheOldestLeave(t *testing.T) {
	var d displays
	for id := range int64(keptDisplays) {
		if dropped := d.put(id, false, shownAt(id)); len(dropped) != 0 {
			t.Fatalf("message %d dropped %v while there was room", id, dropped)
		}
	}
	if _, ok := d.get(0, false); !ok {
		t.Fatal("a kept display was not found")
	}
	if _, ok := d.get(0, true); ok {
		t.Fatal("a display without remote content was served as one with it")
	}
	if dropped := d.put(keptDisplays, false, shownAt(keptDisplays)); !slices.Equal(dropped, []string{shownAt(1).path}) {
		t.Fatalf("past the limit %v left, want the least recently shown %q", dropped, shownAt(1).path)
	}
	if _, ok := d.get(1, false); ok || d.holds(shownAt(1).path) {
		t.Fatal("the display that left is still served")
	}
	if !d.holds(shownAt(0).path) {
		t.Fatal("the display shown again left")
	}
}

func TestShowingAMessageWithItsRemoteContentReplacesItsDisplay(t *testing.T) {
	var d displays
	d.put(1, false, shownAt(1))
	if dropped := d.put(1, true, shownAt(1)); len(dropped) != 0 {
		t.Fatalf("the same file was dropped: %v", dropped)
	}
	if _, ok := d.get(1, false); ok {
		t.Fatal("the blocked display outlived the file it was overwritten in")
	}
	if dropped := d.put(1, false, opened{path: "/shelf/1/renamed.eml"}); !slices.Equal(dropped, []string{shownAt(1).path}) {
		t.Fatalf("a display moved to another file left %v", dropped)
	}
}

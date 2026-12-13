package autobrightness

import "testing"

func TestStatesAndRoomsReadBackAsTheyAreSpelled(t *testing.T) {
	t.Parallel()
	for _, s := range []State{Following, Paused} {
		if got, err := ParseState(s.String()); err != nil || got != s {
			t.Errorf("ParseState(%q) = %v, %v", s, got, err)
		}
	}
	for _, r := range []Room{RoomUnknown, RoomDim, RoomBright} {
		if got, err := ParseRoom(r.String()); err != nil || got != r {
			t.Errorf("ParseRoom(%q) = %v, %v", r, got, err)
		}
	}
	if got, err := ParseState("dimmed"); err == nil {
		t.Errorf("ParseState(dimmed) = %v", got)
	}
	if got, err := ParseRoom(""); err == nil {
		t.Errorf("ParseRoom(\"\") = %v", got)
	}
	if got := State(9).String(); got != "State(9)" {
		t.Errorf("an unknown state reads %q", got)
	}
	if got := Room(0).String(); got != "Room(0)" {
		t.Errorf("an unknown room reads %q", got)
	}
}

package agentsapi

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestTheStateOfASession(t *testing.T) {
	turn, end := TurnChanged{Turn: Turn{Run: "r"}}, TurnEnded{Outcome: Outcome{Run: "r"}}
	approval, form := ApprovalAsked{Approval: Approval{ID: "a"}}, FormAsked{Form: Form{ID: "f"}}
	hidden := SecretAsked{Secret: Secret{ID: "p"}}
	for name, tc := range map[string]struct {
		events []What
		failed bool
		want   State
	}{
		"nothing yet":             {want: StateIdle},
		"a turn runs":             {events: []What{turn, turn}, want: StateWorks},
		"a turn ended":            {events: []What{turn, end}, want: StateIdle},
		"it failed":               {events: []What{turn, end}, failed: true, want: StateFailed},
		"it goes on after that":   {events: []What{turn, end, turn}, failed: true, want: StateWorks},
		"it asks":                 {events: []What{turn, approval}, want: StateWaits},
		"one of two answered":     {events: []What{turn, approval, form, AskClosed{Ask: "a"}}, want: StateWaits},
		"it waits for a password": {events: []What{hidden}, want: StateWaits},
		"the password is given":   {events: []What{hidden, AskClosed{Ask: "p"}}, want: StateIdle},
		"told of it twice":        {events: []What{turn, approval, approval, AskClosed{Ask: "a"}}, want: StateWorks},
		"all answered":            {events: []What{turn, approval, form, AskClosed{Ask: "a"}, AskClosed{Ask: "f"}}, want: StateWorks},
		"deleted meanwhile":       {events: []What{turn, approval, SessionDeleted{}}, want: StateIdle},
		"its title changed":       {events: []What{turn, SessionChanged{}}, want: StateWorks},
	} {
		var a Activity
		for i, w := range tc.events {
			a.Apply(Event{Cursor: Cursor{Seq: uint64(i + 1)}, Session: "s", What: w})
		}
		s := Session{ID: "s"}
		if tc.failed {
			s.Failed = Errorf(CodeInternal, "no")
		}
		if got := a.Of(s); got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
		if other := a.Of(Session{ID: "other"}); other != StateIdle || a.Cursor.Seq != uint64(len(tc.events)) {
			t.Errorf("%s: another session is in %d, at %d", name, other, a.Cursor.Seq)
		}
	}
}

// Activity is what the events before kept lead to.
func (r *record) Activity(context.Context, None) (Activity, error) {
	r.snapshots++
	a := Activity{Cursor: Cursor{Life: "l"}}
	for _, e := range r.events[:r.kept] {
		a.Apply(e)
	}
	return a, nil
}

func TestWhatGoesOnIsWatchedOverLostConnectionsAndLostEvents(t *testing.T) {
	r := &record{events: turnEvents(), each: 2}
	var want, got Activity
	for _, e := range r.events {
		want.Apply(e)
	}
	fresh := func(a Activity) error { got = a; return nil }
	event := func(e Event) error { got.Apply(e); return nil }
	for range 2 {
		if err := Watch(t.Context(), r, got.Cursor, fresh, event); !errors.Is(err, errLost) {
			t.Fatal(err)
		}
	}
	if r.snapshots != 1 || got.Cursor.Seq != 4 {
		t.Errorf("%d snapshots, and it is at %d", r.snapshots, got.Cursor.Seq)
	}
	r.kept, r.each = 6, len(r.events)
	if err := Watch(t.Context(), r, got.Cursor, fresh, event); !errors.Is(err, errLost) {
		t.Fatal(err)
	}
	if r.snapshots != 2 || got.Cursor != want.Cursor || !reflect.DeepEqual(got.Sessions, want.Sessions) {
		t.Errorf("%d snapshots, and it is at %+v, want %+v", r.snapshots, got, want)
	}
}

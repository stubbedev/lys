package agentsapi

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// record is a service that holds the events of one session, the first of
// them no longer than after kept.
type record struct {
	events []Event
	kept   uint64
	// each is how many events a stream has before the service is lost.
	each      int
	snapshots int
}

var errLost = errors.New("lost")

func (r *record) Snapshot(context.Context, SessionID) (View, error) {
	r.snapshots++
	v := View{Cursor: Cursor{Life: "l"}}
	for _, e := range r.events[:r.kept] {
		if err := v.Apply(e); err != nil {
			return View{}, err
		}
	}
	return v, nil
}

func (r *record) Follow(_ context.Context, f Follow, deliver func(Event) error) error {
	if f.After.Life != "l" || f.After.Seq < r.kept {
		return ErrSnapshotNeeded
	}
	rest := r.events[f.After.Seq:]
	for _, e := range rest[:min(r.each, len(rest))] {
		if err := deliver(e); err != nil {
			return err
		}
	}
	return errLost
}

func TestAViewIsKeptOverLostConnectionsAndLostEvents(t *testing.T) {
	events := turnEvents()
	want := View{Cursor: Cursor{Life: "l"}}
	for _, e := range events {
		if err := want.Apply(e); err != nil {
			t.Fatal(err)
		}
	}
	for each := 1; each <= len(events); each++ {
		r := &record{events: events, each: each}
		var v View
		for v.Cursor != want.Cursor {
			if err := Keep(t.Context(), r, "s", &v, func(What) error { return nil }); !errors.Is(err, errLost) {
				t.Fatal(err)
			}
		}
		if !reflect.DeepEqual(v, want) || r.snapshots != 1 {
			t.Errorf("%d events at a time: %d snapshots and the view %+v", each, r.snapshots, v)
		}
	}

	r := &record{events: events, each: 3}
	var v View
	told := 0
	count := func(What) error { told++; return nil }
	_ = Keep(t.Context(), r, "s", &v, count)
	r.kept = 10
	_ = Keep(t.Context(), r, "s", &v, count)
	if r.snapshots != 2 || v.Cursor.Seq != 13 || told != 1+3+1+3 {
		t.Errorf("events that were gone took %d snapshots, to %d, told %d times", r.snapshots, v.Cursor.Seq, told)
	}
}

func TestKeepEndsWithTheCallersError(t *testing.T) {
	stop := errors.New("stop")
	r := &record{events: turnEvents(), each: 5}
	var v View
	if err := Keep(t.Context(), r, "s", &v, func(w What) error {
		if w != nil {
			return stop
		}
		return nil
	}); !errors.Is(err, stop) || v.Cursor.Seq != 1 {
		t.Errorf("ended at %d with %v", v.Cursor.Seq, err)
	}
}

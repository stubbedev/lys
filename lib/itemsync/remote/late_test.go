package remote_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/itemsync/remote"
)

// lesser is a remote that has no place for some of an item.
type lesser struct{ remote.Local }

func (lesser) Whole(kept, got itemsync.Content) (whole itemsync.Content, owed bool) {
	return content(kept.Data + "+" + got.Data), true
}

// marker is a remote whose items have a mark.
type marker struct{ remote.Local }

func (marker) Unmark(_ context.Context, at itemsync.Stamp) (itemsync.Item, error) {
	return itemsync.Item{Ref: at.Ref}, nil
}

func TestALateRemoteTakesMarksOffWhereTheOneItFindsLeavesThem(t *testing.T) {
	missing := errors.New("no route")
	for name, tt := range map[string]struct {
		found     itemsync.Remote
		err, want error
	}{
		"it leaves marks": {marker{}, nil, nil},
		"it leaves none":  {remote.Local{}, nil, itemsync.ErrRefused},
		"none is found":   {nil, missing, missing},
	} {
		l := remote.NewLate(func(context.Context) (itemsync.Remote, error) { return tt.found, tt.err })
		got, err := l.Unmark(t.Context(), itemsync.Stamp{Ref: "a"})
		if !errors.Is(err, tt.want) || (err == nil) != (got.Ref == "a") {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestALateRemoteHasPlaceForWhatTheOneItFindsHas(t *testing.T) {
	for name, tt := range map[string]struct {
		found itemsync.Remote
		err   error
		want  string
		owed  bool
	}{
		"for some of it": {lesser{}, nil, "kept+got", true},
		"for all of it":  {remote.Local{}, nil, "got", false},
		"none is found":  {nil, errors.New("no route"), "got", false},
	} {
		l := remote.NewLate(func(context.Context) (itemsync.Remote, error) { return tt.found, tt.err })
		if _, err := l.Changes(t.Context(), ""); !errors.Is(err, tt.err) {
			t.Errorf("%s: %v", name, err)
		}
		if got, owed := l.Whole(content("kept"), content("got")); got.Data != tt.want || owed != tt.owed {
			t.Errorf("%s: it is %q, owed %v", name, got.Data, owed)
		}
	}
}

func TestALateRemoteIsSyncedOnceItIsFound(t *testing.T) {
	missing := errors.New("no route")
	there := itemsynctest.NewRemote(false)
	l := remote.NewLate(func(context.Context) (itemsync.Remote, error) { return there, missing })
	e, _ := itemsynctest.NewEngine(t, l)
	if _, err := e.Create(t.Context(), content("a")); err != nil {
		t.Fatal(err)
	}
	if err := e.Sync(t.Context()); !errors.Is(err, missing) {
		t.Errorf("without a remote it syncs: %v", err)
	}
	missing = nil
	e.Kick()
	itemsynctest.Sync(t, e)
	if len(there.Contents()) != 1 {
		t.Errorf("the remote has %v", there.Contents())
	}
}

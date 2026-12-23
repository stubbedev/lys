package autobrightness_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/power/autobrightness"
)

func serve(t *testing.T, bus *dbustest.Bus, initial autobrightness.State, resume func(context.Context) error) *autobrightness.Server {
	t.Helper()
	s, release, err := autobrightness.Serve(bus.Conn(t), initial, resume)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return s
}

type followed struct {
	states <-chan autobrightness.State
	rooms  <-chan autobrightness.Room
}

func follow(t *testing.T, client *autobrightness.Client) followed {
	t.Helper()
	rooms := make(chan autobrightness.Room, 8)
	states := dbusxtest.Following(t, func(ctx context.Context, handle func(autobrightness.State), failed func(error)) (*dbusx.Watch, error) {
		return client.Follow(ctx, handle, func(r autobrightness.Room) { rooms <- r }, failed)
	})
	return followed{states: states, rooms: rooms}
}

func TestStateIsReadAndEveryChangeAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	s := serve(t, bus, autobrightness.Following, func(context.Context) error { return nil })
	client := autobrightness.NewClient(bus.Conn(t))
	heard := follow(t, client)
	ctx := context.Background()

	if got, err := client.State(ctx); err != nil || got != autobrightness.Following {
		t.Fatalf("State = %v, %v, want following", got, err)
	}
	if got := waittest.For(t, heard.states, "the State now"); got != autobrightness.Following {
		t.Errorf("following starts with %v, want following", got)
	}
	if err := s.Publish(autobrightness.Paused); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, heard.states, "a State"); got != autobrightness.Paused {
		t.Errorf("announced %v, want paused", got)
	}
	if got, err := client.State(ctx); err != nil || got != autobrightness.Paused {
		t.Errorf("State = %v, %v, want paused", got, err)
	}
	if err := s.Publish(autobrightness.Paused); err != nil {
		t.Fatal(err)
	}
	if err := s.Publish(autobrightness.Following); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, heard.states, "a State"); got != autobrightness.Following {
		t.Errorf("after a repeated paused, announced %v, want following: a state that did not change is not announced", got)
	}
}

func TestPublishRefusesAnInvalidState(t *testing.T) {
	bus := dbustest.Start(t)
	s := serve(t, bus, autobrightness.Following, func(context.Context) error { return nil })
	if err := s.Publish(autobrightness.State(0)); err == nil {
		t.Error("an invalid state published")
	}
	if _, _, err := autobrightness.Serve(bus.Conn(t), autobrightness.State(9), nil); err == nil {
		t.Error("served with an invalid state")
	}
}

func TestResumeReachesTheDaemonAndCarriesItsFailure(t *testing.T) {
	bus := dbustest.Start(t)
	fail := errors.New("no backlight to hand back")
	var mu sync.Mutex
	var calls int
	var answer error
	serve(t, bus, autobrightness.Paused, func(ctx context.Context) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("Resume runs without a deadline")
		}
		mu.Lock()
		defer mu.Unlock()
		calls++
		return answer
	})
	client := autobrightness.NewClient(bus.Conn(t))
	if err := client.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	answer = fail
	mu.Unlock()
	err := client.Resume(context.Background())
	var derr dbus.Error
	if !errors.As(err, &derr) || derr.Name != dbusx.NameFailed {
		t.Errorf("a failing resume: %v, want %s", err, dbusx.NameFailed)
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 2 {
		t.Errorf("the daemon saw %d resumes, want 2", calls)
	}
}

func TestASecondServerFindsTheNameTaken(t *testing.T) {
	bus := dbustest.Start(t)
	serve(t, bus, autobrightness.Following, func(context.Context) error { return nil })
	if _, _, err := autobrightness.Serve(bus.Conn(t), autobrightness.Following, func(context.Context) error { return nil }); !errors.Is(err, dbusx.ErrNameTaken) {
		t.Errorf("a second server: %v, want ErrNameTaken", err)
	}
}

func TestTheRoomIsUnknownUntilPublishedAndEveryChangeAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	s := serve(t, bus, autobrightness.Following, func(context.Context) error { return nil })
	client := autobrightness.NewClient(bus.Conn(t))
	heard := follow(t, client)
	if got, err := client.Room(t.Context()); err != nil || got != autobrightness.RoomUnknown {
		t.Fatalf("Room before an estimate = %v, %v, want unknown", got, err)
	}
	if got := waittest.For(t, heard.rooms, "the Room now"); got != autobrightness.RoomUnknown {
		t.Errorf("following starts with the room %v, want unknown", got)
	}
	publish := func(rooms ...autobrightness.Room) {
		t.Helper()
		for _, room := range rooms {
			if err := s.PublishRoom(room); err != nil {
				t.Fatal(err)
			}
		}
	}
	publish(autobrightness.RoomBright)
	if got := waittest.For(t, heard.rooms, "a Room"); got != autobrightness.RoomBright {
		t.Errorf("announced %v, want bright", got)
	}
	publish(autobrightness.RoomBright, autobrightness.RoomDim)
	if got := waittest.For(t, heard.rooms, "a Room"); got != autobrightness.RoomDim {
		t.Errorf("after a repeated bright, announced %v, want dim", got)
	}
	if got, err := client.Room(t.Context()); err != nil || got != autobrightness.RoomDim {
		t.Errorf("Room = %v, %v, want dim", got, err)
	}
	if err := s.PublishRoom(autobrightness.Room(0)); err == nil {
		t.Error("an invalid room published")
	}
}

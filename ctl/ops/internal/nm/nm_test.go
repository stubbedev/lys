package nm

import (
	"context"
	"errors"
	"iter"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/network/networktest"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestFollowReadsAgainAfterEachChange(t *testing.T) {
	manager := networktest.Start(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	reads := 0
	next, stop := iter.Pull2(Follow(ctx, manager.Bus.Conn(t), (*network.System).Subscribe, func(context.Context) (int, error) {
		reads++
		return reads, nil
	}))
	defer stop()
	for want := 1; want <= 2; want++ {
		if got, err, ok := next(); got != want || err != nil || !ok {
			t.Fatalf("got %d, %v, %v; want %d", got, err, ok, want)
		}
		manager.AddWired(1000)
	}
	cancel()
	for range 5 {
		if _, err, ok := next(); !ok {
			return
		} else if err != nil {
			t.Fatal(err)
		}
	}
	t.Error("it goes on after its context ended")
}

func TestFollowEndsWithTheFirstFailure(t *testing.T) {
	manager := networktest.Start(t)
	lost := errors.New("lost")
	reads := 0
	for _, err := range Follow(t.Context(), manager.Bus.Conn(t), (*network.System).Subscribe, func(context.Context) (int, error) {
		reads++
		return 0, lost
	}) {
		if !errors.Is(err, lost) {
			t.Errorf("got %v", err)
		}
	}
	if reads != 1 {
		t.Errorf("read %d times", reads)
	}
}

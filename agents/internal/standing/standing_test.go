package standing

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
)

func TestAServerStandsSinceItsLatestState(t *testing.T) {
	now, told := time.Unix(1, 0).UTC(), 0
	b := New[string](func() time.Time { return now }, func() { told++ })
	if at := b.Of("a"); at != (Standing{State: agentsapi.ServerIdle}) {
		t.Errorf("one that never started stands as %+v", at)
	}
	for i, step := range []struct {
		state   agentsapi.ServerState
		problem string
		since   int64
		told    int
	}{
		{agentsapi.ServerStarting, "", 1, 1},
		{agentsapi.ServerReady, "", 2, 2},
		{agentsapi.ServerReady, "", 2, 2},
		{agentsapi.ServerReady, "no tools", 2, 3},
		{agentsapi.ServerFailed, "it ended", 5, 4},
	} {
		now = time.Unix(int64(i+1), 0).UTC()
		b.Set("a", step.state, step.problem)
		if want := (Standing{step.state, step.problem, time.Unix(step.since, 0).UTC()}); b.Of("a") != want || told != step.told {
			t.Errorf("step %d: %+v after %d changes, want %+v after %d", i, b.Of("a"), told, want, step.told)
		}
	}
	if all := b.All(); len(all) != 1 || b.Of("b").State != agentsapi.ServerIdle {
		t.Errorf("the others stand as %+v", all)
	}
}

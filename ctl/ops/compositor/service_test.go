package compositor

import (
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/wmipc"
)

func TestWatchFollowsLysWM(t *testing.T) {
	fake := lyswmtest.Start(t)
	watching := make(chan error, 1)
	var got []wmipc.Event
	go func() {
		client, err := onSocket().Dial(t.Context())
		if err != nil {
			watching <- err
			return
		}
		for event, err := range client.State(t.Context(), []wmipc.EventKind{wmipc.EventSubmap}) {
			if err != nil {
				watching <- err
				return
			}
			if got = append(got, event); len(got) == 2 {
				break
			}
		}
		watching <- nil
	}()
	fake.AwaitWatch(t)
	fake.Events <- `{"event":"submap","submap":"a"}`
	fake.Events <- `{"event":"overview","open":true}`
	fake.Events <- `{"event":"submap","submap":"b"}`
	if err := <-watching; err != nil {
		t.Fatal(err)
	}
	if got[0] != (wmipc.SubmapEvent{Submap: "a"}) || got[1] != (wmipc.SubmapEvent{Submap: "b"}) {
		t.Errorf("got %+v", got)
	}
	if requests := fake.Requests(); len(requests) != 1 || requests[0] != `{"request":"watch","params":{"snapshot":true,"kinds":["submap"]}}` {
		t.Errorf("asked %q", requests)
	}
}

func TestACommandReachesLysWM(t *testing.T) {
	fake := lyswmtest.Start(t)
	if got := clitest.Run(Noun(), "compositor", "dispatch", "workspace 3"); (got != clitest.Outcome{}) {
		t.Fatalf("got %+v", got)
	}
	fake.ExpectDispatch(t, "workspace 3")
}

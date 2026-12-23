package nap_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/power/nap"
	"github.com/stubbedev/lys/power/powerbus"
)

type call struct {
	uid   uint32
	unit  nap.Unit
	slack nap.Slack
}

type recorder struct {
	mu    sync.Mutex
	calls []call
	fail  error
}

func (r *recorder) SetTimerSlack(uid uint32, unit nap.Unit, slack nap.Slack) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call{uid, unit, slack})
	return r.fail
}

func (r *recorder) taken() []call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]call(nil), r.calls...)
}

func TestTheCallersUserAsksForItsUnitsSlack(t *testing.T) {
	bus := dbustest.Start(t)
	r := &recorder{}
	conn := bus.Conn(t)
	unexport, err := nap.Export(conn, r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unexport)
	dbusxtest.Own(t, conn, powerbus.Name)
	client := nap.NewClient(bus.Conn(t))
	ctx := context.Background()
	if err := client.SetTimerSlack(ctx, "app-chrome-10.scope", nap.NappingSlack); err != nil {
		t.Fatal(err)
	}
	want := call{uint32(os.Getuid()), "app-chrome-10.scope", nap.NappingSlack}
	if got := r.taken(); len(got) != 1 || got[0] != want {
		t.Fatalf("calls %+v, want %+v", got, want)
	}
	obj := bus.Conn(t).Object(powerbus.Name, nap.ServicePath)
	for _, bad := range []struct {
		unit string
		ns   uint64
	}{
		{"../user-0.slice", 1},
		{"app.slice/app-x.scope", 1},
		{"app-x", 1},
		{"app-x.scope", 0},
		{"app-x.scope", 2 * uint64(nap.MaxSlack)},
	} {
		if err := obj.CallWithContext(ctx, nap.Interface+"."+nap.SetTimerSlackName, 0, bad.unit, bad.ns).Err; dbusxtest.ErrorName(err) != dbusx.NameInvalidArgs {
			t.Errorf("unit %q with slack %d ns: %v, want %s", bad.unit, bad.ns, err, dbusx.NameInvalidArgs)
		}
	}
	if got := len(r.taken()); got != 1 {
		t.Fatalf("%d calls reached the slacker, want only the valid one", got)
	}
	r.mu.Lock()
	r.fail = errors.New("no such unit")
	r.mu.Unlock()
	if err := client.SetTimerSlack(ctx, "app-gone-1.scope", nap.DefaultSlack); err == nil || !strings.Contains(err.Error(), "no such unit") {
		t.Fatalf("a failing write answered %v, want its error", err)
	}
}

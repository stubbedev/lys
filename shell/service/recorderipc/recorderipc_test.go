package recorderipc_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/recorderipc"
)

func TestElapsedLeavesOutThePauses(t *testing.T) {
	at := func(s int64) time.Time { return time.Unix(1000+s, 0) }
	for name, tc := range map[string]struct {
		status recorderipc.Status
		want   time.Duration
	}{
		"idle":           {recorderipc.Status{State: recorderipc.Idle}, 0},
		"recording":      {recorderipc.Status{Started: at(0)}, 60 * time.Second},
		"resumed":        {recorderipc.Status{Started: at(0), PausedFor: 20 * time.Second}, 40 * time.Second},
		"paused":         {recorderipc.Status{Started: at(0), PausedFor: 20 * time.Second, PausedSince: at(50)}, 30 * time.Second},
		"a clock behind": {recorderipc.Status{Started: at(90)}, 0},
	} {
		if got := tc.status.Elapsed(at(60)); got != tc.want {
			t.Errorf("%s: %v elapsed, want %v", name, got, tc.want)
		}
	}
}

func TestAStoppedShellIsNotRunning(t *testing.T) {
	client := recorderipc.NewClient(dbustest.Start(t).Conn(t))
	if _, err := client.Start(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("start = %v, want ErrNotRunning", err)
	}
	if got, err := client.Status(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) || got != (recorderipc.Status{}) {
		t.Errorf("status = %+v, %v; want ErrNotRunning", got, err)
	}
}

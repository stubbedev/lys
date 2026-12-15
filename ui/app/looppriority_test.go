package app

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/threadprio"
	"github.com/stubbedev/lys/lib/threadprio/threadpriotest"
)

const statNiceField = 19

func threadNice(t *testing.T) int {
	t.Helper()
	stat, err := os.ReadFile("/proc/thread-self/stat")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := bytes.Cut(stat, []byte(") "))
	if !ok {
		t.Fatalf("no command in %q", stat)
	}
	fields := strings.Fields(string(rest))
	nice, err := strconv.Atoi(fields[statNiceField-3])
	if err != nil {
		t.Fatalf("nice field of %q: %v", stat, err)
	}
	return nice
}

type loopNice struct {
	before, during, after int
	utilMin               uint32
	err                   error
	log                   string
}

func runLoopOnThisThread(t *testing.T) loopNice {
	t.Helper()
	var log bytes.Buffer
	logutil.Set(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { logutil.Set(nil) })
	runtime.LockOSThread()
	sess, _ := deadPeerSession(t)
	a, _, _ := disconnectApp(t, sess)
	got := loopNice{before: threadNice(t)}
	a.OnDisconnect(func(DisconnectedEvent) {
		got.during = threadNice(t)
		attr, err := unix.SchedGetAttr(0, 0)
		if err != nil {
			t.Errorf("read the loop thread's scheduling: %v", err)
			return
		}
		got.utilMin = attr.Util_min
	})
	got.err = a.Run()
	got.after = threadNice(t)
	got.log = log.String()
	return got
}

func TestTheEventLoopRunsAtNiceMinusTenAndGivesTheThreadBack(t *testing.T) {
	threadpriotest.WithLimit(t, unix.RLIMIT_NICE, 20-threadprio.LoopNice)
	got := runLoopOnThisThread(t)
	if !errors.Is(got.err, ErrDisconnected) {
		t.Fatalf("Run = %v, want ErrDisconnected", got.err)
	}
	if got.during != threadprio.LoopNice {
		t.Fatalf("the loop ran at nice %d, want %d; log:\n%s", got.during, threadprio.LoopNice, got.log)
	}
	if got.after != got.before {
		t.Fatalf("the thread ran at nice %d before Run and %d after it", got.before, got.after)
	}
	if got.utilMin != threadprio.FullUtil {
		t.Fatalf("the loop ran at uclamp_min %d, want %d, so it may run on an efficiency core", got.utilMin, threadprio.FullUtil)
	}
	if !strings.Contains(got.log, threadprio.Nice.String()) {
		t.Fatalf("the log does not say the loop runs at %v:\n%s", threadprio.Nice, got.log)
	}
}

func TestTheEventLoopWithoutANiceAllowanceRunsAtItsPriorityAndSaysWhy(t *testing.T) {
	threadpriotest.WithoutNiceAllowance(t)
	got := runLoopOnThisThread(t)
	if !errors.Is(got.err, ErrDisconnected) {
		t.Fatalf("Run = %v, want ErrDisconnected", got.err)
	}
	if got.during != got.before || got.after != got.before {
		t.Fatalf("the thread ran at nice %d before Run, %d in it and %d after it, want no change", got.before, got.during, got.after)
	}
	if !strings.Contains(got.log, threadprio.ErrNormalPriority.Error()) {
		t.Fatalf("the log does not say why the loop keeps its priority:\n%s", got.log)
	}
}

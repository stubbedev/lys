package threadprio

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/rtkit/rtkittest"
	"github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/threadprio/internal/sched"
	"github.com/stubbedev/lys/lib/threadprio/threadpriotest"
)

const testThread Thread = "the test thread"

func dropJob(string, func() error) {}

func sayTo(t *testing.T) Say {
	return func(line string) { t.Log(line) }
}

func noBus(t *testing.T) string {
	return "unix:path=" + filepath.Join(t.TempDir(), "no-bus")
}

type taken struct {
	level                 Level
	err                   error
	before, raised, after unix.SchedAttr
	raisedFlags           uint64
	attr, restored        error
}

func raiseAndGiveBack(raise func() (Raised, error)) taken {
	return threadpriotest.OnOwnThread(func() (o taken) {
		tid := unix.Gettid()
		if o.before, o.attr = sched.Of(tid); o.attr != nil {
			return o
		}
		r, err := raise()
		o.level, o.err = r.Level, err
		raw, rawErr := unix.SchedGetAttr(0, 0)
		raised, raisedErr := sched.Of(tid)
		o.restored = r.Restore()
		after, afterErr := sched.Of(tid)
		o.attr = errors.Join(rawErr, raisedErr, afterErr)
		if o.attr == nil {
			o.raised, o.raisedFlags, o.after = raised, raw.Flags, after
		}
		return o
	})
}

func (o taken) raisedOnlyByTheClamp() bool {
	clamped := o.before
	clamped.Util_min = FullUtil
	return o.raised == clamped
}

func (o taken) requireGivenBack(t *testing.T) {
	t.Helper()
	if o.attr != nil {
		t.Fatal(o.attr)
	}
	if o.restored != nil {
		t.Fatal(o.restored)
	}
	if o.after != o.before {
		t.Fatalf("the thread was given back %+v, not the %+v it ran at before", o.after, o.before)
	}
}

func TestARealtimeRaiseReadsBackThePriorityItTookAndGivesItBack(t *testing.T) {
	o := raiseAndGiveBack(func() (Raised, error) { return testThread.Realtime(noBus(t), dropJob, sayTo(t)) })
	o.requireGivenBack(t)
	switch o.level {
	case Normal:
		t.Logf("refused here: %v", o.err)
		if !o.raisedOnlyByTheClamp() {
			t.Fatalf("a refused raise moved the thread from %+v to %+v", o.before, o.raised)
		}
		if !errors.Is(o.err, ErrNormalPriority) || !strings.Contains(o.err.Error(), "90-lys-wm.conf") || !strings.Contains(o.err.Error(), "rtkit") {
			t.Fatalf("the refusal is not the defined one that says how to grant the priority: %v", o.err)
		}
	case Realtime:
		if o.err != nil || o.raised.Policy != unix.SCHED_RR || o.raisedFlags&unix.SCHED_FLAG_RESET_ON_FORK == 0 {
			t.Fatalf("policy %d flags %#x error %v, want SCHED_RR that resets on fork", o.raised.Policy, o.raisedFlags, o.err)
		}
	case Nice:
		if o.err != nil || o.raised.Nice != LoopNice || o.raisedFlags&unix.SCHED_FLAG_RESET_ON_FORK == 0 {
			t.Fatalf("nice %d flags %#x error %v, want %d that resets on fork", o.raised.Nice, o.raisedFlags, o.err, LoopNice)
		}
	default:
		t.Fatalf("the raise reached %v without rtkit on the bus", o.level)
	}
}

func TestANiceRaiseTakesNiceMinusTenThatResetsOnForkAndGivesItBack(t *testing.T) {
	threadpriotest.WithLimit(t, unix.RLIMIT_NICE, 20-LoopNice)
	o := raiseAndGiveBack(func() (Raised, error) { return testThread.Nice() })
	o.requireGivenBack(t)
	if o.err != nil || o.level != Nice {
		t.Fatalf("the raise reached %v with %v, want %v", o.level, o.err, Nice)
	}
	if o.raised.Policy != unix.SCHED_NORMAL || o.raised.Nice != LoopNice || o.raisedFlags&unix.SCHED_FLAG_RESET_ON_FORK == 0 {
		t.Fatalf("the thread ran at %+v flags %#x, want SCHED_NORMAL nice %d that resets on fork", o.raised, o.raisedFlags, LoopNice)
	}
}

func TestANiceRaiseNeverTakesSCHED_RR(t *testing.T) {
	threadpriotest.WithLimit(t, unix.RLIMIT_NICE, 20-LoopNice)
	threadpriotest.WithLimit(t, unix.RLIMIT_RTPRIO, sched.LoopRTPriority)
	o := raiseAndGiveBack(func() (Raised, error) { return testThread.Nice() })
	o.requireGivenBack(t)
	if o.raised.Policy != unix.SCHED_NORMAL {
		t.Fatalf("a nice raise where SCHED_RR is allowed ran at policy %d", o.raised.Policy)
	}
}

func TestANiceRaiseWithoutTheLimitOrRtkitKeepsTheThreadAsItWasWithTheDefinedError(t *testing.T) {
	threadpriotest.WithoutNiceAllowance(t)
	o := raiseAndGiveBack(func() (Raised, error) { return testThread.Nice() })
	o.requireGivenBack(t)
	if o.level != Normal || !errors.Is(o.err, ErrNormalPriority) {
		t.Fatalf("the raise reached %v with %v, want %v and %v", o.level, o.err, Normal, ErrNormalPriority)
	}
	if !strings.Contains(o.err.Error(), string(testThread)) {
		t.Fatalf("the refusal does not name the thread: %v", o.err)
	}
	if !o.raisedOnlyByTheClamp() {
		t.Fatalf("a refused raise moved the thread from %+v to %+v", o.before, o.raised)
	}
}

func TestARealtimeRaiseRefusedSCHED_RRAndNiceAsksRtkitForNiceMinusTen(t *testing.T) {
	threadpriotest.WithoutRTPrio(t)
	threadpriotest.WithoutNiceAllowance(t)
	asked := make(chan rtkittest.Request, 4)
	bus := rtkittest.Serve(t, func(req rtkittest.Request) *dbus.Error {
		asked <- req
		if req.Method == rtkittest.Realtime {
			return dbus.MakeFailedError(errors.New("realtime refused"))
		}
		return nil
	})
	o := raiseAndGiveBack(func() (Raised, error) { return testThread.Realtime(bus, dropJob, sayTo(t)) })
	o.requireGivenBack(t)
	if o.err != nil || o.level != NiceThroughRtkit {
		t.Fatalf("the raise reached %v with %v, want %v", o.level, o.err, NiceThroughRtkit)
	}
	close(asked)
	var last rtkittest.Request
	for req := range asked {
		last = req
	}
	if last.Method != rtkittest.HighPriority || last.Value != LoopNice {
		t.Fatalf("rtkit was last asked for %+v, want nice %d", last, LoopNice)
	}
}

func TestARaiseThroughRtkitGivesTheThreadBackItsScheduling(t *testing.T) {
	threadpriotest.RequireStandIn(t)
	threadpriotest.WithoutRTPrio(t)
	bus, _ := threadpriotest.RtkitStandingInWithBatch(t)
	o := raiseAndGiveBack(func() (Raised, error) { return testThread.Realtime(bus, dropJob, sayTo(t)) })
	o.requireGivenBack(t)
	if o.err != nil || o.level != RealtimeThroughRtkit || o.raised.Policy != unix.SCHED_BATCH {
		t.Fatalf("the thread reached %v with %v and ran at %+v, want the fake rtkit's SCHED_BATCH", o.level, o.err, o.raised)
	}
}

const finiteRTTimeChild = "LYS_THREADPRIO_TEST_FINITE_RTTIME"

func inChildWithFiniteRTTime(t *testing.T) bool {
	t.Helper()
	if os.Getenv(finiteRTTimeChild) != "" {
		limit := unix.Rlimit{Cur: rtkittest.RTTimeUSecMax, Max: rtkittest.RTTimeUSecMax}
		if err := unix.Setrlimit(unix.RLIMIT_RTTIME, &limit); err != nil {
			t.Fatalf("lower RLIMIT_RTTIME to %+v as a parent under rtkit would hand it down: %v", limit, err)
		}
		return true
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), finiteRTTimeChild+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the child under a finite RLIMIT_RTTIME: %v\n%s", err, out)
	}
	if _, reason, skipped := strings.Cut(string(out), "--- SKIP: "+t.Name()); skipped {
		t.Skip(strings.TrimSpace(reason))
	}
	if !strings.Contains(string(out), "--- PASS: "+t.Name()) {
		t.Fatalf("the child under a finite RLIMIT_RTTIME did not run %s:\n%s", t.Name(), out)
	}
	return false
}

func realtimeThreads(priority uint32) ([]int, error) {
	tasks, err := os.ReadDir("/proc/self/task")
	if err != nil {
		return nil, err
	}
	var found []int
	for _, task := range tasks {
		tid, err := strconv.Atoi(task.Name())
		if err != nil {
			return nil, fmt.Errorf("task %q: %w", task.Name(), err)
		}
		attr, err := unix.SchedGetAttr(tid, 0)
		if errors.Is(err, unix.ESRCH) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read the policy of thread %d: %w", tid, err)
		}
		if attr.Policy == unix.SCHED_RR && attr.Priority == priority {
			found = append(found, tid)
		}
	}
	return found, nil
}

func TestADirectRealtimeGrantUnderAnInheritedFiniteRTTimeIsGuardedAndKeepsTheLimit(t *testing.T) {
	if !inChildWithFiniteRTTime(t) {
		return
	}
	threadpriotest.RequireStandIn(t)
	threadpriotest.WithLimit(t, unix.RLIMIT_RTPRIO, sched.LoopRTPriority)
	bus, asked := threadpriotest.RtkitStandingInWithBatch(t)
	type grant struct {
		tid    int
		level  Level
		raised unix.SchedAttr
		guards []int
		err    error
	}
	got := threadpriotest.OnOwnThread(func() (got grant) {
		got.tid = unix.Gettid()
		r, err := testThread.Realtime(bus, dropJob, sayTo(t))
		got.level = r.Level
		var raisedErr, guardsErr error
		got.raised, raisedErr = sched.Of(got.tid)
		got.guards, guardsErr = realtimeThreads(sched.GuardRTPriority)
		got.err = errors.Join(err, raisedErr, guardsErr, r.Restore())
		return got
	})
	if got.err != nil {
		t.Fatal(got.err)
	}
	if got.level != Realtime || got.raised.Policy != unix.SCHED_RR {
		t.Fatalf("the thread reached %v and ran at %+v, want SCHED_RR taken directly", got.level, got.raised)
	}
	select {
	case guard := <-asked:
		if guard.TID == got.tid || guard.Priority != sched.GuardRTPriority {
			t.Fatalf("rtkit was asked for %+v, want a guard of thread %d at %d", guard, got.tid, sched.GuardRTPriority)
		}
	default:
		if len(got.guards) != 1 || got.guards[0] == got.tid {
			t.Fatalf("thread %d took SCHED_RR directly under a finite RLIMIT_RTTIME, but rtkit was not asked for a guard and the threads at SCHED_RR %d are %v", got.tid, sched.GuardRTPriority, got.guards)
		}
	}
	select {
	case again := <-asked:
		t.Fatalf("rtkit was asked again for %+v", again)
	default:
	}
	var limit unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_RTTIME, &limit); err != nil {
		t.Fatal(err)
	}
	if want := (unix.Rlimit{Cur: rtkittest.RTTimeUSecMax, Max: rtkittest.RTTimeUSecMax}); limit != want {
		t.Fatalf("RLIMIT_RTTIME is %+v after the raise, want the inherited %+v", limit, want)
	}
}

func TestEveryRaiseClampsTheThreadToFullUtilisationAndGivesTheClampBack(t *testing.T) {
	for _, c := range []struct {
		name  string
		raise func() (Raised, error)
	}{
		{"nice", func() (Raised, error) { return testThread.Nice() }},
		{"realtime", func() (Raised, error) { return testThread.Realtime(noBus(t), dropJob, sayTo(t)) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := raiseAndGiveBack(c.raise)
			o.requireGivenBack(t)
			if errors.Is(o.err, ErrNoUtilClamp) {
				t.Fatalf("the kernel refused the clamp: %v", o.err)
			}
			if o.raised.Util_min != FullUtil {
				t.Fatalf("the thread reached %v at uclamp_min %d, want %d", o.level, o.raised.Util_min, FullUtil)
			}
			if o.before.Util_min == FullUtil {
				t.Fatalf("the thread started at uclamp_min %d, so the test cannot see the clamp given back", o.before.Util_min)
			}
		})
	}
}

func TestARaiseTheKernelWillNotClampKeepsItsLevelAndSaysWhy(t *testing.T) {
	threadpriotest.WithLimit(t, unix.RLIMIT_NICE, 20-LoopNice)
	var clamps []uint32
	refuse := func(_ int, min uint32) error {
		clamps = append(clamps, min)
		return fmt.Errorf("stub kernel without uclamp: %w", unix.EOPNOTSUPP)
	}
	o := raiseAndGiveBack(func() (Raised, error) {
		return testThread.raise(refuse, func(r raising) (Raised, error) { return r.nice(nil, nil) })
	})
	o.requireGivenBack(t)
	if !errors.Is(o.err, ErrNoUtilClamp) || !errors.Is(o.err, unix.EOPNOTSUPP) || errors.Is(o.err, ErrNormalPriority) {
		t.Fatalf("the raise returned %v, want only %v wrapping EOPNOTSUPP", o.err, ErrNoUtilClamp)
	}
	if o.level != Nice || o.raised.Nice != LoopNice {
		t.Fatalf("an unclamped raise reached %v at %+v, want %v", o.level, o.raised, Nice)
	}
	if len(clamps) != 1 || clamps[0] != FullUtil {
		t.Fatalf("the raise asked for clamps %v, want one to %d and none given back", clamps, FullUtil)
	}
}

func TestEveryLevelNamesWhatTheThreadRunsAt(t *testing.T) {
	for l, want := range map[Level]string{
		Normal:               "normal priority",
		Nice:                 "nice -10",
		NiceThroughRtkit:     "nice -10 through rtkit",
		Realtime:             "SCHED_RR",
		RealtimeThroughRtkit: "SCHED_RR through rtkit",
	} {
		if got := l.String(); got != want {
			t.Errorf("level %d is %q, want %q", l, got, want)
		}
	}
}

package swaytest

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/procstat"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestAMsgToAStoppedSwayReportsItsStateAndCPU(t *testing.T) {
	sway := Start(t)
	Msg(t, "-t", "get_version")
	if err := sway.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	waittest.UntilSlow(t, func() bool { return stopped(t, sway.Pid) }, "every thread of sway to stop")
	_, err := msg(os.Getenv(xdg.RuntimeDirEnv), "-t", "get_version")
	if err == nil {
		t.Fatal("a stopped sway answered swaymsg")
	}
	report := err.Error()
	t.Log(report)
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`(?m)^  State: T \(stopped\)$`),
		regexp.MustCompile(`(?m)^  wchan: \S+$`),
		regexp.MustCompile(`(?m)^  CPU \(user\+system\): (\S+) when swaymsg started, (\S+) at failure, 0s in the \S+ between$`),
		regexp.MustCompile(`(?m)^  threads \([1-9]\d*\):$`),
		regexp.MustCompile(`(?m)^  load average: [\d.]+ [\d.]+ [\d.]+ \d+/\d+ \d+$`),
		regexp.MustCompile(`(?m)^  online CPUs: [1-9]\d* \(\S+\), [1-9]\d* usable by this process$`),
		regexp.MustCompile(`(?m)^backtrace`),
		regexp.MustCompile(`(?m)^sway's log `),
	} {
		if !want.MatchString(report) {
			t.Errorf("the report lacks %s", want)
		}
	}
	threads := regexp.MustCompile(`(?m)^    \d+ .*: state (\S+), wchan \S+, CPU \S+$`).FindAllStringSubmatch(report, -1)
	if len(threads) == 0 {
		t.Error("the report lists no thread")
	}
	for _, thread := range threads {
		if thread[1] != "T" {
			t.Errorf("a thread of the stopped sway is not stopped: %s", strings.TrimSpace(thread[0]))
		}
	}
}

// stopped reports whether every thread of the process is, which each is only
// once it next runs after the signal.
func stopped(t *testing.T, pid int) bool {
	t.Helper()
	threads, err := filepath.Glob(filepath.Join(procPath(pid, "task"), "*", "stat"))
	if err != nil {
		t.Fatal(err)
	}
	return len(threads) > 0 && !slices.ContainsFunc(threads, func(name string) bool {
		st, err := procstat.Read(name)
		return err != nil || st.State != "T"
	})
}

func TestASocketThatAcceptsButNeverRepliesIsNotReady(t *testing.T) {
	socket := filepath.Join(sockdir.Dir(t), "ipc.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := answers(socket, time.Now().Add(100*time.Millisecond)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("a socket nothing serves yet: %v, want the deadline to pass", err)
	}
}

func TestAStartedSwayAnswersIPCAtOnce(t *testing.T) {
	Start(t)
	dir := os.Getenv(xdg.RuntimeDirEnv)
	pid, err := readPID(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := answers(ipcSocket(dir, pid), time.Now().Add(time.Second)); err != nil {
		t.Fatalf("right after Start: %v", err)
	}
}

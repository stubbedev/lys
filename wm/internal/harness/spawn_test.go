package harness

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
)

func TestSpawnedCommandsReportHowTheyExited(t *testing.T) {
	t.Parallel()
	r := &reports{}
	h := StartWith(t, func(cfg *compositor.Config) { cfg.Report = r.report }, small)
	h.dispatch("exec true")
	h.dispatch("exec exit 3")
	h.dispatch(`exec ulimit -c 0; kill -SEGV "$$"`)
	want := []string{
		`compositor: "exit 3" exited with status 3`,
		`compositor: "ulimit -c 0; kill -SEGV \"$$\"" was killed by signal SIGSEGV`,
	}
	var got []string
	h.Eventually("both failures reported", func(*headless.Backend, *compositor.Compositor) bool {
		for _, err := range r.take() {
			got = append(got, err.Error())
		}
		return len(got) >= len(want)
	})
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("reports %q, want %q", got, want)
	}
}

func TestSpawnedCommandsWriteToTheCompositorsStderr(t *testing.T) {
	t.Parallel()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = read.Close() })
	h := StartWith(t, func(cfg *compositor.Config) { cfg.ExecOutput.Stderr = write }, small)
	h.dispatch("exec echo spawned-to-stderr >&2")
	h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		c.WaitForExecs()
		return write.Close()
	})
	if line, err := bufio.NewReader(read).ReadString('\n'); strings.TrimSpace(line) != "spawned-to-stderr" {
		t.Fatalf("the file the compositor execs with as stderr got %q (%v)", line, err)
	}
}

type scoped struct {
	pid     int
	command string
}

func scopeWith(h *Harness, scope func(pid int, command string) error) {
	h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		c.ScopeCommands(scope)
		return nil
	})
}

func execsSettled(h *Harness) {
	h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		c.WaitForExecs()
		return nil
	})
	h.Do(func(*headless.Backend, *compositor.Compositor) error { return nil })
}

func TestAnExecStartsInTheScopeItsShellIsMovedTo(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	asked := make(chan scoped, 1)
	scopeWith(h, func(pid int, command string) error {
		asked <- scoped{pid, command}
		return nil
	})
	out := filepath.Join(t.TempDir(), "pid")
	command := `echo "$$" > ` + out
	h.dispatch("exec " + command)
	got := waittest.For(t, asked, "the exec's scope")
	if got.command != command {
		t.Fatalf("the scope was asked for %q, want %q", got.command, command)
	}
	var written int
	waittest.Until(t, func() bool {
		data, err := os.ReadFile(out)
		written, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		return err == nil && written > 0
	}, "the exec to write its pid")
	if got.pid != written {
		t.Fatalf("the scope was asked for pid %d, the command's shell is %d", got.pid, written)
	}
}

func TestARefusedScopeOfARunningCommandIsReported(t *testing.T) {
	t.Parallel()
	r := &reports{}
	h := StartWith(t, func(cfg *compositor.Config) { cfg.Report = r.report }, small)
	scopeWith(h, func(int, string) error { return errors.New("no scope today") })
	fifo := filepath.Join(t.TempDir(), "hold")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	command := "read _ < " + fifo
	h.dispatch("exec " + command)
	want := `compositor: "` + command + `" runs in lys-wm's cgroup: no scope today`
	var got []string
	h.Eventually("the refused scope reported", func(*headless.Backend, *compositor.Compositor) bool {
		for _, err := range r.take() {
			got = append(got, err.Error())
		}
		return len(got) > 0
	})
	if !slices.Equal(got, []string{want}) {
		t.Fatalf("reports %q, want %q", got, want)
	}
	release, err := os.OpenFile(fifo, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := release.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestARefusedScopeOfACommandThatHasEndedIsNotReported(t *testing.T) {
	t.Parallel()
	r := &reports{}
	h := StartWith(t, func(cfg *compositor.Config) { cfg.Report = r.report }, small)
	refused := make(chan struct{}, 1)
	scopeWith(h, func(pid int, _ string) error {
		if err := waitGone(pid); err != nil {
			return err
		}
		refused <- struct{}{}
		return errors.New("no process left to scope")
	})
	h.dispatch("exec true")
	waittest.For(t, refused, "the scope refused after the command ended")
	execsSettled(h)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("a command that ended before its scope reported %v", got)
	}
}

func waitGone(pid int) error {
	fd, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ESRCH) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	for {
		_, err := unix.Poll(fds, -1)
		if !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

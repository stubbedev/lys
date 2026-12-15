package treetest

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/intconv"
)

// syscallsChild names the test a child of this binary runs traced.
const syscallsChild = "LYS_TREETEST_SYSCALLS"

// syscallMarks are the paths the traced child opens, and fails to, at
// the start and the end of the work a test counts.
const (
	syscallBegin = "/lys-treetest-syscalls/begin"
	syscallEnd   = "/lys-treetest-syscalls/end"
)

// fileSyscalls are the calls a file-system budget counts: opening,
// listing, stat'ing, resolving and probing paths.
var fileSyscalls = map[string]bool{
	"open": true, "openat": true, "openat2": true, "creat": true,
	"getdents": true, "getdents64": true,
	"stat": true, "lstat": true, "fstat": true, "newfstatat": true, "fstatat64": true, "statx": true,
	"readlink": true, "readlinkat": true,
	"access": true, "faccessat": true, "faccessat2": true,
}

// SyscallCount is what a traced run of work did: every syscall, those
// a file-system budget counts, the files it opened and their paths.
// Files and Opened leave out the files the kernel serves (under /proc,
// /sys and /dev but /dev/shm), counted in Kernel: what they hold is the machine's
// hardware, and how many there are follows the machine.
type SyscallCount struct {
	Total, Files, Opened, Kernel int
	Paths                        []string
}

// kernelFile reports whether path is a file the kernel serves: under
// /proc, /sys or /dev, but not /dev/shm, where files are a test's own.
func kernelFile(path string) bool {
	switch {
	case path == "/dev/shm", strings.HasPrefix(path, "/dev/shm/"):
		return false
	case strings.HasPrefix(path, "/proc/"), strings.HasPrefix(path, "/sys/"), strings.HasPrefix(path, "/dev/"):
		return true
	}
	return false
}

// Syscalls runs a test's work in a child of this test binary under
// strace -f, runs times one after the other, and counts the syscalls of
// every thread while the work runs in each. setup prepares the work
// (fixtures, a test host), uncounted, and returns it. In the child it
// runs setup and the work once and reports traced false, and the test
// should end there; in the parent, after every child passed, it reports
// what each counted, in order: the runs share env, so a later one finds
// what an earlier one kept (a cache directory). It skips without strace
// on PATH, which the component dev shells carry. A test calls it once.
func Syscalls(t *testing.T, env []string, runs int, setup func(t *testing.T) (work func())) ([]SyscallCount, bool) {
	t.Helper()
	if os.Getenv(syscallsChild) == t.Name() {
		work := setup(t)
		mark(syscallBegin)
		work()
		mark(syscallEnd)
		return nil, false
	}
	strace := lookStrace(t)
	testDeadline, hasDeadline := t.Deadline()
	ctx, cancel := context.WithDeadline(context.Background(), tracedRunsDeadline(time.Now(), testDeadline, hasDeadline))
	defer cancel()
	counts := make([]SyscallCount, 0, runs)
	for i := range runs {
		trace := filepath.Join(t.TempDir(), "strace-"+strconv.Itoa(i)+".txt")
		if err := traceRun(ctx, strace, t.Name(), trace, env); err != nil {
			t.Fatalf("traced run %d of %s failed: %v", i, t.Name(), err)
		}
		count, err := countSyscalls(trace)
		if err != nil {
			t.Fatalf("read the trace of run %d of %s: %v", i, t.Name(), err)
		}
		counts = append(counts, count)
	}
	return counts, true
}

func lookStrace(t *testing.T) string {
	t.Helper()
	strace, err := exec.LookPath("strace")
	if err != nil {
		t.Skip("strace is not on PATH: run in the component's dev shell, which carries it")
	}
	return strace
}

const (
	tracedRunsLimit = 3 * time.Minute
	deadlineGrace   = 10 * time.Second
)

func tracedRunsDeadline(now, testDeadline time.Time, hasDeadline bool) time.Time {
	limit := now.Add(tracedRunsLimit)
	if beforeTheTests := testDeadline.Add(-deadlineGrace); hasDeadline && beforeTheTests.Before(limit) {
		return beforeTheTests
	}
	return limit
}

func testRunPattern(name string) string {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		parts[i] = "^" + regexp.QuoteMeta(p) + "$"
	}
	return strings.Join(parts, "/")
}

func traceRun(ctx context.Context, strace, name, trace string, env []string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	output, err := os.Create(trace + ".out") //nolint:gosec // beside the test's own trace
	if err != nil {
		return err
	}
	defer func() { _ = output.Close() }()
	cmd := exec.CommandContext(ctx, strace, "--kill-on-exit", "-f", "-qq", "-y", "-o", trace, os.Args[0], "-test.run="+testRunPattern(name), "-test.count=1") //nolint:gosec // this test binary, under strace
	cmd.Env = append(append(os.Environ(), syscallsChild+"="+name), env...)
	cmd.Stdout, cmd.Stderr = output, output
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error { return killGroup(cmd.Process.Pid) }
	if err := cmd.Start(); err != nil {
		return err
	}
	waitErr := cmd.Wait()
	if err := endGroup(cmd.Process.Pid); err != nil {
		return errors.Join(waitErr, err)
	}
	if waitErr == nil {
		return nil
	}
	if ctx.Err() != nil {
		waitErr = fmt.Errorf("killed strace and the traced child, which had not ended: %w", context.Cause(ctx))
	}
	out, err := os.ReadFile(output.Name())
	if err != nil {
		return errors.Join(waitErr, err)
	}
	return fmt.Errorf("%w\n%s", waitErr, out)
}

func killGroup(pgid int) error {
	if err := syscall.Kill(-pgid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("kill process group %d: %w", pgid, err)
	}
	return nil
}

func endGroup(pgid int) error {
	if err := killGroup(pgid); err != nil {
		return err
	}
	members, err := groupMembers(pgid)
	if err != nil {
		return err
	}
	for _, pid := range members {
		if err := awaitExit(context.Background(), pid); err != nil {
			return err
		}
	}
	return nil
}

func groupMembers(pgid int) ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var members []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if group, err := unix.Getpgid(pid); err == nil && group == pgid {
			members = append(members, pid)
		}
	}
	return members, nil
}

func awaitExit(ctx context.Context, pid int) error {
	fd, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ESRCH) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open a pidfd of process %d: %w", pid, err)
	}
	defer func() { _ = unix.Close(fd) }()
	fds := []unix.PollFd{{Fd: intconv.Must[int32](fd), Events: unix.POLLIN}}
	for {
		timeout := -1
		if deadline, ok := ctx.Deadline(); ok {
			timeout = max(0, intconv.Clamp[int](time.Until(deadline).Milliseconds()))
		}
		n, err := unix.Poll(fds, timeout)
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case err != nil:
			return fmt.Errorf("poll the pidfd of process %d: %w", pid, err)
		case n > 0:
			return nil
		case timeout == 0:
			return fmt.Errorf("process %d still runs: %w", pid, context.DeadlineExceeded)
		}
	}
}

func mark(path string) {
	if f, err := os.Open(path); err == nil { //nolint:gosec // a fixed path that does not exist
		_ = f.Close()
	}
}

var (
	traceLine   = regexp.MustCompile(`^(\d+)\s+([a-z0-9_]+)\((.*)$`)
	resumedLine = regexp.MustCompile(`^(\d+)\s+<\.\.\. (open|openat|openat2) resumed>(.*)$`)
	fdArg       = regexp.MustCompile(`^(?:\d+|AT_FDCWD)<([^>]*)>`)
)

func syscallPath(args string) string {
	dir := ""
	if m := fdArg.FindStringSubmatch(args); m != nil {
		dir = m[1]
	}
	q := strings.SplitN(args, `"`, 3)
	if len(q) != 3 {
		return dir
	}
	if path := q[1]; filepath.IsAbs(path) || dir == "" {
		return path
	}
	return filepath.Join(dir, q[1])
}

func isOpen(name string) bool { return name == "open" || name == "openat" || name == "openat2" }

func countSyscalls(trace string) (SyscallCount, error) {
	f, err := os.Open(trace) //nolint:gosec // the test's own trace
	if err != nil {
		return SyscallCount{}, err
	}
	defer func() { _ = f.Close() }()
	var c SyscallCount
	inside := false
	pending := map[string]string{}
	opened := func(path, rest string) {
		if strings.Contains(rest, "= -1 ") {
			return
		}
		c.Opened++
		c.Paths = append(c.Paths, path)
	}
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 0, 1<<16), 1<<20)
	for s.Scan() {
		line := s.Text()
		switch {
		case strings.Contains(line, `"`+syscallBegin+`"`):
			inside = true
			continue
		case strings.Contains(line, `"`+syscallEnd+`"`):
			return c, s.Err()
		case !inside:
			continue
		}
		if r := resumedLine.FindStringSubmatch(line); r != nil {
			if path, ok := pending[r[1]]; ok {
				delete(pending, r[1])
				opened(path, r[3])
			}
			continue
		}
		m := traceLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		c.Total++
		if !fileSyscalls[m[2]] {
			continue
		}
		path := syscallPath(m[3])
		if kernelFile(path) {
			c.Kernel++
			continue
		}
		c.Files++
		if !isOpen(m[2]) {
			continue
		}
		if strings.HasSuffix(line, "<unfinished ...>") {
			pending[m[1]] = path
			continue
		}
		opened(path, m[3])
	}
	return c, s.Err()
}

// fixtureIcon is the icon in each directory of IconThemeFixture.
var fixtureIcon = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16"/></svg>`)

// IconThemeFixture writes, under a new directory it returns as an icon
// base directory, a hicolor theme declaring dirs fixed-size directories
// of one icon each, as a desktop's theme declares hundreds: what an icon
// index build lists, for a startup gate to count. A traced child points
// the icon lookups at it (widget.SetIconSearchPaths).
func IconThemeFixture(t testing.TB, dirs int) string {
	t.Helper()
	base := t.TempDir()
	theme := filepath.Join(base, "hicolor")
	var index strings.Builder
	index.WriteString("[Icon Theme]\nName=Hicolor\nDirectories=")
	names := make([]string, dirs)
	for i := range dirs {
		names[i] = fmt.Sprintf("%dx%d/apps", 8+i, 8+i)
	}
	index.WriteString(strings.Join(names, ","))
	index.WriteString("\n")
	for i, name := range names {
		fmt.Fprintf(&index, "\n[%s]\nSize=%d\nType=Fixed\n", name, 8+i)
		dir := filepath.Join(theme, name)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "fixture-"+strconv.Itoa(i)+".svg"), fixtureIcon, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(theme, "index.theme"), []byte(index.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return base
}

package treetest

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	tracedReportEnv = "LYS_TREETEST_SYSCALLS_REPORT"
	tracedParentEnv = "LYS_TREETEST_SYSCALLS_PARENT"
)

type tracedProcess struct{ pid, group int }

func reportTracedProcess(t *testing.T) {
	t.Helper()
	report, err := os.OpenFile(os.Getenv(tracedReportEnv), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = report.Close() }()
	if _, err := fmt.Fprintf(report, "%d %d\n", os.Getpid(), syscall.Getpgrp()); err != nil {
		t.Fatal(err)
	}
}

func blockForever() { time.Sleep(time.Duration(math.MaxInt64)) }

func tracedProcessReports(t *testing.T) (string, <-chan tracedProcess) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "report")
	if err := unix.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = report.Close() })
	reports := make(chan tracedProcess, 1)
	go func() {
		defer close(reports)
		var p tracedProcess
		if _, err := fmt.Fscan(report, &p.pid, &p.group); err == nil {
			reports <- p
		}
	}()
	return path, reports
}

func receiveReport(t *testing.T, reports <-chan tracedProcess) tracedProcess {
	t.Helper()
	p, ok := waittest.Receive(t, reports, "the traced child's pid")
	if !ok {
		t.Fatal("the traced child ended without reporting its pid")
	}
	if p.group == syscall.Getpgrp() {
		t.Fatalf("the traced child, process %d, runs in this test's own process group %d, which no kill of its run's group could spare", p.pid, p.group)
	}
	return p
}

func terminated(pid int) bool {
	now, cancel := context.WithDeadline(context.Background(), time.Time{})
	defer cancel()
	return awaitExit(now, pid) == nil
}

func requireGone(t *testing.T, p tracedProcess) {
	t.Helper()
	if !terminated(p.group) {
		t.Errorf("strace, process %d, still runs after its traced run returned", p.group)
	}
	if !terminated(p.pid) {
		t.Errorf("the traced child, process %d, still runs after its traced run returned", p.pid)
	}
	members, err := groupMembers(p.group)
	if err != nil {
		t.Fatal(err)
	}
	for _, pid := range members {
		if !terminated(pid) {
			t.Errorf("process %d of the traced run's group %d still runs after it returned", pid, p.group)
		}
	}
}

func TestATracedRunThatEndsLeavesNoProcess(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fails bool
	}{{"passes", false}, {"fails", true}} {
		t.Run(tc.name, func(t *testing.T) {
			if os.Getenv(syscallsChild) == t.Name() {
				reportTracedProcess(t)
				if tc.fails {
					t.Fatal("the traced work failed")
				}
				return
			}
			strace := lookStrace(t)
			report, reports := tracedProcessReports(t)
			ctx, cancel := context.WithTimeout(context.Background(), tracedRunsLimit)
			defer cancel()
			err := traceRun(ctx, strace, t.Name(), filepath.Join(t.TempDir(), "trace"), []string{tracedReportEnv + "=" + report})
			switch {
			case tc.fails && (err == nil || !strings.Contains(err.Error(), "the traced work failed")):
				t.Errorf("a traced run whose work failed returned %v, want its failure", err)
			case !tc.fails && err != nil:
				t.Errorf("a traced run whose work passed returned %v", err)
			}
			requireGone(t, receiveReport(t, reports))
		})
	}
}

func TestATracedRunCancelledMidWorkLeavesNoProcess(t *testing.T) {
	if os.Getenv(syscallsChild) == t.Name() {
		reportTracedProcess(t)
		blockForever()
	}
	strace := lookStrace(t)
	report, reports := tracedProcessReports(t)
	ctx, cancel := context.WithTimeout(context.Background(), tracedRunsLimit)
	defer cancel()
	reported := make(chan tracedProcess, 1)
	go func() {
		if p, ok := <-reports; ok {
			reported <- p
			cancel()
		}
	}()
	err := traceRun(ctx, strace, t.Name(), filepath.Join(t.TempDir(), "trace"), []string{tracedReportEnv + "=" + report})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("a traced run cancelled while its work ran returned %v, want it cancelled", err)
	}
	requireGone(t, receiveReport(t, reported))
}

func TestATracedRunOutlivesNoKilledParent(t *testing.T) {
	if os.Getenv(syscallsChild) == t.Name() {
		reportTracedProcess(t)
		blockForever()
	}
	strace := lookStrace(t)
	if os.Getenv(tracedParentEnv) == t.Name() {
		err := traceRun(context.Background(), strace, t.Name(), filepath.Join(t.TempDir(), "trace"), nil)
		t.Fatalf("a traced run whose work never ends returned %v", err)
	}
	report, reports := tracedProcessReports(t)
	parent := exec.Command(os.Args[0], "-test.run="+testRunPattern(t.Name()), "-test.count=1")
	parent.Env = append(os.Environ(), tracedParentEnv+"="+t.Name(), tracedReportEnv+"="+report)
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = parent.Process.Kill(); _ = parent.Wait() })
	p := receiveReport(t, reports)
	t.Cleanup(func() { _ = killGroup(p.group) })
	if err := parent.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = parent.Wait()
	ctx, cancel := context.WithTimeout(context.Background(), tracedRunsLimit)
	defer cancel()
	if err := awaitExit(ctx, p.group); err != nil {
		t.Errorf("strace outlived the test process that started it: %v", err)
	}
	if err := awaitExit(ctx, p.pid); err != nil {
		t.Errorf("the traced child outlived the test process that started it: %v", err)
	}
}

func TestTracedRunsEndBeforeTheTestsDeadline(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	for _, tc := range []struct {
		testDeadline time.Time
		hasDeadline  bool
		want         time.Time
	}{
		{time.Time{}, false, now.Add(tracedRunsLimit)},
		{now.Add(time.Hour), true, now.Add(tracedRunsLimit)},
		{now.Add(time.Minute), true, now.Add(time.Minute - deadlineGrace)},
	} {
		if got := tracedRunsDeadline(now, tc.testDeadline, tc.hasDeadline); !got.Equal(tc.want) {
			t.Errorf("traced runs under a test deadline %v (%v) end at %v, want %v", tc.testDeadline, tc.hasDeadline, got, tc.want)
		}
	}
}

func TestTheTracedRunPatternRunsOnlyTheTestItNames(t *testing.T) {
	if got, want := testRunPattern("TestA/b.c"), `^TestA$/^b\.c$`; got != want {
		t.Errorf("the run pattern of TestA/b.c is %q, want %q", got, want)
	}
}

// The traced child counts the files its work opens, and only those: a
// work that writes three files and reads them back opened six under
// its directory, each run, and not the one its setup wrote.
func TestSyscallsCountTheFilesTheWorkOpened(t *testing.T) {
	dir := os.Getenv("LYS_TREETEST_SYSCALLS_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	counts, traced := Syscalls(t, []string{"LYS_TREETEST_SYSCALLS_DIR=" + dir}, 2, func(t *testing.T) func() {
		if err := os.WriteFile(filepath.Join(dir, "setup"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return func() {
			for i := range 3 {
				name := filepath.Join(dir, strconv.Itoa(i))
				if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := os.ReadFile(name); err != nil {
					t.Fatal(err)
				}
			}
		}
	})
	if !traced {
		return
	}
	if len(counts) != 2 {
		t.Fatalf("two runs counted %d times", len(counts))
	}
	for i, c := range counts {
		under := 0
		for _, p := range c.Paths {
			if strings.HasPrefix(p, dir+"/") {
				under++
			}
		}
		if under != 6 || c.Files < 6 || c.Total < c.Files {
			t.Errorf("run %d opened %d files under its directory (%d in all), made %d file syscalls of %d, want 6 opens: %v", i, under, c.Opened, c.Files, c.Total, c.Paths)
		}
	}
}

// A work doing nothing opens nothing between its marks.
func TestSyscallsCountNothingForNoWork(t *testing.T) {
	counts, traced := Syscalls(t, nil, 1, func(*testing.T) func() { return func() {} })
	if traced && counts[0].Opened != 0 {
		t.Errorf("a work doing nothing opened %d files: %v", counts[0].Opened, counts[0].Paths)
	}
}

// The fixture theme holds one icon in each directory it declares, at
// that directory's size, and nothing else.
func TestIconThemeFixtureDeclaresItsDirectories(t *testing.T) {
	c := icons.New(xdg.OS, "hicolor")
	c.SetSearchPaths([]string{IconThemeFixture(t, 3)})
	if _, err := c.Lookup("fixture-2", 10, 120); err != nil {
		t.Errorf("the fixture's third icon is not found at its size: %v", err)
	}
	if _, err := c.Lookup("fixture-3", 11, 120); err == nil {
		t.Error("a fixture of three directories holds a fourth icon")
	}
}

// A file the kernel serves is counted apart from the files a budget
// counts, opened or stat'ed; /dev/shm, a test's own, is not one.
func TestSyscallsCountKernelFilesApart(t *testing.T) {
	counts, traced := Syscalls(t, nil, 1, func(t *testing.T) func() {
		return func() {
			if _, err := os.ReadFile("/proc/self/stat"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat("/dev/null"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(kernfs.SharedMemory); err != nil {
				t.Fatal(err)
			}
			if _, err := os.ReadDir(kernfs.SelfDescriptors); err != nil {
				t.Fatal(err)
			}
		}
	})
	if !traced {
		return
	}
	if c := counts[0]; c.Kernel < 5 || c.Files != 1 || c.Opened != 0 || slices.ContainsFunc(c.Paths, kernelFile) || kernelFile(kernfs.SharedMemory) || kernelFile("/dev/shm/lys-test/x") {
		t.Errorf("reading and listing /proc and stat'ing /dev counted %d kernel calls, %d file calls, %d opens: %v; want /dev/shm's stat the one file call", c.Kernel, c.Files, c.Opened, c.Paths)
	}
}

func TestSyscallPathResolvesTheDescriptorItActsOn(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		{`9</sys/class/hwmon>, 0x1 /* 7 entries */, 8192) = 208`, "/sys/class/hwmon"},
		{`11</proc/self/stat>, {st_mode=S_IFREG|0444, st_size=0, ...}) = 0`, "/proc/self/stat"},
		{`3</dev/shm/x>, "", {st_mode=S_IFDIR|0755, ...}, AT_EMPTY_PATH) = 0`, "/dev/shm/x"},
		{`AT_FDCWD</home/t>, "/dev/null", {st_mode=S_IFCHR|0666, ...}, 0) = 0`, "/dev/null"},
		{`AT_FDCWD</home/t>, "rel/file", O_RDONLY|O_CLOEXEC) = 7</home/t/rel/file>`, "/home/t/rel/file"},
		{`7</sys/devices>, "uevent", O_RDONLY) = 8</sys/devices/uevent>`, "/sys/devices/uevent"},
		{`"/etc/hosts", O_RDONLY) = 3`, "/etc/hosts"},
		{`0x1, 8192) = 0`, ""},
	} {
		if got := syscallPath(tc.args); got != tc.want {
			t.Errorf("the path of %s is %q, want %q", tc.args, got, tc.want)
		}
	}
}

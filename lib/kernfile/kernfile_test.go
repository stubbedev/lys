package kernfile

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// pollable is a file of the kernel's that can be waited on, so the os
// package leaves it with the runtime's poller.
const pollable = "/proc/self/mounts"

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func openDir(t *testing.T, path string) int {
	t.Helper()
	var r Reader
	dir, err := r.OpenDirAt(unix.AT_FDCWD, []byte(path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := unix.Close(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}

func TestAFileIsReadWholeWhateverTheBufferHolds(t *testing.T) {
	var r Reader
	for _, size := range []int{0, 1, minRead - 1, minRead, minRead + 1, 100_003, 7} {
		want := strings.Repeat("0123456789", size/10+1)[:size]
		got, err := r.Read(write(t, want))
		if err != nil || string(got) != want {
			t.Errorf("a file of %d bytes read as %d, %v", size, len(got), err)
		}
	}
}

func TestAShortReadIsNotTheEndOfAFile(t *testing.T) {
	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC|unix.O_DIRECT); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(p[0]) }()
	for _, packet := range []string{"one ", "at ", "a time"} {
		if _, err := unix.Write(p[1], []byte(packet)); err != nil {
			t.Fatal(err)
		}
	}
	if err := unix.Close(p[1]); err != nil {
		t.Fatal(err)
	}
	var r Reader
	if got, err := r.Read(kernfs.SelfDescriptors + "/" + strconv.Itoa(p[0])); err != nil || string(got) != "one at a time" {
		t.Errorf("three packets read as %q, %v", got, err)
	}
}

func TestReadUntilReadsNoFurtherThanEnough(t *testing.T) {
	path := write(t, strings.Repeat("x", 8*minRead)+"end")
	for _, tc := range []struct {
		name  string
		until string
		whole bool
	}{
		{"at once", "x", false},
		{"never", "y", true},
		{"at its end", "end", true},
	} {
		var r Reader
		got, err := r.ReadUntil(unix.AT_FDCWD, []byte(path), func(read []byte) bool { return bytes.Contains(read, []byte(tc.until)) })
		if err != nil || (len(got) == 8*minRead+3) != tc.whole {
			t.Errorf("enough %s: %d bytes, %v; want the whole file: %v", tc.name, len(got), err, tc.whole)
		}
	}
}

func TestNamesAreRelativeToTheDirectory(t *testing.T) {
	root := t.TempDir()
	if err := errors.Join(
		os.Mkdir(filepath.Join(root, "task"), 0o700),
		os.WriteFile(filepath.Join(root, "task", "status"), []byte("here"), 0o600),
	); err != nil {
		t.Fatal(err)
	}
	dir := openDir(t, root)
	var r Reader
	if got, err := r.ReadAt(dir, []byte("task/status")); err != nil || string(got) != "here" {
		t.Errorf("task/status = %q, %v", got, err)
	}
	task, err := r.OpenDirAt(dir, []byte("task"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(task) }()
	if got, err := r.ReadAt(task, []byte("status")); err != nil || string(got) != "here" {
		t.Errorf("status = %q, %v", got, err)
	}
	if fd, err := r.OpenDirAt(task, []byte("status")); !errors.Is(err, unix.ENOTDIR) {
		t.Errorf("a file opened as a directory: %d, %v; want ENOTDIR", fd, err)
	}
}

func TestALinkIsReadWholeWhateverTheBufferHolds(t *testing.T) {
	root := t.TempDir()
	dir := openDir(t, root)
	for _, size := range []int{1, minRead - 1, minRead, 4*minRead + 1} {
		var r Reader
		target := strings.Repeat("x", size)
		name := strconv.Itoa(size)
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if got, err := r.ReadLinkAt(dir, []byte(name)); err != nil || string(got) != target {
				t.Errorf("a link of %d bytes read as %d, %v", size, len(got), err)
			}
		}
	}
}

func TestAnErrorNamesTheFileAndItsReason(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	dir := openDir(t, root)
	var r Reader
	for _, tc := range []struct {
		op, name string
		read     func(name []byte) error
		want     error
	}{
		{"open", "missing", func(name []byte) error { _, err := r.ReadAt(dir, name); return err }, fs.ErrNotExist},
		{"open", "", func(name []byte) error { _, err := r.ReadAt(dir, name); return err }, fs.ErrNotExist},
		{"open", "file\x00.txt", func(name []byte) error { _, err := r.ReadAt(dir, name); return err }, unix.EINVAL},
		{"read", ".", func(name []byte) error { _, err := r.ReadAt(dir, name); return err }, unix.EISDIR},
		{"open", "missing", func(name []byte) error { _, err := r.OpenDirAt(dir, name); return err }, fs.ErrNotExist},
		{"readlink", "missing", func(name []byte) error { _, err := r.ReadLinkAt(dir, name); return err }, fs.ErrNotExist},
		{"readlink", "file", func(name []byte) error { _, err := r.ReadLinkAt(dir, name); return err }, unix.EINVAL},
		{"readlink", "file\x00", func(name []byte) error { _, err := r.ReadLinkAt(dir, name); return err }, unix.EINVAL},
	} {
		before := descriptors(t)
		err := tc.read([]byte(tc.name))
		if at, ok := errors.AsType[*fs.PathError](err); !ok || at.Op != tc.op || at.Path != tc.name || !errors.Is(err, tc.want) {
			t.Errorf("%s of %q: %v, want a *fs.PathError naming both of %v", tc.op, tc.name, err, tc.want)
		}
		if after := descriptors(t); after != before {
			t.Errorf("%s of %q left %d descriptors open, %d before it", tc.op, tc.name, after, before)
		}
	}
}

func descriptors(t *testing.T) int {
	t.Helper()
	fds, err := os.ReadDir(kernfs.SelfDescriptors)
	if err != nil {
		t.Fatal(err)
	}
	return len(fds)
}

func TestTheRuntimesPollerNeverSeesTheDescriptor(t *testing.T) {
	control, err := os.Open(pollable)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Close() }()
	var r Reader
	fd, err := r.open(unix.AT_FDCWD, []byte(pollable), unix.O_RDONLY|unix.O_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(fd) }()
	polled := polledDescriptors(t)
	if !polled[int(control.Fd())] {
		t.Fatalf("the poller holds %v, without the control descriptor %d os.Open made", polled, control.Fd())
	}
	if polled[fd] {
		t.Errorf("the poller holds descriptor %d a Reader opened", fd)
	}
}

// polledDescriptors is what the process's epoll sets hold.
func polledDescriptors(t *testing.T) map[int]bool {
	t.Helper()
	const fds = kernfs.SelfDescriptors
	entries, err := os.ReadDir(fds)
	if err != nil {
		t.Fatal(err)
	}
	polled := map[int]bool{}
	for _, e := range entries {
		target, err := os.Readlink(filepath.Join(fds, e.Name()))
		if err != nil || target != "anon_inode:[eventpoll]" {
			continue
		}
		info, err := os.ReadFile(filepath.Join("/proc/self/fdinfo", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(info)) {
			fields := strings.Fields(line)
			if len(fields) < 2 || fields[0] != "tfd:" {
				continue
			}
			fd, err := strconv.Atoi(fields[1])
			if err != nil {
				t.Fatal(err)
			}
			polled[fd] = true
		}
	}
	return polled
}

func TestAWarmReaderAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	var r Reader
	if allocs := testbuild.AllocsPerRun(100, func() {
		if _, err := r.ReadAt(unix.AT_FDCWD, []byte(kernfs.SelfStatus)); err != nil {
			t.Fatal(err)
		}
		if _, err := r.ReadLinkAt(unix.AT_FDCWD, []byte(kernfs.SelfExecutable)); err != nil {
			t.Fatal(err)
		}
	}); allocs != 0 {
		t.Errorf("a file and a link allocate %v times, want none", allocs)
	}
}

func TestAFileTakesOneReadAndOneForItsEnd(t *testing.T) {
	path := write(t, "on\n")
	var r Reader
	if got := testbuild.ReadCalls(t, func() {
		if _, err := r.Read(path); err != nil {
			t.Fatal(err)
		}
	}); got != 2 {
		t.Errorf("read with %d read calls, want 2", got)
	}
	if got := testbuild.ReadCalls(t, func() {
		if _, err := r.ReadUntil(unix.AT_FDCWD, []byte(path), func([]byte) bool { return true }); err != nil {
			t.Fatal(err)
		}
	}); got != 1 {
		t.Errorf("read until enough with %d read calls, want 1", got)
	}
}

func TestFieldsAreTheLinesWithAKey(t *testing.T) {
	var got []string
	for key, value := range Fields([]byte("Name:\tfoo:gdrv0 \n\nno key\nEmpty:\nUid:\t1000\t1000\nlast: one")) {
		got = append(got, string(key)+"="+string(value))
	}
	want := []string{"Name=foo:gdrv0", "Empty=", "Uid=1000\t1000", "last=one"}
	if strings.Join(got, ";") != strings.Join(want, ";") {
		t.Errorf("fields = %q, want %q", got, want)
	}
	for key := range Fields([]byte("a: 1\nb: 2\n")) {
		if !bytes.Equal(key, []byte("a")) {
			t.Errorf("%q visited after the first was enough", key)
		}
		break
	}
}

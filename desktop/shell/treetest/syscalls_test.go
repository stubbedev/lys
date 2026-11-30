package treetest

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/icons"
)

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
	c := icons.New("hicolor")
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
			if _, err := os.Stat("/dev/shm"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.ReadDir("/proc/self/fd"); err != nil {
				t.Fatal(err)
			}
		}
	})
	if !traced {
		return
	}
	if c := counts[0]; c.Kernel < 5 || c.Files != 1 || c.Opened != 0 || slices.ContainsFunc(c.Paths, kernelFile) || kernelFile("/dev/shm") || kernelFile("/dev/shm/lys-test/x") {
		t.Errorf("reading and listing /proc and stat'ing /dev counted %d kernel calls, %d file calls, %d opens: %v; want /dev/shm's stat the one file call", c.Kernel, c.Files, c.Opened, c.Paths)
	}
}

func TestSyscallPathResolvesTheDescriptorItActsOn(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		{`9</sys/class/power_supply>, 0x1 /* 7 entries */, 8192) = 208`, "/sys/class/power_supply"},
		{`11</proc/self/stat>, {st_mode=S_IFREG|0444, st_size=0, ...}) = 0`, "/proc/self/stat"},
		{`3</dev/shm/x>, "", {st_mode=S_IFDIR|0755, ...}, AT_EMPTY_PATH) = 0`, "/dev/shm/x"},
		{`AT_FDCWD</home/t>, "/dev/null", {st_mode=S_IFCHR|0666, ...}, 0) = 0`, "/dev/null"},
		{`AT_FDCWD</home/t>, "rel/file", O_RDONLY|O_CLOEXEC) = 7</home/t/rel/file>`, "/home/t/rel/file"},
		{`7</sys/devices>, "uevent", O_RDONLY) = 8</sys/devices/uevent>`, "/sys/devices/uevent"},
		{`"/etc/localtime", O_RDONLY) = 3`, "/etc/localtime"},
		{`0x1, 8192) = 0`, ""},
	} {
		if got := syscallPath(tc.args); got != tc.want {
			t.Errorf("the path of %s is %q, want %q", tc.args, got, tc.want)
		}
	}
}

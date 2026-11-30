package portal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

const (
	hiddenDirsEnv = "LYS_PORTAL_TEST_HIDDEN_DIRS"
	listDirsEnv   = "LYS_PORTAL_TEST_LIST_DIRS"
	listedPrefix  = "listed "
)

var (
	hostProfiles = []string{"/nix/var/nix/profiles", "/etc/profiles"}
	listDirsArgs = []string{"-test.run=^TestListDirsChild$", "-test.count=1"}
)

func presentDirs(t *testing.T, dirs []string) []string {
	t.Helper()
	var present []string
	for _, dir := range dirs {
		_, err := os.Stat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatalf("stat %s: %v", dir, err)
		}
		present = append(present, dir)
	}
	return present
}

func withoutHostProfiles(t *testing.T, bin string, args ...string) *exec.Cmd {
	t.Helper()
	return hiding(presentDirs(t, hostProfiles), bin, args...)
}

func hiding(dirs []string, bin string, args ...string) *exec.Cmd {
	if len(dirs) == 0 {
		return exec.Command(bin, args...)
	}
	cmd := exec.Command(os.Args[0], append([]string{bin}, args...)...)
	cmd.Env = append(os.Environ(), hiddenDirsEnv+"="+strings.Join(dirs, string(os.PathListSeparator)))
	uid, gid := os.Getuid(), os.Getgid()
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: uid, HostID: uid, Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: gid, HostID: gid, Size: 1}},
		AmbientCaps: []uintptr{unix.CAP_SYS_ADMIN},
	}
	return cmd
}

func execHidingIfAsked() {
	dirs, ok := os.LookupEnv(hiddenDirsEnv)
	if !ok {
		return
	}
	err := hideAndExec(filepath.SplitList(dirs), os.Args[1:])
	fmt.Fprintf(os.Stderr, "run %q with %s hidden: %v\n", os.Args[1:], dirs, err)
	os.Exit(2)
}

func hideAndExec(dirs, argv []string) error {
	if len(argv) == 0 {
		return errors.New("no command to run")
	}
	if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
		return fmt.Errorf("make the mount namespace private: %w", err)
	}
	for _, dir := range dirs {
		if err := unix.Mount("tmpfs", dir, "tmpfs", unix.MS_RDONLY|unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, ""); err != nil {
			return fmt.Errorf("mount an empty tmpfs over %s: %w", dir, err)
		}
	}
	if err := unix.Prctl(unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0, 0, 0); err != nil {
		return fmt.Errorf("drop the ambient capabilities: %w", err)
	}
	if err := os.Unsetenv(hiddenDirsEnv); err != nil {
		return fmt.Errorf("unset %s: %w", hiddenDirsEnv, err)
	}
	if err := unix.Exec(argv[0], argv, os.Environ()); err != nil {
		return fmt.Errorf("exec %s: %w", argv[0], err)
	}
	return nil
}

func TestListDirsChild(t *testing.T) {
	dirs, ok := os.LookupEnv(listDirsEnv)
	if !ok {
		t.Skip("the process the hiding tests list directories in")
	}
	var out strings.Builder
	for _, dir := range filepath.SplitList(dirs) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			out.WriteString(listedPrefix + filepath.Join(dir, e.Name()) + "\n")
		}
	}
	if _, err := os.Stdout.WriteString(out.String()); err != nil {
		t.Fatal(err)
	}
}

func listDirs(cmd *exec.Cmd, dirs []string) ([]string, error) {
	cmd.Env = append(cmd.Environ(), listDirsEnv+"="+strings.Join(dirs, string(os.PathListSeparator)))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s: %w\n%s", cmd, err, out)
	}
	var listed []string
	for line := range strings.Lines(string(out)) {
		if path, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), listedPrefix); ok {
			listed = append(listed, path)
		}
	}
	return listed, nil
}

func TestHidingEmptiesTheNamedDirectoriesAlone(t *testing.T) {
	hidden, kept := t.TempDir(), t.TempDir()
	for _, dir := range []string{hidden, kept} {
		if err := os.WriteFile(filepath.Join(dir, "org.host.App.desktop"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dirs := []string{hidden, kept}
	all := []string{filepath.Join(hidden, "org.host.App.desktop"), filepath.Join(kept, "org.host.App.desktop")}

	got, err := listDirs(hiding(nil, os.Args[0], listDirsArgs...), dirs)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, all) {
		t.Errorf("hiding nothing listed %q, want %q", got, all)
	}

	got, err = listDirs(hiding([]string{hidden}, os.Args[0], listDirsArgs...), dirs)
	if errors.Is(err, syscall.EPERM) && len(presentDirs(t, hostProfiles)) == 0 {
		t.Skipf("no user namespace here, and no host profile for startFrontend to hide: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if want := all[1:]; !slices.Equal(got, want) {
		t.Errorf("hiding %s listed %q, want %q", hidden, got, want)
	}
}

func TestTheFrontendCommandSeesNoHostProfile(t *testing.T) {
	present := presentDirs(t, hostProfiles)
	got, err := listDirs(withoutHostProfiles(t, os.Args[0], listDirsArgs...), present)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("the frontend's command sees the host profiles' %q", got)
	}
}

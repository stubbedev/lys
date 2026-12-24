package dochelper

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/stubbedev/lys/lib/third_party/typesetting/fontscan"
	"github.com/stubbedev/lys/lib/xdg"
)

// waitDelay is how long a helper's output may stay open after it was
// killed or exited before Wait gives up on it.
const waitDelay = time.Second

// Locate is lys-docthumb at path, or for "" the running program's own
// (Beside). A path that is not absolute, whose file is not called
// Program, or that is not there, is an error: nothing else is ever run.
func Locate(path string) (string, error) {
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("finding the running program: %w", err)
		}
		return Beside(exe)
	}
	if !filepath.IsAbs(path) || filepath.Base(path) != Program {
		return "", fmt.Errorf("the document helper %q is not an absolute path to %s", path, Program)
	}
	if _, err := exec.LookPath(path); err != nil {
		return "", err
	}
	return path, nil
}

// Beside is the lys-docthumb of the program at exe: next to it, as the
// Nix packages link it, or else in the program's own libexec directory,
// <prefix>/libexec/<program>/lys-docthumb for a program in <prefix>/bin,
// as the Debian and Fedora packages install it. Neither there is an
// error naming both.
func Beside(exe string) (string, error) {
	dir := filepath.Dir(exe)
	tried := []string{
		filepath.Join(dir, Program),
		filepath.Join(filepath.Dir(dir), "libexec", filepath.Base(exe), Program),
	}
	errs := make([]error, 0, len(tried))
	for _, path := range tried {
		_, err := exec.LookPath(path)
		if err == nil {
			return path, nil
		}
		errs = append(errs, err)
	}
	return "", fmt.Errorf("no %s for %s at %s: %w", Program, exe, strings.Join(tried, " or "), errors.Join(errs...))
}

// FontDirs are the directories lys finds fonts in, for the helper to
// look up the fonts a document names and does not carry: fontconfig's,
// the XDG data directories' and the usual system ones that exist.
func FontDirs() []string {
	dirs, err := fontscan.DefaultFontDirectories(log.Default())
	if err != nil {
		log.Printf("%s: documents are drawn with the fonts they carry and folio's own: %v", Program, err)
	}
	return dirs
}

// Command is the helper at path, which Locate found, run with args: a
// child process with an empty environment, in a process group of its
// own killed whole when ctx ends, and killed when its parent dies.
func Command(ctx context.Context, path string, args []string) *exec.Cmd {
	return command(ctx, path, args, nil)
}

func ocrCommand(ctx context.Context, path string, args []string) *exec.Cmd {
	env := make([]string, 0, len(fontEnv))
	for _, key := range fontEnv {
		if v, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+v)
		}
	}
	return command(ctx, path, args, env)
}

var fontEnv = []string{"HOME", xdg.DataHomeEnv, xdg.DataDirsEnv, xdg.CacheHomeEnv, "FONTCONFIG_FILE", "FONTCONFIG_PATH", "FONTCONFIG_SYSROOT"}

func command(ctx context.Context, path string, args, env []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // lys-docthumb, the one program lys runs to read documents
	if env == nil {
		cmd.Env = []string{}
	} else {
		cmd.Env = env
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error { return killGroup(cmd) }
	cmd.WaitDelay = waitDelay
	return cmd
}

// killGroup kills the started cmd's process group whole.
func killGroup(cmd *exec.Cmd) error {
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		return fmt.Errorf("%s: killing process group %d: %w", Program, cmd.Process.Pid, err)
	}
	return nil
}

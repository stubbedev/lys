package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/lib/buildtest"
	"github.com/stubbedev/lys/lib/dbustest"
)

// TestReachesOutsideForNothingUnasked pins what a start opens, runs and
// connects to: nothing for a command line that is answered from the
// declarations, and one connection to the bus for an operation. What the
// Go runtime reads of the kernel is left out.
func TestReachesOutsideForNothingUnasked(t *testing.T) {
	strace, err := exec.LookPath("strace")
	if err != nil {
		t.Skip("strace is not on PATH: run in the component's dev shell, which carries it")
	}
	binaries, err := buildtest.Hold("lysctl-test")
	if err != nil {
		t.Fatal(err)
	}
	if err := binaries.Build("./ctl/cmd/lysctl"); err != nil {
		t.Fatal(err)
	}
	dbustest.Start(t).UseAsSessionBus(t)
	call := regexp.MustCompile(`^\d+ +(\w+)\((.*)`)
	for _, tc := range []struct {
		args   string
		status int
		want   []string
	}{
		{"--help", 0, []string{"execve"}},
		{"audio volume --help", 0, []string{"execve"}},
		{"audio volume loud", 2, []string{"execve"}},
		{"__complete audio mute t", 0, []string{"execve"}},
		{"audio volume +5", 3, []string{"execve", "socket", "connect"}},
	} {
		t.Run(tc.args, func(t *testing.T) {
			trace := filepath.Join(t.TempDir(), "trace")
			args := append([]string{"-f", "-qq", "-e", "trace=execve,socket,connect,openat", "-e", "signal=none", "-o", trace, filepath.Join(binaries.Path(), identity.Name)}, strings.Fields(tc.args)...)
			out, err := exec.CommandContext(t.Context(), strace, args...).CombinedOutput()
			status := 0
			if exit, ok := errors.AsType[*exec.ExitError](err); ok {
				status = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if status != tc.status {
				t.Fatalf("status %d, want %d:\n%s", status, tc.status, out)
			}
			lines, err := os.ReadFile(trace)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for line := range strings.Lines(string(lines)) {
				m := call.FindStringSubmatch(line)
				if m == nil || strings.Contains(m[2], `"/sys/`) || strings.Contains(m[2], `"/proc/`) {
					continue
				}
				got = append(got, m[1])
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("lysctl asked for %q, want %q:\n%s", got, tc.want, lines)
			}
		})
	}
}

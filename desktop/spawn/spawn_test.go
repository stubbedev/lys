package spawn

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/isolation"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestQuietRunsTheCommand(t *testing.T) {
	s := onBus(t, nil)
	marker := filepath.Join(t.TempDir(), "ran")
	s.Quiet("echo hello > " + marker)
	waittest.Until(t, func() bool {
		data, _ := os.ReadFile(marker)
		return strings.TrimSpace(string(data)) == "hello"
	}, "the command to run")
}

func TestQuietLogsFailures(t *testing.T) {
	s := onBus(t, nil)
	logs := logtest.Capture(t)
	s.Quiet("echo oops >&2; exit 3")
	waittest.Until(t, func() bool { return strings.Contains(logs.String(), "exit 3: oops") }, "the failure log")
}

func TestQuietEmptyRunsNothing(t *testing.T) {
	s := New()
	logs := logtest.Capture(t)
	s.Quiet("")
	s.Settle()
	if logs.String() != "" {
		t.Errorf("an empty command logged %q", logs.String())
	}
}

// A test binary lib/testhome did not isolate starts nothing: its programs
// and session bus would be those of whoever runs the tests.
func TestAnUnisolatedTestBinaryStartsNothing(t *testing.T) {
	s := New()
	marker := filepath.Join(t.TempDir(), "ran")
	t.Setenv(isolation.Env, "")
	cmd := exec.Command("sh", "-c", "touch "+marker)
	if err := s.Detached(cmd, "sh"); !errors.Is(err, isolation.ErrUnisolated) {
		t.Fatalf("an unisolated test binary's start returned %v, want ErrUnisolated", err)
	}
	if cmd.Process != nil {
		t.Fatal("an unisolated test binary started the program")
	}
}

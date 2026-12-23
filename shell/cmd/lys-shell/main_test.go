package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/testhome"
)

// TestMain points every per-user location at a scratch home so no
// test (or a daemon it starts, such as the notification service's
// persisted do-not-disturb flag) touches the real user's files.
func TestMain(m *testing.M) {
	// The tests of a whole shell start the test binary as one.
	if os.Getenv("LYS_SHELL_TEST_CLI") == "1" {
		main()
		os.Exit(0)
	}
	testhome.Run(m)
}

func runCaptured(args ...string) (stdout, stderr string, code int) {
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return out.String(), errOut.String(), code
}

func TestVersionAndHelpNameTheProgram(t *testing.T) {
	for arg, want := range map[string]string{
		"--version": "lys-shell " + buildinfo.Version() + "\n",
		"--help":    usage,
		"-h":        usage,
	} {
		if stdout, stderr, code := runCaptured(arg); code != 0 || stdout != want || stderr != "" {
			t.Errorf("%s: code %d stdout %q stderr %q, want %q", arg, code, stdout, stderr, want)
		}
	}
}

// What lysctl took over, and every other argument, is refused before
// anything runs.
func TestArgumentsThatNameNoCommandAreAUsageError(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"screenshot", "region"},
		{"panel", "start"},
		{"lock"},
		{"completions", "bash"},
		{"shell", "extra"},
		{"portal", "stop"},
		{"portal", "run", "--allow-token"},
		{"--version", "shell"},
	} {
		stdout, stderr, code := runCaptured(args...)
		if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "lys-shell: no command is called ") || !strings.HasSuffix(stderr, usage) {
			t.Errorf("%q: code %d stdout %q stderr %q, want the usage", args, code, stdout, stderr)
		}
	}
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

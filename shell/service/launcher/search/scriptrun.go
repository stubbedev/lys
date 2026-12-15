package search

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/stubbedev/lys/shell/service/launcher"
)

const (
	// scriptRunTimeout bounds every run of a script whose output is read.
	scriptRunTimeout = 30 * time.Second
	// scriptStdoutMax and scriptStderrMax bound what a run's output is
	// read up to: past them the run is refused, not cut.
	scriptStdoutMax = 1 << 20
	scriptStderrMax = 16 << 10
	// scriptWaitDelay is how long a run that ended waits for what it
	// started to let go of its output.
	scriptWaitDelay = time.Second
	// scriptCallEnv tells a script why it runs (scriptCall).
	scriptCallEnv = "LYS_SCRIPT_CALL"
)

// scriptCall is why a script runs, as scriptCallEnv tells it.
type scriptCall string

// The calls.
const (
	callCommand scriptCall = "command"
	callList    scriptCall = "list"
	callInline  scriptCall = "inline"
	callAction  scriptCall = "action"
)

// errScriptOutputTooLong is a run that printed more than it may.
var errScriptOutputTooLong = errors.New("the script printed more than its limit")

// scriptResult is a run's output: stdout, and stderr trimmed.
type scriptResult struct {
	stdout []byte
	stderr string
}

// cappedBuffer keeps at most max bytes and notes that more came.
type cappedBuffer struct {
	buf  bytes.Buffer
	max  int
	over bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if room := c.max - c.buf.Len(); len(p) > room {
		c.over = true
		c.buf.Write(p[:max(room, 0)])
		return len(p), nil
	}
	return c.buf.Write(p)
}

// runScript runs argv, a script and its arguments, as an argv, with
// call in its environment, waiting at most scriptRunTimeout or until ctx
// ends, which ends the script and everything it started. A run that
// fails is an error carrying its stderr; one that prints past the limits
// is errScriptOutputTooLong.
func runScript(ctx context.Context, call scriptCall, argv []string) (scriptResult, error) {
	ctx, cancel := context.WithTimeout(ctx, scriptRunTimeout)
	defer cancel()
	stdout, stderr := &cappedBuffer{max: scriptStdoutMax}, &cappedBuffer{max: scriptStderrMax}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // the user's own script, its arguments as an argv
	cmd.Env = append(os.Environ(), scriptCallEnv+"="+string(call))
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = scriptWaitDelay
	err := cmd.Run()
	run := scriptResult{stdout: stdout.buf.Bytes(), stderr: strings.TrimSpace(stderr.buf.String())}
	if err != nil {
		if run.stderr != "" {
			err = fmt.Errorf("%w: %s", err, run.stderr)
		}
		return run, fmt.Errorf("run %s: %w", argv[0], err)
	}
	if stdout.over {
		return run, fmt.Errorf("run %s: %w (%d bytes)", argv[0], errScriptOutputTooLong, scriptStdoutMax)
	}
	return run, nil
}

// markdownPreview shows text in the pane as a Markdown file does: the
// file is written only once its row is selected, and removed once the
// pane shows something else.
func markdownPreview(text string) launcher.Preview {
	return launcher.Preview{File: func(context.Context) (string, func(), error) {
		f, err := os.CreateTemp("", "lys-script-*.md")
		if err != nil {
			return "", nil, fmt.Errorf("write the script's Markdown: %w", err)
		}
		path := f.Name()
		_, werr := f.WriteString(text)
		cerr := f.Close()
		if err := errors.Join(werr, cerr); err != nil {
			_ = os.Remove(path)
			return "", nil, fmt.Errorf("write the script's Markdown %s: %w", path, err)
		}
		return path, func() { _ = os.Remove(path) }, nil
	}}
}

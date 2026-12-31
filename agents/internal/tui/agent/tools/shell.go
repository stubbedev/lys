package tools

import (
	_ "embed"
	"sync"

	"github.com/stubbedev/lys/agents/internal/tui/toolname"
)

type (
	ShellParams struct {
		// Nothing here is required: a poll is an empty call. A schema that
		// demanded a command would reject the very call this tool's own
		// description asks for.
		Command             string `json:"command,omitempty" description:"The literal keystrokes for the terminal: a command line at the prompt (Enter implied), or bytes for the program that is running. Keys with no character of their own go in as their terminal bytes via JSON escapes: \\n or \\r for Enter, \\t tab, \\u0003 ctrl-c, \\u001b escape, \\u001b[A up, \\u001b[3~ delete. Leave empty to wait for the running command's next event."`
		Session             string `json:"session,omitempty" description:"Terminal to use; omit to have one assigned. Name one to pin a long-lived program to it."`
		Reset               bool   `json:"reset,omitempty" description:"Kill a wedged session and start a fresh one, losing everything the old shell held"`
		WorkingDir          string `json:"working_dir,omitempty" description:"Directory for a new session to open in; defaults to the workspace working directory. Has no effect on an existing session - use cd inside it."`
		AutoBackgroundAfter int    `json:"auto_background_after,omitempty" description:"Seconds to hold a command that has gone completely idle before returning it as still running (default 60, ceiling 15 minutes)"`
		RunInBackground     bool   `json:"run_in_background,omitempty" description:"Run the command as a background job detached from every terminal session, returning its job id and log path at once. Its result arrives through the wait tool, so nothing needs polling."`
	}
)

type (
	ShellResponseMetadata struct {
		StartTime        int64        `json:"start_time"`
		EndTime          int64        `json:"end_time"`
		Output           string       `json:"output"`
		Description      string       `json:"description"`
		WorkingDirectory string       `json:"working_directory"`
		Session          string       `json:"session,omitempty"`
		ExitCode         *int         `json:"exit_code,omitempty"`
		Outcome          ShellOutcome `json:"outcome"`
		ShellExitCode    *int         `json:"shell_exit_code,omitempty"`
		// Background marks a call that started a job instead of typing into
		// a terminal; JobID names the job a later wait collects.
		Background bool   `json:"background,omitempty"`
		JobID      string `json:"job_id,omitempty"`
	}
)

// shellStream is one running call's retained output tail.
type (
	shellStream struct {
		output  string
		version uint64
	}
)

var (
	shellStreamsMu sync.Mutex
	shellStreams   = map[string]*shellStream{}
)

// ShellStreamOutput returns the retained tail of a running shell call's
// output and a version that grows whenever it changes. ok is false when the
// call has no live stream, so the row renders exactly as it did before.
func ShellStreamOutput(callID string) (output string, version uint64, ok bool) {
	shellStreamsMu.Lock()
	defer shellStreamsMu.Unlock()
	s, ok := shellStreams[callID]
	if !ok {
		return "", 0, false
	}
	return s.output, s.version, true
}

type (
	ShellOutcome string
)

const (
	ShellOutcomeRunning ShellOutcome = "running"
	ShellOutcomeExited  ShellOutcome = "exited"
)

const (
	// ShellToolName is the terminal-session tool's name: it runs the
	// user's own shell, whatever that is, not bash specifically.
	ShellToolName = toolname.Shell
	ShellNoOutput = "no output"
)

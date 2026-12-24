package files

import (
	"errors"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/widget"
)

// terminalHost is a host whose activation tokens come at once, on the
// calling goroutine, marked as the loop, and whose program starts are recorded
// with the goroutine that made each, failing with fail.
func terminalHost(t *testing.T, fail error) (*host, func() (starts []*exec.Cmd, onLoop int)) {
	t.Helper()
	svc := config.Load(t.TempDir(), config.DiscardDiagnostics)
	t.Cleanup(svc.Close)
	unmark := widget.MarkLoop()
	t.Cleanup(unmark)
	var mu sync.Mutex
	var starts []*exec.Cmd
	onLoop := 0
	h := &host{svc: svc, activate: func(done func(string, error)) { done("the-token", nil) }, getenv: func(k string) string {
		return map[string]string{"TERMINAL": "test-terminal"}[k]
	}}
	h.start = func(cmd *exec.Cmd, _ string) error {
		mu.Lock()
		defer mu.Unlock()
		starts = append(starts, cmd)
		if widget.OnLoop() {
			onLoop++
		}
		return fail
	}
	return h, func() ([]*exec.Cmd, int) {
		h.work.Wait()
		mu.Lock()
		defer mu.Unlock()
		return starts, onLoop
	}
}

// Open in Terminal forked the terminal on the loop, which waits for the
// child to exec (#765): it starts off the loop, in the folder, with the
// activation token.
func TestOpenInTerminalStartsTheTerminalOffTheLoop(t *testing.T) {
	h, starts := terminalHost(t, nil)
	dir := t.TempDir()
	h.OpenTerminal(dir)
	cmds, onLoop := starts()
	if len(cmds) != 1 || onLoop != 0 {
		t.Fatalf("Open in Terminal started %d programs, %d of them on the loop, want one off it", len(cmds), onLoop)
	}
	if cmds[0].Dir != dir || !slices.Contains(cmds[0].Env, xdg.ActivationTokenEnv+"=the-token") {
		t.Fatalf("the terminal starts in %q with the token %v, want %q with the-token", cmds[0].Dir, slices.Contains(cmds[0].Env, xdg.ActivationTokenEnv+"=the-token"), dir)
	}
}

// A terminal that fails to start says so, naming it.
func TestOpenInTerminalReportsAFailedStart(t *testing.T) {
	refused := errors.New("refused")
	h, starts := terminalHost(t, refused)
	if err := h.openTerminal("", t.TempDir(), ""); !errors.Is(err, refused) || !strings.Contains(err.Error(), "test-terminal") {
		t.Fatalf("a failed start reads %v, want the refusal naming test-terminal", err)
	}
	if cmds, onLoop := starts(); len(cmds) != 1 || onLoop != 1 {
		t.Fatalf("the direct start ran %d programs, %d on the calling goroutine", len(cmds), onLoop)
	}
}

package model

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/stubbedev/lys/agents/internal/tui/common"
	"github.com/stubbedev/lys/agents/internal/tui/dialog"
	"github.com/stubbedev/lys/agents/internal/tui/session"
)

// renameWorkspace gives the counting workspace stub one session and
// records the renames the sessions dialog issues.
type renameWorkspace struct {
	*countingWorkspace
	renamed map[string]string
}

func (w *renameWorkspace) ListSessions(context.Context) ([]session.Session, error) {
	return []session.Session{{ID: "s1", Title: "Current title"}}, nil
}

func (w *renameWorkspace) RenameSession(_ context.Context, id, title string) error {
	w.renamed[id] = title
	return nil
}

const fakeClipboardEnv = "LYS_TEST_FAKE_CLIPBOARD"

// inFakeClipboard runs the test again in a process of its own whose clipboard
// readers all print content: the clipboard package looks for one when it is
// loaded, so that one put on PATH later is not found.
func inFakeClipboard(t *testing.T, content string) {
	t.Helper()

	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s' '" + content + "'\n"
	for _, name := range []string{"xclip", "xsel", "wl-paste", "wl-copy", "termux-clipboard-get", "termux-clipboard-set"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755))
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1")
	cmd.Env = append(os.Environ(), fakeClipboardEnv+"=1", "PATH="+dir)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", out)
}

// leafMsgs runs cmd and every command a batch fans out to, returning the
// messages they produce.
func leafMsgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var msgs []tea.Msg
	for _, c := range batch {
		msgs = append(msgs, leafMsgs(c)...)
	}
	return msgs
}

// TestSessionRenameCtrlVPastesFromClipboard pins issue #89: ctrl+v in the
// session rename field asks the text input to paste, and handleAction used
// to send that command back as a message instead of running it, so the
// clipboard never reached the field.
func TestSessionRenameCtrlVPastesFromClipboard(t *testing.T) {
	const pasted = "Pasted title"
	if os.Getenv(fakeClipboardEnv) == "" {
		inFakeClipboard(t, pasted)
		return
	}

	ws := &renameWorkspace{countingWorkspace: &countingWorkspace{}, renamed: map[string]string{}}
	m := newBusyUI(ws.countingWorkspace)
	m.com = common.DefaultCommon(ws)

	for _, msg := range leafMsgs(m.openSessionsDialog()) {
		m.Update(msg)
	}
	require.True(t, m.dialog.ContainsDialog(dialog.SessionsID), "sessions dialog should be open")
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	runCmds(m, cmd)

	_, cmd = m.Update(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	msgs := leafMsgs(cmd)
	require.NotEmpty(t, msgs, "ctrl+v runs the input's paste command")
	for _, msg := range msgs {
		_, isCmd := msg.(tea.Cmd)
		require.False(t, isCmd, "handleAction sent a command back as a message instead of running it")
		if err, ok := msg.(error); ok {
			require.NoError(t, err)
		}
		_, next := m.Update(msg)
		runCmds(m, next)
	}

	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	runCmds(m, cmd)
	require.Equal(t, map[string]string{"s1": pasted}, ws.renamed)
}

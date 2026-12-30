package tui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
)

// Editor has the user edit the file at path in a program that takes the
// terminal, and goes on with then once it ended.
type Editor func(path string, then func(error) tea.Msg) tea.Cmd

// EditorOf is the editor that the environment names, nil when it names none.
// Its variables hold a command as a shell reads it.
func EditorOf(getenv func(string) string) Editor {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if command := strings.TrimSpace(getenv(name)); command != "" {
			return func(path string, then func(error) tea.Msg) tea.Cmd {
				return tea.ExecProcess(exec.Command("sh", "-c", command+` "$1"`, name, path), then) //nolint:gosec // The command is the user's own, of their environment.
			}
		}
	}
	return nil
}

// written is where text is written: the field, or the answer to a question.
type written struct {
	value func() string
	write func(string)
}

func (c *Client) writtenIn() written {
	if a := c.ask; c.focus == onAsk && a.entry != nil {
		return written{a.entry.Value, func(text string) {
			if c.ask == a && a.entry != nil {
				a.entry.SetValue(text)
			}
		}}
	}
	c.focus = onField
	id, d := c.session, c.field.draft()
	return written{func() string { return d.Text }, func(text string) {
		d := desk.Draft{Text: text, Files: d.Files}
		if id == c.session {
			c.field.write(d)
		} else {
			c.field.drafts[id] = d
		}
	}}
}

// edit has what is written edited in the user's editor. It stays as it is when
// that fails.
func (c *Client) edit() tea.Cmd {
	if c.cfg.Editor == nil {
		c.problem = locale.T().Get("agents-editor-none")
		return nil
	}
	in := c.writtenIn()
	path, err := scratch(in.value())
	if err != nil {
		return c.failed("agents-editor-failed", err)
	}
	return c.cfg.Editor(path, func(failed error) tea.Msg {
		text, err := os.ReadFile(path)
		err = errors.Join(failed, err, os.RemoveAll(filepath.Dir(path)))
		return happened(func() tea.Cmd {
			if err != nil {
				return c.failed("agents-editor-failed", err)
			}
			in.write(strings.TrimRight(string(text), "\r\n"))
			return nil
		})
	})
}

// scratch is a file with text that the user alone can read, in a folder of its
// own where an editor may keep others beside it.
func scratch(text string) (string, error) {
	dir, err := os.MkdirTemp("", "lys-agent-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "prompt.md")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", errors.Join(err, os.RemoveAll(dir))
	}
	return path, nil
}

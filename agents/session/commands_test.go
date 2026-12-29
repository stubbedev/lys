package session

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/modeltest"
)

func TestACommandIsAPromptOfTheUser(t *testing.T) {
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		write := func(path, text string) {
			t.Helper()
			path = filepath.Join(h.dir, path)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write("home/.agents/commands/fix.md", "---\ndescription: Fixes\n---\nFix $ISSUE.")
		write("work/.agents/commands/ship.md", "Ship it.")
		runs := func(id agentsapi.CommandID, arguments string) error {
			t.Helper()
			h.runs++
			a, err := h.RunCommand(t.Context(), agentsapi.RunCommand{Session: h.start(), Command: id, Arguments: arguments, Run: "r" + agentsapi.RunID(id)})
			if err == nil {
				h.outcome(a.Run)
			}
			return err
		}
		if err := runs("user:fix", "#12"); err != nil {
			t.Fatal(err)
		}
		if err := runs("user:fix", ""); !errors.Is(err, agentsapi.ErrInvalid) {
			t.Errorf("without its value it gives %v", err)
		}
		if err := runs("project:ship", ""); !errors.Is(err, agentsapi.ErrNotFound) {
			t.Errorf("one of a project nobody trusts gives %v", err)
		}
		h.shows("prompt:Fix #12. | answer:ok")
		workspace := h.view().Session.Workspace
		if _, err := h.TrustWorkspace(t.Context(), agentsapi.TrustWorkspace{Workspace: workspace, Trusted: true}); err != nil {
			t.Fatal(err)
		}
		if err := runs("project:ship", ""); err != nil {
			t.Fatal(err)
		}
		h.shows("prompt:Fix #12. | answer:ok | prompt:Ship it. | answer:ok")
		all, err := h.Commands(t.Context(), workspace)
		if err != nil || len(all) != 2 || all[0].ID != "project:ship" || all[1].Description != "Fixes" || all[1].Text != "" {
			t.Errorf("there are %+v, %v", all, err)
		}
		one, err := h.ReadCommand(t.Context(), agentsapi.ReadCommand{Workspace: workspace, Command: "user:fix"})
		if err != nil || one.Text != "Fix $ISSUE." || one.Path != filepath.Join(h.dir, "home/.agents/commands/fix.md") {
			t.Errorf("it reads %+v, %v", one, err)
		}
	})
}

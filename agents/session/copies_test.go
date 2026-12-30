package session

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/modeltest"
)

// inCopy has the session work in a copy, from a branch or "".
func (h *harness) inCopy(from string) error {
	h.t.Helper()
	_, err := h.ChangeSession(h.t.Context(), agentsapi.ChangeSession{Session: h.start(), Place: &agentsapi.Place{Copy: true, From: from}})
	return err
}

func (h *harness) looks() agentsapi.Copy {
	h.t.Helper()
	c, err := h.LookAtCopy(h.t.Context(), h.id)
	if err != nil {
		h.t.Fatal(err)
	}
	return c
}

// copying runs a test in a project with a commit and a session that works in a
// copy of it.
func copying(t *testing.T, test func(t *testing.T, h *harness)) {
	t.Helper()
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		h.repository()
		if err := h.inCopy(""); err != nil {
			t.Fatal(err)
		}
		if w := h.view().Session.Worktree; w != nil {
			t.Fatalf("before anything is said there is %+v", w)
		}
		test(t, h)
	})
}

func (h *harness) copyRoot() string {
	h.t.Helper()
	w := h.view().Session.Worktree
	if w == nil {
		h.t.Fatal("the session has no copy")
	}
	return w.Root
}

func TestASessionWorksInACopy(t *testing.T) {
	copying(t, func(t *testing.T, h *harness) {
		project := filepath.Join(h.dir, "work")
		h.ask("one")
		root := h.copyRoot()
		if root == project || h.place.Root != root || h.place.Workspace != project {
			t.Errorf("the tools work in %q for %q", h.place.Root, h.place.Workspace)
		}
		if err := h.inCopy(""); !errors.Is(err, agentsapi.ErrInvalid) {
			t.Errorf("where it works changes later: %v", err)
		}
		if c := h.looks(); c.Holds() {
			t.Errorf("a new copy holds %+v", c)
		}
		if err := os.WriteFile(filepath.Join(root, "x"), []byte("1"), 0o600); err != nil {
			t.Fatal(err)
		}
		h.holds("x", "")
		over, err := h.BringOver(t.Context(), h.id)
		if err != nil || !slices.Equal(over.Files, []string{"x"}) || h.view().Session.Worktree.Brought == "" {
			t.Fatalf("there comes %+v, %v", over, err)
		}
		h.holds("x", "1")
		if _, err := h.TakeBack(t.Context(), over.Undo); err != nil || h.view().Session.Worktree.Brought != "" {
			t.Errorf("it is not taken back: %v", err)
		}
		h.holds("x", "")
		again, err := h.BringOver(t.Context(), h.id)
		if err != nil {
			t.Fatal(err)
		}
		held := h.looks()
		if _, err := h.DropCopy(t.Context(), agentsapi.DropCopy{Session: h.id, Digest: "old"}); !errors.Is(err, agentsapi.ErrInvalid) {
			t.Errorf("a copy that nobody looked at goes: %v", err)
		}
		if s, err := h.DropCopy(t.Context(), agentsapi.DropCopy{Session: h.id, Digest: held.Digest}); err != nil || s.Worktree != nil || s.Place != (agentsapi.Place{}) {
			t.Fatalf("it leaves %+v, %v", s, err)
		}
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Errorf("the copy is there: %v", err)
		}
		if _, err := h.TakeBack(t.Context(), again.Undo); err != nil {
			t.Errorf("without the copy it is not taken back: %v", err)
		}
		h.holds("x", "")
		h.ask("two")
		if h.place.Root != project || !slices.Contains(h.model.Requests()[len(h.model.Requests())-1].System, "work in work") {
			t.Errorf("it works in %q", h.place.Root)
		}
		if v := h.view(); v.Session.Failed != nil {
			t.Errorf("what was refused is a failure of the session: %v", v.Session.Failed)
		}
		if _, err := h.LookAtCopy(t.Context(), h.id); !errors.Is(err, agentsapi.ErrInvalid) {
			t.Errorf("there still is a copy: %v", err)
		}
	})
}

func TestACopyThatCannotBeMadeTakesNoPrompt(t *testing.T) {
	for name, tc := range map[string]struct {
		do   func(h *harness)
		from string
		want string
	}{
		"no repository": {func(*harness) {}, "", "not a git repository"},
		"no branch":     {func(h *harness) { h.repository() }, "gone", "no branch gone"},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
				tc.do(h)
				if err := h.inCopy(tc.from); err != nil {
					t.Fatal(err)
				}
				if _, err := h.Prompt(t.Context(), agentsapi.Prompt{Session: h.id, Text: "go"}); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("it says %v, want %s", err, tc.want)
				}
				if v := h.view(); len(v.Messages) > 0 || v.Turn != nil || v.Session.Worktree != nil {
					t.Errorf("there is %+v", v)
				}
				if _, err := h.ChangeSession(t.Context(), agentsapi.ChangeSession{Session: h.id, Place: &agentsapi.Place{}}); err != nil {
					t.Fatal(err)
				}
				if h.ask("go"); h.view().Session.Worktree != nil {
					t.Error("in the project it works in a copy")
				}
			})
		})
	}
}

func TestGoingBackInACopyLeavesTheProject(t *testing.T) {
	copying(t, func(t *testing.T, h *harness) {
		h.ask("one")
		root := h.copyRoot()
		first := h.view().Messages[0].ID
		if err := os.WriteFile(filepath.Join(root, "x"), []byte("1"), 0o600); err != nil {
			t.Fatal(err)
		}
		h.put(map[string]string{"y": "1"})
		before := h.files()
		delete(before, filepath.Join(".worktrees", "copy-1", "x"))
		if done := h.rewind(first, agentsapi.RestoreBoth); done.Changed != 1 {
			t.Errorf("it changed %d files", done.Changed)
		}
		if got := h.files(); !maps.Equal(got, before) {
			t.Errorf("there are %v, want %v", got, before)
		}
	})
}

func TestACopyOutlivesItsSessionOnlyWithWork(t *testing.T) {
	for name, works := range map[string]bool{"with work": true, "without": false} {
		t.Run(name, func(t *testing.T) {
			copying(t, func(t *testing.T, h *harness) {
				h.ask("one")
				root := h.copyRoot()
				if works {
					if err := os.WriteFile(filepath.Join(root, "x"), []byte("1"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := h.DeleteSession(t.Context(), h.id); err != nil {
					t.Fatal(err)
				}
				h.turns.Wait()
				if _, err := os.Stat(root); err != nil {
					t.Errorf("the copy goes before the session is gone for good: %v", err)
				}
				time.Sleep(agentsapi.KeptDeleted)
				h.expireLater()
				h.turns.Wait()
				if _, err := os.Stat(root); (err == nil) != works {
					t.Errorf("then it is %v", err)
				}
			})
		})
	}
}

package session

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/desktop/config"
)

func (h *harness) brings() agentsapi.Brings {
	h.t.Helper()
	b, err := h.Brings(h.t.Context(), h.view().Session.Workspace)
	if err != nil {
		h.t.Fatal(err)
	}
	return b
}

// What the user reviewed runs unasked, until it changes.
func TestAReviewedProjectIsTrustedAsItWasShown(t *testing.T) {
	m := modeltest.Func(sayOK)
	with(t, m, []tool.Tool{echo()}, func(t *testing.T, h *harness) {
		in, ran := h.view().Session.Workspace, filepath.Join(h.dir, "ran")
		script := func(more string) {
			h.projectsHooks(map[config.AgentHookEvent]string{config.AgentHookStop: "echo >> " + ran + more})
		}
		runs := func(when string, want int) {
			t.Helper()
			h.ask("go")
			if got, _ := os.ReadFile(ran); len(got) != want {
				t.Errorf("%s the hook ran %d times, want %d", when, len(got), want)
			}
		}
		script("")
		shown := h.brings()
		if len(shown.Things) != 1 || shown.Trusted || shown.Things[0].Trusted || shown.Things[0].Kind != agentsapi.BroughtHook {
			t.Fatalf("a project nobody trusts brings %+v", shown)
		}
		runs("without trust", 0)
		script("; true")
		trust := agentsapi.TrustWorkspace{Workspace: in, Trusted: true, Reviewed: shown.Digest}
		if _, err := h.TrustWorkspace(t.Context(), trust); !errors.Is(err, agentsapi.ErrInvalid) || h.brings().Trusted {
			t.Fatalf("trusted as something else: %v", err)
		}
		trust.Reviewed = h.brings().Digest
		if w, err := h.TrustWorkspace(t.Context(), trust); err != nil || !w.Trusted {
			t.Fatalf("trust it: %+v, %v", w, err)
		}
		if now := h.brings(); !now.Trusted || !now.Things[0].Trusted {
			t.Errorf("trusted it brings %+v", now)
		}
		runs("once trusted", 1)
		script("; false")
		if now := h.brings(); !now.Trusted || now.Things[0].Trusted {
			t.Errorf("changed it brings %+v", now)
		}
		if _, err := h.TrustWorkspace(t.Context(), agentsapi.TrustWorkspace{Workspace: in}); err != nil {
			t.Fatal(err)
		}
		runs("no longer trusted", 1)
	})
}

func TestAProjectThatChangesIsToldOf(t *testing.T) {
	calls := modeltest.New(
		modeltest.Use(use("a", "compile", "")), modeltest.Say("ok"),
		modeltest.Use(use("b", "compile", "")), modeltest.Say("ok"),
	)
	with(t, calls, []tool.Tool{does("compile", true, 1, func(string) run { return says("ok") })}, func(t *testing.T, h *harness) {
		h.start()
		in := h.view().Session.Workspace
		var told []bool
		go func() {
			_ = h.Follow(t.Context(), agentsapi.Follow{Topic: agentsapi.AllSessions}, func(e agentsapi.Event) error {
				if w, ok := e.What.(agentsapi.WorkspaceChanged); ok {
					if w.Workspace.ID != in || w.Workspace.Root == "" || e.Session != "" {
						t.Errorf("told of %+v", e)
					}
					told = append(told, w.Workspace.Trusted)
				}
				return nil
			})
		}()
		synctest.Wait()
		trusts := func(id agentsapi.WorkspaceID, trusted bool) error {
			_, err := h.TrustWorkspace(t.Context(), agentsapi.TrustWorkspace{Workspace: id, Trusted: trusted})
			return err
		}
		withdraws := func(id agentsapi.WorkspaceID) error {
			_, err := h.WithdrawAllowance(t.Context(), agentsapi.WithdrawAllowance{Workspace: id, Allowance: "x"})
			return err
		}
		answers := func(d agentsapi.Decision) func() error {
			return func() error {
				h.follow("go", func(agentsapi.Approval) agentsapi.Decision { return d })
				return nil
			}
		}
		for _, step := range []struct {
			name string
			do   func() error
			want []bool
			fail bool
		}{
			{"trust", func() error { return trusts(in, true) }, []bool{true}, false},
			{"allowed once", answers(agentsapi.AllowOnce), nil, false},
			{"allowed always", answers(agentsapi.AllowAlways), []bool{true}, false},
			{"no longer trusted", func() error { return trusts(in, false) }, []bool{false}, false},
			{"taken back", func() error { return withdraws(in) }, []bool{false}, false},
			{"trust in no project", func() error { return trusts("none", true) }, nil, true},
			{"taken back in no project", func() error { return withdraws("none") }, nil, true},
		} {
			told = nil
			err := step.do()
			synctest.Wait()
			if (err != nil) != step.fail || !slices.Equal(told, step.want) {
				t.Errorf("%s: told %v, %v, want %v", step.name, told, err, step.want)
			}
		}
	})
}

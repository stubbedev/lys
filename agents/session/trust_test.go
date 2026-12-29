package session

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/hook"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/agents/tool"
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
			h.scripted(projectsHooks, map[hook.Event]string{hook.Stop: "echo >> " + ran + more})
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

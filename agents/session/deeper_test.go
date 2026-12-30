package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
)

func TestInstructionsOfAFolderAreToldOnceItIsTouched(t *testing.T) {
	var root string
	opens := fake{tool.Spec{Name: "open", Parallel: true, Repeatable: true}, func(_ context.Context, args string) (tool.Plan, error) {
		return tool.Plan{Claims: []tool.Claim{{Effect: op.Read, Files: op.Files{Reads: []string{filepath.Join(root, "sub", "x")}}}}, Run: says(args)}, nil
	}}
	opened := func(id string) modeltest.Answer { return modeltest.Use(use(id, "open", "")) }
	m := modeltest.New(opened("a"), opened("b"), modeltest.Say("one"), opened("c"), modeltest.Say("two"))
	with(t, m, []tool.Tool{opens}, func(t *testing.T, h *harness) {
		root = filepath.Join(h.dir, "work")
		instructions := filepath.Join(root, "sub", "AGENTS.md")
		if err := os.MkdirAll(filepath.Dir(instructions), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(instructions, []byte("mind the gap"), 0o600); err != nil {
			t.Fatal(err)
		}
		told := func() (count int) {
			messages, err := h.Service.deps.Store.History(t.Context(), h.id)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range messages {
				for _, p := range m.Parts {
					if text, ok := p.(agentsapi.Text); ok && text.Instructions == instructions {
						count++
					}
				}
			}
			return count
		}
		h.ask("look twice")
		if n := told(); n != 1 {
			t.Errorf("told %d times", n)
		}
		if _, err := h.Compact(t.Context(), agentsapi.Compact{Session: h.id}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if n := told(); n != 0 {
			t.Errorf("the summary leaves %d", n)
		}
		h.ask("look again")
		if n := told(); n != 1 {
			t.Errorf("told %d times after the summary", n)
		}
	})
}

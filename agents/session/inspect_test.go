package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
)

func (h *harness) record(command, output string, exit int) error {
	h.t.Helper()
	_, err := h.RecordCommand(h.t.Context(), agentsapi.RanCommand{Session: h.start(), Command: command, Output: output, Exit: exit})
	return err
}

// sent is what the user said in the last request, one text a line.
func (h *harness) sent() string {
	h.t.Helper()
	all := h.model.Requests()
	var out []string
	for _, m := range all[len(all)-1].Messages {
		for _, p := range m.Parts {
			if text, ok := p.(agentsapi.Text); ok {
				out = append(out, text.Text)
			}
		}
	}
	return strings.Join(out, "\n")
}

func TestACommandOfTheUserIsKnownAtTheNextPrompt(t *testing.T) {
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		if err := h.record("make", "\x1b[31mno rule\x1b[0m\n", 2); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if v := h.view(); v.Turn != nil || len(h.model.Requests()) > 0 || len(v.Messages) != 1 || v.Messages[0].Kind != agentsapi.KindCommand ||
			v.Messages[0].Parts[0] != (agentsapi.Ran{Command: "make", Output: "no rule\n", Exit: 2}) {
			t.Fatalf("it is kept as %+v", v)
		}
		h.ask("why?")
		if got := h.sent(); !strings.Contains(got, "$ make\nno rule\n[It ended with the exit status 2.]\nwhy?") {
			t.Errorf("the model is sent %q", got)
		}
	})
}

func TestACommandIsRecordedOnlyWhereItCanBe(t *testing.T) {
	m := plays(map[string][]modeltest.Answer{
		"go": {modeltest.Use(agent("a", "work", "")), modeltest.Use(use("s", "slow", ""))}, "work": {modeltest.Say("ok")},
	})
	leading(t, m, []tool.Tool{slow("slow")}, func(t *testing.T, h *harness) {
		h.start()
		if err := h.record(" \n", "", 0); !errors.Is(err, agentsapi.ErrInvalid) {
			t.Errorf("no command gives %v", err)
		}
		run := h.prompt("go")
		time.Sleep(time.Second)
		if err := h.record("ls", "", 0); !errors.Is(err, agentsapi.ErrBusy) {
			t.Errorf("while a turn runs it gives %v", err)
		}
		for id, want := range map[agentsapi.SessionID]error{h.agents(h.id)[0].ID: agentsapi.ErrInvalid, "gone": agentsapi.ErrNotFound} {
			if _, err := h.RecordCommand(t.Context(), agentsapi.RanCommand{Session: id, Command: "ls"}); !errors.Is(err, want) {
				t.Errorf("in %s it gives %v", id, err)
			}
		}
		if _, err := h.Cancel(t.Context(), h.id); err != nil {
			t.Fatal(err)
		}
		h.outcome(run)
		if slices.ContainsFunc(h.view().Messages, func(m agentsapi.Message) bool { return m.Kind == agentsapi.KindCommand }) {
			t.Error("a command that was refused is kept")
		}
	})
}

func TestACommandGoesWithTheConversation(t *testing.T) {
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		h.ask("one")
		h.ask("two")
		if err := h.record("ls", "a.go", 0); err != nil {
			t.Fatal(err)
		}
		second := h.view().Messages[2].ID
		undo := h.rewind(second, agentsapi.RestoreConversation).Undo
		h.shows("prompt:one | answer:ok")
		if _, err := h.undo(undo); err != nil {
			t.Fatal(err)
		}
		h.shows("prompt:one | answer:ok | prompt:two | answer:ok | command:$ls")
		undo = h.rewind(second, agentsapi.RestoreConversation).Undo
		if err := h.record("pwd", "/", 0); err != nil {
			t.Fatal(err)
		}
		if _, err := h.undo(undo); !errors.Is(err, agentsapi.ErrNotFound) || h.view().Session.Undo != 0 {
			t.Errorf("a rewind that the session went on after gives %v", err)
		}
		h.shows("prompt:one | answer:ok | command:$pwd")
		if _, err := h.Compact(t.Context(), agentsapi.Compact{Session: h.id}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		asked := h.small.Requests()
		if got := asked[len(asked)-1].Messages[0].Parts[0].(agentsapi.Text).Text; !strings.Contains(got, "$ pwd\n/\n[It ended with") {
			t.Errorf("it is summed up from %q", got)
		}
	})
}

func TestAnOldCommandIsShortened(t *testing.T) {
	old := store.Message{ID: 1, Kind: agentsapi.KindCommand, Parts: agentsapi.Parts{agentsapi.Ran{Command: "make", Output: strings.Repeat("x", longResult+1)}}}
	for before, want := range map[agentsapi.MessageID]string{1: strings.Repeat("x", longResult+1), 2: "[This output, 301 bytes, is no longer shown.]"} {
		got := ageing{results: 9, said: before}.of(old).Parts[0].(agentsapi.Ran)
		if got.Command != "make" || got.Output != want {
			t.Errorf("before %d it is %+v", before, got)
		}
	}
}

func TestTheHistoryIsOfTheWorkspaceAsked(t *testing.T) {
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		h.ask("go")
		if err := h.record("ls", "", 0); err != nil {
			t.Fatal(err)
		}
		w := h.view().Session.Workspace
		if got, err := h.PromptHistory(t.Context(), agentsapi.HistoryOf{Workspace: w, Session: h.id}); err != nil || !slices.Equal(got, []agentsapi.PastPrompt{{Text: "ls", Command: true}, {Text: "go"}}) {
			t.Errorf("the user said %+v, %v", got, err)
		}
		other, err := h.OpenWorkspace(t.Context(), agentsapi.OpenWorkspace{Root: h.dir})
		if err != nil {
			t.Fatal(err)
		}
		for name, tc := range map[string]struct {
			req  agentsapi.HistoryOf
			want error
		}{
			"no workspace": {agentsapi.HistoryOf{Workspace: "gone"}, agentsapi.ErrNotFound}, "no session": {agentsapi.HistoryOf{Workspace: w, Session: "gone"}, agentsapi.ErrNotFound},
			"another workspace": {agentsapi.HistoryOf{Workspace: other.ID, Session: h.id}, agentsapi.ErrInvalid},
		} {
			if got, err := h.PromptHistory(t.Context(), tc.req); !errors.Is(err, tc.want) {
				t.Errorf("%s gives %+v, %v", name, got, err)
			}
		}
	})
}

func TestTheFilesOfASessionAreThoseItsToolsChanged(t *testing.T) {
	edits := does("edit", false, 0, func(string) run {
		return func(context.Context, func(string)) (tool.Output, error) {
			return tool.Output{Detail: agentsapi.Detail{Path: "/work/a.go", Added: 2, Removed: 1}}, nil
		}
	})
	m := plays(map[string][]modeltest.Answer{
		"go": {modeltest.Use(use("e", "edit", ""), agent("a", "work", "")), modeltest.Say("ok")}, "work": {modeltest.Use(use("e", "edit", "")), modeltest.Say("ok")},
	})
	leading(t, m, []tool.Tool{edits}, func(t *testing.T, h *harness) {
		h.ask("go")
		if got, err := h.ChangedFiles(t.Context(), h.id); err != nil || !slices.Equal(got, []agentsapi.ChangedFile{{Path: "/work/a.go", Added: 4, Removed: 2}}) {
			t.Errorf("it changed %+v, %v", got, err)
		}
		if _, err := h.ChangedFiles(t.Context(), "gone"); !errors.Is(err, agentsapi.ErrNotFound) {
			t.Errorf("one that is not there gives %v", err)
		}
	})
}

func TestTheKindsOfAProjectAreListedOnceItIsTrusted(t *testing.T) {
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		h.kind("mine", "---\ndescription: Mends\n---\n")
		h.kind("broken", "---\n---\n")
		dir := filepath.Join(h.dir, "work/.agents/agents")
		if err := errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(filepath.Join(dir, "theirs.md"), []byte("---\ndescription: Theirs\n---\n"), 0o600)); err != nil {
			t.Fatal(err)
		}
		h.start()
		w := h.view().Session.Workspace
		names := func() string {
			t.Helper()
			all, err := h.AgentKinds(t.Context(), w)
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, k := range all {
				if (k.Name == "broken") != (k.Problem != "") || (k.Path == "") != (k.Name == "general" || k.Name == "explore") {
					t.Errorf("there is %+v", k)
				}
				out = append(out, k.Name)
			}
			return strings.Join(out, " ")
		}
		if got := names(); got != "broken explore general mine" {
			t.Errorf("of a project nobody trusts there are %s", got)
		}
		if _, err := h.TrustWorkspace(t.Context(), agentsapi.TrustWorkspace{Workspace: w, Trusted: true}); err != nil {
			t.Fatal(err)
		}
		if got := names(); got != "broken explore general mine theirs" {
			t.Errorf("of a trusted one there are %s", got)
		}
		if _, err := h.AgentKinds(t.Context(), "gone"); !errors.Is(err, agentsapi.ErrNotFound) {
			t.Errorf("of no project there is %v", err)
		}
	})
}

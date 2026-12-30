package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/hook"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/config/configtest"
)

// hooks sets the hooks of the user: for each event a script of the shell.
func (h *harness) hooks(scripts map[config.AgentHookEvent]string) {
	h.t.Helper()
	var all []string
	for event, script := range scripts {
		all = append(all, fmt.Sprintf(`{event: %s, name: h, command: [/bin/sh, -c, %q]}`, event, script))
	}
	h.settings.Store(configtest.Main(h.t, "agents: {hooks: ["+strings.Join(all, ", ")+"]}"))
}

// projectsHooks writes the hooks of the project, as hooks does the user's.
func (h *harness) projectsHooks(scripts map[config.AgentHookEvent]string) {
	h.t.Helper()
	var all []string
	for event, script := range scripts {
		all = append(all, fmt.Sprintf(`%q: [{"name": "h", "command": ["/bin/sh", "-c", %q]}]`, event, script))
	}
	path := filepath.Join(h.dir, "work/.agents/hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"hooks": {`+strings.Join(all, ",")+`}}`), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func TestAHookRefusesACallBeforeAnybodyIsAsked(t *testing.T) {
	ran := 0
	acts := does("act", false, 1, func(string) run { ran++; return says("acted") })
	m := modeltest.New(modeltest.Use(use("a", "act", `{"n":1}`)), modeltest.Say("ok"))
	with(t, m, []tool.Tool{acts}, func(t *testing.T, h *harness) {
		h.hooks(map[config.AgentHookEvent]string{config.AgentHookPreToolUse: `grep -q '"n":1' && { echo not today >&2; exit 2; }`})
		h.ask("go")
		h.shows("prompt:go | answer:+a | results:a=denied | answer:ok")
		r := h.view().Messages[2].Parts[0].(agentsapi.Result)
		if r.Text != "This did not run: the hook h: not today" || len(r.Detail.Hooks) != 1 || r.Detail.Hooks[0].Outcome != agentsapi.HookRefused {
			t.Errorf("the call gave %+v", r)
		}
	})
}

func TestAHookThatAllowsStillLeavesTheQuestion(t *testing.T) {
	acts := does("act", false, 1, func(string) run { return says("acted") })
	m := modeltest.New(modeltest.Use(use("a", "act", "")), modeltest.Say("ok"))
	with(t, m, []tool.Tool{acts}, func(t *testing.T, h *harness) {
		h.hooks(map[config.AgentHookEvent]string{
			config.AgentHookPreToolUse:  `echo '{"decision":"allow","context":"mind the gap"}'`,
			config.AgentHookPostToolUse: `grep -q '"content":"acted"' && { echo that was bad >&2; exit 2; }`,
		})
		run := h.prompt("go")
		synctest.Wait()
		v := h.view()
		if len(v.Approvals) != 1 {
			t.Fatalf("the user is asked %+v", v.Approvals)
		}
		if _, err := h.AnswerApproval(t.Context(), agentsapi.AnswerApproval{Session: h.id, Ask: v.Approvals[0].ID, Decision: agentsapi.AllowOnce}); err != nil {
			t.Fatal(err)
		}
		h.outcome(run)
		r := h.view().Messages[2].Parts[0].(agentsapi.Result)
		if r.Status != agentsapi.StatusOK || r.Text != "acted\n\nThe hook h says: mind the gap\n\nThe hook h: that was bad" || len(r.Detail.Hooks) != 2 {
			t.Errorf("the call gave %+v", r)
		}
	})
}

func TestHooksBesidePrompts(t *testing.T) {
	m := modeltest.Func(func(_ int, r model.Request) modeltest.Answer {
		last := r.Messages[len(r.Messages)-1]
		return modeltest.Say(strconv.Itoa(len(last.Parts[0].(agentsapi.Text).Text)))
	})
	with(t, m, nil, func(t *testing.T, h *harness) {
		h.hooks(map[config.AgentHookEvent]string{
			config.AgentHookSessionStart:     `echo '{"context":"welcome"}'`,
			config.AgentHookUserPromptSubmit: `in=$(cat); case $in in *bad*) echo mind your words >&2; exit 2;; *stop*) exit 49;; *) echo '{"context":"noted"}';; esac`,
		})
		if o := h.ask("good"); o.Error != nil || len(o.Hooks) != 2 {
			t.Errorf("a prompt ends as %+v", o)
		}
		const first = "note:The hook h says: welcome\n\nThe hook h says: noted | prompt:good | answer:4"
		h.shows(first)
		if o := h.ask("bad"); !errors.Is(o.Error, &agentsapi.Error{Code: agentsapi.CodeHook}) || !strings.Contains(o.Error.Message, "mind your words") {
			t.Errorf("one that is refused ends as %+v", o)
		}
		if o := h.ask("stop"); !errors.Is(o.Error, &agentsapi.Error{Code: agentsapi.CodeHook}) {
			t.Errorf("one that is halted ends as %+v", o)
		}
		h.shows(first)
		if v := h.view(); len(v.Queue) > 0 {
			t.Errorf("there wait %+v", v.Queue)
		}
	})
}

func TestAHookHasTheModelGoOnButNotForever(t *testing.T) {
	m := modeltest.Func(sayOK)
	with(t, m, nil, func(t *testing.T, h *harness) {
		h.hooks(map[config.AgentHookEvent]string{config.AgentHookStop: `echo the tests fail >&2; exit 2`})
		o := h.ask("go")
		if o.Error != nil || len(m.Requests()) != 1+maxHeldBack || len(o.Hooks) != 1+maxHeldBack {
			t.Errorf("it asked the model %d times and ended as %+v", len(m.Requests()), o)
		}
		if got := h.view().Messages[2].Text(); got != "You are not done. The hook h: the tests fail" {
			t.Errorf("the model is told %q", got)
		}
	})
}

func TestAHookEndsTheTurnAfterACall(t *testing.T) {
	m := modeltest.New(modeltest.Use(use("a", "echo", "1"), use("b", "echo", "2")))
	with(t, m, []tool.Tool{echo()}, func(t *testing.T, h *harness) {
		h.hooks(map[config.AgentHookEvent]string{config.AgentHookPostToolUse: `exit 49`})
		if o := h.ask("go"); o.Error == nil || o.Error.Code != agentsapi.CodeHook {
			t.Errorf("it ends as %+v", o)
		}
		if got := shown(h.view().Messages); !strings.Contains(got, "a=ok") || !strings.Contains(got, "b=ok") {
			t.Errorf("it shows %s", got)
		}
	})
}

func TestTheHooksOfAProjectAreAskedAboutOnce(t *testing.T) {
	for _, allowed := range []bool{true, false} {
		m := modeltest.Func(func(n int, _ model.Request) modeltest.Answer {
			if n%2 == 0 {
				return modeltest.Use(use(fmt.Sprint("a", n), "echo", ""), use(fmt.Sprint("b", n), "echo", "2"))
			}
			return modeltest.Say("ok")
		})
		with(t, m, []tool.Tool{echo()}, func(t *testing.T, h *harness) {
			h.projectsHooks(map[config.AgentHookEvent]string{config.AgentHookPreToolUse: "exit 2"})
			h.ask("without trust")
			if _, err := h.TrustWorkspace(t.Context(), agentsapi.TrustWorkspace{Workspace: h.view().Session.Workspace, Trusted: true}); err != nil {
				t.Fatal(err)
			}
			run := h.prompt("with trust")
			synctest.Wait()
			v := h.view()
			if len(v.Approvals) != 1 || v.Approvals[0].Tool != hook.Tool || !strings.Contains(v.Approvals[0].Action, "PreToolUse: /bin/sh") {
				t.Fatalf("the user is asked %+v", v.Approvals)
			}
			decision, want := agentsapi.Deny, agentsapi.StatusOK
			if allowed {
				decision, want = agentsapi.AllowOnce, agentsapi.StatusDenied
			}
			if _, err := h.AnswerApproval(t.Context(), agentsapi.AnswerApproval{Session: h.id, Ask: v.Approvals[0].ID, Decision: decision}); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
			if allowed {
				for _, a := range h.view().Approvals {
					if _, err := h.AnswerApproval(t.Context(), agentsapi.AnswerApproval{Session: h.id, Ask: a.ID, Decision: decision}); err != nil {
						t.Fatal(err)
					}
				}
			} else if left := h.view().Approvals; len(left) > 0 {
				t.Errorf("the user is asked again: %+v", left)
			}
			h.outcome(run)
			for _, p := range h.view().Messages[6].Parts {
				if r := p.(agentsapi.Result); r.Status != want {
					t.Errorf("allowed %v, a call gave %+v", allowed, r)
				}
			}
			if h.view().Messages[2].Parts[0].(agentsapi.Result).Status != agentsapi.StatusOK {
				t.Error("a hook of a project nobody trusted ran")
			}
		})
	}
}

func TestAHookThatFailsRefusesOnlyWhatItGuards(t *testing.T) {
	calls := func(n int, _ model.Request) modeltest.Answer {
		if n%2 == 0 {
			return modeltest.Use(use(fmt.Sprint("a", n), "echo", "1"))
		}
		return modeltest.Say("ok")
	}
	with(t, modeltest.Func(calls), []tool.Tool{echo()}, func(t *testing.T, h *harness) {
		result := func() agentsapi.Result {
			t.Helper()
			messages := h.view().Messages
			return messages[len(messages)-2].Parts[0].(agentsapi.Result)
		}
		const names = config.AgentHooksPath + " names it, and it gave no answer: it ended with status 1"
		h.hooks(map[config.AgentHookEvent]string{config.AgentHookPreToolUse: "exit 1"})
		h.ask("one")
		if r := result(); r.Status != agentsapi.StatusDenied || !strings.Contains(r.Text, "the hook h: "+names) || len(r.Detail.Hooks) != 1 || !strings.HasPrefix(r.Detail.Hooks[0].Text, names) {
			t.Errorf("before a call it gives %+v", r)
		}
		h.hooks(map[config.AgentHookEvent]string{config.AgentHookPostToolUse: "exit 1"})
		h.ask("two")
		if r := result(); r.Status != agentsapi.StatusOK || r.Text != "echo 1" || len(r.Detail.Hooks) != 1 || r.Detail.Hooks[0].Outcome != agentsapi.HookFailed {
			t.Errorf("after a call it gives %+v", r)
		}
		h.hooks(map[config.AgentHookEvent]string{config.AgentHookUserPromptSubmit: "exit 1"})
		if o := h.ask("three"); o.Error == nil || o.Error.Code != agentsapi.CodeHook || !strings.Contains(o.Error.Message, names) || len(o.Hooks) != 1 {
			t.Errorf("before a prompt it gives %+v", o)
		}
		h.hooks(nil)
		h.ask("four")
		if r := result(); r.Status != agentsapi.StatusOK {
			t.Errorf("once it is gone the call gives %+v", r)
		}
	})
}

func TestHooksThatCannotBeReadEndTheTurn(t *testing.T) {
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		h.hooks(map[config.AgentHookEvent]string{"Never": ""})
		if o := h.ask("go"); o.Error == nil || !strings.Contains(o.Error.Message, "read your hooks") {
			t.Errorf("it ends as %+v", o)
		}
	})
}

func TestHooksAroundASummary(t *testing.T) {
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		h.ask("one")
		compact := func(want agentsapi.Code) {
			t.Helper()
			if _, err := h.Compact(t.Context(), agentsapi.Compact{Session: h.id}); err != nil {
				t.Fatal(err)
			}
			outcomes := func() []agentsapi.Outcome { return h.view().Outcomes }
			for before := len(outcomes()); h.view().Turn != nil && len(outcomes()) == before; {
				synctest.Wait()
			}
			all := outcomes()
			if last := all[len(all)-1]; (last.Error != nil) != (want != "") || last.Error != nil && last.Error.Code != want {
				t.Errorf("it ends as %+v", last)
			}
		}
		h.hooks(map[config.AgentHookEvent]string{config.AgentHookPreCompact: `grep -q '"trigger":"manual"' && exit 2`})
		compact(agentsapi.CodeHook)
		h.hooks(map[config.AgentHookEvent]string{config.AgentHookPostCompact: `echo '{"context":"read it anew"}'`})
		compact("")
		h.ask("two")
		h.shows("prompt:one | answer:ok | summary:in short | note:The hook h says: read it anew | prompt:two | answer:ok")
	})
}

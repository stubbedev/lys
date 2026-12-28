package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

func operations() []Group { return NounGroups(ops.Nouns(dial.New()), os.Getenv) }

func foreign(tool, args string) Foreign {
	return Foreign{Tool: tool, Args: json.RawMessage(args), Effect: op.Write}
}

func TestACallThatAnotherProgramMakesIsJudgedByTheRules(t *testing.T) {
	unread := confirming()
	unread.Unread = errors.New("no yaml")
	denied := func(change func(*Settings)) Settings {
		settings := confirming()
		change(&settings)
		return settings
	}
	for name, tc := range map[string]struct {
		tool, args string
		settings   Settings
		refused    string
		asked      bool
		says       string
	}{
		"a tool of its own":                   {tool: "bash", args: `{"command":"ls"}`, settings: confirming()},
		"a tool of its own with a rule":       {tool: "bash", args: `{"command":"ls"}`, settings: confirming("bash"), asked: true, says: `bash {"command":"ls"}`},
		"a rule for no tool":                  {tool: "bash", args: `{}`, settings: confirming("files.write"), asked: true, says: `"files.write"`},
		"a denied tool that is gone":          {tool: "bash", args: `{}`, settings: denied(func(s *Settings) { s.Deny.Tools = []string{"files.write"} }), asked: true, says: `"files.write"`},
		"rules that cannot be read":           {tool: "bash", args: `{}`, settings: unread, asked: true, says: "no yaml"},
		"a denied tool":                       {tool: "app_start", args: `{"app":"foot"}`, settings: denied(func(s *Settings) { s.Deny.Tools = []string{"app_start"} }), refused: "denied by policy"},
		"a tool of a denied group":            {tool: "app_start", args: `{"app":"foot"}`, settings: denied(func(s *Settings) { s.Deny.Groups = []string{"app"} }), refused: "denied by policy"},
		"a denied file":                       {tool: "file_read", args: `{"location":"/srv/taxes/a"}`, settings: denied(func(s *Settings) { s.Files.Paths.Deny = []string{"/srv/taxes"} }), refused: "unknown path: /srv/taxes/a"},
		"another file":                        {tool: "file_read", args: `{"location":"/srv/a"}`, settings: denied(func(s *Settings) { s.Files.Paths.Deny = []string{"/srv/taxes"} })},
		"a destructive tool":                  {tool: "app_run", args: `{"command":["ls"]}`, settings: confirming(), asked: true, says: "app_run"},
		"the policy itself":                   {tool: "config_set", args: `{"path":"mcp.confirm","value":"[]"}`, settings: confirming(), asked: true, says: "mcp.confirm"},
		"the name of a tool here":             {tool: "file_read", args: `{"file_path":"/tmp/a"}`, settings: confirming(), asked: true, says: `{"file_path":"/tmp/a"}`},
		"a call that amounts to another":      {tool: rowTool, args: `{"row":"system/system:shutdown"}`, settings: confirming(), asked: true},
		"one that amounts to a denied one":    {tool: rowTool, args: `{"row":"system/system:shutdown"}`, settings: denied(func(s *Settings) { s.Deny.Tools = []string{"session_shutdown"} }), refused: "unknown launcher row: system/system:shutdown"},
		"control characters are not repeated": {tool: "bash", args: "{\"a\":\"\u202e\"}", settings: confirming("bash"), asked: true, says: "bash {"},
	} {
		for decision, allows := range map[dialogqueueipc.Decision]bool{dialogqueueipc.AllowOnce: true, dialogqueueipc.Deny: false} {
			confirmer := &fakeConfirmer{decision: decision}
			audit := NewAuditLog()
			ctx := WithPolicy(t.Context(), Policy{Settings: tc.settings, Audit: audit})
			got, failure := NewRegistry(operations(), tc.settings, confirmer, nil).Judge(ctx, foreign(tc.tool, tc.args))
			if (confirmer.calls > 0) != tc.asked || !strings.Contains(confirmer.act, tc.says) || strings.ContainsRune(confirmer.act, '\u202e') {
				t.Errorf("%s asked %d times: %q", name, confirmer.calls, confirmer.act)
			}
			if want := tc.refused == "" && (allows || !tc.asked); (failure == nil) != want || (got != dialogqueueipc.Deny) != want {
				t.Errorf("%s, answered %s: %s, %v", name, decision, got, failure)
			}
			if tc.refused != "" && (failure == nil || failure.Error() != tc.refused) {
				t.Errorf("%s is refused with %v, want %s", name, failure, tc.refused)
			}
			if len(audit.Entries()) == 0 {
				t.Errorf("%s left no trace in the audit log", name)
			}
		}
	}
}

func TestEveryDestructiveOperationThatAnotherProgramMakesAsks(t *testing.T) {
	groups := operations()
	for _, tool := range toolsOf(groups) {
		confirmer := &fakeConfirmer{decision: dialogqueueipc.Deny}
		if _, failure := NewRegistry(groups, confirming(), confirmer, nil).Judge(t.Context(), foreign(tool.Name, "{}")); tool.Effect == op.Destructive && (failure == nil || confirmer.calls != 1) {
			t.Errorf("%s asked %d times: %v", tool.Name, confirmer.calls, failure)
		}
	}
}

func TestAJudgedCallIsRememberedForItsChatAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		tool, args string
		asked      []int
	}{
		"a tool of its own":       {"bash", `{"command":"ls"}`, []int{1, 1, 2}},
		"the name of a tool here": {"file_read", `{"file_path":"/tmp/a"}`, []int{1, 2, 3}},
	} {
		confirmer := &fakeConfirmer{decision: dialogqueueipc.AllowChat}
		settings := confirming("bash")
		reg, chats := NewRegistry(operations(), settings, confirmer, nil), NewChatScopes()
		var asked []int
		for _, chat := range []string{"one", "one", "another"} {
			if _, failure := reg.Judge(WithPolicy(t.Context(), Policy{Settings: settings, Chat: chats.For(chat)}), foreign(tc.tool, tc.args)); failure != nil {
				t.Errorf("%s: %v", name, failure)
			}
			asked = append(asked, confirmer.calls)
		}
		if !slices.Equal(asked, tc.asked) {
			t.Errorf("%s asked %d times, want %d", name, asked, tc.asked)
		}
	}
}

func TestWhyAJudgedCallCouldNotBeAsked(t *testing.T) {
	expired, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	for name, tc := range map[string]struct {
		ctx       context.Context
		confirmer Confirmer
		outcome   Outcome
		is        error
	}{
		"no shell":        {t.Context(), nil, OutcomeDenied, ErrUnconfirmed},
		"a broken dialog": {t.Context(), &fakeConfirmer{err: errors.New("gone")}, OutcomeDenied, ErrUnconfirmed},
		"no answer":       {expired, &fakeConfirmer{err: context.DeadlineExceeded}, OutcomeTimeout, context.DeadlineExceeded},
	} {
		decision, failure := NewRegistry(operations(), confirming("bash"), tc.confirmer, nil).Judge(tc.ctx, foreign("bash", "{}"))
		if decision != dialogqueueipc.Deny || failure == nil || failure.Outcome != tc.outcome || !errors.Is(failure, tc.is) {
			t.Errorf("%s: %s, %v", name, decision, failure)
		}
	}
}

func TestTheAuditOfAJudgedCallRepeatsWhatItsProgramAllows(t *testing.T) {
	for _, tc := range []struct {
		public Public
		want   Masked
	}{
		{Public{}, `{"command":"[redacted]","text":"[redacted]"}`},
		{Public{Arguments: []string{"command"}}, `{"command":"ls","text":"[redacted]"}`},
	} {
		audit, log := NewAuditLog(), &logged{}
		call := foreign("bash", `{"command":"ls","text":"`+canary+`"}`)
		call.Public = tc.public
		NewRegistry(operations(), confirming(), nil, log).Judge(WithPolicy(t.Context(), Policy{Settings: confirming(), Audit: audit}), call)
		if entries := audit.Entries(); len(entries) != 1 || entries[0].Args != tc.want {
			t.Errorf("the audit log has %+v, want %s", entries, tc.want)
		}
		if strings.Contains(repeated(t, log, audit), canary) {
			t.Errorf("a log repeats what is not public: %s", repeated(t, log, audit))
		}
	}
}

func TestAnOutdatedRuleIsLoggedOnceWhileItStays(t *testing.T) {
	log := &logged{}
	reg := NewRegistry(operations(), confirming("files.write"), nil, log)
	for _, rules := range [][]string{{"files.write"}, {"files.write"}, {}, {"files.write"}} {
		reg.SetSettings(confirming(rules...))
	}
	if len(log.lines) != 2 {
		t.Errorf("logged %q, want the rule when it came and when it came back", log.lines)
	}
}

func TestAResultAsTextAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		result Result
		want   string
	}{
		"text":              {Result{Text: "sent"}, "sent"},
		"data":              {Result{Data: json.RawMessage(`{"a":1}`)}, "{\n  \"a\": 1\n}"},
		"a note":            {Result{Text: "sent", Note: "smaller"}, "sent\nsmaller"},
		"a picture, a note": {Result{Blob: []byte{1}, Note: "smaller"}, "smaller"},
		"nothing":           {Result{}, ""},
		"too much":          {Result{Text: strings.Repeat("a", maxResultBytes+1)}, strings.Repeat("a", maxResultBytes) + truncatedMarker},
	} {
		if got, err := tc.result.Plain(); err != nil || got != tc.want {
			t.Errorf("%s: %d bytes, %v; want %d", name, len(got), err, len(tc.want))
		}
	}
	if _, err := (Result{Data: json.RawMessage("{")}).Plain(); err == nil {
		t.Error("broken data has no error")
	}
}

func TestWhatAProgramTellsOfItsCallIsHeeded(t *testing.T) {
	home := t.TempDir()
	getenv := func(name string) string { return map[string]string{"HOME": home}[name] }
	project := filepath.Join(home, "src", "a.go")
	denied := confirming()
	denied.Files.Paths.Deny = []string{"~/src"}
	for name, tc := range map[string]struct {
		call     Foreign
		settings Settings
		answer   dialogqueueipc.Decision
		// asked is after one call, and after a second in the same chat.
		asked   [2]int
		refused bool
		says    string
	}{
		"reading":                       {call: Foreign{Effect: op.Read, Files: op.Files{Reads: []string{project}}}, settings: confirming()},
		"writing in a project":          {call: Foreign{Effect: op.Write, Files: op.Files{Changes: []string{project}}}, settings: confirming()},
		"a declared risk":               {call: Foreign{Effect: op.Destructive}, settings: confirming(), answer: dialogqueueipc.AllowChat, asked: [2]int{1, 1}, says: "agent_edit {}"},
		"nothing declared":              {call: Foreign{Action: "do a thing"}, settings: confirming(), answer: dialogqueueipc.AllowChat, asked: [2]int{1, 1}, says: "do a thing"},
		"a call no name tells":          {call: Foreign{Effect: op.Read, EachTime: true}, settings: confirming(), answer: dialogqueueipc.AllowChat, asked: [2]int{1, 2}, says: "agent_edit {}"},
		"a folder with a file kept off": {call: Foreign{Effect: op.Read, Files: op.Files{Reads: []string{home}}}, settings: denied, refused: true},
		"a rule for the agents":         {call: Foreign{Effect: op.Read}, settings: confirming("agent_edit"), answer: dialogqueueipc.AllowOnce, asked: [2]int{1, 2}, says: "agent_edit"},
		"a rule for another of them":    {call: Foreign{Effect: op.Read}, settings: confirming("agent_shell_git")},
		"a start-up file":               {call: Foreign{Effect: op.Write, Files: op.Files{Changes: []string{filepath.Join(home, ".profile")}}}, settings: confirming(), answer: dialogqueueipc.AllowChat, asked: [2]int{1, 2}, says: "agent_edit"},
		"a file kept off":               {call: Foreign{Effect: op.Read, Files: op.Files{Reads: []string{project}}}, settings: denied, refused: true},
		"a change of a file kept off":   {call: Foreign{Effect: op.Write, Files: op.Files{Changes: []string{project}}}, settings: denied, refused: true},
	} {
		confirmer := &fakeConfirmer{decision: tc.answer}
		registry := NewRegistry(operations(), tc.settings, confirmer, nil)
		ctx := WithPolicy(t.Context(), Policy{Settings: tc.settings, Home: home, Chat: NewChatScopes().For("one")})
		tc.call.Tool, tc.call.Args, tc.call.Getenv = "agent_edit", json.RawMessage("{}"), getenv
		for i, asked := range tc.asked {
			_, failure := registry.Judge(ctx, tc.call)
			if (failure != nil) != tc.refused || confirmer.calls != asked || !strings.Contains(confirmer.act, tc.says) {
				t.Errorf("%s, call %d: asked %d times %q, %v", name, i+1, confirmer.calls, confirmer.act, failure)
			}
		}
	}
}

func TestAnAllowanceToChangeFilesIsForTheirFolder(t *testing.T) {
	home := t.TempDir()
	confirmer := &fakeConfirmer{decision: dialogqueueipc.AllowChat}
	registry := NewRegistry(operations(), confirming("agent_edit"), confirmer, nil)
	ctx := WithPolicy(t.Context(), Policy{Settings: confirming("agent_edit"), Home: home, Chat: NewChatScopes().For("one")})
	for i, tc := range []struct {
		path  string
		asked int
	}{{"src/a", 1}, {"src/b", 1}, {"src/deep/c", 1}, {"other/d", 2}} {
		if _, failure := registry.Judge(ctx, Foreign{
			Tool: "agent_edit", Args: json.RawMessage("{}"), Effect: op.Write, Files: op.Files{Changes: []string{filepath.Join(home, tc.path)}},
			Getenv: func(name string) string { return map[string]string{"HOME": home}[name] },
		}); failure != nil || confirmer.calls != tc.asked {
			t.Errorf("call %d for %s: asked %d times, %v", i, tc.path, confirmer.calls, failure)
		}
	}
}

// slow answers once it is let.
type slow struct{ answered chan struct{} }

func (s slow) Confirm(ctx context.Context, _, _ string) (dialogqueueipc.Decision, error) {
	select {
	case <-ctx.Done():
		return dialogqueueipc.Deny, ctx.Err()
	case <-s.answered:
		return dialogqueueipc.AllowOnce, nil
	}
}

func TestAQuestionWaitsAsLongAsItsProgramSays(t *testing.T) {
	for _, waits := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			confirmer := slow{make(chan struct{})}
			registry := NewRegistry(nil, confirming("agent_edit"), confirmer, nil)
			if waits {
				registry.WaitForAnswers()
			}
			time.AfterFunc(time.Hour, func() { close(confirmer.answered) })
			if _, failure := registry.Judge(t.Context(), foreign("agent_edit", "{}")); (failure == nil) != waits {
				t.Errorf("a question that waits %v ended with %v", waits, failure)
			}
		})
	}
}

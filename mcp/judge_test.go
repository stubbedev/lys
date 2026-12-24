package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

func operations() []Group { return NounGroups(ops.Nouns(dial.New()), os.Getenv) }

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
			got, failure := NewRegistry(operations(), tc.settings, confirmer, nil).Judge(ctx, tc.tool, json.RawMessage(tc.args), Public{})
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
		if _, failure := NewRegistry(groups, confirming(), confirmer, nil).Judge(t.Context(), tool.Name, json.RawMessage("{}"), Public{}); tool.Effect == op.Destructive && (failure == nil || confirmer.calls != 1) {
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
			if _, failure := reg.Judge(WithPolicy(t.Context(), Policy{Settings: settings, Chat: chats.For(chat)}), tc.tool, json.RawMessage(tc.args), Public{}); failure != nil {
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
		decision, failure := NewRegistry(operations(), confirming("bash"), tc.confirmer, nil).Judge(tc.ctx, "bash", json.RawMessage("{}"), Public{})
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
		NewRegistry(operations(), confirming(), nil, log).Judge(WithPolicy(t.Context(), Policy{Settings: confirming(), Audit: audit}), "bash", json.RawMessage(`{"command":"ls","text":"`+canary+`"}`), tc.public)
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

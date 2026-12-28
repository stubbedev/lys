package approval

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/mcp"
)

type logger struct{ t *testing.T }

func (l logger) Logf(format string, args ...any) { l.t.Logf(format, args...) }

func judge(t *testing.T, home string, change func(*mcp.Settings)) *Judge {
	settings := mcp.DefaultSettings()
	if change != nil {
		change(&settings)
	}
	return NewJudge(func() mcp.Settings { return settings }, func(name string) string { return map[string]string{"HOME": home}[name] }, logger{t})
}

func call(claims ...tool.Claim) Call {
	return Call{Session: "s", ID: "c", Tool: "shell", Args: json.RawMessage(`{"command":"x"}`), Plan: tool.Plan{Action: "run x", Claims: claims}}
}

func TestACallIsAskedAboutOnceWhateverItClaims(t *testing.T) {
	home := t.TempDir()
	runs := func(program string) tool.Claim { return tool.Claim{Rule: "shell_" + program, Effect: op.Destructive} }
	reads := tool.Claim{Rule: "shell_ls", Effect: op.Read, Files: op.Files{Reads: []string{filepath.Join(home, "a")}}}
	unclear := tool.Claim{Rule: "shell", Effect: op.Destructive, EachTime: true}
	for name, tc := range map[string]struct {
		claims []tool.Claim
		change func(*mcp.Settings)
		answer agentsapi.Decision
		// asked is after one call, and after the same again.
		asked  [2]int
		rules  []string
		once   bool
		denied string
	}{
		"nothing claimed":  {},
		"reading":          {claims: []tool.Claim{reads}},
		"two programs":     {claims: []tool.Claim{runs("make"), reads, runs("git")}, answer: agentsapi.AllowOnce, asked: [2]int{1, 2}, rules: []string{"agent_shell_make", "agent_shell_git"}},
		"for the session":  {claims: []tool.Claim{runs("make"), runs("git")}, answer: agentsapi.AllowSession, asked: [2]int{1, 1}, rules: []string{"agent_shell_make", "agent_shell_git"}},
		"denied":           {claims: []tool.Claim{runs("make")}, answer: agentsapi.Deny, asked: [2]int{1, 2}, rules: []string{"agent_shell_make"}, denied: "the user denied it"},
		"what is unclear":  {claims: []tool.Claim{unclear}, answer: agentsapi.AllowOnce, asked: [2]int{1, 2}, rules: []string{"agent_shell"}, once: true},
		"a rule against":   {claims: []tool.Claim{runs("git")}, change: func(s *mcp.Settings) { s.Deny.Tools = []string{"agent_shell_git"} }, denied: "denied by a rule of the user"},
		"a rule to ask":    {claims: []tool.Claim{reads}, change: func(s *mcp.Settings) { *s.Confirm = append(*s.Confirm, "agent_shell_*") }, answer: agentsapi.AllowOnce, asked: [2]int{1, 2}},
		"a file kept off":  {claims: []tool.Claim{reads}, change: func(s *mcp.Settings) { s.Files.Paths.Deny = []string{"~/a"} }, denied: "denied by a rule of the user"},
		"a rule for tools": {claims: []tool.Claim{reads}, change: func(s *mcp.Settings) { s.Deny.Groups = []string{"mail"} }},
	} {
		j, asked := judge(t, home, tc.change), 0
		var last agentsapi.Approval
		for i, want := range tc.asked {
			err := j.Allow(t.Context(), call(tc.claims...), func(_ context.Context, a agentsapi.Approval) (agentsapi.Decision, error) {
				asked, last = asked+1, a
				return tc.answer, nil
			})
			if errors.Is(err, ErrDenied) != (tc.denied != "") || err != nil && !strings.Contains(err.Error(), tc.denied) || asked != want {
				t.Errorf("%s, call %d: asked %d times, %v", name, i+1, asked, err)
			}
		}
		if !slices.Equal(last.Rules, tc.rules) || last.Once != tc.once || asked > 0 && (last.Call != "c" || last.Tool != "shell" || !strings.HasPrefix(last.Action, "run x")) {
			t.Errorf("%s asked %+v", name, last)
		}
	}
}

func TestAnAllowanceIsOfItsSession(t *testing.T) {
	j, asked := judge(t, t.TempDir(), nil), 0
	for _, session := range []agentsapi.SessionID{"a", "a", "b"} {
		c := call(tool.Claim{Rule: "shell_make", Effect: op.Destructive})
		c.Session = session
		if err := j.Allow(t.Context(), c, func(context.Context, agentsapi.Approval) (agentsapi.Decision, error) {
			asked++
			return agentsapi.AllowSession, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if asked != 2 {
		t.Errorf("asked %d times, want once in each session", asked)
	}
}

func TestAQuestionNobodyAnsweredIsNoDenial(t *testing.T) {
	c := call(tool.Claim{Rule: "shell_make", Effect: op.Destructive})
	nobody := errors.New("nobody is there")
	if err := judge(t, t.TempDir(), nil).Allow(t.Context(), c, func(context.Context, agentsapi.Approval) (agentsapi.Decision, error) { return "", nobody }); !errors.Is(err, nobody) || errors.Is(err, ErrDenied) {
		t.Errorf("nobody there: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	if err := judge(t, t.TempDir(), nil).Allow(ctx, c, func(ctx context.Context, _ agentsapi.Approval) (agentsapi.Decision, error) {
		cancel()
		return "", ctx.Err()
	}); !errors.Is(err, context.Canceled) || errors.Is(err, ErrDenied) {
		t.Errorf("taken back: %v", err)
	}
}

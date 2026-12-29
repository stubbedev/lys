package approval

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/shell"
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
	ids := 0
	return NewJudge(Deps{
		Settings: func() mcp.Settings { return settings }, Env: func(name string) string { return map[string]string{"HOME": home}[name] }, Logger: logger{t}, Kept: kept{},
		NewID: func() string { ids++; return strconv.Itoa(ids) },
	})
}

func call(claims ...tool.Claim) Call {
	return Call{Scopes: []Scope{OfSession("s")}, ID: "c", Tool: "shell", Args: json.RawMessage(`{"command":"x"}`), Plan: tool.Plan{Action: "run x", Claims: claims}}
}

// kept is what is allowed in projects, in memory.
type kept map[agentsapi.WorkspaceID][]agentsapi.Allowance

func (k kept) Allowances(_ context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Allowance, error) {
	return k[id], nil
}

func (k kept) AddAllowances(_ context.Context, id agentsapi.WorkspaceID, allowed []agentsapi.Allowance) error {
	k[id] = append(k[id], allowed...)
	return nil
}

func rulesOf(a agentsapi.Approval) []string {
	var out []string
	for _, g := range a.Always {
		out = append(out, g.Rule)
	}
	return out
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
		denied string
	}{
		"nothing claimed":  {},
		"reading":          {claims: []tool.Claim{reads}},
		"two programs":     {claims: []tool.Claim{runs("make"), reads, runs("git")}, answer: agentsapi.AllowOnce, asked: [2]int{1, 2}, rules: []string{"agent_shell_make", "agent_shell_git"}},
		"for the session":  {claims: []tool.Claim{runs("make"), runs("git")}, answer: agentsapi.AllowAlways, asked: [2]int{1, 1}, rules: []string{"agent_shell_make", "agent_shell_git"}},
		"denied":           {claims: []tool.Claim{runs("make")}, answer: agentsapi.Deny, asked: [2]int{1, 2}, rules: []string{"agent_shell_make"}, denied: "the user denied it"},
		"what is unclear":  {claims: []tool.Claim{unclear}, answer: agentsapi.AllowOnce, asked: [2]int{1, 2}},
		"a rule against":   {claims: []tool.Claim{runs("git")}, change: func(s *mcp.Settings) { s.Deny.Tools = []string{"agent_shell_git"} }, denied: "denied by a rule of the user"},
		"a rule to ask":    {claims: []tool.Claim{reads}, change: func(s *mcp.Settings) { *s.Confirm = append(*s.Confirm, "agent_shell_*") }, answer: agentsapi.AllowOnce, asked: [2]int{1, 2}, rules: []string{"agent_shell_ls"}},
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
		if !slices.Equal(rulesOf(last), tc.rules) || last.Takes(agentsapi.AllowAlways) != (tc.rules != nil) || asked > 0 && (last.Call != "c" || last.Tool != "shell" || last.Action != "run x") {
			t.Errorf("%s asked %+v", name, last)
		}
	}
}

// TestAnAllowanceOfAProgramIsNotForWhatRunsLater allows cp and then has it
// put files where git or a shell runs them. It only plans the commands.
func TestAnAllowanceOfAProgramIsNotForWhatRunsLater(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, "git", "w")
	if err := os.MkdirAll(filepath.Join(root, ".git", "hooks"), 0o700); err != nil {
		t.Fatal(err)
	}
	env := func(name string) string { return map[string]string{"HOME": home}[name] }
	set, err := shell.Kit(env, time.Now)(t.Context(), tool.Place{Root: root, Trusted: func() bool { return false }})
	if err != nil {
		t.Fatal(err)
	}
	command, err := set.Find("shell")
	if err != nil {
		t.Fatal(err)
	}
	j := judge(t, home, nil)
	for _, tc := range []struct {
		command string
		asked   bool
	}{
		{"cp a b", true},
		{"cp a b", false},
		{"cp a sub/c", false},
		{"cp a .git/hooks/x", true},
		{"cp a .git/hooks/x", true},
		{"cp a " + home + "/.bashrc", true},
		{"cp a " + home + "/.bashrc", true},
		{"cp a " + home + "/.config/systemd/user/y", true},
		{"cp " + home + "/.ssh/id a", true},
		{"cp a* b", true},
		{"cp b a", false},
	} {
		args, err := json.Marshal(map[string]string{"command": tc.command})
		if err != nil {
			t.Fatal(err)
		}
		plan, err := command.Plan(t.Context(), args)
		if err != nil {
			t.Fatal(err)
		}
		asked := false
		if err := j.Allow(t.Context(), Call{Scopes: []Scope{OfSession("s")}, ID: "c", Tool: "shell", Args: args, Plan: plan}, func(context.Context, agentsapi.Approval) (agentsapi.Decision, error) {
			asked = true
			return agentsapi.AllowAlways, nil
		}); err != nil || asked != tc.asked {
			t.Errorf("%s: asked %v, %v", tc.command, asked, err)
		}
	}
}

func TestAChainAsksForWhatIsNotAllowedYet(t *testing.T) {
	root := t.TempDir()
	env := func(string) string { return "" }
	set, err := shell.Kit(env, time.Now)(t.Context(), tool.Place{Root: root, Trusted: func() bool { return false }})
	if err != nil {
		t.Fatal(err)
	}
	command, err := set.Find("shell")
	if err != nil {
		t.Fatal(err)
	}
	const eachTime = "asked about each time"
	const chain = "gofmt -l . && go vet ./... && go test ./... 2>&1 | tail -5"
	for name, tc := range map[string]struct {
		allowed []string
		command string
		// rules are those the user is asked for, nil for no question.
		rules []string
	}{
		"nothing allowed":           {nil, chain, []string{"agent_shell_go_vet", "agent_shell_go_test"}},
		"one part allowed":          {[]string{"go vet ./x"}, chain, []string{"agent_shell_go_test"}},
		"the other part allowed":    {[]string{"go test ./x"}, chain, []string{"agent_shell_go_vet"}},
		"each allowed by itself":    {[]string{"go vet ./x", "go test ./x"}, chain, nil},
		"the chain allowed":         {[]string{chain}, "go test ./x", nil},
		"in the folder it is in":    {[]string{"go vet ./x", "go test ./x"}, "cd " + root + " && go vet ./... ; go test ./...", nil},
		"a part with no rule":       {[]string{"go vet ./x"}, "go vet ./... && go generate ./...", []string{"agent_shell_go_=*"}},
		"a part with a wider flag":  {[]string{"go vet ./x", "go test ./x"}, "go vet ./... && go test -exec x ./...", []string{"agent_shell_go_=*"}},
		"a part that is not told":   {[]string{"go vet ./x"}, "go vet ./... && $X", []string{eachTime}},
		"a file in another folder":  {[]string{"touch a", "go vet ./x"}, "go vet ./... && touch b/c /elsewhere/d", []string{"agent_shell_touch"}},
		"a file in the same folder": {[]string{"touch a", "go vet ./x"}, "go vet ./... && touch b/c", nil},
	} {
		j := judge(t, t.TempDir(), nil)
		var asked []string
		say := func(text string) {
			t.Helper()
			args, err := json.Marshal(map[string]string{"command": text})
			if err != nil {
				t.Fatal(err)
			}
			plan, err := command.Plan(t.Context(), args)
			if err != nil {
				t.Fatal(err)
			}
			asked = nil
			if err := j.Allow(t.Context(), Call{Scopes: []Scope{OfSession("s")}, ID: "c", Tool: "shell", Args: args, Plan: plan}, func(_ context.Context, a agentsapi.Approval) (agentsapi.Decision, error) {
				asked = rulesOf(a)
				if asked == nil {
					asked = []string{eachTime}
				}
				return agentsapi.AllowAlways, nil
			}); err != nil {
				t.Fatal(err)
			}
		}
		for _, one := range tc.allowed {
			say(one)
		}
		say(tc.command)
		if !slices.EqualFunc(asked, tc.rules, func(got, want string) bool {
			before, exact := strings.CutSuffix(want, "*")
			return got == want || exact && strings.HasPrefix(got, before)
		}) {
			t.Errorf("%s: asked for %q, want %q", name, asked, tc.rules)
		}
	}
}

func TestAnAllowanceIsOfItsSession(t *testing.T) {
	j, asked := judge(t, t.TempDir(), nil), 0
	for _, session := range []agentsapi.SessionID{"a", "a", "b"} {
		c := call(tool.Claim{Rule: "shell_make", Effect: op.Destructive})
		c.Scopes = []Scope{OfSession(session)}
		if err := j.Allow(t.Context(), c, func(context.Context, agentsapi.Approval) (agentsapi.Decision, error) {
			asked++
			return agentsapi.AllowAlways, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if asked != 2 {
		t.Errorf("asked %d times, want once in each session", asked)
	}
}

func TestAnAllowanceHoldsInwardsAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		first, then []agentsapi.SessionID
		asked       int
	}{
		"inwards":    {[]agentsapi.SessionID{"outer"}, []agentsapi.SessionID{"inner", "outer"}, 1},
		"outwards":   {[]agentsapi.SessionID{"inner", "outer"}, []agentsapi.SessionID{"outer"}, 2},
		"beside it":  {[]agentsapi.SessionID{"inner", "outer"}, []agentsapi.SessionID{"other", "outer"}, 2},
		"further in": {[]agentsapi.SessionID{"inner", "outer"}, []agentsapi.SessionID{"last", "inner", "outer"}, 1},
	} {
		j, asked := judge(t, t.TempDir(), nil), 0
		for _, scopes := range [][]agentsapi.SessionID{tc.first, tc.then} {
			c := call(tool.Claim{Rule: "shell_make", Effect: op.Destructive})
			c.Scopes = nil
			for _, id := range scopes {
				c.Scopes = append(c.Scopes, OfSession(id))
			}
			if err := j.Allow(t.Context(), c, func(context.Context, agentsapi.Approval) (agentsapi.Decision, error) {
				asked++
				return agentsapi.AllowAlways, nil
			}); err != nil {
				t.Fatal(err)
			}
		}
		if asked != tc.asked {
			t.Errorf("%s: asked %d times, want %d", name, asked, tc.asked)
		}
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

func TestAnAllowanceOfAProjectIsKept(t *testing.T) {
	k, home := kept{}, t.TempDir()
	file := filepath.Join(t.TempDir(), "src", "a.go")
	folder, err := filepath.EvalSymlinks(filepath.Dir(filepath.Dir(file)))
	if err != nil {
		t.Fatal(err)
	}
	writes := func(path string) tool.Claim {
		return tool.Claim{Rule: "write", Effect: op.Destructive, Files: op.Files{Changes: []string{path}}, Allows: "Change files"}
	}
	// asks is what the user is asked by a judge that began just now.
	asks := func(project agentsapi.WorkspaceID, answer agentsapi.Decision, claims ...tool.Claim) []agentsapi.Grant {
		t.Helper()
		j := judge(t, home, nil)
		j.deps.Kept = k
		c := call(claims...)
		c.Scopes = []Scope{OfProject(project)}
		var asked []agentsapi.Grant
		if err := j.Allow(t.Context(), c, func(_ context.Context, a agentsapi.Approval) (agentsapi.Decision, error) {
			asked = append([]agentsapi.Grant{}, a.Always...)
			return answer, nil
		}); err != nil {
			t.Fatal(err)
		}
		return asked
	}
	file = filepath.Join(folder, "src", "a.go")
	want := []agentsapi.Grant{{Rule: "agent_write", Folders: []string{filepath.Join(folder, "src")}, Says: "Change files, in " + filepath.Join(folder, "src") + " and the folders in it"}}
	if got := asks("p", agentsapi.AllowOnce, writes(file)); !reflect.DeepEqual(got, want) || len(k) != 0 {
		t.Errorf("asked %+v, kept %+v", got, k)
	}
	if got := asks("p", agentsapi.AllowAlways, writes(file)); !reflect.DeepEqual(got, want) || len(k["p"]) != 1 || !reflect.DeepEqual(k["p"][0].Grant, want[0]) {
		t.Errorf("asked %+v, kept %+v", got, k)
	}
	if got := asks("p", agentsapi.Deny, writes(filepath.Join(folder, "src", "deep", "b.go"))); got != nil {
		t.Errorf("asked again about %+v", got)
	}
	each := tool.Claim{Rule: "shell", Effect: op.Destructive, EachTime: true}
	if got := asks("p", agentsapi.AllowAlways, writes(filepath.Join(folder, "b.go")), each); len(got) != 0 || got == nil || len(k["p"]) != 1 {
		t.Errorf("with what is asked each time there may be allowed %+v, kept %+v", got, k)
	}
	if got := asks("other", agentsapi.AllowOnce, writes(file)); got == nil {
		t.Error("another project is not asked")
	}
}

func TestTheUserSeesWhatACallWouldChange(t *testing.T) {
	detail, broken := agentsapi.Detail{Path: "/a", Diff: "+x"}, errors.New("the text is not there")
	for name, tc := range map[string]struct {
		err   error
		asked bool
	}{"it can be made": {nil, true}, "it cannot": {broken, false}} {
		c, asked := call(tool.Claim{Rule: "write", Effect: op.Destructive}), false
		c.Plan.Shows = func(context.Context) (agentsapi.Detail, error) { return detail, tc.err }
		err := judge(t, t.TempDir(), nil).Allow(t.Context(), c, func(_ context.Context, a agentsapi.Approval) (agentsapi.Decision, error) {
			asked = reflect.DeepEqual(a.Detail, detail)
			return agentsapi.AllowOnce, nil
		})
		var moot *Moot
		if asked != tc.asked || errors.As(err, &moot) != (tc.err != nil) || moot != nil && !errors.Is(moot.Why, broken) {
			t.Errorf("%s: asked %v, %v", name, asked, err)
		}
	}
}

// What stands for a call holds for the files in its folders alone, never for
// what is asked about each time, and is not kept.
func TestWhatStandsIsNotAskedAbout(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "work")
	writes := func(path string, each bool) tool.Claim {
		return tool.Claim{Rule: "write", Effect: op.Write, EachTime: each, Files: op.Files{Changes: []string{path}}}
	}
	for name, tc := range map[string]struct {
		claims  []tool.Claim
		folders []string
		change  func(*mcp.Settings)
		asked   int
		denied  bool
	}{
		"nothing stands":        {claims: []tool.Claim{writes(filepath.Join(root, "a"), false)}, asked: 1},
		"in the folder":         {claims: []tool.Claim{writes(filepath.Join(root, "a"), false)}, folders: []string{root}},
		"deep in the folder":    {claims: []tool.Claim{writes(filepath.Join(root, "b", "c"), false)}, folders: []string{root}},
		"beside the folder":     {claims: []tool.Claim{writes(filepath.Join(home, "a"), false)}, folders: []string{root}, asked: 1},
		"what is asked anyway":  {claims: []tool.Claim{writes(filepath.Join(root, "a"), true)}, folders: []string{root}, asked: 1},
		"with a program":        {claims: []tool.Claim{writes(filepath.Join(root, "a"), false), {Rule: "shell_make", Effect: op.Destructive}}, folders: []string{root}, asked: 1},
		"a rule of the user":    {claims: []tool.Claim{writes(filepath.Join(root, "a"), false)}, folders: []string{root}, change: func(s *mcp.Settings) { s.Deny.Tools = []string{"agent_write"} }, denied: true},
		"a file they keep back": {claims: []tool.Claim{writes(filepath.Join(root, "a"), false)}, folders: []string{root}, change: func(s *mcp.Settings) { s.Files.Paths.Deny = []string{"~/work/a"} }, denied: true},
	} {
		j := judge(t, home, func(s *mcp.Settings) {
			*s.Confirm = append(*s.Confirm, "agent_write")
			if tc.change != nil {
				tc.change(s)
			}
		})
		asked := 0
		allow := func(c Call) error {
			return j.Allow(t.Context(), c, func(context.Context, agentsapi.Approval) (agentsapi.Decision, error) {
				asked++
				return agentsapi.AllowOnce, nil
			})
		}
		c := call(tc.claims...)
		if tc.folders != nil {
			c.Standing = []Standing{{Rule: "write", Folders: tc.folders}}
		}
		if err := allow(c); errors.Is(err, ErrDenied) != tc.denied || err != nil && !tc.denied || asked != tc.asked {
			t.Errorf("%s: asked %d times, %v", name, asked, err)
		}
		if tc.denied {
			continue
		}
		asked = 0
		if err := allow(call(tc.claims...)); err != nil || asked != 1 {
			t.Errorf("%s: asked %d times once nothing stands, %v", name, asked, err)
		}
	}
}

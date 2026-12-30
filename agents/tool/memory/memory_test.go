package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
)

type notes struct {
	*testing.T
	held *store.Store
	made int
	last time.Time
}

func open(t *testing.T) *notes {
	t.Helper()
	held, err := store.Open(filepath.Join(t.TempDir(), "agents.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	return &notes{T: t, held: held, last: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
}

func (n *notes) plan(root string, a args) (tool.Plan, error) {
	n.Helper()
	set, err := Kit(n.held, func() time.Time { n.last = n.last.Add(time.Second); return n.last }, func() string { n.made++; return fmt.Sprint("n", n.made) })(n.Context(), tool.Place{
		Root: filepath.Join(root, "elsewhere"), Workspace: root, Trusted: func() bool { return true }, Environ: []string{"DB_PASSWORD=hunter2hunter2"},
	})
	if err != nil {
		n.Fatal(err)
	}
	data, err := json.Marshal(a)
	if err != nil {
		n.Fatal(err)
	}
	found, err := set.Find("memory")
	if err != nil {
		n.Fatal(err)
	}
	return found.Plan(n.Context(), data)
}

func (n *notes) do(root string, a args) string {
	n.Helper()
	plan, err := n.plan(root, a)
	if err != nil {
		return "error: " + err.Error()
	}
	out, err := plan.Run(n.Context(), nil)
	if err != nil {
		return "error: " + err.Error()
	}
	return out.Text
}

func TestNotesAreKeptForTheirProject(t *testing.T) {
	n := open(t)
	one, two := t.TempDir(), t.TempDir()
	for _, step := range []struct {
		root string
		args args
		want string
	}{
		{one, args{Action: actionList}, "There are no notes."},
		{one, args{Action: actionSave, Title: " Build\n with nix", Content: "just gates"}, "Saved as n1."},
		{one, args{Action: actionSave, Title: "Build with nix", Content: "just in", Category: "feedback"}, "Saved in place of what n1 said."},
		{one, args{Action: actionSave, Title: "Likes tabs", Content: "always", Category: "user", Scope: scopeGlobal}, "Saved as n3."},
		{one, args{Action: actionSave, Title: "nix", Content: "is nice"}, "Saved as n4. These are like it; delete what it makes needless:\nn1: Build with nix (feedback, project)"},
		{one, args{Action: actionRead, ID: "n1"}, "Build with nix\n(feedback, 2026-01-02)\n\njust in"},
		{two, args{Action: actionRead, ID: "n1"}, `error: read a memory: there is no memory "n1"`},
		{two, args{Action: actionList}, "n3: Likes tabs (user, global)"},
		{one, args{Action: actionSearch, Query: "just"}, "n1: Build with nix (feedback, project)"},
		{two, args{Action: actionSearch, Query: "just"}, "No note has these words."},
		{two, args{Action: actionDelete, ID: "n1"}, `error: delete a memory: there is no memory "n1"`},
		{one, args{Action: actionDelete, ID: "n4"}, "Deleted: nix"},
		{one, args{Action: actionList}, "n1: Build with nix (feedback, project)\nn3: Likes tabs (user, global)"},
		{two, args{Action: actionSave, Title: "Likes -tabs", Content: "always"}, "Saved as n5. These are like it; delete what it makes needless:\nn3: Likes tabs (user, global)"},
		{two, args{Action: actionSave, Title: "★", Content: "a star"}, "Saved as n6."},
	} {
		if got := n.do(step.root, step.args); got != step.want {
			t.Errorf("%+v gives %q, want %q", step.args, got, step.want)
		}
	}
}

func TestOnlyChangesOfNotesAreAskedAbout(t *testing.T) {
	n, root := open(t), t.TempDir()
	for a, asked := range map[args]bool{
		{Action: actionList}: false, {Action: actionRead, ID: "x"}: false, {Action: actionSearch, Query: "x"}: false,
		{Action: actionDelete, ID: "x"}: true, {Action: actionSave, Title: "a title", Content: "the content"}: true,
	} {
		plan, err := n.plan(root, a)
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Claims) != 1 || (plan.Claims[0].Effect == op.Destructive) != asked {
			t.Errorf("%s claims %+v", a.Action, plan.Claims)
		}
		if a.Action == actionSave && (!strings.Contains(plan.Action, "a title") || !strings.Contains(plan.Action, "the content")) {
			t.Errorf("the user is asked %q", plan.Action)
		}
	}
}

func TestNoSecretIsKept(t *testing.T) {
	n, root := open(t), t.TempDir()
	a := args{Action: actionSave, Title: "Login hunter2hunter2", Content: "use hunter2hunter2 and ghp_" + strings.Repeat("a", 36)}
	plan, err := n.plan(root, a)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plan.Action, "hunter2") {
		t.Errorf("the user is asked %q", plan.Action)
	}
	if got := n.do(root, a); !strings.Contains(got, "a secret was left out") {
		t.Error(got)
	}
	if got := n.do(root, args{Action: actionRead, ID: "n1"}); strings.Contains(got, "hunter2") || strings.Contains(got, "ghp_") {
		t.Errorf("it is kept: %q", got)
	}
}

func TestWhatIsNoNote(t *testing.T) {
	n, root := open(t), t.TempDir()
	for want, a := range map[string]args{
		"needs a title":   {Action: actionSave, Content: "x"},
		"and a content":   {Action: actionSave, Title: "x", Content: " "},
		"title is longer": {Action: actionSave, Title: strings.Repeat("ü", maxTitle+1), Content: "x"},
		"more than 16384": {Action: actionSave, Title: "x", Content: strings.Repeat("a", maxContent+1)},
		`category "x"`:    {Action: actionSave, Title: "x", Content: "x", Category: "x"},
		`scope "x"`:       {Action: actionSave, Title: "x", Content: "x", Scope: "x"},
		"no action":       {Action: "forget"},
		"needs a word to": {Action: actionSearch, Query: ` - "`},
		"an empty search": {Action: actionSearch},
	} {
		if got := n.do(root, a); !strings.HasPrefix(got, "error") || !strings.Contains(got, want) {
			t.Errorf("%+v gives %q, want %q", a, got, want)
		}
	}
}

func TestTheIndexHoldsTitlesOfBothScopes(t *testing.T) {
	n, root := open(t), t.TempDir()
	index := func() string {
		t.Helper()
		text, err := Index(t.Context(), n.held, root, true)
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	if got := index(); got != "" {
		t.Errorf("without notes it is %q", got)
	}
	n.do(root, args{Action: actionSave, Title: "the content stays out", Content: "xyzzy", Scope: scopeGlobal})
	if got := index(); !strings.Contains(got, "the content stays out") || strings.Contains(got, "xyzzy") {
		t.Errorf("it is %q", got)
	}
	for i := range 60 {
		for _, scope := range []string{scopeGlobal, scopeProject} {
			n.do(root, args{Action: actionSave, Title: fmt.Sprintf("%s %d %s", scope, i, strings.Repeat("x", 80)), Content: "x", Scope: scope})
		}
	}
	got := index()
	if len(got) > maxIndex+200 || strings.Count(got, "project)") < 10 || strings.Count(got, "global)") < 10 || !strings.Contains(got, "more are found by a search") {
		t.Errorf("with many it is %d bytes: %s", len(got), got)
	}
}

func TestAProjectIsNamedByItsOrigin(t *testing.T) {
	for origin, want := range map[string]string{
		"https://me:secret@GitHub.com/a/b.git": "github.com/a/b", "git@github.com:a/b.git": "github.com/a/b", "ssh://git@github.com:22/a/b/": "github.com/a/b",
		"/srv/git/x": "", "../x": "", "": "", "https://github.com": "",
	} {
		if got := clean(origin); got != want {
			t.Errorf("%s is %q, want %q", origin, got, want)
		}
	}
	top := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		path = filepath.Join(top, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("main/.git/config", "[core]\n\turl = no\n[remote \"fork\"]\n\turl = git@h:f/b\n[remote \"origin\"]\n\turl = git@h:a/b.git\n")
	write("main/sub/file", "")
	write("main/.git/worktrees/tree/commondir", "../..\n")
	write("tree/.git", "gitdir: ../main/.git/worktrees/tree\n")
	write("bare/file", "")
	write("local/.git/config", "[core]\n")
	for dir, want := range map[string]string{"main": "h/a/b", "main/sub": "h/a/b", "tree": "h/a/b", "bare": filepath.Join(top, "bare"), "local": filepath.Join(top, "local")} {
		if got, err := Project(filepath.Join(top, dir), true); err != nil || got != want {
			t.Errorf("%s is %q, %v, want %q", dir, got, err, want)
		}
	}
	if got, err := Project(filepath.Join(top, "main"), false); err != nil || got != filepath.Join(top, "main") {
		t.Errorf("without trust it is %q, %v", got, err)
	}
}

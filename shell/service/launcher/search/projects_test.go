package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/launchertest"
)

// projectTree is a home with two repositories, one a worktree whose .git
// is a file, and a folder that is none.
func projectTree(t *testing.T) (home string, snap *fileindex.Snapshot) {
	t.Helper()
	home = t.TempDir()
	code := filepath.Join(home, "code")
	for _, dir := range []string{"lys/.git", "lys-wt", "notes"} {
		if err := os.MkdirAll(filepath.Join(code, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(code, "lys-wt", ".git"), []byte("gitdir: ../lys/.git/worktrees/wt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ix, err := fileindex.Open(fileindex.Config{Roots: []string{home}})
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	waittest.Until(t, func() bool { return ix.Snapshot().Ready }, "the first walk")
	return home, ix.Snapshot()
}

// projectRow is p's row of the project dir under home.
func projectRow(t *testing.T, p *Projects, home, dir string) Entry {
	t.Helper()
	rows := loaded(t, p)
	i := slices.IndexFunc(rows, func(e Entry) bool { return e.ID == projectID+filepath.Join(home, dir) })
	if i < 0 {
		t.Fatalf("%s is no project of %q", dir, entryTitles(rows))
	}
	return rows[i]
}

func noEnv(string) string { return "" }

func TestProjectsAreTheIndexedFoldersHoldingARepository(t *testing.T) {
	home, snap := projectTree(t)
	rows := loaded(t, NewProjects(Env{}, newFakeIndex(snap), home, noEnv))
	slices.SortFunc(rows, func(a, b Entry) int { return strings.Compare(a.Title, b.Title) })
	if got, want := entryTitles(rows), []string{"lys", "lys-wt"}; !slices.Equal(got, want) {
		t.Fatalf("projects %q, want %q", got, want)
	}
	if rows[0].Subtitle != "~/code" {
		t.Errorf("subtitle %q, want the folder under ~", rows[0].Subtitle)
	}
}

func TestAProjectOpensInTheTerminalTheEditorAndFiles(t *testing.T) {
	launchertest.OnlyOnPath(t, "term")
	home, snap := projectTree(t)
	ran := &spawned{}
	env := ran.env()
	env.Terminal = launcher.FindTerminal("term", os.Getenv)
	editor := map[string]string{"EDITOR": "vi"}
	p := NewProjects(env, newFakeIndex(snap), home, func(name string) string { return editor[name] })
	row := projectRow(t, p, home, "code/lys")
	dir := filepath.Join(home, "code", "lys")
	actions := p.Actions(row)
	want := []string{shelllocale.T("launcher-action-open-terminal-here"), shelllocale.T("launcher-action-open-in-editor"), shelllocale.T("launcher-action-open-in-files"), shelllocale.T("launcher-action-copy-path")}
	if got := actionTitles(actions); !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	for _, a := range actions[:3] {
		if o := a.Run(context.Background()); o != (Close{}) {
			t.Errorf("%s: %#v", a.Title, o)
		}
	}
	editor["VISUAL"] = "code --wait"
	actions[1].Run(context.Background())
	wantArgv := [][]string{
		{"term", "-e", "sh", "-c", `cd "$1" && exec "${SHELL:-sh}"`, "sh", dir},
		{"term", "-e", "sh", "-c", `cd "$1" && exec vi .`, "sh", dir},
		{"term", "-e", "sh", "-c", `cd "$1" && exec code --wait .`, "sh", dir},
	}
	if !slices.EqualFunc(ran.argv, wantArgv, slices.Equal) {
		t.Errorf("spawned %q, want %q: $VISUAL before $EDITOR, the folder as data", ran.argv, wantArgv)
	}
	if !slices.Equal(ran.opened, []string{dir}) {
		t.Errorf("opened %q, want the project in Files", ran.opened)
	}
	if o, ok := actions[3].Run(context.Background()).(Copy); !ok || o.Text != dir {
		t.Errorf("copy path: %#v", o)
	}
}

func TestAProjectWithoutAnEditorOrGoneSaysSo(t *testing.T) {
	home, snap := projectTree(t)
	ran := &spawned{}
	p := NewProjects(ran.env(), newFakeIndex(snap), home, noEnv)
	row := projectRow(t, p, home, "code/lys")
	if o, ok := p.Actions(row)[1].Run(context.Background()).(Failed); !ok || !errors.Is(o.Err, errNoEditor) || o.Summary != shelllocale.T("launcher-no-editor") {
		t.Errorf("no editor = %#v", o)
	}
	dir := filepath.Join(home, "code", "lys")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	for _, a := range p.Actions(row)[:3] {
		if o, ok := a.Run(context.Background()).(Failed); !ok || o.Summary != shelllocale.T("launcher-path-gone", i18n.Str("path", dir)) {
			t.Errorf("%s on a removed project = %#v", a.Title, o)
		}
	}
	if len(ran.argv) != 0 || len(ran.opened) != 0 {
		t.Errorf("acted on a removed project: %q %q", ran.argv, ran.opened)
	}
}

func TestProjectsAreKeptUntilTheIndexMoves(t *testing.T) {
	home, snap := projectTree(t)
	idx := newFakeIndex(snap)
	sources := NewSources(nil, time.Now)
	p := sources.keep("projects", stagedSource(NewProjects(Env{}, idx, home, noEnv)), keepSpec{changes: idx.Changes})
	loaded(t, p)
	rows, has, fresh := p.(rowsKeeper).keptRows()
	if !has || !fresh || len(rows) != 2 {
		t.Fatalf("kept %d rows, has %v fresh %v", len(rows), has, fresh)
	}
	idx.publish(&fileindex.Snapshot{Ready: true})
	if _, _, fresh := p.(rowsKeeper).keptRows(); fresh {
		t.Error("the projects stayed current after the index moved")
	}
}

// Projects are read off the index: however many folders it holds, finding
// them asks the disk nothing.
func TestFindingProjectsLooksAtNoFile(t *testing.T) {
	runs, traced := treetest.Syscalls(t, nil, 1, func(t *testing.T) func() {
		home, snap := projectTree(t)
		p := NewProjects(Env{}, newFakeIndex(snap), home, noEnv)
		return func() {
			if rows := loaded(t, p); len(rows) != 2 {
				t.Errorf("found %q", entryTitles(rows))
			}
		}
	})
	if traced && runs[0].Files != 0 {
		t.Errorf("finding the projects made %d file syscalls: %q", runs[0].Files, runs[0].Paths)
	}
}

package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/fileindex/fileindextest"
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
	return home, &fileindex.Snapshot{Ready: true, Folders: fileindextest.Folders(
		indexed(home, "code", true),
		indexed(code, "lys", true),
		indexed(code, "lys-wt", true),
		indexed(code, "notes", true),
		indexed(code, "readme.md", false),
	)}
}

func noEnv(string) string { return "" }

func TestProjectsAreTheIndexedFoldersHoldingARepository(t *testing.T) {
	home, snap := projectTree(t)
	rows := loaded(t, NewProjects(Env{}, newFakeIndex(snap), home, noEnv))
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
	row := loaded(t, p)[0]
	dir := filepath.Join(home, "code", "lys")
	actions := p.Actions(row)
	want := []string{i18n.T("launcher-action-open-terminal-here"), i18n.T("launcher-action-open-in-editor"), i18n.T("launcher-action-open-in-files"), i18n.T("launcher-action-copy-path")}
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
	row := loaded(t, p)[0]
	if o, ok := p.Actions(row)[1].Run(context.Background()).(Failed); !ok || !errors.Is(o.Err, errNoEditor) || o.Summary != i18n.T("launcher-no-editor") {
		t.Errorf("no editor = %#v", o)
	}
	dir := filepath.Join(home, "code", "lys")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	for _, a := range p.Actions(row)[:3] {
		if o, ok := a.Run(context.Background()).(Failed); !ok || o.Summary != i18n.T("launcher-path-gone", i18n.Str("path", dir)) {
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

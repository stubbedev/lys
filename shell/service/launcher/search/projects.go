package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// projectMarker is what makes a folder a project: git's repository
// directory, or the file a worktree or submodule has in its place.
const projectMarker = ".git"

// Projects offers the folders of the file index that hold a git
// repository, from two typed letters: Enter opens the terminal in one;
// Open in Editor, Open in Files and Copy Path. Its rows are the index
// snapshot they were found in, kept until the index changes.
type Projects struct {
	env   Env
	index FileIndex
	// home abbreviates the folders shown; getenv reads $VISUAL and
	// $EDITOR as a project is opened in the editor.
	home   string
	getenv func(string) string
}

// NewProjects finds the projects in index, opened through env.
func NewProjects(env Env, index FileIndex, home string, getenv func(string) string) *Projects {
	return &Projects{env: env, index: index, home: home, getenv: getenv}
}

// Spec implements Provider.
func (*Projects) Spec() Spec { return Spec{Section: SectionProjects, MinQuery: 2} }

// Stamp implements Stamped: the rows are the index snapshot they were
// found in.
func (p *Projects) Stamp() any { return p.index.Snapshot() }

// Load implements Loader.
func (p *Projects) Load(ctx context.Context, publish func([]Entry)) { p.LoadStaged(ctx, publish) }

// LoadStaged implements Staged, as the files source does.
func (p *Projects) LoadStaged(session context.Context, publish func([]Entry)) bool {
	return loadIndex(session, p.index, func(snap *fileindex.Snapshot) { publish(p.entries(snap)) })
}

// entries are the folders of snap that hold a repository.
func (p *Projects) entries(snap *fileindex.Snapshot) []Entry {
	var out []Entry
	for _, f := range snap.Files {
		if !f.Dir {
			continue
		}
		dir := f.Path()
		if _, err := os.Lstat(filepath.Join(dir, projectMarker)); err != nil {
			continue
		}
		shown := f.Folder
		if rest, ok := xdg.CutHome(f.Folder, p.home); ok {
			shown = "~" + rest
		}
		out = append(out, Entry{
			ID: "project:" + dir, Learn: "project:" + dir, Title: f.Name, Subtitle: shown, Keywords: "project repository git code",
			Icon: launcher.IconName("ld-code-symbolic"), Data: project(dir),
		})
	}
	return out
}

// project is a project's folder.
type project string

// errNoEditor is Open in Editor with neither $VISUAL nor $EDITOR set.
var errNoEditor = errors.New("neither $VISUAL nor $EDITOR names an editor")

// Actions implements Provider: the terminal in the project, the editor
// on it, Files on it and Copy Path; a project gone since it was found
// says so.
func (p *Projects) Actions(e Entry) []Action {
	dir, ok := e.Data.(project)
	if !ok {
		return nil
	}
	at := string(dir)
	inProject := func(titleKey, icon string, do func(title string) Outcome) Action {
		title := i18n.T(titleKey)
		return Action{Title: title, Icon: icon, Run: func(context.Context) Outcome {
			if gone := pathGone(at); gone != nil {
				return gone
			}
			return do(title)
		}}
	}
	return []Action{
		inProject("launcher-action-open-terminal-here", "ld-terminal-symbolic", func(title string) Outcome { return p.env.terminalAt(title, at) }),
		inProject("launcher-action-open-in-editor", "ld-code-symbolic", func(title string) Outcome {
			editor := p.getenv("VISUAL")
			if editor == "" {
				editor = p.getenv("EDITOR")
			}
			if editor == "" {
				return Failed{Summary: i18n.T("launcher-no-editor"), Err: errNoEditor}
			}
			return p.env.inTerminal(title, "sh", "-c", `cd "$1" && exec `+editor+` .`, "sh", at)
		}),
		inProject("launcher-action-open-in-files", "ld-folder-open-symbolic", func(title string) Outcome { return p.env.open(title, at) }),
		copyAction(i18n.T("launcher-action-copy-path"), at),
	}
}

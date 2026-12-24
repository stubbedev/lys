package search

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher"
)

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
	out := make([]Entry, len(snap.Repositories))
	for i, f := range snap.Repositories {
		dir := f.Path()
		id := projectID + dir
		out[i] = Entry{
			ID: id, Learn: id, Title: f.Name, Subtitle: xdg.CollapseHome(f.Folder, p.home), Keywords: "project repository git code",
			Icon: launcher.IconName(symbolic.Code), Data: project(dir),
		}
	}
	return out
}

// projectID leads a project's row ID, before its folder.
const projectID = "project:"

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
		title := shelllocale.T(titleKey)
		return Action{Title: title, Icon: icon, Run: func(context.Context) Outcome {
			if gone := pathGone(at); gone != nil {
				return gone
			}
			return do(title)
		}}
	}
	return []Action{
		inProject("launcher-action-open-terminal-here", symbolic.Terminal, func(title string) Outcome { return p.env.terminalAt(title, at) }),
		inProject("launcher-action-open-in-editor", symbolic.Code, func(title string) Outcome {
			editor := p.getenv("VISUAL")
			if editor == "" {
				editor = p.getenv("EDITOR")
			}
			if editor == "" {
				return Failed{Summary: shelllocale.T("launcher-no-editor"), Err: errNoEditor}
			}
			return p.env.inTerminal(title, "sh", "-c", `cd "$1" && exec `+editor+` .`, "sh", at)
		}),
		inProject("launcher-action-open-in-files", symbolic.FolderOpen, func(title string) Outcome { return p.env.open(title, at) }),
		copyAction(shelllocale.T("launcher-action-copy-path"), at),
	}
}

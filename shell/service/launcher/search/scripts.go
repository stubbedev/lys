package search

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// ScriptsDeps is what the script commands run through: the environment
// they are spawned in, their directory, the home a file field's `~` is,
// After, which waits a list script's debounce or until ctx ends,
// reporting whether it passed, and the clock a date field's days are
// counted from.
type ScriptsDeps struct {
	Env   Env
	Dir   string
	Home  string
	After func(ctx context.Context, d time.Duration) bool
	Now   func() time.Time
}

// scriptFilterSettle is how long a list script's query rests before the
// script runs with it: typing a word runs it once.
const scriptFilterSettle = 250 * time.Millisecond

// Scripts offers the executables of a directory as commands, and its
// list scripts as levels of their own; inline scripts are InlineScripts'.
// The format is in docs/shell/guide/launcher-scripts.md.
type Scripts struct{ d ScriptsDeps }

// NewScripts reads d's directory.
func NewScripts(d ScriptsDeps) *Scripts { return &Scripts{d: d} }

// Spec implements Provider.
func (*Scripts) Spec() Spec { return Spec{Section: SectionCommands, Weight: 8} }

// Whole implements Whole.
func (*Scripts) Whole() {}

// Load implements Provider.
func (s *Scripts) Load(_ context.Context, publish func([]Entry)) {
	scripts := listScripts(s.d.Dir, func(sc Script) bool { return sc.Mode != ScriptInline })
	entries := make([]Entry, len(scripts))
	for i, sc := range scripts {
		entries[i] = scriptEntry(sc, sc.Subtitle)
	}
	publish(entries)
}

// scriptEntry is sc's row, subtitled subtitle.
func scriptEntry(sc Script, subtitle string) Entry {
	id := "script:" + filepath.Base(sc.Path)
	icon := sc.Icon
	if icon == "" {
		icon = symbolic.Terminal
	}
	return Entry{ID: id, Learn: id, Title: sc.Title, Subtitle: subtitle, Keywords: sc.Keywords, Icon: appIcon(icon, icon), Data: sc}
}

// listScripts reads the scripts of dir keep takes, in its order; a
// script whose header cannot be read is logged and left out, and a
// directory that does not exist lists none.
func listScripts(dir string, keep func(Script) bool) []Script {
	listing, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("launcher: script commands: %v", err)
		}
		return nil
	}
	var out []Script
	for _, d := range listing {
		if d.IsDir() {
			continue
		}
		sc, ok, err := readScript(filepath.Join(dir, d.Name()))
		if err != nil {
			log.Printf("launcher: script command: %v", err)
			continue
		}
		if ok && keep(sc) {
			out = append(out, sc)
		}
	}
	return out
}

func readScript(path string) (Script, bool, error) {
	file, err := os.Open(path) //nolint:gosec // the user's own commands directory
	if err != nil {
		return Script{}, false, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return Script{}, false, err
	}
	if info.Mode()&0o111 == 0 {
		return Script{}, false, nil
	}
	return ParseScript(path, io.LimitReader(file, scriptHeaderBytes))
}

// Actions implements Provider: Run, or Open for a list script, then
// Reveal in Files and Copy Path.
func (s *Scripts) Actions(e Entry) []Action {
	sc, ok := e.Data.(Script)
	if !ok {
		return nil
	}
	first := Action{Title: shelllocale.T("launcher-action-run"), Icon: symbolic.Play, Run: func(ctx context.Context) Outcome {
		return s.withValues(ctx, sc, nil)
	}}
	if sc.Mode == ScriptList {
		first = Action{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.List, Run: func(context.Context) Outcome {
			if gone := pathGone(sc.Path); gone != nil {
				return gone
			}
			return Push{Level: s.filterLevel(sc)}
		}}
	}
	return append(append([]Action{first}, s.d.Env.revealAction(sc.Path)...), copyAction(shelllocale.T("launcher-action-copy-path"), sc.Path))
}

// withValues runs sc with values for its first arguments once they are
// all its arguments, else asks for the rest in its form.
func (s *Scripts) withValues(ctx context.Context, sc Script, values []string) Outcome {
	f := newScriptForm(s, sc, values)
	if len(values) > 0 && f.complete() {
		return s.run(ctx, sc, f.values)
	}
	if len(sc.Args) == 0 {
		return s.run(ctx, sc, nil)
	}
	return Push{Level: f.level()}
}

// TakesQuery implements QueryTaker: a command that asks for an argument.
func (*Scripts) TakesQuery(e Entry) bool {
	sc, ok := e.Data.(Script)
	return ok && sc.Mode == ScriptCommand && len(sc.Args) > 0
}

// PassQuery implements QueryTaker: its form, the first argument holding
// query, for Enter to run.
func (s *Scripts) PassQuery(_ context.Context, e Entry, query string) Outcome {
	sc, ok := e.Data.(Script)
	if !ok || !s.TakesQuery(e) {
		return nil
	}
	return Push{Level: newScriptForm(s, sc, []string{query}).level()}
}

// run runs the script as an argv: arguments stay data whatever they
// hold. A script removed since it was listed says so.
func (s *Scripts) run(ctx context.Context, sc Script, args []string) Outcome {
	if gone := pathGone(sc.Path); gone != nil {
		return gone
	}
	argv := append([]string{sc.Path}, args...)
	switch sc.Output {
	case ScriptTerminal:
		return s.d.Env.inTerminal(sc.Title, argv...)
	case ScriptCopy:
		run, err := runScript(ctx, callCommand, argv)
		if err != nil {
			return failed(sc.Title, err)
		}
		return Copy{Text: strings.TrimRight(string(run.stdout), "\n")}
	case ScriptDetail:
		run, err := runScript(ctx, callCommand, argv)
		if err != nil {
			return failed(sc.Title, err)
		}
		return Push{Level: detailLevel(sc, string(run.stdout))}
	case ScriptSilent:
	}
	s.d.Env.Spawn(argv)
	return Close{}
}

// detailLevel shows a script's output in the preview pane as Markdown,
// its one row titled by its first line, to copy.
func detailLevel(sc Script, out string) *Level {
	first, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if first == "" {
		first = shelllocale.T("launcher-script-no-output")
	}
	row := Entry{
		ID: "script-detail", Title: strings.TrimLeft(first, "# "), Subtitle: sc.Title, Icon: launcher.IconName(symbolic.FileText),
		Preview: markdownPreview(out), LargeType: largeType(out), Data: out,
	}
	return &Level{Title: sc.Title, Placeholder: shelllocale.T("launcher-placeholder-filter"), Providers: []Provider{&scriptDetail{row: row}}}
}

// scriptDetail is a detail level's row.
type scriptDetail struct{ row Entry }

func (*scriptDetail) Spec() Spec { return Spec{Section: SectionNone} }

func (*scriptDetail) Immediate() {}

func (d *scriptDetail) Load(_ context.Context, publish func([]Entry)) { publish([]Entry{d.row}) }

func (*scriptDetail) Actions(e Entry) []Action {
	out, ok := e.Data.(string)
	if !ok {
		return nil
	}
	return []Action{copyAction(shelllocale.T("launcher-action-copy-output"), out)}
}

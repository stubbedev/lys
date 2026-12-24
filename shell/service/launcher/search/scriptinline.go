package search

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

// ScriptLines keeps the line each inline script last printed and when,
// across the panel's sessions, so opening the panel runs only those due.
type ScriptLines struct {
	mu    sync.Mutex
	lines map[string]scriptLine
}

// scriptLine is an inline script's last run: its first line, when it
// ran, and whether it failed.
type scriptLine struct {
	text   string
	at     time.Time
	failed bool
}

// NewScriptLines keeps no lines yet.
func NewScriptLines() *ScriptLines { return &ScriptLines{lines: map[string]scriptLine{}} }

func (l *ScriptLines) get(path string) (scriptLine, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	line, ok := l.lines[path]
	return line, ok
}

func (l *ScriptLines) set(path string, line scriptLine) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines[path] = line
}

// InlineScripts offers the inline scripts of the commands directory:
// each row's subtitle is the first line its script last printed, run
// again on its refresh schedule while the panel is open, and as it
// opens once the line is older than that. Typing runs nothing.
type InlineScripts struct {
	s     *Scripts
	lines *ScriptLines
}

// NewInlineScripts runs s's inline scripts, keeping their lines in
// lines.
func NewInlineScripts(s *Scripts, lines *ScriptLines) *InlineScripts {
	return &InlineScripts{s: s, lines: lines}
}

// Spec implements Provider.
func (*InlineScripts) Spec() Spec { return Spec{Section: SectionCommands, Weight: 8} }

// Load implements Loader: the rows with the lines kept, then again as
// each script due runs, until the panel closes.
func (p *InlineScripts) Load(ctx context.Context, publish func([]Entry)) {
	scripts := listScripts(p.s.d.Dir, func(sc Script) bool { return sc.Mode == ScriptInline })
	if len(scripts) == 0 {
		return
	}
	for {
		publish(p.rows(scripts))
		for _, sc := range scripts {
			if p.due(sc) <= 0 {
				p.refresh(ctx, sc)
				if ctx.Err() != nil {
					return
				}
				publish(p.rows(scripts))
			}
		}
		next := p.due(scripts[0])
		for _, sc := range scripts[1:] {
			next = min(next, p.due(sc))
		}
		if !p.s.d.After(ctx, next) {
			return
		}
	}
}

// due is how long until sc runs again: none while it has no line.
func (p *InlineScripts) due(sc Script) time.Duration {
	line, ok := p.lines.get(sc.Path)
	if !ok {
		return 0
	}
	return line.at.Add(sc.Refresh).Sub(p.s.d.Now())
}

// refresh runs sc and keeps its first line, or that it failed, which is
// logged; a run the panel's end cut short keeps nothing.
func (p *InlineScripts) refresh(ctx context.Context, sc Script) {
	run, err := runScript(ctx, callInline, []string{sc.Path})
	if ctx.Err() != nil {
		return
	}
	line := scriptLine{text: firstLine(strings.TrimSpace(string(run.stdout))), at: p.s.d.Now()}
	if err == nil {
		err = checkLine(line.text)
	}
	if err != nil {
		log.Printf("launcher: inline script: %v", err)
		line = scriptLine{at: line.at, failed: true}
	}
	p.lines.set(sc.Path, line)
}

// rows are the scripts' rows with their lines.
func (p *InlineScripts) rows(scripts []Script) []Entry {
	out := make([]Entry, len(scripts))
	for i, sc := range scripts {
		subtitle := sc.Subtitle
		if line, ok := p.lines.get(sc.Path); ok {
			subtitle = line.text
			if line.failed {
				subtitle = shelllocale.T("launcher-script-inline-failed")
			}
		}
		out[i] = scriptEntry(sc, subtitle)
	}
	return out
}

// Actions implements Provider: Refresh, Copy Output, Reveal in Files and
// Copy Path.
func (p *InlineScripts) Actions(e Entry) []Action {
	sc, ok := e.Data.(Script)
	if !ok {
		return nil
	}
	out := []Action{{Title: shelllocale.T("launcher-action-refresh"), Icon: symbolic.RefreshCw, Run: func(ctx context.Context) Outcome {
		if gone := pathGone(sc.Path); gone != nil {
			return gone
		}
		p.refresh(ctx, sc)
		return Reload{}
	}}}
	if line, ok := p.lines.get(sc.Path); ok && !line.failed && line.text != "" {
		out = append(out, copyAction(shelllocale.T("launcher-action-copy-output"), line.text))
	}
	return append(append(out, p.s.d.Env.revealAction(sc.Path)...), copyAction(shelllocale.T("launcher-action-copy-path"), sc.Path))
}

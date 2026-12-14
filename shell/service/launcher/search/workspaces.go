package search

import (
	"context"
	"errors"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/desktop/i18n"

	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// The icons of workspace and output rows.
var (
	iconWorkspace launcher.Icon = launcher.IconName("ld-layout-grid-symbolic")
	iconOutput    launcher.Icon = launcher.IconName("ld-monitor-symbolic")
)

// workspacePrefix starts a query naming a workspace by number: `ws 3`.
const workspacePrefix = "ws "

// Workspaces offers the compositor's workspaces to switch to: each open
// one but the focused, an empty one only while it has a name, and `ws N`
// for any number.
type Workspaces struct {
	backend modes.WorkspaceBackend

	mu sync.Mutex
	// reached are the numbers the listed rows, and the focused workspace,
	// already reach: `ws N` adds no row of its own for them.
	reached []int
}

// NewWorkspaces uses backend; nil (no compositor that lists workspaces)
// offers nothing.
func NewWorkspaces(backend modes.WorkspaceBackend) *Workspaces {
	return &Workspaces{backend: backend}
}

// Spec implements Provider.
func (*Workspaces) Spec() Spec { return Spec{Section: SectionWorkspaces, Weight: 6} }

// openWorkspace is a listed workspace's row data.
type openWorkspace struct{ ws modes.WorkspaceInfo }

// typedWorkspace is the row data of a workspace `ws N` names.
type typedWorkspace struct{ ws modes.WorkspaceInfo }

// Load implements Loader.
func (p *Workspaces) Load(ctx context.Context, publish func([]Entry)) {
	if p.backend == nil {
		return
	}
	list, err := p.backend.Workspaces(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("launcher: list workspaces: %v", err)
		}
		return
	}
	entries := make([]Entry, 0, len(list))
	reached := make([]int, 0, len(list))
	for _, ws := range list {
		if ws.Focused {
			reached = append(reached, ws.Number)
			continue
		}
		if ws.Windows == 0 && ws.Name == "" {
			continue
		}
		reached = append(reached, ws.Number)
		e := workspaceEntry(ws)
		e.Data = openWorkspace{ws: ws}
		entries = append(entries, e)
	}
	p.mu.Lock()
	p.reached = reached
	p.mu.Unlock()
	publish(entries)
}

// Answer implements Answerer: `ws N` goes to workspace N, open or not,
// unless a listed row already does. Any other query costs a comparison.
func (p *Workspaces) Answer(query string) []Entry {
	if p.backend == nil || len(query) <= len(workspacePrefix) || !strings.EqualFold(query[:len(workspacePrefix)], workspacePrefix) {
		return nil
	}
	n, ok := workspaceNumber(query[len(workspacePrefix):])
	if !ok {
		return nil
	}
	p.mu.Lock()
	reached := slices.Contains(p.reached, n)
	p.mu.Unlock()
	if reached {
		return nil
	}
	ws := modes.WorkspaceInfo{Number: n}
	e := workspaceEntry(ws)
	e.Subtitle, e.Data = i18n.T("launcher-workspace-typed"), typedWorkspace{ws: ws}
	return []Entry{e}
}

// maxWorkspaceDigits bounds a typed workspace number, well inside an int.
const maxWorkspaceDigits = 9

// workspaceNumber is text as a workspace number, false for anything but
// decimal digits naming a number above 0. It allocates nothing: every
// keystroke of a `ws ` query asks it.
func workspaceNumber(text string) (int, bool) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxWorkspaceDigits {
		return 0, false
	}
	n := 0
	for i := range len(text) {
		d := text[i]
		if d < '0' || d > '9' {
			return 0, false
		}
		n = n*10 + int(d-'0')
	}
	return n, n > 0
}

// workspaceEntry is ws's row: its label over its output and windows,
// found by `ws N` too.
func workspaceEntry(ws modes.WorkspaceInfo) Entry {
	key := "workspace:" + ws.Label() + "\x00" + ws.ID
	e := Entry{ID: key, Learn: key, Title: i18n.T("launcher-workspace-title", i18n.Str("workspace", ws.Label())), Icon: iconWorkspace}
	if ws.Number > 0 {
		e.Keywords = workspacePrefix + strconv.Itoa(ws.Number)
	}
	if ws.Output != "" {
		e.Subtitle = i18n.T("launcher-workspace-subtitle", i18n.Str("output", ws.Output), i18n.Int("windows", int64(ws.Windows)))
	}
	return e
}

// Actions implements Provider: go to the workspace, a listed one only
// while it is still open.
func (p *Workspaces) Actions(e Entry) []Action {
	title := i18n.T("launcher-action-go-to-workspace")
	var run func(ctx context.Context) Outcome
	switch d := e.Data.(type) {
	case openWorkspace:
		run = func(ctx context.Context) Outcome { return p.goToOpen(ctx, title, d.ws) }
	case typedWorkspace:
		run = func(ctx context.Context) Outcome { return p.goTo(ctx, title, d.ws) }
	default:
		return nil
	}
	return []Action{{Title: title, Icon: "ld-layout-grid-symbolic", Run: run}}
}

// goToOpen shows ws while it is still open; one gone since it was listed
// says so and leaves the panel open.
func (p *Workspaces) goToOpen(ctx context.Context, title string, ws modes.WorkspaceInfo) Outcome {
	list, err := p.backend.Workspaces(ctx)
	if err != nil {
		return failed(title, err)
	}
	if !slices.ContainsFunc(list, ws.Same) {
		return Failed{Summary: i18n.T("launcher-workspace-gone", i18n.Str("workspace", ws.Label())), Err: errWorkspaceGone}
	}
	return p.goTo(ctx, title, ws)
}

func (p *Workspaces) goTo(ctx context.Context, title string, ws modes.WorkspaceInfo) Outcome {
	if err := p.backend.FocusWorkspace(ctx, ws); err != nil {
		return failed(title, err)
	}
	return Close{}
}

// errWorkspaceGone is a workspace closed since it was listed.
var errWorkspaceGone = errors.New("the workspace is no longer open")

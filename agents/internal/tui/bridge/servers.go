package bridge

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/agents/agentsapi"
	mcptools "github.com/stubbedev/lys/agents/internal/tui/agent/tools/mcp"
	"github.com/stubbedev/lys/agents/internal/tui/lsp"
	"github.com/stubbedev/lys/agents/internal/tui/pubsub"
	"github.com/stubbedev/lys/agents/internal/tui/workspace"
)

var lspStates = map[agentsapi.ServerState]lsp.ServerState{
	agentsapi.ServerOff:      lsp.StateDisabled,
	agentsapi.ServerIdle:     lsp.StateUnstarted,
	agentsapi.ServerStarting: lsp.StateStarting,
	agentsapi.ServerReady:    lsp.StateReady,
	agentsapi.ServerFailed:   lsp.StateError,
}

var mcpStates = map[agentsapi.ServerState]mcptools.State{
	agentsapi.ServerOff:      mcptools.StateDisabled,
	agentsapi.ServerIdle:     mcptools.StateDisabled,
	agentsapi.ServerStarting: mcptools.StateStarting,
	agentsapi.ServerReady:    mcptools.StateConnected,
	agentsapi.ServerFailed:   mcptools.StateError,
	agentsapi.ServerSignsIn:  mcptools.StateNeedsAuth,
}

func problem(says string) error {
	if says == "" {
		return nil
	}
	return errors.New(says)
}

func (w *Workspace) shown() agentsapi.SessionID {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.viewed
}

// servers are those that ask lists for the session that shows, none without
// one.
func servers[T any](w *Workspace, ctx context.Context, ask func(context.Context, agentsapi.SessionID) ([]T, error)) ([]T, error) {
	id := w.shown()
	if id == "" {
		return nil, nil
	}
	return ask(ctx, id)
}

// offers are how many prompts each MCP server of a session offers.
type offers struct {
	session agentsapi.SessionID
	prompts map[string]int
}

// offersOthers notes how many prompts a server offers now, and says whether they
// have to be listed again. Listing them starts the servers and tries those
// that failed once more, which is told as another change: only another number,
// or a server that was not seen yet, is worth it.
func (w *Workspace) offersOthers(in agentsapi.SessionID, s agentsapi.ContextServer) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.offered.session != in || w.offered.prompts == nil {
		w.offered = offers{session: in, prompts: map[string]int{}}
	}
	had, seen := w.offered.prompts[s.Name]
	w.offered.prompts[s.Name] = s.Prompts
	return !seen || had != s.Prompts
}

// tellServers tells how the servers of a session stand.
func (w *Workspace) tellServers(ctx context.Context, id agentsapi.SessionID) {
	if id != w.shown() {
		return
	}
	languages, err := w.service.LanguageServers(ctx, id)
	if err != nil {
		w.failed("The language servers were not read", err)
	}
	for _, s := range languages {
		w.tell(event(pubsub.UpdatedEvent, lsp.Event{Name: s.Name, State: lspStates[s.State], Error: problem(s.Problem), DiagnosticCount: s.Errors + s.Warnings + s.Infos + s.Hints}))
	}
	contexts, err := w.service.ContextServers(ctx, id)
	if err != nil {
		w.failed("The MCP servers were not read", err)
	}
	for _, s := range contexts {
		kind := mcptools.EventStateChanged
		if w.offersOthers(id, s) {
			kind = mcptools.EventPromptsListChanged
		}
		w.tell(event(pubsub.UpdatedEvent, mcptools.Event{Type: kind, Name: s.Name, State: mcpStates[s.State], Error: problem(s.Problem), Counts: mcptools.Counts{Tools: s.Tools, Prompts: s.Prompts, Resources: s.Resources}}))
	}
}

// LSPGetStates implements workspace.Workspace.
func (w *Workspace) LSPGetStates() (map[string]lsp.ClientInfo, error) {
	all, err := servers(w, w.ctx, w.service.LanguageServers)
	if err != nil {
		return nil, err
	}
	out := make(map[string]lsp.ClientInfo, len(all))
	for _, s := range all {
		out[s.Name] = lsp.ClientInfo{
			Name: s.Name, State: lspStates[s.State], Error: problem(s.Problem), DiagnosticCount: s.Errors + s.Warnings + s.Infos + s.Hints,
			ConnectedAt: s.Since, SessionDisabled: s.State == agentsapi.ServerOff,
		}
	}
	return out, nil
}

// LSPGetDiagnosticCounts implements workspace.Workspace.
func (w *Workspace) LSPGetDiagnosticCounts(name string) (lsp.DiagnosticCounts, error) {
	all, err := servers(w, w.ctx, w.service.LanguageServers)
	for _, s := range all {
		if s.Name == name {
			return lsp.DiagnosticCounts{Error: s.Errors, Warning: s.Warnings, Information: s.Infos, Hint: s.Hints}, nil
		}
	}
	return lsp.DiagnosticCounts{}, err
}

// LSPFileDiagnostics implements workspace.Workspace.
func (w *Workspace) LSPFileDiagnostics() (map[string]lsp.DiagnosticCounts, error) {
	all, err := servers(w, w.ctx, w.service.FileDiagnostics)
	if err != nil {
		return nil, err
	}
	out := make(map[string]lsp.DiagnosticCounts, len(all))
	for _, f := range all {
		out[f.Path] = lsp.DiagnosticCounts{Error: f.Errors, Warning: f.Warnings, Information: f.Infos, Hint: f.Hints}
	}
	return out, nil
}

// LSPRestartSingle implements workspace.Workspace.
func (w *Workspace) LSPRestartSingle(ctx context.Context, name string) error {
	_, err := w.service.RestartLanguageServer(ctx, agentsapi.NamedServer{Session: w.shown(), Name: name})
	return err
}

func (w *Workspace) switchServer(ctx context.Context, name string, off bool) error {
	_, err := w.service.SwitchServer(ctx, agentsapi.SwitchServer{Session: w.shown(), Name: name, Off: off})
	return err
}

// LSPSetSessionDisabled implements workspace.Workspace.
func (w *Workspace) LSPSetSessionDisabled(ctx context.Context, name string, disabled bool) error {
	return w.switchServer(ctx, name, disabled)
}

// MCPGetStates implements workspace.Workspace.
func (w *Workspace) MCPGetStates() (map[string]mcptools.ClientInfo, error) {
	all, err := servers(w, w.ctx, w.service.ContextServers)
	if err != nil {
		return nil, err
	}
	out := make(map[string]mcptools.ClientInfo, len(all))
	for _, s := range all {
		out[s.Name] = mcptools.ClientInfo{Name: s.Name, State: mcpStates[s.State], Error: problem(s.Problem), Counts: mcptools.Counts{Tools: s.Tools, Prompts: s.Prompts, Resources: s.Resources}, ConnectedAt: s.Since}
	}
	return out, nil
}

// MCPResources implements workspace.Workspace.
func (w *Workspace) MCPResources() map[string][]*mcptools.Resource {
	all, err := servers(w, w.ctx, w.service.Resources)
	if err != nil {
		w.failed("The resources were not read", err)
		return nil
	}
	out := map[string][]*mcptools.Resource{}
	for _, r := range all {
		out[r.Server] = append(out[r.Server], &mcptools.Resource{URI: r.URI, Name: r.Name, MIMEType: r.MIME})
	}
	return out
}

// ReadMCPResource implements workspace.Workspace.
func (w *Workspace) ReadMCPResource(ctx context.Context, name, uri string) ([]workspace.MCPResourceContents, error) {
	f, err := w.service.ReadResource(ctx, agentsapi.ResourceRef{Session: w.shown(), Server: name, URI: uri})
	if err != nil {
		return nil, err
	}
	return []workspace.MCPResourceContents{{URI: uri, MIMEType: f.MIME, Blob: f.Data}}, nil
}

// MCPReconnect implements workspace.Workspace.
func (w *Workspace) MCPReconnect(ctx context.Context, name string) error {
	_, err := w.service.ReconnectServer(ctx, agentsapi.NamedServer{Session: w.shown(), Name: name})
	return err
}

// MCPDisableForSession implements workspace.Workspace.
func (w *Workspace) MCPDisableForSession(ctx context.Context, name string) error {
	return w.switchServer(ctx, name, true)
}

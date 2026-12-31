package agentsock

import (
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
)

var (
	recordCommand         = call[agentsapi.RanCommand, agentsapi.None]{"record-command", agentsapi.Service.RecordCommand}
	promptHistory         = call[agentsapi.HistoryOf, []agentsapi.PastPrompt]{"prompt-history", agentsapi.Service.PromptHistory}
	languageServers       = call[agentsapi.SessionID, []agentsapi.LanguageServer]{"language-servers", agentsapi.Service.LanguageServers}
	restartLanguageServer = call[agentsapi.NamedServer, agentsapi.None]{"restart-language-server", agentsapi.Service.RestartLanguageServer}
	fileDiagnostics       = call[agentsapi.SessionID, []agentsapi.FileDiagnostics]{"file-diagnostics", agentsapi.Service.FileDiagnostics}
	contextServers        = call[agentsapi.SessionID, []agentsapi.ContextServer]{"context-servers", agentsapi.Service.ContextServers}
	reconnectServer       = call[agentsapi.NamedServer, agentsapi.None]{"reconnect-server", agentsapi.Service.ReconnectServer}
	switchServer          = call[agentsapi.SwitchServer, agentsapi.None]{"switch-server", agentsapi.Service.SwitchServer}
	resources             = call[agentsapi.SessionID, []agentsapi.Resource]{"resources", agentsapi.Service.Resources}
	readResource          = call[agentsapi.ResourceRef, agentsapi.File]{"read-resource", agentsapi.Service.ReadResource}
	changedFiles          = call[agentsapi.SessionID, []agentsapi.ChangedFile]{"changed-files", agentsapi.Service.ChangedFiles}
	agentKinds            = call[agentsapi.WorkspaceID, []agentsapi.AgentKind]{"agent-kinds", agentsapi.Service.AgentKinds}
)

func inspections() []server {
	return []server{recordCommand, promptHistory, languageServers, restartLanguageServer, fileDiagnostics, contextServers, reconnectServer, switchServer, resources, readResource, changedFiles, agentKinds}
}

// RecordCommand implements agentsapi.Inspections.
func (c *Client) RecordCommand(ctx context.Context, req agentsapi.RanCommand) (agentsapi.None, error) {
	return ask(ctx, c, recordCommand, req)
}

// PromptHistory implements agentsapi.Inspections.
func (c *Client) PromptHistory(ctx context.Context, req agentsapi.HistoryOf) ([]agentsapi.PastPrompt, error) {
	return ask(ctx, c, promptHistory, req)
}

// LanguageServers implements agentsapi.Inspections.
func (c *Client) LanguageServers(ctx context.Context, req agentsapi.SessionID) ([]agentsapi.LanguageServer, error) {
	return ask(ctx, c, languageServers, req)
}

// RestartLanguageServer implements agentsapi.Inspections.
func (c *Client) RestartLanguageServer(ctx context.Context, req agentsapi.NamedServer) (agentsapi.None, error) {
	return ask(ctx, c, restartLanguageServer, req)
}

// FileDiagnostics implements agentsapi.Inspections.
func (c *Client) FileDiagnostics(ctx context.Context, req agentsapi.SessionID) ([]agentsapi.FileDiagnostics, error) {
	return ask(ctx, c, fileDiagnostics, req)
}

// ContextServers implements agentsapi.Inspections.
func (c *Client) ContextServers(ctx context.Context, req agentsapi.SessionID) ([]agentsapi.ContextServer, error) {
	return ask(ctx, c, contextServers, req)
}

// ReconnectServer implements agentsapi.Inspections.
func (c *Client) ReconnectServer(ctx context.Context, req agentsapi.NamedServer) (agentsapi.None, error) {
	return ask(ctx, c, reconnectServer, req)
}

// SwitchServer implements agentsapi.Inspections.
func (c *Client) SwitchServer(ctx context.Context, req agentsapi.SwitchServer) (agentsapi.None, error) {
	return ask(ctx, c, switchServer, req)
}

// Resources implements agentsapi.Inspections.
func (c *Client) Resources(ctx context.Context, req agentsapi.SessionID) ([]agentsapi.Resource, error) {
	return ask(ctx, c, resources, req)
}

// ReadResource implements agentsapi.Inspections.
func (c *Client) ReadResource(ctx context.Context, req agentsapi.ResourceRef) (agentsapi.File, error) {
	return ask(ctx, c, readResource, req)
}

// ChangedFiles implements agentsapi.Inspections.
func (c *Client) ChangedFiles(ctx context.Context, req agentsapi.SessionID) ([]agentsapi.ChangedFile, error) {
	return ask(ctx, c, changedFiles, req)
}

// AgentKinds implements agentsapi.Inspections.
func (c *Client) AgentKinds(ctx context.Context, req agentsapi.WorkspaceID) ([]agentsapi.AgentKind, error) {
	return ask(ctx, c, agentKinds, req)
}

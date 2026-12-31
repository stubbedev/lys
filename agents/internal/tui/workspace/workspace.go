// Package workspace defines the Workspace interface used by all
// frontends (TUI, CLI) to interact with a running workspace. Two
// implementations exist: one wrapping a local app.App instance and one
// wrapping the HTTP client SDK.
package workspace

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/agents/internal/tui/agent"
	mcptools "github.com/stubbedev/lys/agents/internal/tui/agent/tools/mcp"
	"github.com/stubbedev/lys/agents/internal/tui/catalog"
	"github.com/stubbedev/lys/agents/internal/tui/checkpoints"
	"github.com/stubbedev/lys/agents/internal/tui/commands"
	"github.com/stubbedev/lys/agents/internal/tui/config"
	"github.com/stubbedev/lys/agents/internal/tui/history"
	"github.com/stubbedev/lys/agents/internal/tui/lsp"
	"github.com/stubbedev/lys/agents/internal/tui/message"
	"github.com/stubbedev/lys/agents/internal/tui/oauth"
	"github.com/stubbedev/lys/agents/internal/tui/proto"
	"github.com/stubbedev/lys/agents/internal/tui/question"
	"github.com/stubbedev/lys/agents/internal/tui/session"
	"github.com/stubbedev/lys/agents/internal/tui/skills"
	"github.com/stubbedev/lys/agents/internal/tui/subagents"
)

// Reasons the coder agent may be unavailable, returned by
// Workspace.AgentReadyErr so callers can tell a genuinely
// uninitialized agent apart from a lost server connection.
var (
	// ErrAgentNotInitialized means the workspace exists but its coder
	// agent has not been configured/initialized (e.g. no model set).
	ErrAgentNotInitialized = errors.New("coder agent is not initialized")
)

// ConnectionState describes the health of the client-server link as
// reported by the [ClientWorkspace] subscription loop.
type (
	ConnectionState int
)

const (
	// ConnectionDegraded means the event stream is down (or the workspace
	// was lost server-side) and the client is retrying or re-registering
	// in the background.
	ConnectionDegraded ConnectionState = iota
	// ConnectionRecovered means the event stream was re-established,
	// possibly against a re-created workspace.
	ConnectionRecovered
)

// ConnectionEvent is delivered to the TUI as a tea.Msg on degraded and
// recovered transitions of the client-server link. Local (in-process)
// workspaces never emit it.
type (
	ConnectionEvent struct {
		State ConnectionState
		// Err is the most recent failure, set when State is
		// ConnectionDegraded.
		Err error
		// Stuck marks a degraded connection that has resisted repeated
		// recovery attempts. The loop keeps retrying regardless; the UI
		// should escalate from a transient notice to a persistent error.
		Stuck bool
	}
)

// AgentModel holds the model information exposed to the UI.
type (
	AgentModel struct {
		CatalogCfg catalog.Model
		ModelCfg   config.SelectedModel
	}
)

// Workspace is the main abstraction consumed by the TUI and CLI. It
// groups every operation a frontend needs to perform against a running
// workspace, regardless of whether the workspace is in-process or
// remote.
type (
	Workspace interface {
		// Sessions
		CreateSession(ctx context.Context, title string) (session.Session, error)
		GetSession(ctx context.Context, sessionID string) (session.Session, error)
		ListSessions(ctx context.Context) ([]session.Session, error)
		// RenameSession changes only the session's title; usage, summary
		// and compaction fields are never rewritten from a client copy.
		RenameSession(ctx context.Context, sessionID, title string) error
		DeleteSession(ctx context.Context, sessionID string) error
		// SetCurrentSession reports the session this client is currently
		// viewing. Empty sessionID clears the entry (e.g. landing screen).
		// In single-client local mode this is a no-op. In client/server
		// mode it informs the server's per-client presence map so other
		// observers can compute attached-client counts per session.
		SetCurrentSession(ctx context.Context, sessionID string) error

		// Messages
		ListMessages(ctx context.Context, sessionID string) ([]message.Message, error)
		ListUserMessages(ctx context.Context, sessionID string) ([]message.Message, error)
		// PromptHistory returns the prompt-history entries of the session's
		// user messages, newest first; an empty sessionID reads every session.
		PromptHistory(ctx context.Context, sessionID string) ([]message.PromptHistoryEntry, error)

		// Checkpoints
		// ListCheckpoints returns the per-turn working-tree snapshots
		// recorded for a session, oldest first.
		ListCheckpoints(ctx context.Context, sessionID string) ([]checkpoints.Checkpoint, error)
		// Rewind restores a session to the state just before the given
		// user message was sent: the transcript, the files on disk, or
		// both. It fails while the session is busy.
		Rewind(ctx context.Context, sessionID, messageID string, mode checkpoints.Mode) error

		// Agent
		AgentRun(ctx context.Context, sessionID, prompt string, attachments ...message.Attachment) error
		AgentRunShellCommand(ctx context.Context, sessionID, command string, termWidth int, onProgress func(string), isFirstMessage bool) (proto.ShellCommandResponse, error)
		// AgentCancel stops everything the session is doing: the active
		// run, queued prompts, accepted runs, and the background subagents
		// it dispatched.
		AgentCancel(sessionID string) error
		AgentIsBusy(ctx context.Context) (bool, error)
		AgentIsSessionBusy(ctx context.Context, sessionID string) (bool, error)
		AgentModel(ctx context.Context) (AgentModel, error)
		AgentIsReady(ctx context.Context) bool
		// AgentReadyErr reports nil when the coder agent is ready to accept
		// work, or a descriptive error otherwise: ErrAgentNotInitialized
		// when the agent simply isn't set up, or ErrServerUnreachable
		// (wrapped) when the client could not reach the server to find out.
		// It lets the UI show an actionable message instead of collapsing
		// both cases into "agent offline".
		AgentReadyErr(ctx context.Context) error
		AgentQueuedPromptsList(ctx context.Context, sessionID string) ([]string, error)
		AgentClearQueue(sessionID string) error
		AgentSummarize(ctx context.Context, sessionID, instructions string) error
		// AgentSetGoal sets the session goal the agent works toward until a
		// judge finds it met, replacing any earlier one. An empty condition
		// clears it. It does not start a turn.
		AgentSetGoal(ctx context.Context, sessionID, condition string) error
		UpdateAgentModel(ctx context.Context) error
		InitCoderAgent(ctx context.Context) error
		GetDefaultSmallModel(providerID catalog.InferenceProvider) (config.SelectedModel, error)

		// Questions
		//
		// QuestionAnswer resolves the pending question with responses.
		QuestionAnswer(ctx context.Context, responses []question.Answer) bool

		// QuestionCancel cancels the pending question.
		QuestionCancel(ctx context.Context) bool

		// FileTracker
		FileTrackerRecordRead(ctx context.Context, sessionID, path string) error
		FileTrackerLastReadTime(ctx context.Context, sessionID, path string) (time.Time, error)
		FileTrackerListReadFiles(ctx context.Context, sessionID string) ([]string, error)

		// History
		ListSessionHistory(ctx context.Context, sessionID string) ([]history.File, error)

		LSPGetStates() (map[string]lsp.ClientInfo, error)
		LSPGetDiagnosticCounts(name string) (lsp.DiagnosticCounts, error)
		// LSPFileDiagnostics aggregates every server's current diagnostics into
		// per-file severity counts. It backs the transcript's live diagnostics
		// overlay, which needs to know that a file is clean now, not just that
		// some server somewhere still counts problems.
		LSPFileDiagnostics() (map[string]lsp.DiagnosticCounts, error)
		LSPRestartSingle(ctx context.Context, name string) error
		LSPSetSessionDisabled(ctx context.Context, name string, disabled bool) error

		// Config (read-only data)
		Config() *config.Config
		WorkingDir() string

		// Providers are those that can be set up, with their models.
		Providers() ([]catalog.Provider, error)
		// SignInFlow is how a provider is signed in to, false for one that takes a
		// key.
		SignInFlow(providerID catalog.InferenceProvider) (oauth.DeviceFlow, bool)
		// TestProvider asks a provider that need not be saved for an answer.
		TestProvider(ctx context.Context, provider config.ProviderConfig) error
		CustomCommands() []commands.CustomCommand
		SkillStates() []*skills.SkillState

		// Config mutations (proxied to server in client mode)
		UpdatePreferredModel(scope config.Scope, modelType config.SelectedModelType, model config.SelectedModel) error
		// SignedIn takes over what a sign-in to a provider brought.
		SignedIn(ctx context.Context) error
		SetConfigField(scope config.Scope, key string, value any) error
		ProviderSettings(providerID catalog.InferenceProvider) (config.ProviderConfig, bool, error)
		UpdateProvider(ctx context.Context, scope config.Scope, providerID catalog.InferenceProvider, update config.ProviderUpdate) error
		RemoveProvider(ctx context.Context, scope config.Scope, providerID catalog.InferenceProvider) error
		ImportCopilot() bool

		// Project lifecycle
		InitializePrompt() (string, error)
		ActiveSubagents() []SubagentInfo
		RunningSubagents(parentSessionID string) []RunningSubagentInfo
		// RunningJobs reports the background shell jobs a session started,
		// oldest first, terminal ones included so a viewer can reap a row
		// when its job ends.
		RunningJobs(parentSessionID string) []RunningJobInfo
		// SteerAgent delivers a user message to a running sub-agent's own
		// session: persisted to the child session and injected into its next
		// step. It errors when the child is not running or (in client mode)
		// steering is not wired for the remote protocol yet.
		SteerAgent(ctx context.Context, childSessionID, text string) error
		// ResumeAgent continues an interrupted sub-agent in its own session,
		// which keeps the provider's cached prefix for that conversation. It
		// errors when the agent finished cleanly or (in client mode) resuming
		// is not wired for the remote protocol yet.
		ResumeAgent(ctx context.Context, childSessionID string) error

		// MCP operations (server-side in client mode)
		MCPGetStates() (map[string]mcptools.ClientInfo, error)
		MCPResources() map[string][]*mcptools.Resource
		ReadMCPResource(ctx context.Context, name, uri string) ([]MCPResourceContents, error)
		ListMCPPrompts(ctx context.Context) ([]commands.MCPPrompt, error)
		GetMCPPrompt(clientID, promptID string, args map[string]string) (string, error)
		MCPReconnect(ctx context.Context, name string) error
		MCPDisableForSession(ctx context.Context, name string) error

		// Events
		Subscribe(program *tea.Program)
		Shutdown()
	}
)

// SubagentInfo holds the minimal frontend-facing data for an active subagent.
type (
	SubagentInfo struct {
		Name        string
		Description string
	}
)

// RunningSubagentInfo holds frontend-facing data for a currently running
// subagent instance, enriched with session token counts.
type (
	RunningSubagentInfo struct {
		ChildSessionID   string
		ParentSessionID  string
		Name             string
		Color            string
		Model            string
		Status           subagents.RunStatus
		StartedAt        time.Time
		PromptTokens     int64
		CompletionTokens int64
	}
)

// RunningJobInfo holds frontend-facing data for one background shell job
// of a session: enough to render its row in the background tasks strip.
type (
	RunningJobInfo struct {
		ID        string
		Command   string
		State     agent.JobState
		StartedAt time.Time
		Elapsed   time.Duration
	}
)

// MCPResourceContents holds the contents of an MCP resource.
type (
	MCPResourceContents = proto.MCPResourceContents
)

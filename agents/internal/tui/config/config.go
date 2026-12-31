package config

import (
	"maps"
	"slices"

	"github.com/stubbedev/lys/agents/internal/tui/catalog"
	"github.com/stubbedev/lys/agents/internal/tui/csync"
	"github.com/stubbedev/lys/agents/internal/tui/oauth"
	desktop "github.com/stubbedev/lys/desktop/config"
)

type (
	SelectedModelType string
)

// String returns the string representation of the [SelectedModelType].
func (s SelectedModelType) String() string {
	return string(s)
}

const (
	SelectedModelTypeLarge SelectedModelType = "large"
	SelectedModelTypeSmall SelectedModelType = "small"
)

const (
	AgentCoder string = "coder"
	AgentTask  string = "task"
	// AgentFast is the task agent's cheap twin: same tool set, run on the
	// small model. It exists so fanning work out in parallel has a
	// zero-config target that does not cost a large-model call per branch.
	AgentFast string = "fast"
)

type (
	SelectedModel struct {
		// The model id as used by the provider API.
		// Required.
		Model string `json:"model" jsonschema:"required,description=The model ID as used by the provider API,example=gpt-4o"`
		// The model provider, same as the key/id used in the providers config.
		// Required.
		Provider catalog.InferenceProvider `json:"provider" jsonschema:"required,description=The model provider ID that matches a key in the providers config,example=openai"`

		// Only used by models that use the openai provider and need this set.
		ReasoningEffort string `json:"reasoning_effort,omitempty" jsonschema:"description=Reasoning effort level for OpenAI models that support it,enum=low,enum=medium,enum=high"`

		// Used by anthropic models that can reason to indicate if the model should think.
		Think bool `json:"think,omitempty" jsonschema:"description=Enable thinking mode for Anthropic models that support reasoning"`

		// Overrides the default model configuration.
		MaxTokens        int64    `json:"max_tokens,omitempty" jsonschema:"description=Maximum tokens for model responses; reserved from the same context window as the prompt so a high value shrinks the usable input budget,maximum=200000,example=4096"`
		Temperature      *float64 `json:"temperature,omitempty" jsonschema:"description=Sampling temperature,minimum=0,maximum=1,example=0.7"`
		TopP             *float64 `json:"top_p,omitempty" jsonschema:"description=Top-p (nucleus) sampling parameter,minimum=0,maximum=1,example=0.9"`
		TopK             *int64   `json:"top_k,omitempty" jsonschema:"description=Top-k sampling parameter"`
		FrequencyPenalty *float64 `json:"frequency_penalty,omitempty" jsonschema:"description=Frequency penalty to reduce repetition"`
		PresencePenalty  *float64 `json:"presence_penalty,omitempty" jsonschema:"description=Presence penalty to increase topic diversity"`

		// Override provider specific options.
		ProviderOptions map[string]any `json:"provider_options,omitempty" jsonschema:"description=Additional provider-specific options for the model"`
	}
)

type (
	ProviderConfig struct {
		// The provider's id.
		ID catalog.InferenceProvider `json:"id,omitempty" jsonschema:"description=Unique identifier for the provider,example=openai"`
		// The provider's name, used for display purposes.
		Name string `json:"name,omitempty" jsonschema:"description=Human-readable name for the provider,example=OpenAI"`
		// The provider's API endpoint.
		BaseURL string `json:"base_url,omitempty" jsonschema:"description=Base URL for the provider's API,format=uri,example=https://api.openai.com/v1"`
		// The provider type, e.g. "openai", "anthropic", etc. if empty it defaults to openai.
		Type catalog.Type `json:"type,omitempty" jsonschema:"description=Provider type that determines the API format,default=openai"`
		// The configured API key template.
		APIKey string `json:"api_key,omitempty" jsonschema:"description=API key for authentication with the provider,example=$OPENAI_API_KEY"`
		// OAuthToken for providers that use OAuth2 authentication.
		OAuthToken *oauth.Token `json:"oauth,omitempty" jsonschema:"description=OAuth2 token for authentication with the provider"`
		// Marks the provider as disabled.
		Disable bool `json:"disable,omitempty" jsonschema:"description=Whether this provider is disabled,default=false"`

		// Extra headers to send with each request to the provider. Values
		// run through shell expansion at config-load time, so $VAR and
		// $(cmd) work the same way they do in MCP headers. A header whose
		// value resolves to the empty string (unset bare $VAR under
		// lenient nounset, $(echo), or literal "") is omitted from the
		// outgoing request rather than sent as "Header:".
		ExtraHeaders map[string]string `json:"extra_headers,omitempty" jsonschema:"description=Additional HTTP headers to send with requests"`

		// DisableHTTP2 forces HTTP/1.1 for this provider. Needed for gateways
		// that are broken only on their HTTP/2 path -- ai.eu.corti.app answers
		// 413 to any body over ~64KB over HTTP/2 while serving the same body
		// fine over HTTP/1.1, which makes it reject every lys turn.
		DisableHTTP2 bool `json:"disable_http2,omitempty" jsonschema:"description=Force HTTP/1.1 for this provider - for gateways that mishandle HTTP/2 request bodies,default=false"`

		ProviderOptions map[string]any `json:"provider_options,omitempty" jsonschema:"description=Additional provider-specific options for this provider"`

		APIVersion string `json:"api_version,omitempty" jsonschema:"description=Azure OpenAI API version (Azure only); falls back to $AZURE_OPENAI_API_VERSION,example=2025-01-01-preview"`
		Project    string `json:"project,omitempty" jsonschema:"description=Google Cloud project (Vertex AI only); falls back to $VERTEXAI_PROJECT"`
		Location   string `json:"location,omitempty" jsonschema:"description=Google Cloud location (Vertex AI only); falls back to $VERTEXAI_LOCATION,example=us-east5"`
		Region     string `json:"region,omitempty" jsonschema:"description=AWS region (Bedrock only); falls back to the AWS SDK's own resolution,example=us-east-1"`
		Profile    string `json:"profile,omitempty" jsonschema:"description=AWS shared config profile (Bedrock only); falls back to $AWS_PROFILE"`

		// AutoDiscoverModels controls model discovery via /v1/models endpoint.
		// When Models is empty and this is nil or true, lys auto-discovers
		// models. When true and Models is non-empty, discovered models are
		// merged in (user-specified models take precedence). When false,
		// only explicitly listed models are used.
		AutoDiscoverModels *bool `json:"discover_models,omitempty" jsonschema:"description=Auto-discover models from /v1/models endpoint. When true with existing models they are merged (yours win),default=true"`

		// Problem is why the provider cannot be asked, or did not list its
		// models, empty for neither.
		Problem string `json:"-"`

		// The provider models
		Models []catalog.Model `json:"models,omitempty" jsonschema:"description=List of models available from this provider"`
	}
)

// ToProvider converts the [ProviderConfig] to a [catalog.Provider].
func (c *ProviderConfig) ToProvider() catalog.Provider {
	return catalog.Provider{
		Name:   c.Name,
		ID:     c.ID,
		Models: slices.Clone(c.Models),
	}
}

type (
	MCPType string
)

const (
	MCPStdio MCPType = "stdio"
	MCPHttp  MCPType = MCPType(desktop.AgentMCPHTTP)
)

type (
	MCPConfig struct {
		Command       string            `json:"command,omitempty" jsonschema:"description=Command to execute for stdio MCP servers,example=npx"`
		Env           map[string]string `json:"env,omitempty" jsonschema:"description=Environment variables to set for the MCP server"`
		Args          []string          `json:"args,omitempty" jsonschema:"description=Arguments to pass to the MCP server command"`
		Type          MCPType           `json:"type" jsonschema:"required,description=Type of MCP connection,enum=stdio,enum=sse,enum=http,default=stdio"`
		URL           string            `json:"url,omitempty" jsonschema:"description=URL for HTTP or SSE MCP servers,format=uri,example=http://localhost:3000/mcp"`
		Disabled      bool              `json:"disabled,omitempty" jsonschema:"description=Whether this MCP server is disabled,default=false"`
		DisabledTools []string          `json:"disabled_tools,omitempty" jsonschema:"description=List of tools from this MCP server to disable,example=get-library-doc"`
		Timeout       int               `json:"timeout,omitempty" jsonschema:"description=Timeout in seconds for MCP server connections,default=10,example=30,example=60,example=120"`

		// ToolSearch defer-loads this server's tools behind a search tool
		// instead of expanding every tool schema into the model's context.
		// nil means the default, which is to defer; false opts the server
		// back into eager loading. See DeferToolSearch.
		ToolSearch *bool `json:"tool_search,omitempty" jsonschema:"description=Defer-load this server's tools behind a search tool instead of expanding every schema into context (default true; set false to load eagerly)"`

		// Headers are HTTP headers for HTTP/SSE MCP servers. Values run
		// through shell expansion at MCP startup, so $VAR and $(cmd)
		// work. A header whose value resolves to the empty string (unset
		// bare $VAR under lenient nounset, $(echo), or literal "") is
		// omitted from the outgoing request rather than sent as
		// "Header:".
		Headers map[string]string `json:"headers,omitempty" jsonschema:"description=HTTP headers for HTTP/SSE MCP servers"`

		// OAuth enables the MCP OAuth 2.1 authorization flow for HTTP
		// transport servers. When true, the client uses dynamic client
		// registration and opens a browser for the user to authorize.
		// Tokens are persisted automatically. Only supported for type=http.
		OAuth bool `json:"oauth,omitempty" jsonschema:"description=Enable OAuth 2.1 authorization flow for this MCP server (HTTP transport only),default=false"`

		// OAuthToken is the persisted OAuth token for this server. It is
		// managed internally and stored in the global data config.
		OAuthToken *oauth.Token `json:"oauth_token,omitempty" jsonschema:"-"`
	}
)

type (
	LSPConfig struct {
		Disabled  bool              `json:"disabled,omitempty" jsonschema:"description=Whether this LSP server is disabled,default=false"`
		Command   string            `json:"command,omitempty" jsonschema:"description=Command to execute for the LSP server,example=gopls"`
		Args      []string          `json:"args,omitempty" jsonschema:"description=Arguments to pass to the LSP server command"`
		Env       map[string]string `json:"env,omitempty" jsonschema:"description=Environment variables to set to the LSP server command"`
		FileTypes []string          `json:"filetypes,omitempty" jsonschema:"description=File types this LSP server handles,example=go,example=mod,example=rs,example=c,example=js,example=ts"`
		Options   map[string]any    `json:"options,omitempty" jsonschema:"description=LSP server-specific settings passed during initialization"`
		Timeout   int               `json:"timeout,omitempty" jsonschema:"description=Timeout in seconds for LSP server initialization,default=30,example=60,example=120"`
	}
)

type (
	TUIOptions struct {
		// CompactMode renders every tool call in the transcript as one line
		// instead of its full renderer. Readers go through Compact.
		CompactMode bool `json:"compact_mode,omitempty" jsonschema:"description=Render every tool call in the transcript as a one-line row instead of its full renderer,default=false"`
		// DiffMode picks the diff layout. Readers go through Diff.
		DiffMode string `json:"diff_mode,omitempty" jsonschema:"description=How file diffs render in the transcript: auto picks split or unified to fit the terminal\\, unified always renders inline\\, split always renders side by side,enum=auto,enum=unified,enum=split,default=auto"`
		Theme    string `json:"theme,omitempty" jsonschema:"description=Color theme for the TUI. Overrides the provider-based default theme,example=charmtone,example=catppuccin-mocha,example=gruvbox-dark"`

		// Icons picks the glyph set. Readers go through IconSet.
		Icons string `json:"icons,omitempty" jsonschema:"description=Glyph set the TUI draws with: nerd font icons\\, plain Unicode glyphs\\, or 7-bit ASCII fallbacks,enum=nerd,enum=unicode,enum=ascii,default=nerd"`
		// Animations runs the TUI's spinners and transitions. Readers go
		// through AnimationsEnabled.
		Animations *bool `json:"animations,omitempty" jsonschema:"description=Animate spinners and transitions in the TUI. Disabling renders static frames for reduced-motion setups and screen readers,default=true"`
		// Color says when the TUI emits colour. Readers go through ColorMode.
		Color string `json:"color,omitempty" jsonschema:"description=When the TUI emits colour: auto when the terminal supports it\\, always even where it looks unsupported\\, never for plain text,enum=auto,enum=always,enum=never,default=auto"`

		Completions       Completions `json:"completions,omitzero" jsonschema:"description=Completions UI options"`
		Scrollbar         string      `json:"scrollbar,omitempty" jsonschema:"description=Chat scrollbar visibility,enum=default,enum=always,enum=never,default=default"`
		Mouse             *bool       `json:"mouse,omitempty" jsonschema:"description=Enable terminal mouse capture for selection\\, clicks\\, and scrolling in the TUI. Disable to let the terminal emulator or tmux handle text selection and copy/paste,default=true"`
		ExitBanner        ExitBanner  `json:"exit_banner,omitempty" jsonschema:"description=Exit banner style after quitting lys,enum=default,enum=compact,enum=none,default=default"`
		DialogPlacement   string      `json:"dialog_placement,omitempty" jsonschema:"description=Where floating dialogs (command palette\\, sessions\\, models\\, themes\\, ...) anchor on screen: the bottom edge like which-key popups\\, or the top like noice.nvim,enum=bottom,enum=top,default=bottom"`
		GitStatus         *bool       `json:"git_status,omitempty" jsonschema:"description=Show git branch and working-tree status in the compact header,default=true"`
		ShowThinking      *bool       `json:"show_thinking,omitempty" jsonschema:"description=Render model reasoning (thinking) blocks in the transcript. Reasoning is still requested\\, streamed and stored when disabled - only the rendering is suppressed,default=true"`
		TextareaMinHeight *int        `json:"textarea_min_height,omitempty" jsonschema:"description=Minimum height of the prompt textarea in rows. The textarea grows to fit content\\, so this only sets the collapsed floor. Values below 1 are clamped to 1.,default=1,example=1,example=3,example=5"`
		InlineImages      *bool       `json:"inline_images,omitempty" jsonschema:"description=Draw images in the transcript and the editor when the terminal supports a graphics protocol (kitty or Ghostty\\, also inside tmux with allow-passthrough on). Disable on terminals that draw them badly; images then show as their alt text.,default=true"`
		InlineImageRows   *int        `json:"inline_image_rows,omitempty" jsonschema:"description=Most rows an inline image thumbnail takes in the transcript and above the editor. Values below 1 are clamped to 1.,default=6,example=4,example=10"`

		// Keybinds rebinds TUI keys. Keys are stable action names (e.g.
		// "editor.send_message"); values are one key or a list of keys. Overrides
		// merge over the built-in defaults: only the listed actions change.
		Keybinds map[string]KeybindList `json:"keybinds,omitempty" jsonschema:"description=Rebind TUI keys. Maps a stable action name (e.g. editor.send_message or chat.copy) to one key or a list of keys. Only listed actions change; everything else keeps its default binding"`
	}
)

// KeybindOverrides returns the user's key overrides as plain string slices.
// The nil receiver and the unset map both mean "all defaults".
func (t *TUIOptions) KeybindOverrides() map[string][]string {
	if t == nil || len(t.Keybinds) == 0 {
		return nil
	}
	overrides := make(map[string][]string, len(t.Keybinds))
	for action, keys := range t.Keybinds {
		overrides[action] = keys
	}
	return overrides
}

// ShowGitStatus reports whether the compact header includes the git branch
// and working-tree status segment. The nil receiver and the unset pointer
// both mean enabled.
func (t *TUIOptions) ShowGitStatus() bool {
	return t == nil || t.GitStatus == nil || *t.GitStatus
}

// ShouldShowThinking reports whether reasoning (thinking) blocks render in
// the transcript. The nil receiver and the unset pointer both mean enabled.
func (t *TUIOptions) ShouldShowThinking() bool {
	return t == nil || t.ShowThinking == nil || *t.ShowThinking
}

// Compact reports whether the transcript renders tool calls as one-line
// rows (options.tui.compact_mode). The nil receiver and the unset value
// both mean [CompactOff]. Callers must use this instead of reading the
// field: TUI may be nil, and a raw bool at the call site is what left the
// option unused.
func (t *TUIOptions) Compact() CompactMode {
	return CompactMode(t != nil && t.CompactMode)
}

// Diff returns the diff layout in effect (options.tui.diff_mode). An
// unset or unrecognised value means [DiffModeAuto]. Callers must use this
// instead of reading the field: TUI may be nil.
func (t *TUIOptions) Diff() DiffMode {
	if t == nil || t.DiffMode == "" {
		return DiffModeAuto
	}
	return DiffMode(t.DiffMode)
}

// IconSet returns the glyph set in effect (options.tui.icons). The nil
// receiver and the unset value both mean [IconSetNerd]. Callers must use
// this instead of reading the field: TUI may be nil.
func (t *TUIOptions) IconSet() IconSet {
	if t == nil || t.Icons == "" {
		return IconSetNerd
	}
	return IconSet(t.Icons)
}

// AnimationsEnabled reports whether the TUI animates (options.tui.animations).
// The nil receiver and the unset pointer both mean enabled.
func (t *TUIOptions) AnimationsEnabled() bool {
	return t == nil || t.Animations == nil || *t.Animations
}

// ColorMode returns when the TUI emits colour (options.tui.color). The nil
// receiver and the unset value both mean [ColorAuto]. Callers must use
// this instead of reading the field: TUI may be nil.
func (t *TUIOptions) ColorMode() ColorMode {
	if t == nil || t.Color == "" {
		return ColorAuto
	}
	return ColorMode(t.Color)
}

// Dialog anchor placements: "bottom" anchors floating dialogs to the
// bottom edge of the screen (which-key style), "top" floats them at the
// top (noice.nvim style).
const (
	DialogPlacementBottom = "bottom"
	DialogPlacementTop    = "top"
)

// InlineImagesEnabled reports whether images are drawn where the terminal
// supports it (options.tui.inline_images). The nil receiver and the unset
// pointer both mean enabled.
func (t *TUIOptions) InlineImagesEnabled() bool {
	return t == nil || t.InlineImages == nil || *t.InlineImages
}

// DefaultInlineImageRows is the thumbnail row cap when
// options.tui.inline_image_rows is unset.
const (
	DefaultInlineImageRows = 6
)

// ImageRows returns the thumbnail row cap, at least one row.
func (t *TUIOptions) ImageRows() int {
	if t == nil || t.InlineImageRows == nil {
		return DefaultInlineImageRows
	}
	return max(1, *t.InlineImageRows)
}

// DefaultTextareaMinHeight is the prompt textarea's minimum height in rows
// when options.tui.textarea_min_height is unset.
const (
	DefaultTextareaMinHeight = 1
)

// MinTextareaHeight returns the prompt textarea's minimum height in rows.
// Unset values fall back to DefaultTextareaMinHeight; values below one are
// clamped to one so the prompt never collapses to zero rows.
func (t *TUIOptions) MinTextareaHeight() int {
	if t == nil || t.TextareaMinHeight == nil {
		return DefaultTextareaMinHeight
	}
	return max(1, *t.TextareaMinHeight)
}

// Placement returns the dialog placement (see the DialogPlacement*
// constants), defaulting to the bottom-anchored panel. Callers must use
// this instead of reading the field: TUI may be nil.
func (t *TUIOptions) Placement() string {
	if t == nil || t.DialogPlacement == "" {
		return DialogPlacementBottom
	}
	return t.DialogPlacement
}

// ScrollbarMode returns the chat scrollbar visibility setting; the nil
// receiver means the default ("" - decide from content). Callers must
// use this instead of reading the field: TUI may be nil.
func (t *TUIOptions) ScrollbarMode() string {
	if t == nil {
		return ""
	}
	return t.Scrollbar
}

// Completions defines options for the completions UI.
type (
	Completions struct {
		MaxDepth *int `json:"max_depth,omitempty" jsonschema:"description=Maximum directory depth the @-mention file picker lists (0 means unlimited),default=0,example=10"`
		MaxItems *int `json:"max_items,omitempty" jsonschema:"description=Maximum number of files the @-mention file picker lists (0 means unlimited),default=1000,example=100"`
	}
)

// Completion defaults. TestOptionDefaultsMatchSchema holds the schema's
// default for each field to these.
const (
	DefaultCompletionMaxDepth = 0
	DefaultCompletionMaxItems = 1000
)

// Limits returns the completion limits in effect: the configured ones, or
// the defaults. Zero means unlimited.
func (c Completions) Limits() (depth, items int) {
	return ptrValOr(c.MaxDepth, DefaultCompletionMaxDepth), ptrValOr(c.MaxItems, DefaultCompletionMaxItems)
}

// CompletionLimits returns the configured completion limits, nil-safe:
// a missing options.tui section means nothing is pinned, so callers
// apply their own built-in caps. Callers must go through this method,
// never read Options.TUI.Completions directly - TUI may be nil.
func (t *TUIOptions) CompletionLimits() (depth, items int) {
	if t == nil {
		return 0, 0
	}
	return t.Completions.Limits()
}

// MemoryOptions configures the agent's durable cross-session memory.
type (
	MemoryOptions struct {
		Enabled *bool `json:"enabled,omitempty" jsonschema:"description=Let the agent keep durable notes across sessions and load their index into every session,default=true"`
	}
)

// DiffMode says how a file diff renders in the transcript.
type (
	DiffMode string
)

// Diff mode values. They are untyped so a config field holding the raw
// string compares to them directly; readers take the typed form from
// [TUIOptions.Diff].
const (
	// DiffModeAuto picks split or unified to fit the terminal width. It is
	// also what an unset option means.
	DiffModeAuto = "auto"
	// DiffModeUnified renders diffs inline, one file at a time.
	DiffModeUnified = "unified"
	// DiffModeSplit renders diffs side by side.
	DiffModeSplit = "split"
)

// CompactMode says how the transcript renders a tool call.
type (
	CompactMode bool
)

const (
	// CompactOn renders a tool call as a single-line row.
	CompactOn CompactMode = true
)

// IconSet names the glyph set the TUI draws with, so a terminal without a
// Nerd Font - or a screen reader - gets glyphs it can show.
type (
	IconSet string
)

// Icon set values; readers take the typed form from [TUIOptions.IconSet].
const (
	// IconSetNerd is Nerd Font icons, private-use glyphs included. The
	// default.
	IconSetNerd = "nerd"
	// IconSetUnicode is plain Unicode: no private-use glyphs, so an
	// unpatched font still draws every icon.
	IconSetUnicode = "unicode"
	// IconSetASCII is 7-bit ASCII only, for terminals and readers that
	// cannot render the others.
	IconSetASCII = "ascii"
)

// ColorMode says when the TUI emits colour.
type (
	ColorMode string
)

// Colour values; readers take the typed form from [TUIOptions.ColorMode].
const (
	// ColorAuto emits colour when the terminal supports it. The default.
	ColorAuto = "auto"
	// ColorNever emits no colour at all: plain text for monochrome
	// terminals, logs and screen readers.
	ColorNever = "never"
)

// Scrollbar visibility options.
const (
	ScrollbarDefault = "default" // Auto-hide after 2 seconds
	ScrollbarAlways  = "always"  // Always show when content exceeds viewport
	ScrollbarNever   = "never"   // Never show scrollbar
)

// Notification styles.
const (
	NotificationsAuto     = "auto"
	NotificationsNative   = "native"
	NotificationsOSC      = "osc"
	NotificationsBell     = "bell"
	NotificationsDisabled = "disabled"
)

// ExitBanner selects what lys prints after the TUI exits.
type (
	ExitBanner string
)

const (
	// ExitBannerDefault renders the full ASCII art logo with padding. It is
	// also what the zero value and any unrecognized value fall back to.
	ExitBannerDefault ExitBanner = "default"
	// ExitBannerCompact renders only the session and resume lines, with no
	// logo and no padding. With no active session it renders nothing at all,
	// so lys exits silently.
	ExitBannerCompact ExitBanner = "compact"
	// ExitBannerNone renders nothing.
	ExitBannerNone ExitBanner = "none"
)

type (
	Options struct {
		ContextPaths []string       `json:"context_paths,omitempty" jsonschema:"description=Paths to files containing context information for the AI,example=.cursorrules,example=AGENTS.md"`
		TUI          *TUIOptions    `json:"tui,omitempty" jsonschema:"description=Terminal user interface options"`
		Memory       *MemoryOptions `json:"memory,omitempty" jsonschema:"description=Durable agent memory options"`
		Debug        bool           `json:"debug,omitempty" jsonschema:"description=Enable debug logging,default=false"`
		// DataDirectory is where lys keeps per-workspace machine-owned
		// state such as the SQLite database, logs and workspace overrides.
		// It defaults to a per-workspace directory under the global data
		// root, so nothing lys-owned is written inside the project.
		// Relative paths are resolved against the working directory;
		// absolute paths are used verbatim. After defaulting the stored
		// value is always absolute.
		DataDirectory  string   `json:"data_directory,omitempty" jsonschema:"description=Directory for storing application data. Defaults to a per-workspace directory under the global data root. Relative paths are resolved against the working directory; absolute paths are used as-is."`
		DisabledTools  []string `json:"disabled_tools,omitempty" jsonschema:"description=List of built-in tools to disable and hide from the agent,example=shell,example=web_search"`
		Progress       *bool    `json:"progress,omitempty" jsonschema:"description=Show indeterminate progress updates during long operations,default=true"`
		Notifications  string   `json:"notifications,omitempty" jsonschema:"description=Notification style to use. Options: auto (default)\\, native\\, osc\\, bell\\, disabled. Auto selects based on environment: native for local sessions\\, osc for SSH (with automatic OSC 99/777 detection).,enum=auto,enum=native,enum=osc,enum=bell,enum=disabled,default=auto"`
		DisabledSkills []string `json:"disabled_skills,omitempty" jsonschema:"description=List of skill names to disable and hide from the agent,example=lys-config"`
	}
)

type (
	MCPs map[string]MCPConfig
)

type (
	MCP struct {
		Name string    `json:"name"`
		MCP  MCPConfig `json:"mcp"`
	}
)

func (m MCPs) Sorted() []MCP {
	sorted := make([]MCP, 0, len(m))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		sorted = append(sorted, MCP{Name: k, MCP: m[k]})
	}
	return sorted
}

type (
	LSPs map[string]LSPConfig
)

type (
	Agent struct {
		ID          string `json:"id,omitempty"`
		Name        string `json:"name,omitempty"`
		Description string `json:"description,omitempty"`
		// This is the id of the system prompt used by the agent
		Disabled bool `json:"disabled,omitempty"`

		Model SelectedModelType `json:"model" jsonschema:"required,description=The model type to use for this agent,enum=large,enum=small,default=large"`

		// Overrides the context paths for this agent
		ContextPaths []string `json:"context_paths,omitempty"`
	}
)

// HookConfig defines a user-configured shell command that fires on a hook
// event (e.g. PreToolUse). This is a pure-data struct: matcher compilation
// is owned by hooks.Runner so a JSON round-trip, merge, or reload can't
// silently drop compiled state.
type (
	HookConfig struct {
		// Friendly display name shown in the TUI. Falls back to Command when empty.
		Name string `json:"name,omitempty" jsonschema:"description=Friendly display name shown in the TUI for this hook"`
		// Regex pattern tested against the tool name. Empty means match all.
		Matcher string `json:"matcher,omitempty" jsonschema:"description=Regex pattern tested against the tool name. Empty means match all tools."`
		// Shell command to execute.
		Command string `json:"command" jsonschema:"required,description=Shell command to execute when the hook fires"`
		// Timeout in seconds. Default 30.
		Timeout int `json:"timeout,omitempty" jsonschema:"description=Timeout in seconds for the hook command,default=30"`
	}
)

// DisplayName returns the hook name for display purposes. It returns Name
// when set, otherwise falls back to Command.
func (h *HookConfig) DisplayName() string {
	if h.Name != "" {
		return h.Name
	}
	return h.Command
}

// Config holds the configuration for lys.
type (
	Config struct {
		// We currently only support large/small as values here.
		Models map[SelectedModelType]SelectedModel `json:"models,omitempty" jsonschema:"description=Model configurations for different model types,example={\"large\":{\"model\":\"gpt-4o\",\"provider\":\"openai\"}}"`

		// Recently used models stored in the data directory config.
		RecentModels map[SelectedModelType][]SelectedModel `json:"recent_models,omitempty" jsonschema:"-"`

		// ReasoningEfforts remembers manual reasoning effort choices per
		// model, keyed by "provider/model", so switching models and back
		// restores each model's own effort instead of leaking the current
		// one. Stored in the data directory config.
		ReasoningEfforts map[string]string `json:"reasoning_efforts,omitempty" jsonschema:"-"`

		// The providers that are configured
		Providers *csync.Map[catalog.InferenceProvider, ProviderConfig] `json:"providers,omitempty" jsonschema:"description=AI provider configurations"`

		MCP MCPs `json:"mcp,omitempty" jsonschema:"description=Model Context Protocol server configurations"`

		LSP LSPs `json:"lsp,omitempty" jsonschema:"description=Language Server Protocol configurations"`

		Options *Options `json:"options,omitempty" jsonschema:"description=General application options"`

		Hooks map[string][]HookConfig `json:"hooks,omitempty" jsonschema:"description=User-defined shell commands that fire on hook events (e.g. PreToolUse)"`

		// Env is a map of environment variables set on startup.
		Env map[string]string `json:"env,omitempty" jsonschema:"description=Environment variables to set on startup"`

		Agents map[string]Agent `json:"-"`
	}
)

// ModelReasoningKey builds the ReasoningEfforts map key for a model.
func ModelReasoningKey(provider catalog.InferenceProvider, model string) string {
	return string(provider) + "/" + model
}

func (c *Config) EnabledProviders() []ProviderConfig {
	var enabled []ProviderConfig
	for p := range c.Providers.Seq() {
		if !p.Disable {
			enabled = append(enabled, p)
		}
	}
	return enabled
}

// IsConfigured  return true if at least one provider is configured
func (c *Config) IsConfigured() bool {
	return len(c.EnabledProviders()) > 0
}

func (c *Config) GetModel(provider catalog.InferenceProvider, model string) *catalog.Model {
	if providerConfig, ok := c.Providers.Get(provider); ok {
		for _, m := range providerConfig.Models {
			if m.ID == model {
				return &m
			}
		}
	}
	return nil
}

// IsModelAvailable returns true if the provider is enabled and the model
// exists in its catalog. Unlike GetModel, it rejects disabled providers.
func (c *Config) IsModelAvailable(provider catalog.InferenceProvider, model string) bool {
	providerConfig, ok := c.Providers.Get(provider)
	return ok && !providerConfig.Disable && c.GetModel(provider, model) != nil
}

func (c *Config) GetProviderForModel(modelType SelectedModelType) *ProviderConfig {
	model, ok := c.Models[modelType]
	if !ok {
		return nil
	}
	if providerConfig, ok := c.Providers.Get(model.Provider); ok {
		return &providerConfig
	}
	return nil
}

func (c *Config) GetModelByType(modelType SelectedModelType) *catalog.Model {
	model, ok := c.Models[modelType]
	if !ok {
		return nil
	}
	return c.GetModel(model.Provider, model.Model)
}

// Defaults of the optional boolean options, read through the nil-safe
// accessors below rather than spelled out at each reader.
const (
	DefaultProgress = true
	DefaultMouse    = true
)

// ProgressEnabled reports whether progress output is on.
func (o *Options) ProgressEnabled() bool {
	if o == nil {
		return DefaultProgress
	}
	return ptrValOr(o.Progress, DefaultProgress)
}

// MouseEnabled reports whether the TUI captures the mouse.
func (t *TUIOptions) MouseEnabled() bool {
	if t == nil {
		return DefaultMouse
	}
	return ptrValOr(t.Mouse, DefaultMouse)
}

func ptrValOr[T any](t *T, el T) T {
	if t == nil {
		return el
	}
	return *t
}

// UsableContextWindow returns the part of a model's context window that a
// request's input may occupy: the window minus the output reservation.
//
// Providers that enforce prompt + max_tokens <= context_window spend the
// output budget from the same window as the prompt, so planning against
// the raw number overstates what will actually be accepted — and the
// overstatement grows with max_tokens, which is the opposite of what
// raising it looks like it should do. Everything that measures how full
// the context is, in the agent and in the UI alike, measures against this.
//
// A window of 0 means unknown and stays 0, so callers can tell "no budget
// information" from "no budget left". A max_tokens at or above the whole
// window is a misconfiguration rather than an instruction to leave no room
// for input, and is ignored.
func UsableContextWindow(catalogCfg catalog.Model, modelCfg SelectedModel) int64 {
	cw := catalogCfg.ContextWindow
	if cw <= 0 {
		return 0
	}
	maxTokens := catalogCfg.DefaultMaxTokens
	if modelCfg.MaxTokens != 0 {
		maxTokens = modelCfg.MaxTokens
	}
	if maxTokens <= 0 || maxTokens >= cw {
		return cw
	}
	return cw - maxTokens
}

// UsableContextWindowFor resolves the model selected for modelType and
// returns its usable input budget, or 0 when the model or its window is
// unknown. The UI's context meter uses it so "70% full" means 70% of what
// the provider will accept rather than 70% of a number no request can
// reach.
func (c *Config) UsableContextWindowFor(modelType SelectedModelType) int64 {
	modelCfg, ok := c.Models[modelType]
	if !ok {
		return 0
	}
	catalogCfg := c.GetModel(modelCfg.Provider, modelCfg.Model)
	if catalogCfg == nil {
		return 0
	}
	return UsableContextWindow(*catalogCfg, modelCfg)
}

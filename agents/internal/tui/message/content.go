package message

import (
	"encoding/base64"
	"fmt"
	"time"

	"github.com/stubbedev/lys/agents/internal/tui/catalog"
	"github.com/stubbedev/lys/lib/urischeme"
)

type (
	MessageRole string
)

const (
	Assistant MessageRole = "assistant"
	User      MessageRole = "user"
	System    MessageRole = "system"
	Tool      MessageRole = "tool"
)

// QueuedPromptSeparator joins prompts that were queued behind a running
// turn into the single user message created when the queue drains. The
// transcript's queued placeholder joins with the same separator so it
// materializes into that message.
const (
	QueuedPromptSeparator = "\n\n"
)

type (
	FinishReason string
)

const (
	FinishReasonEndTurn   FinishReason = "end_turn"
	FinishReasonMaxTokens FinishReason = "max_tokens"
	FinishReasonToolUse   FinishReason = "tool_use"
	FinishReasonCanceled  FinishReason = "canceled"
	FinishReasonError     FinishReason = "error"
	// FinishReasonContentFilter is a provider safety/refusal stop
	// (Anthropic stop_reason=refusal, OpenAI content_filter, etc.).
	// The TUI renders this as a REFUSED banner rather than a silent
	// empty turn.
	FinishReasonContentFilter FinishReason = "content_filter"
	// FinishReasonInterrupted closes a turn whose process stopped before
	// the turn finished: it was found unfinished when lys next opened
	// the database.
	FinishReasonInterrupted FinishReason = "interrupted"
)

// ContentPart is one piece of a message. partType names its stored
// encoding, so a part type cannot exist without one.
//
//sumtype:decl
type (
	ContentPart interface {
		partType() partType
	}
)

type (
	ReasoningContent struct {
		Thinking   string `json:"thinking"`
		StartedAt  int64  `json:"started_at,omitempty"`
		FinishedAt int64  `json:"finished_at,omitempty"`
	}
)

func (tc ReasoningContent) String() string {
	return tc.Thinking
}

func (ReasoningContent) partType() partType { return reasoningType }

type (
	TextContent struct {
		Text string `json:"text"`
	}
)

func (tc TextContent) String() string {
	return tc.Text
}

func (TextContent) partType() partType { return textType }

type (
	ImageURLContent struct {
		URL    string `json:"url"`
		Detail string `json:"detail,omitempty"`
	}
)

func (iuc ImageURLContent) String() string {
	return iuc.URL
}

func (ImageURLContent) partType() partType { return imageURLType }

type (
	BinaryContent struct {
		Path     string
		MIMEType string
		Data     []byte
	}
)

// ReferencedImage is a picture on disk that the text of a message names.
type ReferencedImage struct {
	Name string
	Path string
}

func (ReferencedImage) partType() partType { return referencedImageType }

// ReferencedImages are the pictures that the text of the message names.
func (m *Message) ReferencedImages() []ReferencedImage {
	return PartsOf[ReferencedImage](m)
}

func (bc BinaryContent) String(p catalog.InferenceProvider) string {
	base64Encoded := base64.StdEncoding.EncodeToString(bc.Data)
	if p == catalog.InferenceProviderOpenAI {
		return urischeme.Data + bc.MIMEType + ";base64," + base64Encoded
	}
	return base64Encoded
}

func (BinaryContent) partType() partType { return binaryType }

type (
	ToolCall struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Input    string `json:"input"`
		Finished bool   `json:"finished"`
		// MCPServer names the MCP server the called tool belongs to, empty
		// for built-in and extension tools. The wire name cannot say it
		// unambiguously: a server name may hold the underscore that joins
		// it to the tool's.
		MCPServer string `json:"mcp_server,omitempty"`
	}
)

func (ToolCall) partType() partType { return toolCallType }

type (
	ToolResult struct {
		ToolCallID string `json:"tool_call_id"`
		Name       string `json:"name"`
		Content    string `json:"content"`
		Data       string `json:"data"`
		MIMEType   string `json:"mime_type"`
		Metadata   string `json:"metadata"`
		IsError    bool   `json:"is_error"`
		// Canceled marks an error result that is a deliberate stop (the user
		// cancelled the call, or the tool halted the turn) rather than a
		// failure, so it can be shown as a warning instead of an error.
		Canceled bool `json:"canceled,omitempty"`
	}
)

func (ToolResult) partType() partType { return toolResultType }

type (
	Finish struct {
		Reason  FinishReason `json:"reason"`
		Time    int64        `json:"time"`
		Message string       `json:"message,omitempty"`
		Details string       `json:"details,omitempty"`
	}
)

func (Finish) partType() partType { return finishType }

// ShellCommand stores a bang-mode shell command and its output as a
// distinct content part so it can be reconstructed on session restore.
type (
	ShellCommand struct {
		Command  string `json:"command"`
		Output   string `json:"output"`
		ExitCode int    `json:"exit_code"`
	}
)

func (ShellCommand) partType() partType { return shellCommandType }

// SubagentNote is a message a running background sub-agent pushed to its
// orchestrator through the send_message tool. It is stored as a user
// message so the orchestrator's next step reads it, but it is
// LLM-to-LLM communication rather than conversation the user wrote or
// saw: renderers skip it, and the background tasks strip is where the
// report-back surfaces.
type (
	SubagentNote struct {
		AgentName      string `json:"agent_name"`
		Handle         string `json:"handle,omitempty"`
		ChildSessionID string `json:"child_session_id,omitempty"`
		Text           string `json:"text"`
	}
)

func (sn SubagentNote) String() string {
	return fmt.Sprintf("[Message from background agent %q (handle %s)]\n%s", sn.AgentName, sn.Handle, sn.Text)
}

func (SubagentNote) partType() partType { return subagentNoteType }

// ContextNote is context lys put in front of the model on its
// own: a directory's instructions, an auto-activated skill, a
// language-server report, the execution-state snapshot, the runtime
// environment, or the prompt of a turn lys started on its own to
// keep the agent working. Nobody typed it and nobody reads it in the transcript,
// so renderers skip it like a SubagentNote. It is stored as a user
// message all the same, because a note that only lives in one step's
// request sits past every cached token and is paid for again on every
// step; a stored row has a fixed place in the history the model is sent
// and is cached like the rest of it.
type (
	ContextNote struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	}
)

func (ContextNote) partType() partType { return contextNoteType }

// ContextNotesOnly reports whether the message carries nothing but
// lys context notes (and the Finish part persistence appends to
// every non-assistant message). Such a message is history for the
// model, not conversation for the reader.
func (m *Message) ContextNotesOnly() bool {
	notes := 0
	for _, part := range m.Parts {
		switch part.(type) {
		case ContextNote:
			notes++
		case Finish:
		default:
			return false
		}
	}
	return notes > 0
}

// ShellCommands returns all ShellCommand parts from the message.
func (m *Message) ShellCommands() []ShellCommand { return PartsOf[ShellCommand](m) }

// PartOf returns the first part of m with type T, if any. Single source
// for the part-type scans the UI re-typed per call site.
func PartOf[T ContentPart](m *Message) (T, bool) {
	var zero T
	if m == nil {
		return zero, false
	}
	for _, part := range m.Parts {
		if t, ok := part.(T); ok {
			return t, true
		}
	}
	return zero, false
}

// HasPart reports whether m carries at least one part with type T.
func HasPart[T ContentPart](m *Message) bool {
	_, ok := PartOf[T](m)
	return ok
}

// PartsOf returns every part of m with type T: an empty, non-nil slice
// when there are none (nil only for a nil message).
func PartsOf[T ContentPart](m *Message) []T {
	if m == nil {
		return nil
	}
	out := []T{}
	for _, part := range m.Parts {
		if t, ok := part.(T); ok {
			out = append(out, t)
		}
	}
	return out
}

// SubagentNotesOnly reports whether the message carries nothing but
// sub-agent report-backs. Persistence appends a Finish bookkeeping part
// to every non-assistant message, so a report-back persists as
// [SubagentNote, Finish]; comparing SubagentNotes to Parts directly
// would miss that and render an empty user bubble. Finish parts carry
// no user-visible content and are ignored here.
func (m *Message) SubagentNotesOnly() bool {
	notes := 0
	for _, part := range m.Parts {
		switch part.(type) {
		case SubagentNote:
			notes++
		case Finish:
		default:
			return false
		}
	}
	return notes > 0
}

type (
	Message struct {
		ID               string
		Role             MessageRole
		SessionID        string
		Parts            []ContentPart
		Model            string
		Provider         catalog.InferenceProvider
		CreatedAt        int64
		UpdatedAt        int64
		IsSummaryMessage bool
		PrismModelName   string

		// Builders backing the two parts that grow one provider delta at a
		// time. Concatenating a string per delta copies everything received
		// so far on every token, which is quadratic in the length of the
		// response; a builder appends with amortized growth and hands back
		// the accumulated string without copying it.
		//
		// They are an optimization, never the source of truth: the parts
		// stay authoritative and a builder that has fallen out of step with
		// its part (a retry, a clone, a message read back from the database)
		// is rebuilt from it. See [Message.appendTo].
		// toolInputBuilder does the same for the input of the tool call
		// streaming now, the one toolInputID names. Calls stream one after
		// another; a provider that interleaves them only costs a rebuild
		// when the stream switches calls.
	}
)

func (m *Message) Content() TextContent {
	for _, part := range m.Parts {
		switch c := part.(type) {
		case TextContent:
			return c
		case *TextContent:
			return *c
		default:
		}
	}
	return TextContent{}
}

func (m *Message) ReasoningContent() ReasoningContent {
	for _, part := range m.Parts {
		switch c := part.(type) {
		case ReasoningContent:
			return c
		case *ReasoningContent:
			return *c
		default:
		}
	}
	return ReasoningContent{}
}

func (m *Message) ImageURLContent() []ImageURLContent { return PartsOf[ImageURLContent](m) }

func (m *Message) BinaryContent() []BinaryContent { return PartsOf[BinaryContent](m) }

func (m *Message) ToolCalls() []ToolCall { return PartsOf[ToolCall](m) }

func (m *Message) ToolResults() []ToolResult { return PartsOf[ToolResult](m) }

func (m *Message) IsFinished() bool {
	for _, part := range m.Parts {
		if _, ok := part.(Finish); ok {
			return true
		}
	}
	return false
}

func (m *Message) FinishPart() *Finish {
	for _, part := range m.Parts {
		if c, ok := part.(Finish); ok {
			return &c
		}
	}
	return nil
}

func (m *Message) FinishReason() FinishReason {
	for _, part := range m.Parts {
		if c, ok := part.(Finish); ok {
			return c.Reason
		}
	}
	return ""
}

// IsErrorLike reports whether the message finished with an error-style
// banner (a real error, a provider safety refusal or an interrupted
// turn). The TUI renders all three through the same banner path.
func (m *Message) IsErrorLike() bool {
	switch m.FinishReason() {
	case FinishReasonError, FinishReasonContentFilter, FinishReasonInterrupted:
		return true
	default:
	}
	return false
}

func (m *Message) IsThinking() bool {
	if m.ReasoningContent().Thinking != "" && m.Content().Text == "" && !m.IsFinished() {
		return true
	}
	return false
}

// ThinkingDuration returns how long the thinking phase lasted, or 0 when
// it has not finished. It deliberately reads no clock: an unfinished
// phase has no duration yet, and measuring one here would make every
// caller's render depend on when it ran (#233). A caller that wants the
// elapsed time of a phase still streaming supplies its own reference
// point.
func (m *Message) ThinkingDuration() time.Duration {
	reasoning := m.ReasoningContent()
	if reasoning.StartedAt == 0 || reasoning.FinishedAt == 0 {
		return 0
	}

	return time.Duration(reasoning.FinishedAt-reasoning.StartedAt) * time.Second
}

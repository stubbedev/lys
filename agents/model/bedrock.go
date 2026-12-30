package model

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/internal/eventstream"
	"github.com/stubbedev/lys/agents/model/internal/sigv4"
	"github.com/stubbedev/lys/desktop/config"
)

// bedrock is the Converse API of Amazon Bedrock.
type bedrock struct {
	model, origin string
	region        config.BedrockRegion
	family        family
	now           func() time.Time
}

// family is what the models of Bedrock differ in within Converse.
type family struct {
	named *regexp.Regexp
	// thinking is how a model is told to think, and efforts those it takes.
	thinking Thinking
	efforts  []agentsapi.Effort
	effortIn effortField
	// richResults is that the result of a call may hold pictures and say that it
	// failed.
	richResults bool
	cache       cachePoints
}

// effortField is where a request has the effort.
type effortField int

const (
	// effortOfConverse is the field of the API itself.
	effortOfConverse effortField = iota
	effortOfClaude
	effortOfNova
)

// cachePoints are what a request may mark the end of, for the next to begin with
// it at a lower price.
type cachePoints struct{ system, messages, tools bool }

var (
	converseEfforts = []agentsapi.Effort{agentsapi.EffortLow, agentsapi.EffortMedium, agentsapi.EffortHigh, agentsapi.EffortXHigh, agentsapi.EffortMax}
	novaEfforts     = []agentsapi.Effort{agentsapi.EffortLow, agentsapi.EffortMedium, agentsapi.EffortHigh}
	noEfforts       = []agentsapi.Effort{}
	cacheAll        = cachePoints{system: true, messages: true, tools: true}
	cacheNova       = cachePoints{system: true, messages: true}
)

// families are the models that differ, the first that a model is of.
var families = []family{
	{named: regexp.MustCompile(`anthropic\.claude-(3-7-|(opus|sonnet)-4(-1)?-\d{8}|sonnet-4-5-)`), thinking: ThinkingBudget, efforts: noEfforts, richResults: true},
	{named: regexp.MustCompile(`anthropic\.claude-(opus|haiku)-4-5-`), thinking: ThinkingBudget, efforts: noEfforts, richResults: true, cache: cacheAll},
	{named: regexp.MustCompile(`anthropic\.claude-(3-|v\d|instant)`), efforts: noEfforts, richResults: true},
	{named: regexp.MustCompile(`anthropic\.claude-`), thinking: ThinkingAdaptive, efforts: converseEfforts, effortIn: effortOfClaude, richResults: true, cache: cacheAll},
	{named: regexp.MustCompile(`amazon\.nova-2-lite-`), efforts: novaEfforts, effortIn: effortOfNova, richResults: true, cache: cacheNova},
	{named: regexp.MustCompile(`amazon\.nova-2-`), efforts: novaEfforts, effortIn: effortOfNova, richResults: true},
	{named: regexp.MustCompile(`amazon\.nova-(micro|lite|pro)-`), efforts: noEfforts, richResults: true, cache: cacheNova},
	{named: regexp.MustCompile(`amazon\.nova-`), efforts: noEfforts, richResults: true},
	{named: regexp.MustCompile(`amazon\.ergo-`), efforts: converseEfforts, cache: cachePoints{system: true, tools: true}},
}

// familyOf is the family of a model, which may be named by an inference profile
// or an ARN.
func familyOf(model string) family {
	for _, f := range families {
		if f.named.MatchString(model) {
			return f
		}
	}
	return family{efforts: converseEfforts}
}

type converseImage struct {
	Format string `json:"format"`
	Source struct {
		Bytes []byte `json:"bytes"`
	} `json:"source"`
}

type converseToolUse struct {
	ID    agentsapi.CallID `json:"toolUseId"`
	Name  string           `json:"name"`
	Input json.RawMessage  `json:"input"`
}

type converseResult struct {
	ID      agentsapi.CallID `json:"toolUseId"`
	Content []converseBlock  `json:"content"`
	Status  string           `json:"status,omitempty"`
}

type converseThoughtText struct {
	Text      string `json:"text"`
	Signature string `json:"signature,omitempty"`
}

type converseThought struct {
	Text     *converseThoughtText `json:"reasoningText,omitempty"`
	Redacted []byte               `json:"redactedContent,omitempty"`
}

type converseCachePoint struct {
	Type string `json:"type"`
}

type converseBlock struct {
	Text    *string             `json:"text,omitempty"`
	Image   *converseImage      `json:"image,omitempty"`
	ToolUse *converseToolUse    `json:"toolUse,omitempty"`
	Result  *converseResult     `json:"toolResult,omitempty"`
	Thought *converseThought    `json:"reasoningContent,omitempty"`
	Cache   *converseCachePoint `json:"cachePoint,omitempty"`
}

var converseCache = converseBlock{Cache: &converseCachePoint{Type: "default"}}

type converseMessage struct {
	Role    Role  `json:"role"`
	Content []any `json:"content"`
}

type converseSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Schema      converseSchema `json:"inputSchema"`
}

type converseSchema struct {
	JSON map[string]any `json:"json"`
}

type converseTool struct {
	Spec  *converseSpec       `json:"toolSpec,omitempty"`
	Cache *converseCachePoint `json:"cachePoint,omitempty"`
}

type converseTools struct {
	Tools []converseTool `json:"tools"`
}

type converseInference struct {
	Max int `json:"maxTokens,omitempty"`
}

type converseOutput struct {
	Effort agentsapi.Effort `json:"effort"`
}

type novaReasoning struct {
	Type   string           `json:"type"`
	Effort agentsapi.Effort `json:"maxReasoningEffort"`
}

// converseFields are those of the models themselves.
type converseFields struct {
	Output    *anthropicOutput   `json:"output_config,omitempty"`
	Thinking  *anthropicThinking `json:"thinking,omitempty"`
	Reasoning *novaReasoning     `json:"reasoningConfig,omitempty"`
}

type converseRequest struct {
	System    []converseBlock   `json:"system,omitempty"`
	Messages  []converseMessage `json:"messages"`
	Tools     *converseTools    `json:"toolConfig,omitempty"`
	Inference converseInference `json:"inferenceConfig,omitzero"`
	Output    *converseOutput   `json:"outputConfig,omitempty"`
	Fields    converseFields    `json:"additionalModelRequestFields,omitzero"`
}

func (w bedrock) path() string { return "/model/" + url.PathEscape(w.model) + "/converse-stream" }

// accessKeyID is how AWS writes the id of an access key.
var accessKeyID = regexp.MustCompile(`^[A-Z0-9]{16,128}$`)

// awsKeys are the credentials in key, written as the id of an access key, its
// secret and a session's token if it has one, with a colon between them. Any
// other key is an API key of Bedrock.
func awsKeys(key string) (sigv4.Keys, bool) {
	id, rest, ok := strings.Cut(key, ":")
	if !ok || !accessKeyID.MatchString(id) {
		return sigv4.Keys{}, false
	}
	secret, session, _ := strings.Cut(rest, ":")
	return sigv4.Keys{ID: id, Secret: secret, Session: session}, true
}

func (w bedrock) authorize(r *http.Request, body []byte, key string) error {
	if authorized(r) {
		return nil
	}
	keys, signs := awsKeys(key)
	if !signs {
		return bearer(r, key)
	}
	if w.region == "" {
		return errors.New("an access key of AWS needs the region it is used in")
	}
	sigv4.Sign(r, body, keys, sigv4.Scope{Region: string(w.region), Service: "bedrock"}, w.now())
	return nil
}

// models are those that can be asked by their own name, and the inference
// profiles of those that answer in text.
func (bedrock) models(get getter) ([]string, error) {
	body, err := get("/foundation-models?byOutputModality=TEXT")
	if err != nil {
		return nil, err
	}
	var listed struct {
		Models []struct {
			ID     string   `json:"modelId"`
			Asked  []string `json:"inferenceTypesSupported"`
			Stream bool     `json:"responseStreamingSupported"`
		} `json:"modelSummaries"`
	}
	if err := json.Unmarshal(body, &listed); err != nil {
		return nil, err
	}
	var out []string
	answers := map[string]bool{}
	for _, m := range listed.Models {
		answers[m.ID] = m.Stream
		if m.Stream && slices.Contains(m.Asked, "ON_DEMAND") {
			out = append(out, m.ID)
		}
	}
	err = eachPage("/inference-profiles?maxResults=1000", "nextToken", get, func(body []byte) (string, error) {
		var page struct {
			Profiles []struct {
				ID     string `json:"inferenceProfileId"`
				Status string `json:"status"`
				Models []struct {
					ARN string `json:"modelArn"`
				} `json:"models"`
			} `json:"inferenceProfileSummaries"`
			Next string `json:"nextToken"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return "", err
		}
		for _, p := range page.Profiles {
			for _, m := range p.Models {
				if _, id, _ := strings.Cut(m.ARN, "foundation-model/"); p.Status == "ACTIVE" && answers[id] {
					out = append(out, p.ID)
					break
				}
			}
		}
		return page.Next, nil
	})
	return out, err
}

func (w bedrock) request(req Request) (any, error) {
	messages, err := w.messages(req.Messages)
	if err != nil {
		return nil, err
	}
	out := converseRequest{Messages: messages, Inference: converseInference{Max: req.MaxOutput}}
	for _, text := range req.System {
		out.System = append(out.System, converseBlock{Text: &text})
	}
	if w.family.cache.system && len(out.System) > 0 {
		out.System = append(out.System, converseCache)
	}
	if len(req.Tools) > 0 {
		out.Tools = &converseTools{}
		for _, t := range req.Tools {
			out.Tools.Tools = append(out.Tools.Tools, converseTool{Spec: &converseSpec{Name: t.Name, Description: t.Description, Schema: converseSchema{JSON: t.Schema}}})
		}
		if w.family.cache.tools {
			out.Tools.Tools = append(out.Tools.Tools, converseTool{Cache: converseCache.Cache})
		}
	}
	if req.Thinking == ThinkingBudget && out.Inference.Max <= 0 {
		out.Inference.Max = DefaultMaxOutput
	}
	out.Fields.Thinking = anthropicThinks(req.Thinking, out.Inference.Max)
	if req.Effort == agentsapi.EffortDefault {
		return out, nil
	}
	switch w.family.effortIn {
	case effortOfConverse:
		out.Output = &converseOutput{Effort: req.Effort}
	case effortOfClaude:
		out.Fields.Output = &anthropicOutput{Effort: req.Effort}
	case effortOfNova:
		out.Fields.Reasoning = &novaReasoning{Type: thinkingOn, Effort: req.Effort}
	}
	return out, nil
}

// messages are the messages in turns, which the API wants: those that follow
// one another from the same side are one.
func (w bedrock) messages(messages []Message) ([]converseMessage, error) {
	out := []converseMessage{}
	for _, m := range messages {
		content := w.asked(m)
		if m.Role == RoleAssistant {
			var err error
			if content, err = w.answered(m); err != nil {
				return nil, err
			}
		}
		if len(content) == 0 {
			continue
		}
		if last := len(out) - 1; last >= 0 && out[last].Role == m.Role {
			out[last].Content = append(out[last].Content, content...)
			continue
		}
		out = append(out, converseMessage{Role: m.Role, Content: content})
	}
	if last := len(out) - 1; w.family.cache.messages && last >= 0 {
		out[last].Content = append(out[last].Content, converseCache)
	}
	return out, nil
}

func (w bedrock) answered(m Message) ([]any, error) {
	if raw, ok := m.sentBack(w.origin); ok {
		return elements(raw)
	}
	var out []any
	if text := (agentsapi.Message{Parts: m.Parts}).Text(); strings.TrimSpace(text) != "" {
		out = append(out, converseBlock{Text: &text})
	}
	for _, c := range m.calls() {
		out = append(out, converseBlock{ToolUse: &converseToolUse{ID: c.ID, Name: c.Tool, Input: arguments(c.Args)}})
	}
	return out, nil
}

func conversePicture(f agentsapi.File) converseBlock {
	image := &converseImage{Format: strings.TrimPrefix(f.MIME, "image/")}
	image.Source.Bytes = f.Data
	return converseBlock{Image: image}
}

func (w bedrock) asked(m Message) []any {
	s := spreadOf(m)
	var out []any
	var pictures []agentsapi.File
	for _, r := range s.results {
		result := &converseResult{ID: r.Call}
		text := r.Text
		if w.family.richResults {
			result.Status = "success"
			if r.Status.Failed() {
				result.Status = "error"
			}
			for _, f := range r.Files {
				result.Content = append(result.Content, conversePicture(f))
			}
		} else {
			text = resultText(r)
			pictures = append(pictures, r.Files...)
		}
		if text != "" || len(result.Content) == 0 {
			result.Content = append(result.Content, converseBlock{Text: &text})
		}
		out = append(out, converseBlock{Result: result})
	}
	for _, f := range append(pictures, s.pictures...) {
		out = append(out, conversePicture(f))
	}
	if strings.TrimSpace(s.text) != "" {
		out = append(out, converseBlock{Text: &s.text})
	}
	return out
}

type converseEvent struct {
	Index int `json:"contentBlockIndex"`
	Start struct {
		ToolUse *converseToolUse `json:"toolUse"`
	} `json:"start"`
	Delta struct {
		Text    *string `json:"text"`
		ToolUse *struct {
			Input string `json:"input"`
		} `json:"toolUse"`
		Thought *struct {
			Text      string `json:"text"`
			Signature string `json:"signature"`
			Redacted  []byte `json:"redactedContent"`
		} `json:"reasoningContent"`
	} `json:"delta"`
	StopReason string `json:"stopReason"`
	Usage      struct {
		Input      int64 `json:"inputTokens"`
		Output     int64 `json:"outputTokens"`
		CacheRead  int64 `json:"cacheReadInputTokens"`
		CacheWrite int64 `json:"cacheWriteInputTokens"`
	} `json:"usage"`
	Message string `json:"message"`
}

// conversePiece is a block of an answer: the part that shows it, nil for one
// that shows as nothing, and what only the model reads of it.
type conversePiece struct {
	piece     *piece
	signature strings.Builder
	redacted  []byte
}

// converseStops are why an answer ended, by the API's names. An answer that
// ended for another reason said all it had to.
var converseStops = map[string]agentsapi.StopReason{
	"tool_use":                      agentsapi.StopTools,
	"max_tokens":                    agentsapi.StopLength,
	"model_context_window_exceeded": agentsapi.StopLength,
	"guardrail_intervened":          agentsapi.StopDeclined,
	"content_filtered":              agentsapi.StopDeclined,
}

// converseMalformed are the ends of an answer that cannot be read, which another
// attempt may do better.
var converseMalformed = []string{"malformed_model_output", "malformed_tool_use"}

func (w bedrock) read(stream io.Reader, a *answer) (*Sent, error) {
	blocks := map[int]*conversePiece{}
	reason := ""
	for whole := false; !whole; {
		m, err := eventstream.Read(stream)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			if reason != "" {
				break
			}
			return nil, ErrTruncated
		}
		if err != nil {
			return nil, err
		}
		var ev converseEvent
		kind := m.Headers[eventstream.EventType]
		switch m.Headers[eventstream.MessageType] {
		case eventstream.TypeError:
			return nil, said{kind: m.Headers[eventstream.ErrorCode], message: m.Headers[eventstream.ErrorMessage]}.inStream()
		case eventstream.TypeException:
			kind = m.Headers[eventstream.ExceptionType]
			if err := json.Unmarshal(m.Payload, &ev); err != nil {
				return nil, said{kind: kind, message: string(m.Payload)}.inStream()
			}
			return nil, said{kind: kind, message: ev.Message}.inStream()
		}
		if err := json.Unmarshal(m.Payload, &ev); err != nil {
			return nil, err
		}
		switch kind {
		case "contentBlockStart":
			if use := ev.Start.ToolUse; use != nil {
				blocks[ev.Index] = &conversePiece{piece: a.begin(agentsapi.Call{ID: use.ID, Tool: use.Name})}
			}
		case "contentBlockDelta":
			if blocks[ev.Index] == nil {
				blocks[ev.Index] = &conversePiece{}
			}
			blocks[ev.Index].take(a, ev)
		case "contentBlockStop":
			if b := blocks[ev.Index]; b != nil && b.piece != nil {
				a.end(b.piece)
			}
		case "messageStop":
			reason = ev.StopReason
		case "metadata":
			a.usage = agentsapi.Usage{Input: ev.Usage.Input, CacheRead: ev.Usage.CacheRead, CacheWrite: ev.Usage.CacheWrite, Output: ev.Usage.Output}
			whole = reason != ""
		}
	}
	if slices.Contains(converseMalformed, reason) {
		return nil, said{kind: reason, message: "the answer of the model could not be read"}.inStream()
	}
	for _, p := range a.parts {
		a.end(p)
	}
	stop, abnormal := converseStops[reason]
	switch {
	case abnormal:
	case a.hasCalls():
		stop = agentsapi.StopTools
	default:
		stop = agentsapi.StopDone
	}
	a.stop = stop
	var content []converseBlock
	for _, i := range slices.Sorted(maps.Keys(blocks)) {
		if back, ok := blocks[i].sentBack(); ok {
			content = append(content, back)
		}
	}
	if len(content) == 0 {
		return nil, nil
	}
	return newSent(w.origin, content)
}

func (b *conversePiece) take(a *answer, ev converseEvent) {
	switch d := ev.Delta; {
	case d.Text != nil:
		b.grow(a, agentsapi.Text{}, *d.Text)
	case d.ToolUse != nil:
		if b.piece != nil {
			a.grow(b.piece, d.ToolUse.Input)
		}
	case d.Thought != nil:
		b.signature.WriteString(d.Thought.Signature)
		b.redacted = append(b.redacted, d.Thought.Redacted...)
		b.grow(a, agentsapi.Reasoning{}, d.Thought.Text)
	}
}

// grow adds text to what the block shows, which begins as part with its first.
func (b *conversePiece) grow(a *answer, part agentsapi.Part, text string) {
	if text == "" {
		return
	}
	if b.piece == nil {
		b.piece = a.begin(part)
	}
	a.grow(b.piece, text)
}

// sentBack is the block as the model has to get it back, false for one it would
// refuse: blank text, and thinking that nobody signed.
func (b *conversePiece) sentBack() (converseBlock, bool) {
	var text string
	var part agentsapi.Part = agentsapi.Reasoning{}
	if b.piece != nil {
		text, part = b.piece.text.String(), b.piece.part
	}
	switch part := part.(type) {
	case agentsapi.Text:
		return converseBlock{Text: &text}, strings.TrimSpace(text) != ""
	case agentsapi.Call:
		return converseBlock{ToolUse: &converseToolUse{ID: part.ID, Name: part.Tool, Input: arguments(text)}}, true
	}
	if len(b.redacted) > 0 {
		return converseBlock{Thought: &converseThought{Redacted: b.redacted}}, true
	}
	signature := b.signature.String()
	return converseBlock{Thought: &converseThought{Text: &converseThoughtText{Text: text, Signature: signature}}}, signature != ""
}

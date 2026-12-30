package model

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const (
	stepAsked    = "user_input"
	stepSaid     = "model_output"
	stepThought  = "thought"
	stepCall     = "function_call"
	stepResult   = "function_result"
	geminiText   = "text"
	geminiPrefix = "models/"
	// geminiAnswers is the method of the models that answer, among those that
	// embed text or make pictures.
	geminiAnswers = "generateContent"
)

// geminiEfforts are the levels that Gemini thinks at; a model takes some.
var geminiEfforts = []agentsapi.Effort{
	agentsapi.EffortMinimal, agentsapi.EffortLow, agentsapi.EffortMedium, agentsapi.EffortHigh, agentsapi.EffortXHigh,
}

// gemini is Google's Interactions API, with nothing kept at the service.
type gemini struct{ model, origin string }

type geminiContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	MIME string `json:"mime_type,omitempty"`
	Data string `json:"data,omitempty"`
}

type geminiStep struct {
	Type      string           `json:"type"`
	Content   []geminiContent  `json:"content,omitempty"`
	ID        agentsapi.CallID `json:"id,omitempty"`
	CallID    agentsapi.CallID `json:"call_id,omitempty"`
	Name      string           `json:"name,omitempty"`
	Arguments json.RawMessage  `json:"arguments,omitempty"`
	Result    []geminiContent  `json:"result,omitempty"`
	IsError   bool             `json:"is_error,omitempty"`
}

type geminiGeneration struct {
	Level     agentsapi.Effort `json:"thinking_level,omitempty"`
	Summaries string           `json:"thinking_summaries,omitempty"`
	Max       int              `json:"max_output_tokens,omitempty"`
}

type geminiTool struct {
	Type string `json:"type"`
	chatFunction
}

type geminiRequest struct {
	Model      string           `json:"model"`
	Stream     bool             `json:"stream"`
	Store      bool             `json:"store"`
	System     string           `json:"system_instruction,omitempty"`
	Input      []any            `json:"input"`
	Tools      []geminiTool     `json:"tools,omitempty"`
	Generation geminiGeneration `json:"generation_config,omitzero"`
}

func (gemini) path() string { return "/interactions?alt=sse" }

func (gemini) authorize(r *http.Request, _ []byte, key string) error {
	r.Header.Set("x-goog-api-key", key)
	return nil
}

type geminiModel struct {
	Name     string   `json:"name"`
	Input    int      `json:"inputTokenLimit"`
	Output   int      `json:"outputTokenLimit"`
	Methods  []string `json:"supportedGenerationMethods"`
	Thinking bool     `json:"thinking"`
}

func (w gemini) infoPath() string { return "/" + geminiPrefix + url.PathEscape(w.model) }

func (gemini) readInfo(body []byte) (Info, error) {
	var told geminiModel
	if err := json.Unmarshal(body, &told); err != nil {
		return Info{}, err
	}
	info := Info{Window: told.Input, MaxOutput: told.Output}
	if told.Thinking {
		info.Thinking = ThinkingAdaptive
	}
	return info, nil
}

func (gemini) models(get getter) ([]string, error) {
	var out []string
	err := eachPage("/models?pageSize=1000", "pageToken", get, func(body []byte) (string, error) {
		var page struct {
			Models []geminiModel `json:"models"`
			Next   string        `json:"nextPageToken"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return "", err
		}
		for _, m := range page.Models {
			if slices.Contains(m.Methods, geminiAnswers) {
				out = append(out, strings.TrimPrefix(m.Name, geminiPrefix))
			}
		}
		return page.Next, nil
	})
	return out, err
}

func (w gemini) request(req Request) (any, error) {
	input, err := w.input(req.Messages)
	if err != nil {
		return nil, err
	}
	out := geminiRequest{
		Model: w.model, Stream: true, System: strings.Join(req.System, "\n\n"), Input: input,
		Generation: geminiGeneration{Level: req.Effort, Max: req.MaxOutput},
	}
	if req.Thinking == ThinkingAdaptive {
		out.Generation.Summaries = "auto"
	}
	for _, t := range req.Tools {
		out.Tools = append(out.Tools, geminiTool{Type: functionType, Name: t.Name, Description: t.Description, Parameters: t.Schema})
	}
	return out, nil
}

func (w gemini) input(messages []Message) ([]any, error) {
	out := []any{}
	names := callNames(messages)
	for _, m := range messages {
		if m.Role == RoleAssistant {
			steps, err := w.answered(m)
			if err != nil {
				return nil, err
			}
			out = append(out, steps...)
			continue
		}
		s := spreadOf(m)
		for _, r := range s.results {
			out = append(out, geminiStep{
				Type: stepResult, CallID: r.Call, Name: names[r.Call], Result: geminiContents(r.Text, r.Files), IsError: r.Status.Failed(),
			})
		}
		if content := geminiContents(s.text, s.pictures); len(content) > 0 {
			out = append(out, geminiStep{Type: stepAsked, Content: content})
		}
	}
	return out, nil
}

func geminiContents(text string, pictures []agentsapi.File) []geminiContent {
	var out []geminiContent
	for _, f := range pictures {
		out = append(out, geminiContent{Type: "image", MIME: f.MIME, Data: base64.StdEncoding.EncodeToString(f.Data)})
	}
	if text != "" {
		out = append(out, geminiContent{Type: geminiText, Text: text})
	}
	return out
}

func (w gemini) answered(m Message) ([]any, error) {
	if raw, ok := m.sentBack(w.origin); ok {
		return elements(raw)
	}
	var out []any
	if text := (agentsapi.Message{Parts: m.Parts}).Text(); text != "" {
		out = append(out, geminiStep{Type: stepSaid, Content: geminiContents(text, nil)})
	}
	for _, c := range m.calls() {
		out = append(out, geminiStep{Type: stepCall, ID: c.ID, Name: c.Tool, Arguments: arguments(c.Args)})
	}
	return out, nil
}

type geminiEvent struct {
	Type  string  `json:"event_type"`
	Index int     `json:"index"`
	Step  started `json:"step"`
	Delta struct {
		Type      string        `json:"type"`
		Text      string        `json:"text"`
		Content   geminiContent `json:"content"`
		Signature string        `json:"signature"`
		Arguments string        `json:"arguments"`
	} `json:"delta"`
	Interaction struct {
		Status string `json:"status"`
		Usage  struct {
			Input   int64 `json:"total_input_tokens"`
			Cached  int64 `json:"total_cached_tokens"`
			Output  int64 `json:"total_output_tokens"`
			Thought int64 `json:"total_thought_tokens"`
		} `json:"usage"`
	} `json:"interaction"`
	Error said `json:"error"`
}

// geminiDeclined are the errors of an answer that was held back for what it
// says.
var geminiDeclined = []string{"safety", "recitation", "language", "prohibited_content", "spii", "blocklist", "content_blocked"}

// geminiPiece is a step of an answer: what it began with, and the part that
// shows it, nil for one that shows as nothing so far.
type geminiPiece struct {
	start     started
	piece     *piece
	signature strings.Builder
}

func (w gemini) read(stream io.Reader, a *answer) (*Sent, error) {
	steps := map[int]*geminiPiece{}
	status := ""
	err := eachLine(stream, eventData, func(data []byte) error {
		if string(data) == streamDone {
			return ErrTruncated
		}
		var ev geminiEvent
		if err := json.Unmarshal(data, &ev); err != nil {
			return err
		}
		switch ev.Type {
		case "step.start":
			s, err := beginGemini(a, ev.Step)
			if err != nil {
				return err
			}
			steps[ev.Index] = s
		case "step.delta":
			s := steps[ev.Index]
			if s == nil {
				return nil
			}
			s.signature.WriteString(ev.Delta.Signature)
			text := ev.Delta.Text + ev.Delta.Arguments
			if ev.Delta.Type == "thought_summary" {
				text = ev.Delta.Content.Text
			}
			s.grow(a, text)
		case "step.stop":
			if s := steps[ev.Index]; s != nil && s.piece != nil {
				a.end(s.piece)
			}
		case "interaction.completed":
			status = ev.Interaction.Status
			u := ev.Interaction.Usage
			a.usage = openAIUsage(u.Input, u.Cached, 0, u.Output+u.Thought, u.Thought)
			return errWhole
		case "error":
			if slices.Contains(geminiDeclined, ev.Error.kind) {
				a.stop = agentsapi.StopDeclined
				return errWhole
			}
			return ev.Error.inStream()
		}
		return nil
	}, never)
	if err != nil {
		return nil, err
	}
	for _, p := range a.parts {
		a.end(p)
	}
	switch {
	case a.stop != "":
		return nil, nil
	case status == "incomplete":
		a.stop = agentsapi.StopLength
		return nil, nil
	case status != "completed" && status != "requires_action":
		return nil, said{kind: status, message: "the answer ended as " + status}.inStream()
	case a.hasCalls():
		a.stop = agentsapi.StopTools
	default:
		a.stop = agentsapi.StopDone
	}
	back := make([]started, 0, len(steps))
	for _, i := range slices.Sorted(maps.Keys(steps)) {
		step, err := steps[i].sentBack()
		if err != nil {
			return nil, err
		}
		back = append(back, step)
	}
	if len(back) == 0 {
		return nil, nil
	}
	return newSent(w.origin, back)
}

func beginGemini(a *answer, start started) (*geminiPiece, error) {
	s := &geminiPiece{start: start}
	shown := func(field string) error {
		var content []geminiContent
		if raw := start[field]; raw != nil {
			if err := json.Unmarshal(raw, &content); err != nil {
				return err
			}
		}
		for _, c := range content {
			s.grow(a, c.Text)
		}
		return nil
	}
	switch start.field("type") {
	case stepSaid:
		return s, shown("content")
	case stepThought:
		return s, shown("summary")
	case stepCall:
		if start.field("name") == "" {
			return nil, errors.New("a call names no tool")
		}
		s.piece = a.begin(agentsapi.Call{ID: agentsapi.CallID(start.field("id")), Tool: start.field("name")})
	}
	return s, nil
}

// grow adds text to what the step shows, which begins with its first.
func (s *geminiPiece) grow(a *answer, text string) {
	if s.piece == nil && text != "" {
		switch s.start.field("type") {
		case stepSaid:
			s.piece = a.begin(agentsapi.Text{})
		case stepThought:
			s.piece = a.begin(agentsapi.Reasoning{})
		}
	}
	if s.piece != nil {
		a.grow(s.piece, text)
	}
}

// sentBack is the whole step, as the model has to get it back.
func (s *geminiPiece) sentBack() (started, error) {
	whole := maps.Clone(s.start)
	set := func(name string, value any) error {
		data, err := json.Marshal(value)
		whole[name] = data
		return err
	}
	if s.signature.Len() > 0 {
		if err := set("signature", s.start.field("signature")+s.signature.String()); err != nil {
			return nil, err
		}
	}
	if s.piece == nil {
		return whole, nil
	}
	text := s.piece.text.String()
	switch s.start.field("type") {
	case stepSaid:
		return whole, set("content", geminiContents(text, nil))
	case stepThought:
		return whole, set("summary", geminiContents(text, nil))
	case stepCall:
		if text != "" || whole["arguments"] == nil {
			whole["arguments"] = arguments(text)
		}
	}
	return whole, nil
}

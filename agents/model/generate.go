package model

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const (
	generateUser  = string(RoleUser)
	generateModel = "model"
	// finishedWhole and finishedLong are why an answer ended when nothing kept
	// it back.
	finishedWhole = "stop"
	finishedLong  = "max_tokens"
)

// generate is Google's generateContent, which Vertex AI has and gateways pass
// on. Gemini itself is asked through its Interactions.
type generate struct{ model, origin string }

type generateData struct {
	MIME string `json:"mimeType"`
	Data string `json:"data"`
}

type generateCall struct {
	ID   agentsapi.CallID `json:"id,omitempty"`
	Name string           `json:"name"`
	Args json.RawMessage  `json:"args,omitempty"`
}

type generateResult struct {
	ID       agentsapi.CallID  `json:"id,omitempty"`
	Name     string            `json:"name"`
	Response map[string]string `json:"response"`
}

type generatePart struct {
	Text      string          `json:"text,omitempty"`
	Thought   bool            `json:"thought,omitempty"`
	Signature string          `json:"thoughtSignature,omitempty"`
	Data      *generateData   `json:"inlineData,omitempty"`
	Call      *generateCall   `json:"functionCall,omitempty"`
	Result    *generateResult `json:"functionResponse,omitempty"`
}

// MarshalJSON writes a part that has a signature alone with its empty text,
// without which it would be none.
func (p generatePart) MarshalJSON() ([]byte, error) {
	type plain generatePart
	if p.Text != "" || p.Data != nil || p.Call != nil || p.Result != nil {
		return json.Marshal(plain(p))
	}
	return json.Marshal(struct {
		plain
		Text string `json:"text"`
	}{plain: plain(p)})
}

type generateContent struct {
	Role  string         `json:"role,omitempty"`
	Parts []generatePart `json:"parts"`
}

type generateFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parametersJsonSchema,omitempty"`
}

type generateTools struct {
	Functions []generateFunction `json:"functionDeclarations"`
}

type generateThinking struct {
	Include bool   `json:"includeThoughts,omitempty"`
	Level   string `json:"thinkingLevel,omitempty"`
}

type generateConfig struct {
	Max      int              `json:"maxOutputTokens,omitempty"`
	Thinking generateThinking `json:"thinkingConfig,omitzero"`
}

type generateRequest struct {
	System   *generateContent  `json:"systemInstruction,omitempty"`
	Contents []generateContent `json:"contents"`
	Tools    []generateTools   `json:"tools,omitempty"`
	Config   generateConfig    `json:"generationConfig,omitzero"`
}

func (w generate) path() string {
	return "/" + modelsPath + url.PathEscape(w.model) + ":streamGenerateContent?alt=sse"
}

func (generate) authorize(r *http.Request, body []byte, key string) error {
	return gemini{}.authorize(r, body, key)
}

func (generate) models(get getter) ([]string, error) { return gemini{}.models(get) }

func (w generate) request(req Request) (any, error) {
	contents, err := w.contents(req.Messages)
	if err != nil {
		return nil, err
	}
	out := generateRequest{Contents: contents, Config: generateConfig{
		Max:      req.MaxOutput,
		Thinking: generateThinking{Include: req.Thinking == ThinkingAdaptive, Level: strings.ToUpper(string(req.Effort))},
	}}
	if len(req.System) > 0 {
		out.System = &generateContent{Parts: []generatePart{{Text: strings.Join(req.System, "\n\n")}}}
	}
	if len(req.Tools) > 0 {
		functions := make([]generateFunction, len(req.Tools))
		for i, t := range req.Tools {
			functions[i] = generateFunction{Name: t.Name, Description: t.Description, Parameters: t.Schema}
		}
		out.Tools = []generateTools{{Functions: functions}}
	}
	return out, nil
}

func (w generate) contents(messages []Message) ([]generateContent, error) {
	out := make([]generateContent, 0, len(messages))
	add := func(role string, parts []generatePart) {
		if len(parts) > 0 {
			out = append(out, generateContent{Role: role, Parts: parts})
		}
	}
	names := callNames(messages)
	// numbered are the calls that the model gave an ID, which only those go
	// back with.
	numbered := map[agentsapi.CallID]bool{}
	for _, m := range messages {
		if m.Role == RoleAssistant {
			parts, err := w.answered(m)
			if err != nil {
				return nil, err
			}
			for _, p := range parts {
				if p.Call != nil && p.Call.ID != "" {
					numbered[p.Call.ID] = true
				}
			}
			add(generateModel, parts)
			continue
		}
		s := spreadOf(m)
		var results, rest []generatePart
		for _, r := range s.results {
			result := &generateResult{Name: names[r.Call], Response: map[string]string{"output": resultText(r)}}
			if r.Status.Failed() {
				result.Response = map[string]string{"error": resultText(r)}
			}
			if numbered[r.Call] {
				result.ID = r.Call
			}
			results = append(results, generatePart{Result: result})
			rest = append(rest, generatePictures(r.Files)...)
		}
		add(generateUser, results)
		rest = append(rest, generatePictures(s.pictures)...)
		if s.text != "" {
			rest = append(rest, generatePart{Text: s.text})
		}
		add(generateUser, rest)
	}
	return out, nil
}

func generatePictures(files []agentsapi.File) []generatePart {
	out := make([]generatePart, len(files))
	for i, f := range files {
		out[i] = generatePart{Data: &generateData{MIME: f.MIME, Data: base64.StdEncoding.EncodeToString(f.Data)}}
	}
	return out
}

func (w generate) answered(m Message) ([]generatePart, error) {
	var out []generatePart
	if raw, ok := m.sentBack(w.origin); ok {
		err := json.Unmarshal(raw, &out)
		return out, err
	}
	if text := (agentsapi.Message{Parts: m.Parts}).Text(); text != "" {
		out = append(out, generatePart{Text: text})
	}
	for _, c := range m.calls() {
		out = append(out, generatePart{Call: &generateCall{Name: c.Tool, Args: arguments(c.Args)}})
	}
	return out, nil
}

type generateEvent struct {
	Candidates []struct {
		Content generateContent `json:"content"`
		Finish  string          `json:"finishReason"`
	} `json:"candidates"`
	Feedback struct {
		Blocked string `json:"blockReason"`
	} `json:"promptFeedback"`
	Usage *struct {
		Prompt  int64 `json:"promptTokenCount"`
		Cached  int64 `json:"cachedContentTokenCount"`
		Output  int64 `json:"candidatesTokenCount"`
		Thought int64 `json:"thoughtsTokenCount"`
	} `json:"usageMetadata"`
	Error *said `json:"error"`
}

// generated is an answer in parts, of which those that follow one another as
// text are one.
type generated struct {
	*answer
	open *piece
	// thinks is that open is a thought.
	thinks bool
	back   []generatePart
	finish string
}

func (w generate) read(stream io.Reader, a *answer) (*Sent, error) {
	g := &generated{answer: a}
	err := eachLine(stream, eventData, func(data []byte) error {
		var ev generateEvent
		if err := json.Unmarshal(data, &ev); err != nil {
			return err
		}
		if ev.Error != nil {
			return ev.Error.inStream()
		}
		if u := ev.Usage; u != nil {
			a.usage = openAIUsage(u.Prompt, u.Cached, 0, u.Output+u.Thought, u.Thought)
		}
		if ev.Feedback.Blocked != "" {
			a.stop = agentsapi.StopDeclined
			return errWhole
		}
		for _, c := range ev.Candidates {
			for _, p := range c.Content.Parts {
				if err := g.take(p); err != nil {
					return err
				}
			}
			if c.Finish != "" {
				g.finish = strings.ToLower(c.Finish)
			}
		}
		return nil
	}, func() bool { return g.finish != "" })
	if err != nil {
		return nil, err
	}
	for _, p := range a.parts {
		a.end(p)
	}
	switch {
	case a.stop != "":
		return nil, nil
	case slices.Contains(geminiDeclined, g.finish):
		a.stop = agentsapi.StopDeclined
		return nil, nil
	case g.finish == finishedLong:
		a.stop = agentsapi.StopLength
		return nil, nil
	case g.finish != finishedWhole:
		return nil, said{kind: g.finish, message: "the answer ended as " + g.finish}.inStream()
	case a.hasCalls():
		a.stop = agentsapi.StopTools
	default:
		a.stop = agentsapi.StopDone
	}
	if len(g.back) == 0 {
		return nil, nil
	}
	return newSent(w.origin, g.back)
}

// take adds a part of the answer. What was thought goes back only as it is
// signed, and no signed part is joined with another.
func (g *generated) take(p generatePart) error {
	if c := p.Call; c != nil {
		if c.Name == "" {
			return errors.New("a call names no tool")
		}
		g.shut()
		called := g.begin(agentsapi.Call{ID: c.ID, Tool: c.Name})
		g.grow(called, string(c.Args))
		g.end(called)
		g.back = append(g.back, p)
		return nil
	}
	if p.Text != "" {
		if g.open != nil && g.thinks != p.Thought {
			g.shut()
		}
		if g.open == nil {
			var part agentsapi.Part = agentsapi.Text{}
			if p.Thought {
				part = agentsapi.Reasoning{}
			}
			g.open, g.thinks = g.begin(part), p.Thought
		}
		g.grow(g.open, p.Text)
	}
	if p.Signature == "" && (p.Thought || p.Text == "") {
		return nil
	}
	if last := len(g.back) - 1; last >= 0 && p.Signature == "" && g.back[last].Signature == "" && g.back[last].Call == nil {
		g.back[last].Text += p.Text
		return nil
	}
	g.back = append(g.back, p)
	return nil
}

func (g *generated) shut() {
	if g.open != nil {
		g.end(g.open)
		g.open = nil
	}
}

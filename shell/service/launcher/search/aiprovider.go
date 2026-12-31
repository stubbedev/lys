package search

import (
	"context"
	"encoding/json"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/desktop/config"
)

// AIMessage is one message of a provider conversation.
type AIMessage struct {
	Role       string
	Content    string
	ToolCalls  []AIToolCall
	ToolCallID string
	Name       string
	// Pictures are the paths of the pictures sent with a message of the
	// user, each read as a request is made.
	Pictures []string
	// Added is the tools that the result of a call is the first to offer.
	Added []string
	// Sent is a reply as its provider wrote it, with the reasoning that only
	// the provider can read. Without it the reply is sent back as its text and
	// its calls.
	Sent *model.Sent
}

// AIToolCall is a tool call the model asked for.
type AIToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

type aiProvider interface {
	stream(ctx context.Context, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error)
}

// modelProvider is a model as a chat asks it.
type modelProvider struct{ client model.Client }

func newModelProvider(cfg config.LauncherAIProvider, silence time.Duration, key func(context.Context) (string, error)) (modelProvider, error) {
	client, err := model.New(cfg, cfg.DefaultModel, model.Options{Key: key, Silence: silence})
	return modelProvider{client: client}, err
}

// contextWindow implements aiContextTeller.
func (p modelProvider) contextWindow(ctx context.Context) (int, error) {
	info, err := p.client.Info(ctx)
	return info.Window, err
}

func (p modelProvider) stream(ctx context.Context, messages []AIMessage, tools []AITool, emit func(string)) (AIMessage, error) {
	asked, err := modelMessages(messages)
	if err != nil {
		return AIMessage{}, err
	}
	offered := make([]model.Tool, len(tools))
	for i, t := range tools {
		offered[i] = model.Tool{Name: t.Name, Description: t.Description, Schema: t.InputSchema}
	}
	reply, err := p.client.Stream(ctx, model.Request{Messages: asked, Tools: offered, Session: AIChatIDFromContext(ctx)}, &textSink{emit: emit})
	if err != nil {
		return AIMessage{}, err
	}
	switch reply.Stop {
	case agentsapi.StopLength:
		return AIMessage{}, errAIAnswerTooLong
	case agentsapi.StopDeclined:
		return AIMessage{}, errAIDeclined
	}
	out := AIMessage{Role: "assistant", Content: agentsapi.Message{Parts: reply.Parts}.Text(), Sent: reply.Sent}
	for _, p := range reply.Parts {
		if c, ok := p.(agentsapi.Call); ok {
			out.ToolCalls = append(out.ToolCalls, AIToolCall{ID: string(c.ID), Name: c.Tool, Arguments: json.RawMessage(c.Args)})
		}
	}
	return out, nil
}

// textSink hands on what an answer says, and not what was thought.
type textSink struct {
	emit  func(string)
	index int
	says  bool
}

// Set implements model.Sink.
func (s *textSink) Set(index int, part agentsapi.Part) {
	_, says := part.(agentsapi.Text)
	s.index, s.says = index, says
}

// Grow implements model.Sink.
func (s *textSink) Grow(index int, text string) {
	if s.emit != nil && s.says && index == s.index {
		s.emit(text)
	}
}

// modelMessages is messages as a model is sent them, the results of one
// reply together.
func modelMessages(messages []AIMessage) ([]model.Message, error) {
	out := make([]model.Message, 0, len(messages))
	for i, m := range messages {
		switch m.Role {
		case "tool":
			if i == 0 || messages[i-1].Role != "tool" {
				out = append(out, model.Message{Role: model.RoleUser, Introduced: map[agentsapi.CallID][]string{}})
			}
			results, id := &out[len(out)-1], agentsapi.CallID(m.ToolCallID)
			results.Parts = append(results.Parts, agentsapi.Result{Call: id, Status: agentsapi.StatusOK, Text: m.Content})
			results.Introduced[id] = m.Added
		case "assistant":
			parts := agentsapi.Parts{agentsapi.Text{Text: m.Content}}
			for _, c := range m.ToolCalls {
				parts = append(parts, agentsapi.Call{ID: agentsapi.CallID(c.ID), Tool: c.Name, Args: string(c.Arguments)})
			}
			out = append(out, model.Message{Role: model.RoleAssistant, Parts: parts, Sent: m.Sent})
		default:
			parts := make(agentsapi.Parts, 0, len(m.Pictures)+1)
			for _, path := range m.Pictures {
				picture, err := readSentPicture(path)
				if err != nil {
					return nil, err
				}
				parts = append(parts, picture)
			}
			if m.Content != "" {
				parts = append(parts, agentsapi.Text{Text: m.Content})
			}
			out = append(out, model.Message{Role: model.RoleUser, Parts: parts})
		}
	}
	return out, nil
}

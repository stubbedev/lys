package bridge

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/tui/catalog"
	"github.com/stubbedev/lys/agents/internal/tui/message"
	"github.com/stubbedev/lys/agents/internal/tui/session"
)

var goalStates = map[agentsapi.GoalState]session.GoalStatus{
	agentsapi.GoalOpen: session.GoalActive, agentsapi.GoalAsks: session.GoalActive, agentsapi.GoalUnjudged: session.GoalActive,
	agentsapi.GoalMet: goalMet, agentsapi.GoalCancelled: goalOver, agentsapi.GoalFailed: goalOver, agentsapi.GoalSpent: goalOver,
}

const (
	goalMet  session.GoalStatus = "met"
	goalOver session.GoalStatus = "impossible"
)

func messageID(id agentsapi.MessageID) string { return strconv.FormatInt(int64(id), 10) }

func messageOf(id string) (agentsapi.MessageID, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return 0, agentsapi.Errorf(agentsapi.CodeInvalid, "%q is no message", id)
	}
	return agentsapi.MessageID(n), nil
}

var roles = map[agentsapi.Kind]message.MessageRole{
	agentsapi.KindPrompt:  message.User,
	agentsapi.KindPeer:    message.User,
	agentsapi.KindNote:    message.User,
	agentsapi.KindCommand: message.User,
	agentsapi.KindAnswer:  message.Assistant,
	agentsapi.KindSummary: message.Assistant,
	agentsapi.KindResults: message.Tool,
}

var finishes = map[agentsapi.StopReason]message.FinishReason{
	agentsapi.StopDone:        message.FinishReasonEndTurn,
	agentsapi.StopTools:       message.FinishReasonToolUse,
	agentsapi.StopLength:      message.FinishReasonMaxTokens,
	agentsapi.StopDeclined:    message.FinishReasonContentFilter,
	agentsapi.StopError:       message.FinishReasonError,
	agentsapi.StopCancelled:   message.FinishReasonCanceled,
	agentsapi.StopInterrupted: message.FinishReasonInterrupted,
}

// told is a message as the client shows it. Calls are those of the session, by
// their id, for the results to be told by.
func told(id agentsapi.SessionID, m agentsapi.Message, calls map[agentsapi.CallID]agentsapi.Call) message.Message {
	out := message.Message{
		ID: messageID(m.ID), SessionID: string(id), Role: roles[m.Kind], IsSummaryMessage: m.Kind == agentsapi.KindSummary,
		Model: m.Model.Model, Provider: catalog.InferenceProvider(m.Model.Provider),
		CreatedAt: m.Created.Unix(), UpdatedAt: m.Created.Unix(),
	}
	for i, p := range m.Parts {
		grows := m.Finish == nil && i == len(m.Parts)-1
		switch p := p.(type) {
		case agentsapi.Text:
			if m.Kind == agentsapi.KindNote {
				out.Parts = append(out.Parts, message.ContextNote{Text: p.Text})
				continue
			}
			out.Parts = append(out.Parts, message.TextContent{Text: p.Text})
		case agentsapi.Said:
			out.Parts = append(out.Parts, message.SubagentNote{AgentName: p.By.Title, ChildSessionID: string(p.By.Session), Text: p.Text})
		case agentsapi.Reasoning:
			out.Parts = append(out.Parts, thought(p, m.Created, grows))
		case agentsapi.File:
			out.Parts = append(out.Parts, message.BinaryContent{Path: p.Name, MIMEType: p.MIME, Data: p.Data})
		case agentsapi.Ran:
			out.Parts = append(out.Parts, message.ShellCommand{Command: p.Command, Output: p.Output, ExitCode: p.Exit})
		case agentsapi.Call:
			name, input, server := toldCall(p)
			out.Parts = append(out.Parts, message.ToolCall{ID: string(p.ID), Name: name, Input: input, MCPServer: server, Finished: m.Finish != nil || !grows})
		case agentsapi.Result:
			out.Parts = append(out.Parts, toldResult(p, calls[p.Call], m.Created))
		}
	}
	if m.Finish != nil {
		ended := m.Created.Add(m.Finish.Took).Unix()
		out.UpdatedAt = ended
		out.Parts = append(out.Parts, message.Finish{Reason: finishes[m.Finish.Reason], Time: ended})
	}
	return out
}

// thought is what a model thought, for a time that began with the message.
func thought(p agentsapi.Reasoning, began time.Time, grows bool) message.ReasoningContent {
	out := message.ReasoningContent{Thinking: p.Text, StartedAt: began.Unix()}
	if !grows {
		out.FinishedAt = began.Add(p.Took).Unix()
	}
	return out
}

func toldResult(r agentsapi.Result, c agentsapi.Call, at time.Time) message.ToolResult {
	name, _, _ := toldCall(c)
	out := message.ToolResult{
		ToolCallID: string(r.Call), Name: name, Content: toldText(r, c), Metadata: metadata(r, c, at),
		IsError: r.Status.Failed(), Canceled: r.Status == agentsapi.StatusCancelled,
	}
	for _, f := range r.Files {
		if f.IsPicture() && len(f.Data) > 0 {
			out.Data, out.MIMEType = base64.StdEncoding.EncodeToString(f.Data), f.MIME
			break
		}
	}
	return out
}

func toldSession(s agentsapi.Session) session.Session {
	out := session.Session{
		ID: string(s.ID), ParentSessionID: string(s.Parent), Title: s.Title,
		PromptTokens: s.Context, Cost: s.Cost.Dollars(), CreatedAt: s.Created.Unix(), UpdatedAt: s.Updated.Unix(),
	}
	for _, t := range s.Todos {
		out.Todos = append(out.Todos, session.Todo{Content: t.Text, Status: session.TodoStatus(strings.ReplaceAll(string(t.Status), "-", "_"))})
	}
	if g := s.Goal; g != nil {
		out.Goal = &session.Goal{Condition: g.Text, Status: goalStates[g.State], Reason: g.Reason, Turns: g.Rounds, CreatedAt: s.Created.Unix(), UpdatedAt: s.Updated.Unix()}
	}
	return out
}

// callsIn are the calls of messages by their ids.
func callsIn(messages []agentsapi.Message) map[agentsapi.CallID]agentsapi.Call {
	out := map[agentsapi.CallID]agentsapi.Call{}
	for _, m := range messages {
		for _, c := range m.Calls() {
			out[c.ID] = c
		}
	}
	return out
}

func asJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}

package search

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
)

func offered(o Offer) []string {
	out := make([]string, len(o.Actions))
	for i, a := range o.Actions {
		out[i] = a.Title
	}
	return out
}

func texts(keys ...string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = shelllocale.T(k)
	}
	return out
}

func message(n int) conversation.Target {
	return conversation.Target{Item: conversation.ID{Message: n}}
}

// echoing answers each request with "answer" and the prompt.
func echoing() *fakeAIProvider {
	return &fakeAIProvider{run: func(_ int, messages []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
		text := "answer to " + messages[len(messages)-1].Content
		emit(text)
		return AIMessage{Role: "assistant", Content: text}, nil
	}}
}

func TestAToolCallShowsWithItsResult(t *testing.T) {
	call := func(id string) AIChatToolCall {
		return AIChatToolCall{ID: id, Name: "mail_list", Arguments: json.RawMessage(`{"folder":"in","secret":"s"}`), Public: mcp.Public{Arguments: []string{"folder"}, Result: true}}
	}
	masked := string(toolArgsForDisplay(call("")))
	messages := []AIChatMessage{
		{Role: "user", Content: "q"},
		{Role: "assistant", Content: "Looking.", ToolCalls: []AIChatToolCall{call("a"), call("b"), call("c")}},
		{Role: "tool", ToolCallID: "a", Name: "mail_list", Status: aiToolStatusOK, Content: "two"},
		{Role: "tool", ToolCallID: "b", Name: "mail_list", Status: aiToolStatusFail, Content: "denied"},
		{Role: "tool", ToolCallID: "gone", Name: "other", Content: "old"},
		{Role: "assistant", Content: "Two", Stopped: true},
		{Role: "error", Content: "no"},
	}
	want := []conversation.Item{
		{ID: conversation.ID{Message: 1}, Body: conversation.Asked{Text: "q"}},
		{ID: conversation.ID{Message: 2}, Body: conversation.Answered{Text: "Looking."}},
		{ID: conversation.ID{Message: 2, Call: 1}, Body: conversation.ToolCall{Name: "mail_list", Arguments: masked, Result: "two", State: conversation.CallSucceeded}},
		{ID: conversation.ID{Message: 2, Call: 2}, Body: conversation.ToolCall{Name: "mail_list", Arguments: masked, Result: "denied", State: conversation.CallFailed}},
		{ID: conversation.ID{Message: 2, Call: 3}, Body: conversation.ToolCall{Name: "mail_list", Arguments: masked, State: conversation.CallFailed}},
		{ID: conversation.ID{Message: 5}, Body: conversation.ToolCall{Name: "other", Result: "old", State: conversation.CallSucceeded}},
		{ID: conversation.ID{Message: 6}, Body: conversation.Answered{Text: "Two", State: conversation.Stopped}},
		{ID: conversation.ID{Message: 7}, Body: conversation.Failed{Reason: "no"}},
	}
	ai := testAI(t, config.LauncherAIConfig{}, echoing(), AIDeps{})
	if got := ai.stored(AIChat{Messages: messages}).Items; !reflect.DeepEqual(got, want) {
		t.Errorf("items\n%+v\nwant\n%+v", got, want)
	}
}

func TestEditingAMessageAsksAgainFromThere(t *testing.T) {
	ai := testAI(t, config.LauncherAIConfig{}, echoing(), AIDeps{})
	s := chatOf(ai.Ask("one").(Push).Level)
	turnShown(s)
	s.ask(t.Context(), "two")
	turnShown(s)
	edit := actionTitled(t, s.Offer(message(1)).Actions, shelllocale.T("launcher-action-edit"))
	if got := edit.Run(t.Context()); got != (SetQuery{Text: "one"}) {
		t.Errorf("Edit = %#v, want the message in the field", got)
	}
	if got := s.Conversation(); got.Editing != (conversation.ID{Message: 1}) || len(got.Items) != 4 {
		t.Errorf("while editing: %+v, want every message still there", got)
	}
	s.EndEdit()
	s.ask(t.Context(), "three")
	turnShown(s)
	if got := s.Conversation(); len(got.Items) != 6 || got.Editing != (conversation.ID{}) {
		t.Errorf("a message sent after giving up the edit made %d items, want it added", len(got.Items))
	}
	edit.Run(t.Context())
	s.ask(t.Context(), "uno")
	turnShown(s)
	want := "You: uno\nAI: answer to uno\n"
	if got := s.Conversation(); shown(got) != want || got.Title != "uno" {
		t.Errorf("after the edit %q titled %q, want %q", shown(got), got.Title, want)
	}
}

func TestAskingAgainDropsWhatCameAfter(t *testing.T) {
	provider := echoing()
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{})
	s := chatOf(ai.Ask("one").(Push).Level)
	turnShown(s)
	s.ask(t.Context(), "two")
	turnShown(s)
	again := actionTitled(t, s.Offer(message(2)).Actions, shelllocale.T("launcher-ai-ask-again"))
	if got := again.Run(t.Context()); got != (LeaveActions{Then: Restart{}}) {
		t.Errorf("Ask Again = %#v", got)
	}
	turnShown(s)
	if got, want := shown(s.Conversation()), "You: one\nAI: answer to one\n"; got != want || provider.callCount() != 3 {
		t.Errorf("after %d requests the chat is %q, want %q", provider.callCount(), got, want)
	}
}

func TestWhatIsOfferedGoesByTheMessage(t *testing.T) {
	failing := &fakeAIProvider{run: func(call int, _ []AIMessage, _ []AITool, _ func(string)) (AIMessage, error) {
		if call == 1 {
			return AIMessage{}, errors.New("boom")
		}
		return AIMessage{Role: "assistant", Content: "fine"}, nil
	}}
	ai := testAI(t, config.LauncherAIConfig{}, failing, AIDeps{Open: func(string) error { return nil }})
	s := chatOf(ai.Ask("one").(Push).Level)
	if got := offered(s.Offer(conversation.Target{})); !slices.Equal(got, texts("launcher-action-stop")) {
		t.Errorf("a chat waiting for its first answer offers %q", got)
	}
	turnShown(s)
	s.ask(t.Context(), "two")
	turnShown(s)
	out := []string{"launcher-action-copy", "launcher-action-paste", "launcher-action-replace-selection"}
	part := func(p conversation.Part) conversation.Target {
		return conversation.Target{Item: conversation.ID{Message: 2}, Part: p}
	}
	for name, c := range map[string]struct {
		target conversation.Target
		want   []string
	}{
		"the chat":              {conversation.Target{}, append(slices.Clone(out), "launcher-action-copy-transcript")},
		"a question":            {message(1), []string{"launcher-action-edit", "launcher-ai-ask-again", "launcher-action-copy"}},
		"an answer":             {message(2), append(slices.Clone(out), "launcher-ai-ask-again")},
		"a failure":             {message(4), []string{"launcher-ai-retry", "launcher-action-copy"}},
		"no message":            {message(9), nil},
		"code":                  {part(conversation.Code{Text: "x"}), out},
		"a web link":            {part(conversation.Link{Address: "https://x.org"}), []string{"launcher-action-open", "launcher-action-copy-url"}},
		"a mail link":           {part(conversation.Link{Address: "MAILTO:a@b.org"}), []string{"launcher-action-open", "launcher-action-copy-url"}},
		"a link to a file":      {part(conversation.Link{Address: "file:///etc/passwd"}), []string{"launcher-action-copy-url"}},
		"a link to a program":   {part(conversation.Link{Address: "steam://run/1"}), []string{"launcher-action-copy-url"}},
		"a picture's file":      {part(conversation.Picture{Address: "/tmp/a.png"}), []string{"launcher-action-open"}},
		"a picture in the text": {part(conversation.Picture{Address: "data:image/png;base64,AA"}), nil},
	} {
		if got := offered(s.Offer(c.target)); !slices.Equal(got, texts(c.want...)) {
			t.Errorf("%s offers %q, want %q", name, got, texts(c.want...))
		}
	}
}

func TestASessionTheBackendKeepsIsNotRewound(t *testing.T) {
	fail := true
	backend := &fakeChatBackend{caps: ChatCapabilities{SessionResume: true}, session: func(bool) ChatSession {
		return &fakeChatSession{id: "s", send: func(context.Context, ChatTurn, func(ChatEvent)) (ChatResult, error) {
			if fail {
				return ChatResult{}, errAIBackendFailed
			}
			return ChatResult{Answer: "fine", SessionID: "s"}, nil
		}}
	}}
	ai := NewAI(backendConfig(config.BackendSocket, "agent"), AIDeps{Now: aiNow, BackendFactory: func(config.LauncherAIBackend, time.Duration) (ChatBackend, error) { return backend, nil }})
	s := chatOf(ai.Ask("one").(Push).Level)
	turnShown(s)
	if got := offered(s.Offer(message(2))); !slices.Contains(got, shelllocale.T("launcher-ai-retry")) {
		t.Errorf("a turn that failed last offers %q, want it tried again", got)
	}
	fail = false
	actionTitled(t, s.Offer(message(2)).Actions, shelllocale.T("launcher-ai-retry")).Run(t.Context())
	turnShown(s)
	if got := offered(s.Offer(message(1))); !slices.Equal(got, texts("launcher-action-copy")) {
		t.Errorf("a question the backend remembers offers %q, want only a copy", got)
	}
}

func TestStopKeepsTheCallsThatWereAnswered(t *testing.T) {
	ran := make(chan struct{})
	tools := &fakeAITools{tools: []AITool{{Name: "a", Public: mcp.Public{Result: true}}, {Name: "b"}}, call: func(ctx context.Context, name string, _ json.RawMessage) (string, error) {
		if name == "a" {
			return "done", nil
		}
		close(ran)
		<-ctx.Done()
		return "", ctx.Err()
	}}
	provider := &fakeAIProvider{run: func(call int, _ []AIMessage, _ []AITool, _ func(string)) (AIMessage, error) {
		return AIMessage{Role: "assistant", ToolCalls: []AIToolCall{{ID: []string{"1", "2"}[call], Name: []string{"a", "b"}[call]}}}, nil
	}}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Tools: tools})
	s := chatOf(ai.Ask("go").(Push).Level)
	done := make(chan []string, 1)
	go func() { done <- turnShown(s) }()
	waittest.For(t, ran, "the second call")
	s.Stop()
	<-done
	chat := s.snapshot()
	if len(chat.Messages) != 4 || chat.Messages[2].Content != "done" || !chat.Messages[3].Stopped {
		t.Errorf("after Stop %+v, want the answered call and no other", chat.Messages)
	}
}

func TestAnAnswerGoesOnUnderTheActionsPanel(t *testing.T) {
	started, more := make(chan struct{}), make(chan struct{})
	provider := &fakeAIProvider{runCtx: func(ctx context.Context, _ int, _ []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
		emit("first")
		close(started)
		select {
		case <-more:
		case <-ctx.Done():
			return AIMessage{}, ctx.Err()
		}
		emit(" and last")
		return AIMessage{Role: "assistant"}, nil
	}}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{})
	level := ai.Ask("go").(Push).Level
	s := &sink{}
	e := startLevel(t, s, level, nil)
	waittest.For(t, started, "the answer's start")
	if f := s.last(); f.Chat != level.Chat || len(f.Rows) != 0 {
		t.Errorf("the level shows %d rows and the chat %v", len(f.Rows), f.Chat != nil)
	}
	e.SetQuery("a draft", 1)
	e.ShowChatActions(conversation.Target{})
	waittest.Until(t, func() bool { return s.last().Depth == 1 }, "the actions panel")
	if f := s.last(); f.Chat != nil || len(f.Rows) == 0 || f.Rows[0].Entry.Title != shelllocale.T("launcher-action-stop") {
		t.Errorf("the panel lists %q", titles(f))
	}
	close(more)
	waittest.Until(t, func() bool { return !level.Chat.Conversation().Answering }, "the answer's end")
	if got, want := shown(level.Chat.Conversation()), "You: go\nAI: first and last\n"; got != want {
		t.Errorf("the chat is %q, want %q", got, want)
	}
	e.Activate("0", 0)
	waittest.Until(t, func() bool { f := s.last(); return f.Depth == 0 && f.SetField && f.Field == "a draft" }, "the chat with its draft")
}

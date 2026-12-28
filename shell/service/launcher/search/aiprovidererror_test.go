package search

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
)

// chatAnswering is a chat whose question a provider of kind answered with
// status and body.
func chatAnswering(t *testing.T, kind config.LauncherProviderType, status int, body string) *aiChatSession {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	ai := NewAI(config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{Name: "it", Kind: kind, URL: srv.URL, Model: "m"}}}, AIDeps{
		Secrets: &fakeAIKeyring{keys: map[string][]byte{"it": []byte("k")}}, Now: aiNow,
	})
	chat := chatOf(ai.Ask("hello").(Push).Level)
	turnShown(chat)
	return chat
}

func TestAChatSaysWhyItsProviderRefused(t *testing.T) {
	failed := shelllocale.T("launcher-ai-request-failed")
	refused := failed + " — " + shelllocale.T("launcher-ai-key-refused")
	for name, c := range map[string]struct {
		kind   config.LauncherProviderType
		status int
		body   string
		want   string
	}{
		"an expired key":        {config.ProviderOpenAICompat, 401, `{"error":{"type":"authentication_error","message":"This API key\nhas expired."}}`, refused + ": This API key has expired."},
		"a key refused barely":  {config.ProviderAnthropic, 401, ``, refused},
		"no credit":             {config.ProviderAnthropic, 400, `{"type":"error","error":{"message":"Your credit balance is too low"}}`, failed + " — Your credit balance is too low"},
		"a missing model":       {config.ProviderOllama, 404, `{"error":"model 'llama' not found"}`, failed + " — model 'llama' not found"},
		"a proxy's page":        {config.ProviderOpenAI, 502, `<html>Bad gateway at 10.0.0.7</html>`, failed},
		"a stream of Anthropic": {config.ProviderAnthropic, 200, "data: {\"type\":\"error\",\"error\":{\"message\":\"Overloaded\"}}\n\n", failed + " — Overloaded"},
		"a stream of OpenAI":    {config.ProviderOpenAI, 200, "data: {\"error\":{\"message\":\"Out of memory\"}}\n\n", failed + " — Out of memory"},
		"a stream of Ollama":    {config.ProviderOllama, 200, "{\"error\":\"unexpected end of JSON input\"}\n", failed + " — unexpected end of JSON input"},
		"an unreadable stream":  {config.ProviderOllama, 200, "<html>\n", failed},
	} {
		t.Run(name, func(t *testing.T) {
			chat := chatAnswering(t, c.kind, c.status, c.body)
			items := chat.Conversation().Items
			if got, ok := items[len(items)-1].Body.(conversation.Failed); !ok || got.Reason != c.want {
				t.Errorf("the chat ends with %+v, want %q", items[len(items)-1].Body, c.want)
			}
		})
	}
	if long := (&aiProviderError{said: strings.Repeat("a", 4*aiProviderSaidMax)}).shown(); len(long) > 2*aiProviderSaidMax {
		t.Errorf("%d bytes are shown of a long error", len(long))
	}
}

func TestAnAnswerThatEndsEarlyIsKeptWithTheReason(t *testing.T) {
	const (
		anthropicText = "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Once\"}}\n\n"
		openAIText    = "data: {\"choices\":[{\"delta\":{\"content\":\"Once\"}}]}\n\n"
		ollamaText    = "{\"message\":{\"content\":\"Once\"}}\n"
	)
	anthropicEnd := func(reason string) string {
		return "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"" + reason + "\"}}\n\n"
	}
	openAIEnd := func(reason string) string {
		return "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"" + reason + "\"}]}\n\ndata: [DONE]\n\n"
	}
	ollamaEnd := func(reason string) string { return "{\"done\":true,\"done_reason\":\"" + reason + "\"}\n" }
	stopped := conversation.Answered{Text: "Once", State: conversation.Stopped}
	tooLong := conversation.Failed{Reason: shelllocale.T("launcher-ai-answer-too-long")}
	declined := conversation.Failed{Reason: shelllocale.T("launcher-ai-declined")}
	whole := []conversation.Body{conversation.Answered{Text: "Once", State: conversation.Whole}}
	for name, c := range map[string]struct {
		kind config.LauncherProviderType
		body string
		want []conversation.Body
	}{
		"Anthropic, whole":             {config.ProviderAnthropic, anthropicText + anthropicEnd("end_turn"), whole},
		"Anthropic, too long":          {config.ProviderAnthropic, anthropicText + anthropicEnd("max_tokens"), []conversation.Body{stopped, tooLong}},
		"Anthropic, all of it thought": {config.ProviderAnthropic, anthropicEnd("max_tokens"), []conversation.Body{tooLong}},
		"Anthropic, declined":          {config.ProviderAnthropic, anthropicEnd("refusal"), []conversation.Body{declined}},
		"Anthropic, broken off":        {config.ProviderAnthropic, anthropicText + "data: {\"type\":\"error\",\"error\":{\"message\":\"Overloaded\"}}\n\n", []conversation.Body{stopped, conversation.Failed{Reason: aiFailedBecause("Overloaded")}}},
		"OpenAI, whole":                {config.ProviderOpenAI, openAIText + openAIEnd("stop"), whole},
		"OpenAI, too long":             {config.ProviderOpenAI, openAIText + openAIEnd("length"), []conversation.Body{stopped, tooLong}},
		"OpenAI, declined":             {config.ProviderOpenAI, openAIEnd("content_filter"), []conversation.Body{declined}},
		"Ollama, whole":                {config.ProviderOllama, ollamaText + ollamaEnd("stop"), whole},
		"Ollama, too long":             {config.ProviderOllama, ollamaText + ollamaEnd("length"), []conversation.Body{stopped, tooLong}},
	} {
		t.Run(name, func(t *testing.T) {
			chat := chatAnswering(t, c.kind, http.StatusOK, c.body)
			var got []conversation.Body
			for _, it := range chat.Conversation().Items[1:] {
				got = append(got, it.Body)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("the chat goes on with %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestAChatGoesOnAfterAnAnswerThatEndedEarly(t *testing.T) {
	provider := &fakeAIProvider{run: func(call int, _ []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
		emit("Once")
		if call == 0 {
			return AIMessage{}, errAIAnswerTooLong
		}
		return AIMessage{Role: "assistant"}, nil
	}}
	s := chatOf(testAI(t, config.LauncherAIConfig{}, provider, AIDeps{}).Ask("a story").(Push).Level)
	s.run(t.Context())
	s.ask(t.Context(), "go on")
	s.run(t.Context())
	sent := provider.calls[1].messages
	if len(sent) != 3 || sent[1].Role != "assistant" || sent[1].Content != "Once" || sent[2].Content != "go on" {
		t.Errorf("the next request has %+v, want the text that came", sent)
	}
}

func TestASavedCommandShowsWhatCameBeforeItsAnswerEndedEarly(t *testing.T) {
	provider := &fakeAIProvider{run: func(_ int, _ []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
		emit("Once")
		return AIMessage{}, errAIAnswerTooLong
	}}
	s := &aiCommandSession{ai: testAI(t, config.LauncherAIConfig{}, provider, AIDeps{}), prompt: "a story"}
	s.provider = s.ai.defaultProvider()
	want := "Once\n\n" + shelllocale.T("launcher-ai-answer-too-long")
	for range 2 {
		var last string
		if err := s.generate(t.Context(), func(text string) { last = text }); !errors.Is(err, errAIAnswerTooLong) || last != want {
			t.Errorf("shows %q, %v; want %q", last, err, want)
		}
	}
	if answer, err := s.result(t.Context()); err == nil || answer != "" || provider.callCount() != 1 {
		t.Errorf("hands on %q, %v after %d calls, want nothing of an answer that is not whole", answer, err, provider.callCount())
	}
}

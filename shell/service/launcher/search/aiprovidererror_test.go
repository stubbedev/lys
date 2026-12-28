package search

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
)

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
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, c.body)
			}))
			defer srv.Close()
			ai := NewAI(config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{Name: "it", Kind: c.kind, URL: srv.URL, Model: "m"}}}, AIDeps{
				Secrets: &fakeAIKeyring{keys: map[string][]byte{"it": []byte("k")}}, Now: aiNow,
			})
			chat := chatOf(ai.Ask("hello").(Push).Level)
			turnShown(chat)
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

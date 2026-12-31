package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/mcp"
)

// desktopTools is the tools of lys-mcp under rules, none of which runs.
func desktopTools(rules mcp.Settings) *fakeAITools {
	f := &fakeAITools{result: "done"}
	for _, group := range mcp.NewRegistry(mcp.NounGroups(ops.Nouns(dial.New()), os.Getenv), rules, nil, nil).Groups() {
		g := AIToolGroup{Name: group.Name, Summary: group.Summary}
		for _, tool := range group.Tools {
			g.Tools = append(g.Tools, AITool{Name: tool.Name, Description: tool.Description, InputSchema: tool.InputSchema, Public: tool.Public})
		}
		f.groups = append(f.groups, g)
	}
	return f
}

func toolNames(tools []AITool) []string {
	names := make([]string, len(tools))
	for i, tool := range tools {
		names[i] = tool.Name
	}
	return names
}

func answered[T any](t *testing.T, box aiToolbox, tool, args string) (T, []string) {
	t.Helper()
	text, added, err := box.answer(tool, json.RawMessage(args))
	if err != nil {
		t.Fatalf("%s %s: %v", tool, args, err)
	}
	var found T
	if err := json.Unmarshal([]byte(text), &found); err != nil {
		t.Fatal(err)
	}
	return found, added
}

func TestTheFindersTakeTheNameOfNoTool(t *testing.T) {
	box := aiToolbox{groups: desktopTools(mcp.DefaultSettings()).groups}
	for _, finder := range box.finders() {
		if _, taken := box.tool(finder.Name); taken || !finds(finder.Name) {
			t.Errorf("%s is a tool of the desktop: %t", finder.Name, taken)
		}
	}
	if finds("audio_volume") {
		t.Error("audio_volume is answered by the toolbox")
	}
}

// TestTheFirstRequestOfAChatIsSmall pins what each provider is sent for a
// short question: every token of it is paid for again with each turn.
func TestTheFirstRequestOfAChatIsSmall(t *testing.T) {
	const most = 2 << 10
	for kind, reply := range map[config.LauncherProviderType]string{
		config.ProviderAnthropic:    modeltest.AnthropicText("Hi") + modeltest.AnthropicEnd("end_turn"),
		config.ProviderOpenAI:       "data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"}}]}\n\ndata: [DONE]\n",
		config.ProviderOpenAICompat: "data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"}}]}\n\ndata: [DONE]\n",
		config.ProviderGemini:       "data: {\"event_type\":\"step.start\",\"index\":0,\"step\":{\"type\":\"model_output\",\"content\":[{\"type\":\"text\",\"text\":\"Hi\"}]}}\n\ndata: {\"event_type\":\"interaction.completed\",\"interaction\":{\"status\":\"completed\"}}\n",
		config.ProviderBedrock:      modeltest.ConverseEvent("contentBlockDelta", `{"delta":{"text":"Hi"}}`) + modeltest.ConverseEvent("messageStop", `{"stopReason":"end_turn"}`),
		config.ProviderOllama:       "{\"message\":{\"content\":\"Hi\"},\"done\":true}\n",
	} {
		var body []byte
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ = io.ReadAll(r.Body)
			_, _ = io.WriteString(w, reply)
		}))
		ai := NewAI(config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{Name: "it", Type: kind, BaseURL: srv.URL, DefaultModel: "m"}}}, AIDeps{
			Access: (&fakeAIKeyring{keys: map[string][]byte{"it": []byte("k")}}).source, Now: aiNow, Tools: desktopTools(mcp.DefaultSettings()),
		})
		turnShown(chatOf(ai.Ask("hello").(Push).Level))
		srv.Close()
		var request struct {
			Tools      []json.RawMessage
			ToolConfig struct{ Tools []json.RawMessage }
		}
		err := json.Unmarshal(body, &request)
		if tools := len(request.Tools) + len(request.ToolConfig.Tools); err != nil || tools != 2 || len(body) > most {
			t.Errorf("%s got %d tools in %d bytes, %v; want 2 in at most %d", kind, tools, len(body), err, most)
		}
	}
}

func TestAToolIsFoundByWhatItDoes(t *testing.T) {
	box := aiToolbox{groups: desktopTools(mcp.DefaultSettings()).groups}
	for words, want := range map[string]string{
		"volume":                             "audio_volume",
		"set the sound volume":               "audio_volume",
		"mute":                               "audio_mute",
		"connect my bluetooth headphones":    "bluetooth_connect",
		"lock the screen":                    "session_lock",
		"take a screenshot of the output":    "capture_output",
		"send an email":                      "mail_send",
		"what is playing":                    "media_status",
		"next song":                          "media_next",
		"dark wallpaper image":               "wallpaper_set",
		"close a window":                     "window_close",
		"search files":                       "file_search",
		"read the clipboard":                 "clipboard_get",
		"calendar events today":              "calendar_events",
		"start an app":                       "app_start",
		"change a setting":                   "config_set",
		"BRIGHTNESS":                         "output_brightness",
		"connect to a wifi network":          "wifi_connect",
		"how much battery is left":           "power_status",
		"free disk space":                    "system_disks",
		"reboot":                             "session_reboot",
		"do not disturb":                     "notification_dnd",
		"passwords of the vault":             "vault_get",
		"move a window to another workspace": "window_move_to_workspace",
	} {
		found, added := answered[aiFoundTools](t, box, findToolName, `{"words":"`+words+`"}`)
		at := slices.IndexFunc(found.Tools, func(tool aiFoundTool) bool { return tool.Name == want })
		if at < 0 || found.Tools[at].Does == "" || len(found.Tools) > aiFoundMax || added != nil {
			t.Errorf("%q finds %+v and %d more, want %s among them", words, found.Tools, found.More, want)
		}
	}
	found, _ := answered[aiFoundTools](t, box, findToolName, `{"words":"xyzzy"}`)
	if found.Tools == nil || len(found.Tools) != 0 || found.More != 0 {
		t.Errorf("nonsense finds %+v", found)
	}
}

func TestAGroupTellsAllOfItsTools(t *testing.T) {
	box := aiToolbox{groups: desktopTools(mcp.DefaultSettings()).groups}
	for _, args := range []string{`{}`, `{"words":" "}`} {
		listed, _ := answered[aiListedGroups](t, box, findToolName, args)
		if len(listed.Groups) != len(box.groups) {
			t.Fatalf("%s lists %d groups, want %d", args, len(listed.Groups), len(box.groups))
		}
		for i, group := range listed.Groups {
			if want := box.groups[i]; group.Name != want.Name || group.About == "" || group.Tools != len(want.Tools) || !strings.Contains(box.findTool().Description, want.Name) {
				t.Errorf("%+v, want %s with %d tools", group, want.Name, len(want.Tools))
			}
			found, _ := answered[aiFoundTools](t, box, findToolName, `{"words":"`+group.Name+`"}`)
			if len(found.Tools) != group.Tools || found.More != 0 {
				t.Errorf("%s tells %d of its %d tools", group.Name, len(found.Tools), group.Tools)
			}
			if text, _, _ := box.answer(findToolName, json.RawMessage(`{"words":"`+group.Name+`"}`)); len(text) > aiToolOutputMax {
				t.Errorf("the tools of %s are cut off after %d of %d bytes", group.Name, aiToolOutputMax, len(text))
			}
		}
		if text, _, _ := box.answer(findToolName, json.RawMessage(args)); len(text) > aiToolOutputMax {
			t.Errorf("the groups are cut off after %d of %d bytes", aiToolOutputMax, len(text))
		}
	}
}

func TestADeniedToolIsNotFound(t *testing.T) {
	rules := mcp.DefaultSettings()
	rules.DenyTools = []string{"secret_*", "audio_mute"}
	box := aiToolbox{groups: desktopTools(rules).groups, added: []string{"audio_mute", "secret_get", "audio_volume"}}
	if got := toolNames(box.offered()); !slices.Equal(got, []string{findToolName, addToolName, "audio_volume"}) {
		t.Errorf("offered %q", got)
	}
	for _, args := range []string{`{}`, `{"words":"mute"}`, `{"words":"audio"}`, `{"words":"secret"}`} {
		text, _, err := box.answer(findToolName, json.RawMessage(args))
		if err != nil || strings.Contains(text, "audio_mute") || strings.Contains(text, "secret_get") || strings.Contains(text, `"secret"`) {
			t.Errorf("%s: %s, %v", args, text, err)
		}
	}
	result, added := answered[aiAddedTools](t, box, addToolName, `{"tools":["audio_mute","audio_status","nonsense"]}`)
	if !slices.Equal(added, []string{"audio_status"}) || !slices.Equal(result.Added, added) || !slices.Equal(result.Unknown, []string{"audio_mute", "nonsense"}) {
		t.Errorf("added %q: %+v", added, result)
	}
	for _, call := range []struct{ tool, args string }{{addToolName, `{"tools":["secret_get"]}`}, {addToolName, `{}`}} {
		if _, added, err := box.answer(call.tool, json.RawMessage(call.args)); !errors.Is(err, mcp.ErrUnknownTool) || added != nil {
			t.Errorf("%s: added %q, %v", call.args, added, err)
		}
	}
	if _, _, err := (aiToolbox{}).answer(findToolName, json.RawMessage(`{}`)); !errors.Is(err, mcp.ErrUnknownTool) {
		t.Errorf("without tools: %v", err)
	}
	if _, _, err := box.answer(findToolName, json.RawMessage(`{"words":7}`)); err == nil {
		t.Error("words that are none were taken")
	}
}

func TestAProviderIsOfferedNoMoreToolsThanItTakes(t *testing.T) {
	var all []string
	groups := desktopTools(mcp.DefaultSettings()).groups
	for _, group := range groups {
		all = append(all, toolNames(group.Tools)...)
	}
	for _, kind := range config.LauncherProviderTypes() {
		limit, want := kind.MaxTools(), len(all)+2
		if limit > 0 {
			want = limit
		}
		box := aiToolbox{groups: groups, added: all, limit: limit}
		offered := toolNames(box.offered())
		if len(offered) != want || offered[0] != findToolName || offered[1] != addToolName || offered[len(offered)-1] != all[len(all)-1] {
			t.Errorf("%s is offered %d of %d tools, want %d and the last ones: %q", kind, len(offered), len(all), want, offered)
		}
		if limit == 0 {
			continue
		}
		oldest := offered[2]
		result, _ := answered[aiAddedTools](t, box, addToolName, `{"tools":["`+all[0]+`"]}`)
		if !slices.Equal(result.Added, all[:1]) || !slices.Equal(result.Removed, []string{oldest}) {
			t.Errorf("%s: %+v, want %s to make room", kind, result, oldest)
		}
	}
	if config.ProviderOpenAI.MaxTools() == 0 || config.ProviderAnthropic.MaxTools() != 0 {
		t.Error("OpenAI has no known limit, or Anthropic has one")
	}
}

func TestARequestOffersNoMoreToolsThanTheProviderTakes(t *testing.T) {
	tools := desktopTools(mcp.DefaultSettings())
	var all []string
	for _, group := range tools.groups {
		all = append(all, toolNames(group.Tools)...)
	}
	args, err := json.Marshal(map[string][]string{"tools": all})
	if err != nil {
		t.Fatal(err)
	}
	var offered []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Tools []json.RawMessage }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		delta := map[string]any{"content": "Hi"}
		if offered = append(offered, len(request.Tools)); len(offered) == 1 {
			delta = map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "1", "function": map[string]any{"name": addToolName, "arguments": string(args)}}}}
		}
		raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}})
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n", raw)
	}))
	defer srv.Close()
	ai := NewAI(config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{Name: "it", Type: config.ProviderOpenAICompat, BaseURL: srv.URL, DefaultModel: "m"}}}, AIDeps{
		Access: (&fakeAIKeyring{keys: map[string][]byte{"it": []byte("k")}}).source, Now: aiNow, Tools: tools,
	})
	turnShown(chatOf(ai.Ask("everything").(Push).Level))
	if want := []int{2, config.ProviderOpenAICompat.MaxTools()}; !slices.Equal(offered, want) {
		t.Errorf("the requests offer %d tools, want %d", offered, want)
	}
}

// TestAToolAddedToAChatStaysInIt finds, adds and calls a tool, and goes on
// with the chat after it was stored and most of it was trimmed.
func TestAToolAddedToAChatStaysInIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), aiChatLegacyName)
	tools := desktopTools(mcp.DefaultSettings())
	var offered [][]string
	replies := []AIMessage{
		{ToolCalls: []AIToolCall{{ID: "1", Name: findToolName, Arguments: json.RawMessage(`{"words":"volume"}`)}}},
		{ToolCalls: []AIToolCall{
			{ID: "2", Name: addToolName, Arguments: json.RawMessage(`{"tools":["audio_volume"]}`)},
			{ID: "3", Name: addToolName, Arguments: json.RawMessage(`{"tools":["audio_mute","audio_volume"]}`)},
		}},
		{ToolCalls: []AIToolCall{{ID: "4", Name: "audio_volume", Arguments: json.RawMessage(`{"level":"50"}`)}}},
		{Content: strings.Repeat("quiet ", 200)},
		{Content: "still here"},
	}
	provider := &fakeAIProvider{run: func(call int, messages []AIMessage, given []AITool, _ func(string)) (AIMessage, error) {
		offered = append(offered, toolNames(given))
		if call == 1 && !strings.Contains(messages[len(messages)-1].Content, `"name":"audio_volume"`) {
			t.Errorf("the model learns %q", messages[len(messages)-1].Content)
		}
		reply := replies[call]
		reply.Role = "assistant"
		return reply, nil
	}}
	cfg := config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{Name: "fake", Type: config.ProviderOllama, DefaultModel: "m", Models: []config.LauncherAIModel{{ID: "m", ContextLimit: 60}}}}}
	level := testAI(t, cfg, provider, AIDeps{Chats: NewAIChatStore(path, aiNow), Tools: tools}).Ask("quieter").(Push).Level
	turnShown(chatOf(level))
	if got := tools.callNames(); !slices.Equal(got, []string{"audio_volume"}) {
		t.Errorf("called %q", got)
	}

	reopened := testAI(t, cfg, provider, AIDeps{Chats: NewAIChatStore(path, aiNow), Tools: tools})
	open := actionTitled(t, reopened.Actions(loaded(t, reopened)[1]), "Open").Run(context.Background()).(Push).Level
	open.Submit(context.Background(), "and now")
	turnShown(chatOf(open))

	finders, both := []string{findToolName, addToolName}, []string{findToolName, addToolName, "audio_mute", "audio_volume"}
	if want := [][]string{finders, finders, both, both, both}; fmt.Sprint(offered) != fmt.Sprint(want) {
		t.Errorf("offered %q, want %q", offered, want)
	}
	if last := provider.calls[len(provider.calls)-1].messages; slices.ContainsFunc(last, func(m AIMessage) bool { return m.ToolCallID == "2" }) {
		t.Errorf("the call that added the tool was not trimmed: %+v", last)
	}

	another := &fakeAIProvider{run: func(_ int, _ []AIMessage, given []AITool, _ func(string)) (AIMessage, error) {
		if got := toolNames(given); !slices.Equal(got, finders) {
			t.Errorf("another chat is offered %q", got)
		}
		return AIMessage{Role: "assistant", Content: "hi"}, nil
	}}
	turnShown(chatOf(testAI(t, cfg, another, AIDeps{Chats: NewAIChatStore(path, aiNow), Tools: tools}).Ask("hello").(Push).Level))
	if another.callCount() != 1 {
		t.Errorf("%d requests of another chat", another.callCount())
	}
}

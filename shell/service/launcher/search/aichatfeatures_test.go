package search

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
)

func TestAIChatStoreMigratesLegacyFileToPerChatFilesAndSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "launcher-ai-chats.json")
	now := aiNow()
	legacy := fileAIChat{Version: 1, Chats: []AIChat{
		{
			ID: "old-1", Title: "Old", Provider: "fake", Model: "model-1", Created: now.Add(-time.Hour), Updated: now.Add(-time.Hour),
			Messages: []AIChatMessage{
				{Role: "user", Content: "hello"},
				{Role: "assistant", ToolCalls: []AIChatToolCall{{ID: "c1", Name: "mail_send", Arguments: json.RawMessage(`{"to":["a@b"],"body":"secret body"}`), Public: mcp.Public{Arguments: []string{"to"}, Result: true}}}},
				{Role: "tool", ToolCallID: "c1", Name: "mail_send", Content: "sent"},
				{Role: "tool", ToolCallID: "c2", Name: "secret_get", Content: "s3cr3t"},
			},
		},
		{ID: "old-2", Title: "Second", Provider: "fake", Created: now, Updated: now},
	}}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	store := NewAIChatStore(path, aiNow)
	chats, err := store.List()
	if err != nil || len(chats) != 2 {
		t.Fatalf("migrated chats = %+v, %v", chats, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("legacy file still exists: %v", err)
	}
	chatDir := filepath.Join(root, "launcher-ai-chats")
	for _, id := range []string{"old-1", "old-2"} {
		p := filepath.Join(chatDir, chatFileName(id))
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("per-chat file for %s: %v", id, err)
		}
	}
	migrated, found, err := store.Get("old-1")
	if err != nil || !found {
		t.Fatalf("Get old-1: %+v %v %v", migrated, found, err)
	}
	if migrated.Pinned {
		t.Error("migrated chat is pinned")
	}
	raw, err := os.ReadFile(filepath.Join(chatDir, chatFileName("old-1")))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret body", "s3cr3t"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("migration stored %q: %s", secret, raw)
		}
	}
	if !strings.Contains(string(raw), `"version":2`) {
		t.Errorf("per-chat file lacks version 2: %s", raw)
	}

	reopened := NewAIChatStore(path, aiNow)
	again, err := reopened.List()
	if err != nil || len(again) != 2 || again[0].Title != "Second" || again[1].Title != "Old" {
		t.Fatalf("reopened chats = %+v, %v", again, err)
	}
}

func TestAIChatStorePinsFirstPersistsAndBulkClearsUnpinned(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "chats.json")
	store := NewAIChatStore(path, aiNow)
	now := aiNow()
	older := AIChat{ID: "a", Title: "Older", Created: now.Add(-time.Hour), Updated: now.Add(-time.Hour), Pinned: true}
	newer := AIChat{ID: "b", Title: "Newer", Created: now, Updated: now}
	third := AIChat{ID: "c", Title: "Third", Created: now.Add(time.Minute), Updated: now.Add(time.Minute)}
	for _, chat := range []AIChat{older, newer, third} {
		if err := store.Save(chat); err != nil {
			t.Fatal(err)
		}
	}
	chats, err := store.List()
	if err != nil || len(chats) != 3 || chats[0].ID != "a" {
		t.Fatalf("pinned-first chats = %+v, %v", chats, err)
	}
	if err := store.DeleteAll(true); err != nil {
		t.Fatal(err)
	}
	chats, err = NewAIChatStore(path, aiNow).List()
	if err != nil || len(chats) != 1 || chats[0].ID != "a" || !chats[0].Pinned {
		t.Fatalf("after clearing unpinned = %+v, %v", chats, err)
	}
	for _, id := range []string{"b", "c"} {
		if _, err := os.Stat(filepath.Join(root, "chats", chatFileName(id))); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("cleared chat %s file remains: %v", id, err)
		}
	}
	if err := store.Delete("missing"); !errors.Is(err, errAIChatGone) {
		t.Errorf("Delete missing = %v, want errAIChatGone", err)
	}
}

func TestAIChatStoreRejectsCorruptAndUnknownVersionFiles(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "chats.json")
	dir := filepath.Join(root, "chats")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewAIChatStore(path, aiNow).List(); err == nil || !strings.Contains(err.Error(), "parse") {
		t.Errorf("corrupt file error = %v, want parse error", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{"version":9,"chat":{"id":"x"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewAIChatStore(path, aiNow).List(); err == nil || !strings.Contains(err.Error(), "version") {
		t.Errorf("unknown version error = %v, want version error", err)
	}
	legacyPath := filepath.Join(root, "legacy.json")
	if err := os.WriteFile(legacyPath, []byte(`{"version":9,"chats":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewAIChatStore(legacyPath, aiNow).List(); err == nil || !strings.Contains(err.Error(), "version") {
		t.Errorf("legacy unknown version error = %v, want version error", err)
	}
}

func TestAIChatRenamePinDeleteClearAndSummaryDisplay(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "chats.json")
	store := NewAIChatStore(path, aiNow)
	provider := &fakeAIProvider{}
	ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store})

	firstPush, ok := ai.NewChat().(Push)
	if !ok || firstPush.Level == nil {
		t.Fatal("New Chat did not open")
	}
	firstReplace, ok := firstPush.Level.Submit(context.Background(), "first prompt").(Replace)
	if !ok || firstReplace.Level == nil {
		t.Fatal("first prompt did not replace the chat level")
	}
	firstSession := chatOf(firstReplace.Level)
	turnShown(firstSession)

	secondPush, ok := ai.NewChat().(Push)
	if !ok || secondPush.Level == nil {
		t.Fatal("second New Chat did not open")
	}
	secondReplace, ok := secondPush.Level.Submit(context.Background(), "second prompt").(Replace)
	if !ok || secondReplace.Level == nil {
		t.Fatal("second prompt did not replace the chat level")
	}
	secondSession := chatOf(secondReplace.Level)
	turnShown(secondSession)

	rows := loaded(t, ai)
	if len(rows) != 3 || rows[0].ID != aiNewChatEntryID {
		t.Fatalf("AI rows = %+v", rows)
	}
	var firstRow Entry
	for _, row := range rows {
		if row.Title == "first prompt" {
			firstRow = row
		}
	}
	if firstRow.ID == "" {
		t.Fatalf("first row missing: %+v", rows)
	}
	if !strings.Contains(firstRow.Subtitle, "fake · model-1") {
		t.Errorf("row subtitle %q lacks provider · model", firstRow.Subtitle)
	}
	if firstRow.Keywords == "" || !strings.Contains(firstRow.Keywords, "first prompt") {
		t.Errorf("row keywords %q lack the prompt", firstRow.Keywords)
	}
	rename, ok := actionTitled(t, ai.Actions(firstRow), shelllocale.T("launcher-action-rename")).Run(context.Background()).(Push)
	if !ok || rename.Level == nil {
		t.Fatal("Rename did not open a level")
	}
	if rename.Level.Query != "first prompt" {
		t.Errorf("rename query = %q", rename.Level.Query)
	}
	if got, ok := rename.Level.Submit(context.Background(), "   ").(Stay); !ok || got.Message == "" {
		t.Errorf("empty rename = %#v, want Stay", rename.Level.Submit(context.Background(), "   "))
	}
	if got, ok := rename.Level.Submit(context.Background(), "  New Name  ").(Return); !ok && got != (Return{}) {
		t.Errorf("rename submit = %#v, want Return", got)
	}
	chats, _ := store.List()
	if len(chats) != 2 {
		t.Fatalf("stored chats = %+v", chats)
	}
	var firstID string
	for _, c := range chats {
		if c.Title == "New Name" {
			firstID = c.ID
		}
	}
	if firstID == "" {
		t.Fatalf("rename did not save: %+v", chats)
	}

	rows = loaded(t, ai)
	var firstAIChat, secondAIChat Entry
	for _, row := range rows {
		if row.ID == "ai-chat:"+firstID {
			firstAIChat = row
		} else if c, ok := row.Data.(AIChat); ok && c.Title == "second prompt" {
			secondAIChat = row
		}
	}
	if firstAIChat.ID == "" || secondAIChat.ID == "" {
		t.Fatalf("renamed/second rows missing: %+v", rows)
	}
	if got := actionTitled(t, ai.Actions(firstAIChat), shelllocale.T("launcher-action-pin")).Run(context.Background()); got != (Reload{}) {
		t.Errorf("Pin = %#v, want Reload", got)
	}
	chats, _ = store.List()
	if len(chats) != 2 || chats[0].ID != firstID || !chats[0].Pinned {
		t.Fatalf("pinned chats = %+v", chats)
	}
	firstAIChat.Data = chats[0]
	if got := actionTitled(t, ai.Actions(firstAIChat), shelllocale.T("launcher-action-unpin")).Run(context.Background()); got != (Reload{}) {
		t.Errorf("Unpin = %#v, want Reload", got)
	}
	chats, _ = store.List()
	for _, c := range chats {
		if c.ID == firstID {
			firstAIChat.Data = c
		}
	}

	// Pin again and bulk clear: pinned survives, unpinned is deleted.
	actionTitled(t, ai.Actions(firstAIChat), shelllocale.T("launcher-action-pin")).Run(context.Background())
	newRow := loaded(t, ai)[0]
	if got := actionTitled(t, ai.Actions(newRow), shelllocale.T("launcher-action-clear-unpinned")).Run(context.Background()); got != (Reload{}) {
		t.Errorf("Clear Unpinned = %#v, want Reload", got)
	}
	chats, _ = store.List()
	if len(chats) != 1 || chats[0].ID != firstID || !chats[0].Pinned {
		t.Fatalf("chats after clear unpinned = %+v", chats)
	}

	secondRow := firstAIChat
	secondRow.Data = chats[0]
	if got := actionTitled(t, ai.Actions(secondRow), shelllocale.T("launcher-action-delete-chat")).Run(context.Background()); got != (Reload{}) {
		t.Errorf("Delete Chat = %#v, want Reload", got)
	}
	if chats, _ = store.List(); len(chats) != 0 {
		t.Errorf("chats after delete = %+v", chats)
	}
}

func TestAIChatSearchCoversTitlesAndLongMessageBodies(t *testing.T) {
	store := NewAIChatStore("", aiNow)
	now := aiNow()
	chat := AIChat{
		ID: "c1", Title: "Project Alpha", Provider: "fake", Model: "model-1", Created: now, Updated: now,
		Messages: []AIChatMessage{
			{Role: "user", Content: "first"},
			{Role: "assistant", Content: strings.Repeat("word ", 2048) + "needleword"},
			{Role: "assistant", ToolCalls: []AIChatToolCall{{ID: "c1", Name: "mail_archive", Arguments: json.RawMessage(`{"query":"x"}`)}}},
		},
	}
	if err := store.Save(chat); err != nil {
		t.Fatal(err)
	}
	ai := testAI(t, config.LauncherAIConfig{}, &fakeAIProvider{}, AIDeps{Chats: store})
	rows := loaded(t, ai)
	var row Entry
	for _, r := range rows {
		if r.ID == "ai-chat:c1" {
			row = r
		}
	}
	if row.ID == "" {
		t.Fatalf("chat row missing: %+v", rows)
	}
	if row.Title != "Project Alpha" || !strings.Contains(row.Keywords, "Project Alpha") ||
		!strings.Contains(row.Keywords, "needleword") || !strings.Contains(row.Keywords, "mail_archive") {
		t.Errorf("searchable row title %q keywords %.100q", row.Title, row.Keywords)
	}
	if got := row.Preview.Chat(); got.Title != "Project Alpha" || got.Context.Used == 0 || got.Context.Budget == 0 || len(got.Items) != 3 {
		t.Errorf("the preview shows %+v", got)
	}
}

func TestAIChatExportMarkdownAndCopyTranscript(t *testing.T) {
	root := t.TempDir()
	store := NewAIChatStore(filepath.Join(root, "chats.json"), aiNow)
	now := aiNow()
	chat := AIChat{
		ID: "export-1", Title: "Trip / plan", Provider: "fake", Model: "model-1", Pinned: true,
		Created: now.Add(-time.Minute), Updated: now,
		Messages: []AIChatMessage{
			{Role: "user", Content: "hello"},
			{Role: "assistant", ToolCalls: []AIChatToolCall{{ID: "c1", Name: "mail_send", Arguments: json.RawMessage(`{"to":["a@b"],"body":"secret body"}`), Public: mcp.Public{Arguments: []string{"to"}, Result: true}}}},
			{Role: "tool", ToolCallID: "c1", Name: "mail_send", Status: aiToolStatusOK, Content: "sent"},
			{Role: "tool", ToolCallID: "c2", Name: "secret_get", Status: aiToolStatusOK, Content: "s3cr3t-value"},
			{Role: "assistant", Content: "Done", Stopped: true},
		},
	}
	if err := store.Save(chat); err != nil {
		t.Fatal(err)
	}
	ai := testAI(t, config.LauncherAIConfig{}, &fakeAIProvider{}, AIDeps{Chats: store})
	rows := loaded(t, ai)
	var row Entry
	for _, r := range rows {
		if r.ID == "ai-chat:export-1" {
			row = r
		}
	}
	if row.ID == "" {
		t.Fatalf("chat row missing: %+v", rows)
	}
	if !strings.Contains(row.Subtitle, "fake · model-1") || !strings.Contains(row.Subtitle, shelllocale.T("launcher-clipboard-pinned")) {
		t.Errorf("subtitle %q lacks provider/model or pinned", row.Subtitle)
	}
	copiedOut := actionTitled(t, ai.Actions(row), shelllocale.T("launcher-action-copy-transcript")).Run(context.Background())
	copyOutcome, ok := copiedOut.(Copy)
	if !ok || !strings.Contains(copyOutcome.Text, "You: hello") || !strings.Contains(copyOutcome.Text, "Done") {
		t.Fatalf("Copy Transcript = %#v", copiedOut)
	}
	exported := actionTitled(t, ai.Actions(row), shelllocale.T("launcher-action-export-markdown")).Run(context.Background())
	stay, ok := exported.(Stay)
	exportPrefix := strings.SplitN(shelllocale.T("launcher-ai-exported-to", i18n.Str("path", "PATH")), "PATH", 2)
	if !ok || !strings.HasPrefix(stay.Message, exportPrefix[0]) {
		t.Fatalf("Export Markdown = %#v, want Stay with path", exported)
	}
	path := strings.TrimSuffix(strings.TrimPrefix(stay.Message, exportPrefix[0]), exportPrefix[1])
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	md := string(data)
	for _, want := range []string{
		"# Trip / plan", "- Provider: fake", "- Model: model-1", "- Pinned: yes",
		"- Created: " + now.Add(-time.Minute).Format(time.RFC3339), "- Updated: " + now.Format(time.RFC3339),
		"### You", "hello", "Tool call", "mail_send", "### AI", "Done", shelllocale.T("launcher-ai-stopped"),
	} {
		if !strings.Contains(md, want) {
			t.Errorf("export lacks %q:\n%s", want, md)
		}
	}
	for _, secret := range []string{"secret body", "s3cr3t-value"} {
		if strings.Contains(md, secret) {
			t.Errorf("export leaked %q:\n%s", secret, md)
		}
	}
	if !filepath.IsAbs(path) || !strings.HasSuffix(path, ".md") {
		t.Errorf("export path = %q", path)
	}
}

func TestAIContextTrimsOldMessagesButKeepsRecentToolResults(t *testing.T) {
	messages := []AIMessage{
		{Role: "user", Content: strings.Repeat("old user ", 100)},
		{Role: "assistant", Content: strings.Repeat("old answer ", 100)},
		{Role: "assistant", ToolCalls: []AIToolCall{{ID: "t0", Name: "mail_list", Arguments: json.RawMessage(`{}`)}}},
		{Role: "tool", ToolCallID: "t0", Name: "mail_list", Content: strings.Repeat("oldest tool result ", 30)},
		{Role: "assistant", ToolCalls: []AIToolCall{{ID: "t1", Name: "mail_list", Arguments: json.RawMessage(`{}`)}}},
		{Role: "tool", ToolCallID: "t1", Name: "mail_list", Content: "old tool result"},
		{Role: "user", Content: "middle question"},
		{Role: "assistant", Content: "middle answer"},
		{Role: "assistant", ToolCalls: []AIToolCall{{ID: "t2", Name: "mail_archive", Arguments: json.RawMessage(`{}`)}}},
		{Role: "tool", ToolCallID: "t2", Name: "mail_archive", Content: "recent tool result stays"},
		{Role: "user", Content: "latest question"},
	}
	budget := 120
	fitted, usage, err := fitChatMessages(messages, budget)
	if err != nil {
		t.Fatalf("fit: %v", err)
	}
	if !usage.Summarised || usage.Trimmed == 0 || usage.Used > budget {
		t.Fatalf("usage = %+v", usage)
	}
	var joined strings.Builder
	for _, m := range fitted {
		joined.WriteString(m.Content)
		joined.WriteByte('\n')
	}
	if !strings.Contains(joined.String(), "Earlier conversation summary") || !strings.Contains(joined.String(), "latest question") {
		t.Fatalf("fitted messages = %+v", fitted)
	}
	if !strings.Contains(joined.String(), "recent tool result stays") {
		t.Errorf("a recent tool result was dropped: %+v", fitted)
	}
	if strings.Contains(joined.String(), "oldest tool result") {
		t.Errorf("old tool result should have been summarised, got %+v", fitted)
	}
	if fitted[len(fitted)-1].Role != "user" || fitted[len(fitted)-1].Content != "latest question" {
		t.Errorf("latest message not last: %+v", fitted)
	}
	if slices.ContainsFunc(fitted, func(m AIMessage) bool { return m.Role == "tool" && m.ToolCallID == "t2" }) == false {
		t.Errorf("recent tool pair missing: %+v", fitted)
	}
}

func TestAIContextExhaustionIsReportedAndSendsNothing(t *testing.T) {
	huge := strings.Repeat("x", 4096)
	_, usage, err := fitChatMessages([]AIMessage{{Role: "user", Content: huge}}, 100)
	if !errors.Is(err, errAIContextExhausted) || !usage.Exhausted || usage.Total <= 100 {
		t.Fatalf("fit huge = %+v, %v", usage, err)
	}

	store := NewAIChatStore("", aiNow)
	provider := &fakeAIProvider{}
	cfg := config.LauncherAIConfig{
		Provider: "fake",
		Providers: config.AIProviderList{{
			Name: "fake", Type: config.ProviderOllama, DefaultModel: "model-1",
			Models: []config.LauncherAIModel{{ID: "model-1", ContextLimit: 200}},
		}},
	}
	ai := testAI(t, cfg, provider, AIDeps{Chats: store})
	push, ok := ai.Ask(huge).(Push)
	if !ok || push.Level == nil {
		t.Fatalf("Ask = %#v", push)
	}
	session := chatOf(push.Level)
	updates := turnShown(session)
	if provider.callCount() != 0 {
		t.Errorf("provider called %d times, want none when over budget", provider.callCount())
	}
	last := updates[len(updates)-1]
	if got := session.Conversation().Context; got != (conversation.Context{Used: 1028, Budget: 150}) || !got.Exceeded() || !strings.Contains(last, shelllocale.T("launcher-ai-context-exhausted", i18n.Int("tokens", 1028), i18n.Int("budget", 150))) {
		t.Errorf("budget exhaustion preview %q", last)
	}
	chat, found, err := store.Get(session.snapshot().ID)
	if err != nil || !found {
		t.Fatalf("stored chat %v %v", found, err)
	}
	if len(chat.Messages) != 2 || chat.Messages[1].Role != "error" || !strings.Contains(chat.Messages[1].Content, "context budget is exhausted") {
		t.Fatalf("stored exhaustion %+v", chat.Messages)
	}
}

func TestAIChatTrimsOlderTurnsForTheProviderAndShowsTheBudget(t *testing.T) {
	root := t.TempDir()
	store := NewAIChatStore(filepath.Join(root, "chats.json"), aiNow)
	now := aiNow()
	chat := AIChat{
		ID: "long", Title: "Long chat", Provider: "fake", Model: "model-1", Created: now, Updated: now,
		Messages: []AIChatMessage{
			{Role: "user", Content: strings.Repeat("old history ", 150)},
			{Role: "assistant", Content: "old reply"},
			{Role: "assistant", ToolCalls: []AIChatToolCall{{ID: "t1", Name: "mail_archive", Arguments: json.RawMessage(`{}`), Public: mcp.Public{Result: true}}}},
			{Role: "tool", ToolCallID: "t1", Name: "mail_archive", Status: aiToolStatusOK, Content: "recent tool result kept"},
			{Role: "assistant", Content: "ready"},
		},
	}
	if err := store.Save(chat); err != nil {
		t.Fatal(err)
	}
	provider := &fakeAIProvider{}
	cfg := config.LauncherAIConfig{
		Provider: "fake",
		Providers: config.AIProviderList{{
			Name: "fake", Type: config.ProviderOllama, DefaultModel: "model-1",
			Models: []config.LauncherAIModel{{ID: "model-1", ContextLimit: 400}},
		}},
	}
	ai := testAI(t, cfg, provider, AIDeps{Chats: store})
	rows := loaded(t, ai)
	var row Entry
	for _, r := range rows {
		if r.ID == "ai-chat:long" {
			row = r
		}
	}
	if row.ID == "" {
		t.Fatalf("long chat row missing: %+v", rows)
	}
	open, ok := actionTitled(t, ai.Actions(row), shelllocale.T("launcher-action-open")).Run(context.Background()).(Push)
	if !ok || open.Level == nil {
		t.Fatalf("Open = %#v", open)
	}
	next, ok := open.Level.Submit(context.Background(), "latest question").(Replace)
	if !ok || next.Level == nil {
		t.Fatalf("Submit = %#v", next)
	}
	session := chatOf(next.Level)
	updates := turnShown(session)
	if provider.callCount() != 1 {
		t.Fatalf("provider called %d times, want once", provider.callCount())
	}
	sent := provider.calls[0].messages
	var joined strings.Builder
	for _, m := range sent {
		joined.WriteString(m.Content)
		joined.WriteByte('\n')
	}
	if !strings.Contains(joined.String(), "Earlier conversation summary") || !strings.Contains(joined.String(), "latest question") {
		t.Fatalf("sent messages %+v", sent)
	}
	if !strings.Contains(joined.String(), "recent tool result kept") {
		t.Errorf("recent tool result was not kept: %+v", sent)
	}
	if strings.Contains(joined.String(), strings.Repeat("old history ", 150)) {
		t.Errorf("old history was sent whole: %+v", sent)
	}
	last := updates[len(updates)-1]
	if got := session.Conversation().Context; got != (conversation.Context{Used: 299, Budget: 300, Trimmed: 1}) {
		t.Errorf("final preview %q lacks visible context usage", last)
	}
}

func TestAIChatStoredToolArgumentsAndSecretResultsAreRedacted(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "chats.json")
	store := NewAIChatStore(path, aiNow)
	now := aiNow()
	chat := AIChat{
		ID: "secret-chat", Title: "Secret", Created: now, Updated: now,
		Messages: []AIChatMessage{
			{Role: "assistant", ToolCalls: []AIChatToolCall{{ID: "c1", Name: "mail_send", Arguments: json.RawMessage(`{"to":["a@b"],"body":"secret body"}`), Public: mcp.Public{Arguments: []string{"to"}, Result: true}}}},
			{Role: "tool", ToolCallID: "c1", Name: "mail_send", Content: "ok"},
			{Role: "tool", ToolCallID: "c2", Name: "secret_get", Content: "s3cr3t-value"},
		},
	}
	if err := store.Save(chat); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(root, "chats", chatFileName("secret-chat")),
		filepath.Join(path),
	} {
		data, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"secret body", "s3cr3t-value"} {
			if strings.Contains(string(data), secret) {
				t.Fatalf("stored file %s leaked %q: %s", p, secret, data)
			}
		}
	}
	got, _, err := store.Get("secret-chat")
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages[1].Content != "ok" || got.Messages[2].Content != shelllocale.T("launcher-ai-tool-redacted") {
		t.Errorf("stored tool results = %+v", got.Messages)
	}
	if args := string(got.Messages[0].ToolCalls[0].Arguments); strings.Contains(args, "secret body") || !strings.Contains(args, "a@b") {
		t.Errorf("stored tool arguments: %s", got.Messages[0].ToolCalls[0].Arguments)
	}
}

// TestATranscriptRepeatsOnlyWhatAToolCallsPublic has the model call a tool of
// each kind with a secret, and reads what is shown, exported and saved.
func TestATranscriptRepeatsOnlyWhatAToolCallsPublic(t *testing.T) {
	const secret = "s3cr3t"
	for name, tc := range map[string]struct {
		public       mcp.Public
		called       string
		args, result bool
		failure      error
	}{
		"public":                 {public: mcp.Public{Arguments: []string{"entry"}, Result: true}, args: true, result: true},
		"nothing declared":       {public: mcp.Public{}},
		"only the argument":      {public: mcp.Public{Arguments: []string{"entry"}}, args: true},
		"a tool nobody offers":   {public: mcp.Public{Result: true}, called: "tray_other"},
		"a failure that says it": {public: mcp.Public{}, failure: refused(mcp.OutcomeError, secret)},
	} {
		t.Run(name, func(t *testing.T) {
			called := cmp.Or(tc.called, "tray_choose")
			provider := &fakeAIProvider{run: func(call int, _ []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
				if call == 0 {
					return AIMessage{Role: "assistant", ToolCalls: []AIToolCall{{ID: "c1", Name: called, Arguments: json.RawMessage(`{"entry":"in ` + secret + `"}`)}}}, nil
				}
				emit("done")
				return AIMessage{Role: "assistant", Content: "done"}, nil
			}}
			tools := &fakeAITools{tools: []AITool{{Name: "tray_choose", Public: tc.public}}, result: "out " + secret, err: tc.failure}
			root := t.TempDir()
			store := NewAIChatStore(filepath.Join(root, aiChatLegacyName), aiNow)
			ai := testAI(t, config.LauncherAIConfig{}, provider, AIDeps{Chats: store, Tools: tools})
			push := ai.Ask("choose").(Push)
			chat := chatOf(push.Level)
			turnShown(chat)
			chats, err := store.List()
			if err != nil || len(chats) != 1 {
				t.Fatalf("saved %+v, %v", chats, err)
			}
			raw, err := os.ReadFile(filepath.Join(root, aiChatDirName, chatFileName(chats[0].ID)))
			if err != nil {
				t.Fatal(err)
			}
			for where, text := range map[string]string{
				"shown": renderTranscript(chat.chat), "exported": renderChatMarkdown(chat.chat), "saved": string(raw), "exported again": renderChatMarkdown(chats[0]),
			} {
				if got := strings.Contains(text, "in "+secret); got != tc.args {
					t.Errorf("%s holds the argument: %t, want %t: %s", where, got, tc.args, text)
				}
				if got := strings.Contains(text, "out "+secret); got != tc.result {
					t.Errorf("%s holds the result: %t, want %t: %s", where, got, tc.result, text)
				}
			}
		})
	}
}

// fakeProviders is an AI with the named of providers, the first the default.
func fakeProviders(t *testing.T, store AIChatStore, tools AITools, names []string, providers map[string]aiProvider) *AI {
	t.Helper()
	var cfg config.LauncherAIConfig
	for _, name := range names {
		cfg.Providers = append(cfg.Providers, config.LauncherAIProvider{Name: name, Type: config.ProviderOllama, DefaultModel: "m"})
	}
	return testAI(t, cfg, nil, AIDeps{Chats: store, Tools: tools, providerFactory: func(c config.LauncherAIProvider, _ model.CredentialSource, _ time.Duration) (aiProvider, error) {
		return providers[c.Name], nil
	}})
}

// followedUp opens the chat with id in ai, sends it a message, and is the
// tool results provider was sent with it.
func followedUp(t *testing.T, ai *AI, id string, provider *fakeAIProvider) []string {
	t.Helper()
	chat, found, err := ai.chats.Get(id)
	if err != nil || !found {
		t.Fatalf("the chat to open: %t, %v", found, err)
	}
	return followUp(t, newAIChatSession(ai, ai.provider(chat.Provider), chat), provider)
}

func followUp(t *testing.T, chat *aiChatSession, provider *fakeAIProvider) []string {
	t.Helper()
	before := provider.callCount()
	if out, ok := chat.ask(t.Context(), "and then?").(Replace); !ok {
		t.Fatalf("the follow-up did %+v", out)
	}
	turnShown(chat)
	if provider.callCount() == before {
		t.Fatal("the follow-up asked the provider nothing")
	}
	var results []string
	for _, m := range provider.calls[before].messages {
		if m.Role == "tool" {
			results = append(results, m.Content)
		}
	}
	return results
}

// TestAModelKeepsAHiddenResultWhileItsChatIsOpen follows up on calls with a
// result that may not be repeated: the open chat still sends it, while one
// opened from the store, with whatever provider, says that it is not kept.
func TestAModelKeepsAHiddenResultWhileItsChatIsOpen(t *testing.T) {
	const secret = "s3cr3t-level"
	calling := &fakeAIProvider{run: func(call int, _ []AIMessage, _ []AITool, emit func(string)) (AIMessage, error) {
		switch call {
		case 0:
			return AIMessage{Role: "assistant", ToolCalls: []AIToolCall{{ID: "c1", Name: "power_status", Arguments: json.RawMessage(`{}`)}}}, nil
		case 3:
			return AIMessage{}, errors.New("the provider went away")
		}
		emit("done")
		return AIMessage{Role: "assistant", Content: "done"}, nil
	}}
	other := &fakeAIProvider{}
	providers := map[string]aiProvider{"first": calling, "second": other}
	tools := &fakeAITools{tools: []AITool{{Name: "power_status"}}, result: secret}
	root := t.TempDir()
	path := filepath.Join(root, aiChatLegacyName)
	store := NewAIChatStore(path, aiNow)
	ai := fakeProviders(t, store, tools, []string{"first", "second"}, providers)

	var logged strings.Builder
	out := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(out) })

	open := chatOf(ai.Ask("how full is it?").(Push).Level)
	turnShown(open)
	for _, turn := range []string{"answered", "failed", "after a failure"} {
		if got := followUp(t, open, calling); !slices.Equal(got, []string{secret}) {
			t.Errorf("the open chat, %s, sent the results %q, want the one the model read", turn, got)
		}
	}
	if !strings.Contains(logged.String(), "the provider went away") {
		t.Errorf("the log lacks the failed turn: %s", logged.String())
	}

	id := open.snapshot().ID
	kept, _, err := store.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ExportMarkdown(open.snapshot()); err != nil {
		t.Fatal(err)
	}
	for _, m := range kept.Messages {
		if m.private != "" {
			t.Errorf("the store handed out the hidden result: %+v", m)
		}
	}

	notKept := []string{aiResultNotKept}
	if got := followedUp(t, ai, id, calling); !slices.Equal(got, notKept) {
		t.Errorf("opened again, the chat sent the results %q, want %q", got, notKept)
	}
	if got := followedUp(t, fakeProviders(t, store, tools, []string{"second"}, providers), id, other); !slices.Equal(got, notKept) {
		t.Errorf("another provider was sent the results %q, want %q", got, notKept)
	}
	if got := followedUp(t, fakeProviders(t, NewAIChatStore(path, aiNow), tools, []string{"first"}, providers), id, calling); !slices.Equal(got, notKept) {
		t.Errorf("read from the disk, the chat sent the results %q, want %q", got, notKept)
	}

	files := 0
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		files++
		data, err := os.ReadFile(path)
		if strings.Contains(string(data), secret) {
			t.Errorf("%s holds the hidden result: %s", path, data)
		}
		return err
	})
	if err != nil || files < 2 {
		t.Errorf("read %d files, want the chat and its export: %v", files, err)
	}
	if strings.Contains(logged.String(), secret) {
		t.Errorf("the log holds the hidden result: %s", logged.String())
	}
}

func TestWhatAModelIsSentForAStoredResult(t *testing.T) {
	hidden := shelllocale.T("launcher-ai-tool-redacted")
	for name, tc := range map[string]struct {
		public bool
		result AIChatMessage
		want   string
	}{
		"public":                      {public: true, result: AIChatMessage{Status: aiToolStatusOK, Content: "42"}, want: "42"},
		"hidden":                      {result: AIChatMessage{Status: aiToolStatusOK, Content: hidden}, want: aiResultNotKept},
		"hidden, of an older version": {result: AIChatMessage{Content: hidden}, want: aiResultNotKept},
		"hidden, in the open chat":    {result: AIChatMessage{Status: aiToolStatusOK, Content: hidden, private: "42"}, want: "42"},
		"failed":                      {result: AIChatMessage{Status: aiToolStatusFail, Content: "denied"}, want: "denied"},
		"empty":                       {result: AIChatMessage{Status: aiToolStatusOK}},
	} {
		t.Run(name, func(t *testing.T) {
			tc.result.Role, tc.result.ToolCallID = "tool", "c1"
			sent := chatMessages(AIChat{Messages: []AIChatMessage{
				{Role: "assistant", ToolCalls: []AIChatToolCall{{ID: "c1", Name: "power_status", Public: mcp.Public{Result: tc.public}}}},
				tc.result,
			}})
			if len(sent) != 2 || sent[1].Content != tc.want {
				t.Errorf("sent %+v, want the result %q", sent, tc.want)
			}
		})
	}
}

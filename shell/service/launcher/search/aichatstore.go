package search

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	aiChatFileVersion   = 1
	aiChatRecordVersion = 2
	aiChatDirName       = "launcher-ai-chats"
	aiChatLegacyName    = "launcher-ai-chats.json"
)

// AIChatStore keeps AI chats.
type AIChatStore interface {
	List() ([]AIChat, error)
	Get(id string) (AIChat, bool, error)
	Save(chat AIChat) error
	Delete(id string) error
}

// aiChatBulkStore is an AIChatStore that can remove many chats at once.
type aiChatBulkStore interface {
	DeleteAll(keepPinned bool) error
}

type fileAIChat struct {
	Version int      `json:"version"`
	Chats   []AIChat `json:"chats"`
}

type aiChatRecord struct {
	Version int    `json:"version"`
	Chat    AIChat `json:"chat"`
}

// FileAIChatStore keeps AI chats as one JSON file per chat in a directory,
// migrating the former single-file launcher-ai-chats.json on first use.
type FileAIChatStore struct {
	mu     sync.Mutex
	path   string
	dir    string
	now    func() time.Time
	loaded bool
	chats  []AIChat
}

// AIChatsPath is the legacy single-file path of the AI chats, migrated to
// the per-chat directory beside it.
func AIChatsPath(env xdg.Env) (string, bool) {
	dir, ok := env.DataDir(identity.Name)
	if !ok {
		return "", false
	}
	return filepath.Join(dir, aiChatLegacyName), true
}

// AIChatsDir is the directory the AI chats are stored in, one file per chat.
func AIChatsDir(env xdg.Env) (string, bool) {
	dir, ok := env.DataDir(identity.Name)
	if !ok {
		return "", false
	}
	return filepath.Join(dir, aiChatDirName), true
}

// NewAIChatStore keeps AI chats beside path as one JSON file per chat,
// timestamped by now. path names the legacy launcher-ai-chats.json whose
// chats are migrated on first use; its directory is path without .json.
func NewAIChatStore(path string, now func() time.Time) *FileAIChatStore {
	if now == nil {
		now = time.Now
	}
	legacy, dir := path, ""
	if path != "" {
		if trimmed, found := strings.CutSuffix(path, ".json"); found {
			dir = trimmed
		} else {
			dir = path
			legacy = path + ".json"
		}
	}
	return &FileAIChatStore{path: legacy, dir: dir, now: now}
}

func chatFileName(id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(id)) + ".json"
}

func (s *FileAIChatStore) chatPath(id string) string {
	return filepath.Join(s.dir, chatFileName(id))
}

func (s *FileAIChatStore) loadLocked() error {
	if s.loaded {
		return nil
	}
	if s.path == "" && s.dir == "" {
		s.loaded = true
		return nil
	}
	byID := map[string]int{}
	entries, err := os.ReadDir(s.dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("AI chats: read %s: %w", s.dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		p := filepath.Join(s.dir, entry.Name())
		data, err := os.ReadFile(p) //nolint:gosec // p is a file named by the chat store's own directory
		if err != nil {
			return fmt.Errorf("AI chats: read %s: %w", p, err)
		}
		var record aiChatRecord
		if err := json.Unmarshal(data, &record); err != nil {
			return fmt.Errorf("AI chats: parse %s: %w", p, err)
		}
		if record.Version != aiChatRecordVersion {
			return fmt.Errorf("AI chats: %s has version %d, want %d", p, record.Version, aiChatRecordVersion)
		}
		chat, changed := sanitizeChat(record.Chat)
		if chat.ID == "" {
			continue
		}
		byID[chat.ID] = len(s.chats)
		s.chats = append(s.chats, chat)
		if changed {
			if err := s.writeChatLocked(chat); err != nil {
				return err
			}
		}
	}
	if err := s.migrateLegacyLocked(byID); err != nil {
		return err
	}
	s.loaded = true
	return nil
}

func (s *FileAIChatStore) migrateLegacyLocked(byID map[string]int) error {
	if s.path == "" {
		return nil
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("AI chats: read %s: %w", s.path, err)
	}
	var file fileAIChat
	if err := json.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("AI chats: parse %s: %w", s.path, err)
	}
	if file.Version != aiChatFileVersion {
		return fmt.Errorf("AI chats: %s has version %d, want %d", s.path, file.Version, aiChatFileVersion)
	}
	for _, raw := range file.Chats {
		chat, _ := sanitizeChat(raw)
		if chat.ID == "" {
			continue
		}
		if at, ok := byID[chat.ID]; ok {
			if !chat.Updated.After(s.chats[at].Updated) {
				continue
			}
			s.chats[at] = chat
		} else {
			byID[chat.ID] = len(s.chats)
			s.chats = append(s.chats, chat)
		}
		if err := s.writeChatLocked(chat); err != nil {
			return err
		}
	}
	if err := os.Remove(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("AI chats: remove migrated %s: %w", s.path, err)
	}
	return nil
}

func (s *FileAIChatStore) writeChatLocked(chat AIChat) error {
	if s.dir == "" {
		return nil
	}
	data, err := json.Marshal(aiChatRecord{Version: aiChatRecordVersion, Chat: chat})
	if err != nil {
		return fmt.Errorf("AI chats: encode: %w", err)
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("AI chats: create the data directory: %w", err)
	}
	p := s.chatPath(chat.ID)
	if err := atomicfile.WriteFile(p, data, 0o600); err != nil {
		return fmt.Errorf("AI chats: write %s: %w", p, err)
	}
	return nil
}

// sanitizeChat masks what the tools called in chat do not let a saved chat
// repeat, and tells whether there was any of it.
func sanitizeChat(chat AIChat) (AIChat, bool) {
	changed := false
	results := map[string]bool{}
	for i := range chat.Messages {
		m := &chat.Messages[i]
		if m.Role == "tool" && m.Status != aiToolStatusFail && !results[m.ToolCallID] && strings.TrimSpace(m.Content) != "" {
			redacted := shelllocale.T("launcher-ai-tool-redacted")
			if m.Content != redacted {
				m.Content = redacted
				changed = true
			}
		}
		for j := range m.ToolCalls {
			call := &m.ToolCalls[j]
			results[call.ID] = call.Public.Result
			if len(call.Arguments) == 0 {
				continue
			}
			redacted := redactStoredArguments(*call)
			if string(redacted) != string(call.Arguments) {
				call.Arguments = redacted
				changed = true
			}
		}
	}
	return chat, changed
}

func redactStoredArguments(call AIChatToolCall) json.RawMessage {
	text := call.Public.Mask(call.Arguments)
	if !json.Valid([]byte(text)) {
		return json.RawMessage("{}")
	}
	return json.RawMessage(text)
}

func cloneChat(chat AIChat) AIChat {
	messages := chat.Messages
	chat.Messages = make([]AIChatMessage, len(messages))
	for i, m := range messages {
		m.ToolCalls = slices.Clone(m.ToolCalls)
		for j := range m.ToolCalls {
			m.ToolCalls[j].Arguments = slices.Clone(m.ToolCalls[j].Arguments)
		}
		chat.Messages[i] = m
	}
	return chat
}

// List returns every stored chat, pinned first and then newest first.
func (s *FileAIChatStore) List() ([]AIChat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return nil, err
	}
	out := make([]AIChat, len(s.chats))
	for i := range s.chats {
		out[i] = cloneChat(s.chats[i])
	}
	slices.SortStableFunc(out, func(a, b AIChat) int {
		if a.Pinned != b.Pinned {
			if a.Pinned {
				return -1
			}
			return 1
		}
		if a.Updated.After(b.Updated) {
			return -1
		}
		if a.Updated.Before(b.Updated) {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out, nil
}

// Get returns the chat with id, if one is stored.
func (s *FileAIChatStore) Get(id string) (AIChat, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return AIChat{}, false, err
	}
	for _, chat := range s.chats {
		if chat.ID == id {
			return cloneChat(chat), true, nil
		}
	}
	return AIChat{}, false, nil
}

// Save stores chat, replacing one with the same id.
func (s *FileAIChatStore) Save(chat AIChat) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return err
	}
	chat, _ = sanitizeChat(cloneChat(chat))
	at := slices.IndexFunc(s.chats, func(c AIChat) bool { return c.ID == chat.ID })
	if at < 0 {
		s.chats = append(s.chats, chat)
	} else {
		s.chats[at] = chat
	}
	return s.writeChatLocked(chat)
}

// Delete removes the chat with id.
func (s *FileAIChatStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return err
	}
	at := slices.IndexFunc(s.chats, func(c AIChat) bool { return c.ID == id })
	if at < 0 {
		return errAIChatGone
	}
	if s.dir != "" {
		if err := os.Remove(s.chatPath(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("AI chats: remove %s: %w", s.chatPath(id), err)
		}
	}
	s.chats = slices.Delete(s.chats, at, at+1)
	return nil
}

// DeleteAll removes every stored chat, keeping pinned ones when keepPinned is set.
func (s *FileAIChatStore) DeleteAll(keepPinned bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return err
	}
	kept := s.chats[:0]
	for _, chat := range s.chats {
		if keepPinned && chat.Pinned {
			kept = append(kept, chat)
			continue
		}
		if s.dir != "" {
			if err := os.Remove(s.chatPath(chat.ID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				s.chats = kept
				return fmt.Errorf("AI chats: remove %s: %w", s.chatPath(chat.ID), err)
			}
		}
	}
	s.chats = kept
	return nil
}

// ExportMarkdown writes chat as Markdown into the store's exports folder
// and returns the file's path.
func (s *FileAIChatStore) ExportMarkdown(chat AIChat) (string, error) {
	if s.dir == "" {
		return "", errors.New("no AI chat directory to export into")
	}
	exports := filepath.Join(s.dir, "exports")
	if err := os.MkdirAll(exports, 0o700); err != nil {
		return "", fmt.Errorf("AI chats: create the export directory: %w", err)
	}
	name := exportFileStem(chat) + ".md"
	path := filepath.Join(exports, name)
	if err := atomicfile.WriteFile(path, []byte(renderChatMarkdown(chat)), 0o600); err != nil {
		return "", fmt.Errorf("AI chats: write %s: %w", path, err)
	}
	return path, nil
}

func exportFileStem(chat AIChat) string {
	title := strings.TrimSpace(chat.Title)
	var b strings.Builder
	for _, r := range title {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_':
			b.WriteRune(r)
		default:
			continue
		}
		if b.Len() >= 40 {
			break
		}
	}
	stem := strings.Trim(b.String(), "-_")
	if stem == "" {
		stem = "chat"
	}
	return stem + "-" + base64.RawURLEncoding.EncodeToString([]byte(chat.ID))
}

package search

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/xdg"
)

// maxHarnessLine bounds an event of a harness run.
const maxHarnessLine = 1 << 20

// harnessChatBackend talks to the peer sessions of stubbedev/harness and
// Claude Code. A session is discovered from its published record, named by
// its inbox socket, and messaged over the documented line JSON peer
// protocol. A new chat runs `harness run` in the configured working
// directory.
type harnessChatBackend struct {
	cfg     config.LauncherAIBackend
	timeout time.Duration
	command string

	mu   sync.Mutex
	self map[string]struct{}
}

var errHarnessNoLiveSession = fmt.Errorf("%w: no live session matches", errAIBackendUnavailable)

func withHarness(backends config.AIBackendList, harness string) config.AIBackendList {
	if harness == "" || slices.ContainsFunc(backends, func(b config.LauncherAIBackend) bool { return b.Kind == config.BackendHarness }) {
		return backends
	}
	return append(slices.Clone(backends), config.LauncherAIBackend{Name: string(config.BackendHarness), Kind: config.BackendHarness, Command: harness})
}

// harnessPeerSession is one live session published under the harness config
// directory's sessions folder.
type harnessPeerSession struct {
	PID          int
	SessionID    string
	Name         string
	Agent        string
	Kind         string
	Status       string
	WorkingDir   string
	LastActivity time.Time
	Socket       string
	File         string
}

// HarnessSession is the peer session type, kept as an alias for callers that
// name the harness explicitly.
type HarnessSession = harnessPeerSession

// harnessRecord is the on-disk shape a session publishes under
// `<config dir>/sessions/<pid>.json` (also accepting the snake_case shape of
// `harness peers list --json`).
type harnessRecord struct {
	PID          int             `json:"pid"`
	SessionID    string          `json:"sessionId"`
	SessionIDAlt string          `json:"session_id"`
	Name         string          `json:"name"`
	Cwd          string          `json:"cwd"`
	WorkingDir   string          `json:"working_dir"`
	StartedAt    harnessFlexTime `json:"startedAt"`
	UpdatedAt    harnessFlexTime `json:"updatedAt"`
	UpdatedAlt   harnessFlexTime `json:"updated_at"`
	Version      string          `json:"version"`
	Actor        string          `json:"actor"`
	Kind         string          `json:"kind"`
	Status       string          `json:"status"`
	Socket       string          `json:"messagingSocketPath"`
	SocketAlt    string          `json:"messaging_socket_path"`
	SocketShort  string          `json:"socket"`
}

// harnessFlexTime accepts the millisecond Unix timestamps in a session
// record and RFC 3339 or numeric strings from a listing.
type harnessFlexTime struct {
	time.Time
}

func (t *harnessFlexTime) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		t.Time = time.Time{}
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			t.Time = time.Time{}
			return nil
		}
		if parsed, err := time.Parse(time.RFC3339Nano, s); err == nil {
			t.Time = parsed
			return nil
		}
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return fmt.Errorf("invalid session time %q", s)
		}
		t.Time = unixFlexTime(n)
		return nil
	}
	var n float64
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	t.Time = unixFlexTime(n)
	return nil
}

func unixFlexTime(n float64) time.Time {
	if n <= 0 {
		return time.Time{}
	}
	switch {
	case n >= 1e17:
		return time.Unix(0, int64(n)).UTC()
	case n >= 1e14:
		return time.UnixMicro(int64(n)).UTC()
	case n >= 1e11:
		return time.UnixMilli(int64(n)).UTC()
	default:
		sec := int64(n)
		nsec := int64((n - float64(sec)) * 1e9)
		return time.Unix(sec, nsec).UTC()
	}
}

// newHarnessChatBackend makes a backend for the harness peer protocol. It
// fails as unavailable when no harness executable is on PATH, so the AI
// source omits the entry on a machine without the harness.
func newHarnessChatBackend(cfg config.LauncherAIBackend, timeout time.Duration) (*harnessChatBackend, error) {
	if err := cfg.Validate(cfg.Name); err != nil {
		return nil, err
	}
	command := strings.TrimSpace(cfg.Command)
	if command == "" {
		command = "harness"
	}
	path, err := exec.LookPath(command)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errAIBackendUnavailable, command, err)
	}
	return &harnessChatBackend{
		cfg: cfg, timeout: timeout, command: path,
		self: map[string]struct{}{},
	}, nil
}

// Capabilities implements ChatBackend: peer replies stream as text and a
// session can be resumed by attaching to its published record.
func (*harnessChatBackend) Capabilities() ChatCapabilities {
	return ChatCapabilities{StreamText: true, SessionResume: true}
}

// Start implements ChatBackend; a new harness session is run when a turn is
// sent, in the configured working directory.
func (b *harnessChatBackend) Start(_ context.Context, req ChatStart) (ChatSession, error) {
	if req.WorkingDir == "" {
		req.WorkingDir = b.cfg.WorkingDir
	}
	return &harnessChatSession{backend: b, meta: req}, nil
}

// Attach implements ChatBackend for a live peer session, named by its
// session id, name, PID or inbox socket path.
func (b *harnessChatBackend) Attach(_ context.Context, sessionID string, req ChatStart) (ChatSession, error) {
	if req.WorkingDir == "" {
		req.WorkingDir = b.cfg.WorkingDir
	}
	sess, err := b.findSession(sessionID)
	if errors.Is(err, errHarnessNoLiveSession) {
		return &harnessChatSession{backend: b, meta: req, id: sessionID}, nil
	}
	if err != nil {
		return nil, err
	}
	return &harnessChatSession{backend: b, meta: req, id: sessionID, target: &sess}, nil
}

// ListSessions implements ChatSessionLister: the live harness and Claude
// Code sessions found in the session record folder, newest activity first.
func (b *harnessChatBackend) ListSessions(_ context.Context) ([]ChatSessionInfo, error) {
	sessions, err := b.listSessions()
	if err != nil {
		return nil, err
	}
	out := make([]ChatSessionInfo, 0, len(sessions))
	for _, s := range sessions {
		id := s.SessionID
		if id == "" {
			id = s.Socket
		}
		kind := s.Kind
		if kind == "" {
			kind = s.Agent
		}
		out = append(out, ChatSessionInfo{
			ID: id, Name: s.Name, Kind: kind, Agent: s.Agent, Status: s.Status,
			WorkingDir: s.WorkingDir, LastActivity: s.LastActivity,
			PID: s.PID, Socket: s.Socket,
		})
	}
	return out, nil
}

// Sessions is an alias for ListSessions.
func (b *harnessChatBackend) Sessions(ctx context.Context) ([]ChatSessionInfo, error) {
	return b.ListSessions(ctx)
}

func (b *harnessChatBackend) listSessions() ([]harnessPeerSession, error) {
	dir, err := harnessSessionsDir()
	if err != nil {
		return nil, err
	}
	sessions, err := readHarnessSessions(dir)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	self := make(map[string]struct{}, len(b.self))
	for k := range b.self {
		self[k] = struct{}{}
	}
	b.mu.Unlock()
	if len(self) > 0 {
		sessions = slices.DeleteFunc(sessions, func(s harnessPeerSession) bool {
			_, ownSocket := self[s.Socket]
			_, ownFile := self[s.File]
			return ownSocket || ownFile
		})
	}
	return sessions, nil
}

func (b *harnessChatBackend) findSession(identifier string) (harnessPeerSession, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return harnessPeerSession{}, fmt.Errorf("%w: session id is empty", errAIBackendUnavailable)
	}
	sessions, err := b.listSessions()
	if err != nil {
		return harnessPeerSession{}, fmt.Errorf("%w: %w", errAIBackendUnavailable, err)
	}
	for _, s := range sessions {
		candidates := []string{s.SessionID, s.Name, s.Socket, strconv.Itoa(s.PID), filepath.Base(s.File)}
		if slices.Contains(candidates, identifier) {
			return s, nil
		}
	}
	return harnessPeerSession{}, fmt.Errorf("%w: %q", errHarnessNoLiveSession, identifier)
}

// harnessSessionsDir is the sessions folder inside the Claude/harness config
// directory, which CLAUDE_CONFIG_DIR relocates.
func harnessSessionsDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); dir != "" {
		return filepath.Join(dir, "sessions"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "sessions"), nil
}

func readHarnessSessions(dir string) ([]harnessPeerSession, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var out []harnessPeerSession
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path) //nolint:gosec // session records under the config dir
		if err != nil {
			continue
		}
		var rec harnessRecord
		if err := json.Unmarshal(data, &rec); err != nil {
			continue
		}
		pid := rec.PID
		if pid <= 0 {
			base := strings.TrimSuffix(entry.Name(), ".json")
			if parsed, err := strconv.Atoi(base); err == nil {
				pid = parsed
			}
		}
		if pid <= 0 || !harnessProcessAlive(pid) {
			continue
		}
		socket := firstNonEmpty(rec.Socket, rec.SocketAlt, rec.SocketShort)
		socket = strings.TrimSpace(socket)
		if socket == "" {
			continue
		}
		info, err := os.Stat(socket)
		if err != nil || info.Mode()&os.ModeSocket == 0 {
			continue
		}
		sessionID := firstNonEmpty(rec.SessionID, rec.SessionIDAlt)
		name := strings.TrimSpace(rec.Name)
		if name == "" {
			name = firstNonEmpty(sessionID, "session-"+strconv.Itoa(pid))
		}
		updated := firstTime(rec.UpdatedAt.Time, rec.UpdatedAlt.Time, rec.StartedAt.Time)
		if updated.IsZero() {
			if fi, err := entry.Info(); err == nil {
				updated = fi.ModTime()
			} else {
				updated = now
			}
		}
		agent := "claude"
		if rec.Actor == "harness" || rec.Version == "harness" ||
			strings.HasPrefix(filepath.Base(socket), "harness-") ||
			strings.HasPrefix(name, "harness-") {
			agent = "harness"
		}
		out = append(out, harnessPeerSession{
			PID: pid, SessionID: sessionID, Name: name, Agent: agent,
			Kind: rec.Kind, Status: rec.Status,
			WorkingDir:   firstNonEmpty(rec.Cwd, rec.WorkingDir),
			LastActivity: updated, Socket: socket, File: path,
		})
	}
	slices.SortStableFunc(out, func(a, b harnessPeerSession) int {
		if a.LastActivity.After(b.LastActivity) {
			return -1
		}
		if a.LastActivity.Before(b.LastActivity) {
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func firstTime(values ...time.Time) time.Time {
	for _, v := range values {
		if !v.IsZero() {
			return v
		}
	}
	return time.Time{}
}

func harnessProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// ChatSessionInfo is what a chat backend that discovers live sessions offers
// the launcher to list and attach to.
type ChatSessionInfo struct {
	ID           string
	Name         string
	Kind         string
	Agent        string
	Status       string
	WorkingDir   string
	LastActivity time.Time
	PID          int
	Socket       string
}

// harnessPeerEnvelope is the line JSON a peer inbox accepts and sends.
type harnessPeerEnvelope struct {
	Type      string          `json:"type"`
	From      string          `json:"from"`
	SessionID string          `json:"session_id"`
	MsgID     string          `json:"msg_id"`
	Message   json.RawMessage `json:"message"`
	Content   string          `json:"content"`
	Text      string          `json:"text"`
}

func (e harnessPeerEnvelope) body() string {
	if len(bytes.TrimSpace(e.Message)) > 0 {
		var obj struct {
			Content string `json:"content"`
			Text    string `json:"text"`
		}
		if err := json.Unmarshal(e.Message, &obj); err == nil {
			if obj.Content != "" {
				return obj.Content
			}
			if obj.Text != "" {
				return obj.Text
			}
		}
		var s string
		if err := json.Unmarshal(e.Message, &s); err == nil {
			return s
		}
	}
	if e.Text != "" {
		return e.Text
	}
	return e.Content
}

type harnessInbound struct {
	From    string
	Content string
	Err     error
}

type harnessInbox struct {
	ln     *net.UnixListener
	path   string
	record string
	done   chan struct{}
	once   sync.Once
}

func (in *harnessInbox) close() {
	in.once.Do(func() {
		close(in.done)
		err := errors.Join(in.ln.Close(), removeIfThere(in.path))
		if in.record != "" {
			err = errors.Join(err, removeIfThere(in.record))
		}
		if err != nil {
			log.Printf("launcher: close the harness inbox: %v", err)
		}
	})
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

type harnessChatSession struct {
	backend *harnessChatBackend
	meta    ChatStart

	sendMu  sync.Mutex
	mu      sync.Mutex
	id      string
	target  *harnessPeerSession
	inbox   *harnessInbox
	pending chan harnessInbound
	cancel  context.CancelFunc
	closed  bool
}

// SessionID implements ChatSession.
func (s *harnessChatSession) SessionID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.id
}

func (s *harnessChatSession) inboxDir() (string, error) {
	if runtime := strings.TrimSpace(os.Getenv(xdg.RuntimeDirEnv)); runtime != "" && filepath.IsAbs(runtime) {
		return filepath.Join(runtime, "cc-socks"), nil
	}
	uid := os.Getuid()
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("lys-harness-%d", uid))
	return dir, os.MkdirAll(dir, 0o700)
}

func randomHarnessID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("msg-%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("%s-%s-%s-%s-%s", hex.EncodeToString(b[0:4]), hex.EncodeToString(b[4:6]), hex.EncodeToString(b[6:8]), hex.EncodeToString(b[8:10]), hex.EncodeToString(b[10:16]))
}

func (s *harnessChatSession) ensureInbox() (*harnessInbox, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, fmt.Errorf("%w: session is closed", errAIBackendUnavailable)
	}
	if s.inbox != nil {
		return s.inbox, nil
	}
	dir, err := s.inboxDir()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errAIBackendUnavailable, err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("%w: %w", errAIBackendUnavailable, err)
	}
	seq := s.backend.nextSeq()
	name := fmt.Sprintf("lys-%d-%d", os.Getpid(), seq)
	sockPath := filepath.Join(dir, name+".sock")
	if err := removeIfThere(sockPath); err != nil {
		return nil, fmt.Errorf("%w: %w", errAIBackendUnavailable, err)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sockPath, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errAIBackendUnavailable, err)
	}
	ln.SetUnlinkOnClose(false)
	if err := os.Chmod(sockPath, 0o600); err != nil {
		return nil, fmt.Errorf("%w: %w", errAIBackendUnavailable, errors.Join(err, ln.Close(), os.Remove(sockPath)))
	}

	sessionsDir, err := harnessSessionsDir()
	if err == nil {
		if mkErr := os.MkdirAll(sessionsDir, 0o700); mkErr == nil {
			recPath := filepath.Join(sessionsDir, name+".json")
			now := time.Now()
			rec := map[string]any{
				"pid": os.Getpid(), "sessionId": name, "cwd": firstNonEmpty(s.meta.WorkingDir, s.backend.cfg.WorkingDir, "."),
				"startedAt": now.UnixMilli(), "version": "lys", "actor": "lys", "kind": "interactive",
				"messagingSocketPath": sockPath, "name": name, "status": "idle", "updatedAt": now.UnixMilli(),
			}
			data, _ := json.Marshal(rec)
			if atomicfile.WriteFile(recPath, data, 0o600) == nil {
				s.backend.mu.Lock()
				if s.backend.self == nil {
					s.backend.self = map[string]struct{}{}
				}
				s.backend.self[sockPath] = struct{}{}
				s.backend.self[recPath] = struct{}{}
				s.backend.mu.Unlock()
				s.inbox = &harnessInbox{ln: ln, path: sockPath, record: recPath, done: make(chan struct{})}
				go s.serveInbox(s.inbox)
				return s.inbox, nil
			}
		}
	}
	s.inbox = &harnessInbox{ln: ln, path: sockPath, done: make(chan struct{})}
	go s.serveInbox(s.inbox)
	return s.inbox, nil
}

var harnessInboxSeq atomic.Uint64

func (b *harnessChatBackend) nextSeq() uint64 {
	return harnessInboxSeq.Add(1)
}

func (s *harnessChatSession) deliver(in harnessInbound) {
	s.mu.Lock()
	ch := s.pending
	s.mu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- in:
	default:
	}
}

func (s *harnessChatSession) serveInbox(in *harnessInbox) {
	for {
		conn, err := in.ln.AcceptUnix()
		if err != nil {
			select {
			case <-in.done:
				return
			default:
				return
			}
		}
		go s.readInbound(conn)
	}
}

func (s *harnessChatSession) readInbound(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	reader := bufio.NewReaderSize(conn, 64<<10)
	for {
		line, err := reader.ReadBytes('\n')
		line = bytes.TrimSpace(line)
		if len(line) > 0 {
			var env harnessPeerEnvelope
			if json.Unmarshal(line, &env) == nil {
				if env.Type == "error" || env.Type == "failure" {
					msg := firstNonEmpty(env.body(), env.Content, "harness peer error")
					s.deliver(harnessInbound{From: env.From, Err: backendFailure("%s", msg)})
				} else if body := env.body(); body != "" {
					s.deliver(harnessInbound{From: env.From, Content: body})
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func (s *harnessChatSession) clearInbox(in *harnessInbox) {
	s.mu.Lock()
	if s.inbox == in {
		s.inbox = nil
	}
	s.mu.Unlock()
	if in != nil {
		in.close()
	}
}

// Send implements ChatSession.
func (s *harnessChatSession) Send(ctx context.Context, turn ChatTurn, emit func(ChatEvent)) (ChatResult, error) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if s.backend.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.backend.timeout)
		defer cancel()
	}
	sendCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ChatResult{}, fmt.Errorf("%w: session is closed", errAIBackendUnavailable)
	}
	var target *harnessPeerSession
	if s.target != nil {
		copyTarget := *s.target
		target = &copyTarget
	}
	s.cancel = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.cancel = nil
		s.mu.Unlock()
	}()

	prompt := turn.Prompt
	if prompt == "" {
		for _, m := range slices.Backward(turn.Messages) {
			if m.Role == "user" && m.Content != "" {
				prompt = m.Content
				break
			}
		}
	}
	if strings.TrimSpace(prompt) == "" {
		return ChatResult{}, backendFailure("empty prompt")
	}
	if len(prompt) > 1<<20 {
		return ChatResult{}, backendFailure("prompt is larger than a receiving inbox accepts")
	}

	if target == nil {
		return s.runNew(ctx, prompt, emit)
	}
	if live, err := s.backend.findSession(target.SessionID); err == nil {
		target = &live
	} else if live, err := s.backend.findSession(target.Socket); err == nil {
		target = &live
	}

	inbox, err := s.ensureInbox()
	if err != nil {
		return ChatResult{}, err
	}
	pending := make(chan harnessInbound, 4)
	s.mu.Lock()
	s.pending = pending
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.pending == pending {
			s.pending = nil
		}
		s.mu.Unlock()
	}()

	from := inbox.path
	req := harnessPeerEnvelope{
		Type: "user", From: from, SessionID: target.SessionID, MsgID: randomHarnessID(),
		Message: marshalHarnessMessage(prompt),
	}
	conn, err := net.DialTimeout("unix", target.Socket, s.dialTimeout())
	if err != nil {
		s.clearInbox(inbox)
		return ChatResult{}, fmt.Errorf("%w: %s: %w", errAIBackendDisconnected, target.Socket, err)
	}
	_ = conn.SetWriteDeadline(time.Now().Add(s.dialTimeout()))
	if err := writeHarnessEnvelope(conn, req); err != nil {
		_ = conn.Close()
		s.clearInbox(inbox)
		return ChatResult{}, fmt.Errorf("%w: %s: %w", errAIBackendDisconnected, target.Socket, err)
	}
	if uc, ok := conn.(*net.UnixConn); ok {
		_ = uc.CloseWrite()
	}
	go s.readInbound(conn)
	defer func() { _ = conn.Close() }()

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	resultID := firstNonEmpty(target.SessionID, s.SessionID(), target.Socket)
	for {
		select {
		case in := <-pending:
			if in.Err != nil {
				return ChatResult{}, in.Err
			}
			if strings.TrimSpace(in.Content) == "" {
				continue
			}
			if emit != nil {
				emit(ChatEvent{Kind: ChatEventText, Text: in.Content})
			}
			return ChatResult{Answer: in.Content, SessionID: resultID}, nil
		case <-ticker.C:
			select {
			case in := <-pending:
				if in.Err != nil {
					return ChatResult{}, in.Err
				}
				if strings.TrimSpace(in.Content) != "" {
					if emit != nil {
						emit(ChatEvent{Kind: ChatEventText, Text: in.Content})
					}
					return ChatResult{Answer: in.Content, SessionID: resultID}, nil
				}
			default:
			}
			if harnessSessionGone(*target) {
				s.clearInbox(inbox)
				return ChatResult{}, fmt.Errorf("%w: %s", errAIBackendDisconnected, target.Socket)
			}
		case <-sendCtx.Done():
			s.clearInbox(inbox)
			if ctx.Err() != nil {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) && harnessSessionGone(*target) {
					return ChatResult{}, fmt.Errorf("%w: %s", errAIBackendDisconnected, target.Socket)
				}
				return ChatResult{}, ctx.Err()
			}
			return ChatResult{}, context.Canceled
		}
	}
}

func marshalHarnessMessage(content string) json.RawMessage {
	data, _ := json.Marshal(map[string]string{"content": content})
	return data
}

func writeHarnessEnvelope(w io.Writer, env harnessPeerEnvelope) error {
	data, err := json.Marshal(env)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = w.Write(data)
	return err
}

func (s *harnessChatSession) dialTimeout() time.Duration {
	if s.backend.timeout > 0 {
		return s.backend.timeout
	}
	return model.DefaultSilence
}

func harnessSessionGone(session harnessPeerSession) bool {
	if session.PID > 0 && !harnessProcessAlive(session.PID) {
		return true
	}
	info, err := os.Stat(session.Socket)
	return err != nil || info.Mode()&os.ModeSocket == 0
}

type harnessRunEvent struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id"`
	Text      string `json:"text"`
}

const harnessRunErrorMax = 4 << 10

func (s *harnessChatSession) runNew(ctx context.Context, prompt string, emit func(ChatEvent)) (ChatResult, error) {
	args := []string{"run", "--json", "--quiet"}
	workingDir := firstNonEmpty(s.meta.WorkingDir, s.backend.cfg.WorkingDir)
	if workingDir != "" {
		args = append(args, "--cwd", workingDir)
	}
	if id := s.SessionID(); id != "" {
		args = append(args, "--session", id)
	}
	cmd := exec.CommandContext(ctx, s.backend.command, args...) //nolint:gosec // the user configured the harness command
	cmd.Dir = workingDir
	cmd.Stdin = strings.NewReader(prompt)
	var stderr boundedBuffer
	stderr.limit = harnessRunErrorMax
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return ChatResult{}, backendFailure("%v", err)
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			return ChatResult{}, fmt.Errorf("%w: %s: %w", errAIBackendUnavailable, s.backend.command, err)
		}
		return ChatResult{}, backendFailure("%v", err)
	}
	var answer strings.Builder
	readErr := s.readRunEvents(stdout, func(text string) {
		answer.WriteString(text)
		if emit != nil {
			emit(ChatEvent{Kind: ChatEventText, Text: strings.TrimSpace(answer.String())})
		}
	})
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return ChatResult{}, ctx.Err()
	}
	if waitErr != nil {
		return ChatResult{}, backendFailure("harness run: %v: %s", waitErr, strings.TrimSpace(stderr.String()))
	}
	if readErr != nil {
		return ChatResult{}, backendFailure("harness run output: %v", readErr)
	}
	return ChatResult{Answer: strings.TrimSpace(answer.String()), SessionID: s.SessionID()}, nil
}

func (s *harnessChatSession) readRunEvents(r io.Reader, text func(string)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), maxHarnessLine)
	for sc.Scan() {
		var ev harnessRunEvent
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			return fmt.Errorf("decode %q: %w", boundedText(sc.Text(), aiToolErrorMax), err)
		}
		switch ev.Type {
		case "session":
			s.mu.Lock()
			s.id = ev.SessionID
			s.mu.Unlock()
		case "text":
			text(ev.Text)
		}
	}
	return sc.Err()
}

type boundedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if room := b.limit - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// Cancel implements ChatSession: the waiting turn stops, and the launcher's
// temporary inbox record is removed. A peer message already handed to the
// receiving session cannot be withdrawn and is not treated as user consent.
func (s *harnessChatSession) Cancel() {
	s.mu.Lock()
	cancel := s.cancel
	inbox := s.inbox
	s.cancel = nil
	s.inbox = nil
	s.pending = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if inbox != nil {
		inbox.close()
	}
}

// Close implements ChatSession.
func (s *harnessChatSession) Close() {
	s.mu.Lock()
	s.closed = true
	cancel := s.cancel
	inbox := s.inbox
	s.cancel = nil
	s.inbox = nil
	s.pending = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if inbox != nil {
		inbox.close()
	}
}

// ChatSessionLister is implemented by chat backends whose live sessions can
// be listed in chat mode.
type ChatSessionLister interface {
	ListSessions(ctx context.Context) ([]ChatSessionInfo, error)
}

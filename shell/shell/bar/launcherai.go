package bar

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os/exec"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

func newLauncherAIChats(env xdg.Env, now func() time.Time) search.AIChatStore {
	path, ok := search.AIChatsPath(env)
	if !ok {
		log.Print("launcher: no data directory: AI chats last until the shell exits")
		return nil
	}
	return search.NewAIChatStore(path, now)
}

func harnessExecutable() string {
	path, err := exec.LookPath("harness")
	if err != nil {
		return ""
	}
	return path
}

type launcherAITools struct{}

func (launcherAITools) Open(ctx context.Context) (search.AIToolSession, error) {
	path, err := exec.LookPath(mcp.Program)
	if err != nil {
		return nil, errors.Join(search.ErrAIToolsMissing, err)
	}
	cmd := exec.Command(path) //nolint:gosec // the binary resolved from PATH
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, err
	}
	s := &launcherAIToolSession{cmd: cmd, stdin: stdin, client: mcp.NewClient(stdout, stdin), done: make(chan struct{})}
	s.client.SetChatID(search.AIChatIDFromContext(ctx))
	s.client.OnNotification(s.onNotification)
	go func() {
		_ = cmd.Wait()
		close(s.done)
	}()
	if err := s.client.Initialize(ctx); err != nil {
		s.Close()
		return nil, err
	}
	if err := s.Refresh(ctx); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

type launcherAIToolSession struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	client *mcp.Client
	done   chan struct{}

	mu        sync.Mutex
	refreshMu sync.Mutex
	tools     []search.AITool
	resources []search.AIResource
	broken    bool
	once      sync.Once
}

func (s *launcherAIToolSession) onNotification(method string) {
	if method != "notifications/tools/list_changed" && method != "notifications/resources/list_changed" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.Refresh(ctx)
	}()
}

func (s *launcherAIToolSession) Refresh(ctx context.Context) error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	list, err := s.client.ListTools(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.mu.Lock()
			s.broken = true
			s.mu.Unlock()
		}
		return err
	}
	tools := make([]search.AITool, len(list))
	for i, t := range list {
		tools[i] = search.AITool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema, Public: t.Public}
	}
	var resources []search.AIResource
	if listed, rerr := s.client.ListResources(ctx); rerr == nil {
		resources = make([]search.AIResource, len(listed))
		for i, r := range listed {
			resources[i] = search.AIResource{URI: r.URI, Name: r.Name, MimeType: r.MimeType}
		}
	} else if ctx.Err() != nil {
		return ctx.Err()
	}
	s.mu.Lock()
	s.tools, s.resources = tools, resources
	s.mu.Unlock()
	return nil
}

func (s *launcherAIToolSession) Tools() []search.AITool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]search.AITool(nil), s.tools...)
}

func (s *launcherAIToolSession) Resources() []search.AIResource {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]search.AIResource(nil), s.resources...)
}

func (s *launcherAIToolSession) Call(ctx context.Context, name string, args json.RawMessage) (string, error) {
	text, outcome, err := s.client.CallTool(ctx, name, args)
	if err != nil {
		if ctx.Err() == nil {
			s.mu.Lock()
			s.broken = true
			s.mu.Unlock()
		}
		return "", err
	}
	if outcome != mcp.OutcomeOK {
		return "", &mcp.ToolFailure{Outcome: outcome, Detail: text}
	}
	return text, nil
}

func (s *launcherAIToolSession) ReadResource(ctx context.Context, uri string) (string, error) {
	return s.client.ReadResource(ctx, uri)
}

func (s *launcherAIToolSession) Alive() bool {
	s.mu.Lock()
	broken := s.broken
	s.mu.Unlock()
	if broken {
		return false
	}
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

func (s *launcherAIToolSession) Close() {
	s.once.Do(func() {
		_ = s.stdin.Close()
		<-s.done
	})
}

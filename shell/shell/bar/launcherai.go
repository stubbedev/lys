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

type launcherAITools struct{}

func (launcherAITools) Open(ctx context.Context) (search.AIToolSession, error) {
	path, err := exec.LookPath("lys-mcp")
	if err != nil {
		return nil, nil
	}
	cmd := exec.CommandContext(ctx, path) //nolint:gosec // the binary resolved from PATH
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
		return nil, nil
	}
	c := mcp.NewClient(stdout, stdin)
	fail := func(err error) (search.AIToolSession, error) {
		_ = stdin.Close()
		_ = cmd.Wait()
		return nil, err
	}
	if err := c.Initialize(ctx); err != nil {
		return fail(err)
	}
	list, err := c.ListTools(ctx)
	if err != nil {
		return fail(err)
	}
	tools := make([]search.AITool, len(list))
	for i, t := range list {
		tools[i] = search.AITool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema}
	}
	return &launcherAIToolSession{cmd: cmd, stdin: stdin, client: c, tools: tools}, nil
}

type launcherAIToolSession struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	client *mcp.Client
	tools  []search.AITool
	once   sync.Once
}

func (s *launcherAIToolSession) Tools() []search.AITool { return s.tools }

func (s *launcherAIToolSession) Call(ctx context.Context, name string, args json.RawMessage) (string, error) {
	text, isError, err := s.client.CallTool(ctx, name, args)
	if err != nil {
		return "", err
	}
	if isError {
		if text == "" {
			text = "the tool failed"
		}
		return "", errors.New(text)
	}
	return text, nil
}

func (s *launcherAIToolSession) Close() {
	s.once.Do(func() {
		_ = s.stdin.Close()
		_ = s.cmd.Wait()
	})
}

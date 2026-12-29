package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/signin"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/lib/jsonrpc"
	"github.com/stubbedev/lys/mcp"
)

const (
	// maxMessage is the longest message a server may send.
	maxMessage = 32 << 20
	// maxTools is how many tools or resources of a server are listed.
	maxTools = 2_000
	// farewell is how long a server is told of an end.
	farewell = 2 * time.Second
	// calling is how long a call may take.
	calling = 10 * time.Minute

	methodInitialize  = "initialize"
	methodInitialized = "notifications/initialized"
	methodCancelled   = "notifications/cancelled"
	methodNewTools    = "notifications/tools/list_changed"
	methodPing        = "ping"
	methodTools       = "tools/list"
	methodCall        = "tools/call"
	methodResources   = "resources/list"
	methodRead        = "resources/read"
	methodPrompts     = "prompts/list"
	methodPrompt      = "prompts/get"
	methodNewPrompts  = "notifications/prompts/list_changed"
	methodElicit      = "elicitation/create"
)

func cancelled(id int64) (string, any) { return methodCancelled, map[string]any{"requestId": id} }

// link is the way to a server.
type link interface {
	Call(ctx context.Context, method string, params, result any) error
	Notify(ctx context.Context, method string, params any) error
	ended() bool
	Close() error
}

// pipes is the link to a program.
type pipes struct {
	*jsonrpc.Conn
	server process.Server
}

func (p pipes) ended() bool  { return p.Err() != nil }
func (p pipes) Close() error { return p.server.Close() }

// Call implements link. When the program ended, the error has the end of what
// it wrote.
func (p pipes) Call(ctx context.Context, method string, params, result any) error {
	err := p.Conn.Call(ctx, method, params, result)
	if said := p.server.Said(); err != nil && p.ended() && said != "" {
		return fmt.Errorf("%w; it wrote: %s", err, said)
	}
	return err
}

// offered is a tool as its server lists it.
type offered struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"inputSchema"`
}

// client is a server that runs.
type client struct {
	server server
	digest string
	host   tool.Host
	link

	mu      sync.Mutex
	running []*running

	tools   listed[offered]
	prompts listed[prompt]
	// prompting is a server that has prompts.
	prompting bool
}

// listed is a list of a server until the server says that it changed.
type listed[Item any] struct {
	mu    sync.Mutex
	items []Item
}

func (k *listed[Item]) drop() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.items = nil
}

// get is the list, which list asks for when none is held.
func (k *listed[Item]) get(list func() ([]Item, error)) ([]Item, error) {
	k.mu.Lock()
	held := k.items
	k.mu.Unlock()
	if held != nil {
		return held, nil
	}
	held, err := list()
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.items = held
	return held, nil
}

var _ jsonrpc.Handler = (*client)(nil)

// Request implements jsonrpc.Handler.
func (c *client) Request(ctx context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case methodPing:
		return struct{}{}, nil
	case methodElicit:
		return c.elicit(ctx, params)
	}
	return nil, &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: "this client does not know " + method}
}

// Notified implements jsonrpc.Handler.
func (c *client) Notified(method string, _ json.RawMessage) {
	switch method {
	case methodNewTools:
		c.tools.drop()
	case methodNewPrompts:
		c.prompts.drop()
	}
}

// dialer reaches servers.
type dialer struct {
	start process.Starter
	over  http.RoundTripper
	host  tool.Host
	// signer signs in with the servers that want it.
	signer *signin.Signer
}

// dial starts or reaches s, whose program works in dir, and has it begin.
func (d dialer) dial(ctx context.Context, s server, digest, root, dir string, environ []string, trusted bool) (*client, error) {
	c := &client{server: s, digest: digest, host: d.host}
	s, err := s.resolved(environ)
	if err != nil {
		return nil, err
	}
	switch s.transport() {
	case overHTTP, overSSE:
		if c.link, err = d.reach(ctx, s, c); err != nil {
			return nil, err
		}
	case overPipes:
		if c.link, err = d.pipe(ctx, s, c, root, dir, environ, trusted); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("an MCP server of the type %q is not supported, only %s, %s and %s", s.Type, overPipes, overHTTP, overSSE)
	}
	if err := c.begin(ctx); err != nil {
		return nil, errors.Join(err, c.Close())
	}
	return c, nil
}

func (d dialer) reach(ctx context.Context, s server, h jsonrpc.Handler) (link, error) {
	at, err := s.address()
	if err != nil {
		return nil, err
	}
	var with *signed
	if !s.hasKey() {
		with = &signed{signer: d.signer, server: s.signIn(at)}
	}
	way := newDoor(at, s.Headers, d.over, with)
	if s.transport() == overHTTP {
		return &remote{door: way, handler: h}, nil
	}
	ctx, cancel := s.soon(ctx)
	defer cancel()
	return listen(ctx, way, h)
}

func (d dialer) pipe(ctx context.Context, s server, h jsonrpc.Handler, root, dir string, environ []string, trusted bool) (link, error) {
	if s.Command == "" {
		return nil, errors.New("it has no command")
	}
	path, err := process.Find(s.Command, dir, environ)
	if err != nil {
		return nil, err
	}
	if part, err := steer.OfProject(root, path); err != nil || part && !trusted {
		return nil, errors.Join(err, fmt.Errorf("%s is part of the project, which the user has not trusted", path))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("make its directory: %w", err)
	}
	program, err := d.start(process.Command{Path: path, Args: s.Args, Dir: dir, Env: s.environ(environ)})
	if err != nil {
		return nil, err
	}
	return pipes{jsonrpc.Open(context.WithoutCancel(ctx), jsonrpc.Lines(program, program, maxMessage), h, cancelled), program}, nil
}

func (c *client) begin(ctx context.Context) error {
	ctx, cancel := c.server.soon(ctx)
	defer cancel()
	var told struct {
		Version      string `json:"protocolVersion"`
		Capabilities struct {
			Prompts *struct{} `json:"prompts"`
		} `json:"capabilities"`
	}
	if err := c.Call(ctx, methodInitialize, map[string]any{
		"protocolVersion": mcp.LatestProtocolVersion, "capabilities": map[string]any{"elicitation": struct{}{}}, "clientInfo": map[string]any{"name": agentsapi.Program, "version": "1"},
	}, &told); err != nil {
		return err
	}
	if !mcp.SpeaksProtocolVersion(told.Version) {
		return fmt.Errorf("it speaks the version %q of the protocol, which is not known", told.Version)
	}
	c.prompting = told.Capabilities.Prompts != nil
	if r, ok := c.link.(*remote); ok {
		r.speaks(told.Version)
	}
	return c.Notify(ctx, methodInitialized, struct{}{})
}

// pages asks for a list page by page.
func pages[Item any](ctx context.Context, c *client, method string, items func(page json.RawMessage) ([]Item, error)) ([]Item, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, c.server.patience(), errors.New("it did not list them in time"))
	defer cancel()
	var all []Item
	cursor := ""
	for {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var page json.RawMessage
		if err := c.Call(ctx, method, params, &page); err != nil {
			return nil, err
		}
		found, err := items(page)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", method, err)
		}
		all = append(all, found...)
		var next struct {
			Cursor string `json:"nextCursor"`
		}
		if err := json.Unmarshal(page, &next); err != nil {
			return nil, fmt.Errorf("%s: %w", method, err)
		}
		if len(all) > maxTools {
			return nil, fmt.Errorf("%s: it lists more than %d", method, maxTools)
		}
		if next.Cursor == "" {
			return all, nil
		}
		if next.Cursor == cursor {
			return nil, fmt.Errorf("%s: it gives the same page again", method)
		}
		cursor = next.Cursor
	}
}

// list are the tools the server offers and the user has not left out.
func (c *client) list(ctx context.Context) ([]offered, error) {
	return c.tools.get(func() ([]offered, error) {
		found, err := pages(ctx, c, methodTools, func(page json.RawMessage) ([]offered, error) {
			var p struct {
				Tools []offered `json:"tools"`
			}
			return p.Tools, json.Unmarshal(page, &p)
		})
		held := make([]offered, 0, len(found))
		for _, t := range found {
			if toolName.MatchString(t.Name) && c.server.offers(t.Name) {
				held = append(held, t)
			}
		}
		return held, err
	})
}

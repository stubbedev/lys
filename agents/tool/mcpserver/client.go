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
	methodNewReading  = "notifications/resources/list_changed"
	methodElicit      = "elicitation/create"
)

func cancelled(id int64) (string, any) { return methodCancelled, map[string]any{"requestId": id} }

// link is the way to a server.
type link interface {
	Call(ctx context.Context, method string, params, result any) error
	Notify(ctx context.Context, method string, params any) error
	// Done is closed when the server ends by itself, nil for one that is
	// reached anew each time, and Err is then why.
	Done() <-chan struct{}
	Err() error
	Close() error
}

// pipes is the link to a program.
type pipes struct {
	*jsonrpc.Conn
	server process.Server
}

func (p pipes) Close() error { return p.server.Close() }

// Call implements link.
func (p pipes) Call(ctx context.Context, method string, params, result any) error {
	return p.told(p.Conn.Call(ctx, method, params, result))
}

// Err implements link.
func (p pipes) Err() error { return p.told(p.Conn.Err()) }

// told is err with the end of what the program wrote, when it ended.
func (p pipes) told(err error) error {
	if said := p.server.Said(); err != nil && p.Conn.Err() != nil && said != "" {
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
	host   asker
	link
	// life ends when the client is closed.
	life context.Context
	stop context.CancelFunc
	// news has room for one word that the server offers something else.
	news chan struct{}

	mu      sync.Mutex
	running []*running
	offers  offers

	tools     listed[offered]
	prompts   listed[prompt]
	resources listed[resource]
	// prompting is a server that has prompts.
	prompting bool
}

func (c *client) ended() bool { return c.Err() != nil }

// Close ends it.
func (c *client) Close() error {
	c.stop()
	return c.link.Close()
}

// listed is a list of a server until the server says that it changed.
type listed[Item any] struct {
	mu    sync.Mutex
	held  bool
	items []Item
	// drops counts how often it changed, so that a list which was asked for
	// before is not kept.
	drops int
}

func (k *listed[Item]) drop() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.items, k.held = nil, false
	k.drops++
}

// get is the list, which list asks for when none is held.
func (k *listed[Item]) get(list func() ([]Item, error)) ([]Item, error) {
	k.mu.Lock()
	items, held, drops := k.items, k.held, k.drops
	k.mu.Unlock()
	if held {
		return items, nil
	}
	items, err := list()
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.drops == drops {
		k.items, k.held = items, true
	}
	return items, nil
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
	case methodNewReading:
		c.resources.drop()
	default:
		return
	}
	select {
	case c.news <- struct{}{}:
	default:
	}
}

// Effects are what servers are reached by.
type Effects struct {
	Start process.Starter
	Over  http.RoundTripper
	// Signer signs in with the servers that want it.
	Signer *signin.Signer
}

// dialer reaches servers.
type dialer struct {
	Effects
	host asker
}

// dial starts or reaches s, whose program works in dir, and has it begin.
func (d dialer) dial(ctx context.Context, s server, digest, root, dir string, environ []string, trusted bool) (*client, error) {
	c := &client{server: s, digest: digest, host: d.host, news: make(chan struct{}, 1)}
	s, err := s.resolved(environ)
	if err != nil {
		return nil, err
	}
	c.life, c.stop = context.WithCancel(context.WithoutCancel(ctx))
	if c.link, err = d.link(ctx, s, c, root, dir, environ, trusted); err != nil {
		c.stop()
		return nil, err
	}
	if err := c.begin(ctx); err != nil {
		return nil, errors.Join(err, c.Close())
	}
	return c, nil
}

// link is the way to s, whose messages h takes.
func (d dialer) link(ctx context.Context, s server, h jsonrpc.Handler, root, dir string, environ []string, trusted bool) (link, error) {
	switch s.transport() {
	case overHTTP, overSSE:
		return d.reach(ctx, s, h)
	case overPipes:
		return d.pipe(ctx, s, h, root, dir, environ, trusted)
	}
	return nil, fmt.Errorf("an MCP server of the type %q is not supported, only %s, %s and %s", s.Type, overPipes, overHTTP, overSSE)
}

func (d dialer) reach(ctx context.Context, s server, h jsonrpc.Handler) (link, error) {
	at, err := s.address()
	if err != nil {
		return nil, err
	}
	var with *signed
	if !s.hasKey() {
		with = &signed{signer: d.Signer, server: s.signIn(at)}
	}
	way := newDoor(at, s.Headers, d.Over, with)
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
	program, err := d.Start(process.Command{Path: path, Args: s.Args, Dir: dir, Env: s.environ(environ)})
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

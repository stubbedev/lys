package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/stubbedev/lys/desktop/identity"
)

type ClientTool struct {
	Name        string
	Description string
	InputSchema map[string]any
	// Public is what may be repeated of its calls, nil when the server does
	// not tell.
	Public *Public
}

type ClientResource struct {
	URI      string
	Name     string
	MimeType string
}

type clientReply struct {
	result json.RawMessage
	err    error
}

type Client struct {
	r       *bufio.Reader
	w       io.Writer
	writeMu sync.Mutex
	mu      sync.Mutex
	next    int64
	pending map[int64]chan clientReply
	notify  func(string)
	chatID  string
	done    chan struct{}
	readErr error
}

func NewClient(r io.Reader, w io.Writer) *Client {
	c := &Client{
		r:       bufio.NewReaderSize(r, 1<<20),
		w:       w,
		pending: map[int64]chan clientReply{},
		done:    make(chan struct{}),
	}
	go c.readLoop()
	return c
}

func (c *Client) OnNotification(fn func(method string)) {
	c.mu.Lock()
	c.notify = fn
	c.mu.Unlock()
}

// SetChatID names the chat whose per-chat permissions apply to this
// client's tool calls.
func (c *Client) SetChatID(chatID string) {
	c.mu.Lock()
	c.chatID = chatID
	c.mu.Unlock()
}

func (c *Client) readLoop() {
	defer close(c.done)
	for {
		line, err := c.r.ReadBytes('\n')
		if len(line) > 0 {
			if herr := c.handleLine(line); herr != nil {
				c.fail(herr)
				return
			}
		}
		if err != nil {
			c.fail(err)
			return
		}
	}
}

func (c *Client) handleLine(line []byte) error {
	var msg struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Result json.RawMessage `json:"result"`
		Error  *rpcError       `json:"error"`
	}
	if err := json.Unmarshal(line, &msg); err != nil {
		return err
	}
	if len(msg.ID) == 0 || string(msg.ID) == "null" {
		if msg.Method == "" {
			return nil
		}
		c.mu.Lock()
		fn := c.notify
		c.mu.Unlock()
		if fn != nil {
			go fn(msg.Method)
		}
		return nil
	}
	var id int64
	if err := json.Unmarshal(msg.ID, &id); err != nil {
		return nil
	}
	c.mu.Lock()
	ch := c.pending[id]
	delete(c.pending, id)
	c.mu.Unlock()
	if ch == nil {
		return nil
	}
	reply := clientReply{result: msg.Result}
	if msg.Error != nil {
		reply.err = msg.Error
	}
	ch <- reply
	return nil
}

func (c *Client) fail(err error) {
	if err == nil {
		err = io.EOF
	}
	c.mu.Lock()
	c.readErr = err
	for id, ch := range c.pending {
		ch <- clientReply{err: err}
		delete(c.pending, id)
	}
	c.mu.Unlock()
}

func (c *Client) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		rawParams = b
	}
	c.mu.Lock()
	select {
	case <-c.done:
		err := c.readErr
		c.mu.Unlock()
		if err == nil {
			err = io.EOF
		}
		return nil, err
	default:
	}
	c.next++
	id := c.next
	ch := make(chan clientReply, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	if err := c.write(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": rawParams}); err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, err
	}
	select {
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		_ = c.sendNotification("notifications/cancelled", map[string]any{"requestId": id, "reason": ctx.Err().Error()})
		return nil, ctx.Err()
	case reply := <-ch:
		if reply.err != nil {
			return nil, reply.err
		}
		return reply.result, nil
	}
}

func (c *Client) write(msg map[string]any) error {
	line, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("encode %v: %w", msg["method"], err)
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if _, err := c.w.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("write %v: %w", msg["method"], err)
	}
	return nil
}

func (c *Client) sendNotification(method string, params any) error {
	return c.write(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

func (c *Client) Initialize(ctx context.Context) error {
	if _, err := c.request(ctx, "initialize", map[string]any{
		"protocolVersion": latestProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": identity.Name, "version": "0.1.0"},
	}); err != nil {
		return fmt.Errorf("initialize: %w", err)
	}
	return c.sendNotification("notifications/initialized", map[string]any{})
}

func (c *Client) ListTools(ctx context.Context) ([]ClientTool, error) {
	raw, err := c.request(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var out struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
			Meta        toolMeta       `json:"_meta"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	tools := make([]ClientTool, len(out.Tools))
	for i, t := range out.Tools {
		tools[i] = ClientTool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema, Public: t.Meta.Public}
	}
	return tools, nil
}

func (c *Client) ListResources(ctx context.Context) ([]ClientResource, error) {
	raw, err := c.request(ctx, "resources/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var out struct {
		Resources []struct {
			URI      string `json:"uri"`
			Name     string `json:"name"`
			MimeType string `json:"mimeType"`
		} `json:"resources"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	resources := make([]ClientResource, len(out.Resources))
	for i, r := range out.Resources {
		resources[i] = ClientResource{URI: r.URI, Name: r.Name, MimeType: r.MimeType}
	}
	return resources, nil
}

func (c *Client) ReadResource(ctx context.Context, uri string) (string, error) {
	raw, err := c.request(ctx, "resources/read", map[string]any{"uri": uri})
	if err != nil {
		return "", err
	}
	var out struct {
		Contents []struct {
			URI  string `json:"uri"`
			Text string `json:"text"`
			Blob string `json:"blob"`
		} `json:"contents"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	for _, content := range out.Contents {
		if content.Text != "" {
			return content.Text, nil
		}
		if content.Blob != "" {
			return content.Blob, nil
		}
	}
	return "", nil
}

// ToolFailure is a tool call the server reported as failed, denied or timed out.
type ToolFailure struct {
	Outcome Outcome
	Detail  string
}

func (e *ToolFailure) Error() string { return e.Detail }

func (c *Client) CallTool(ctx context.Context, name string, args json.RawMessage) (string, Outcome, error) {
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	c.mu.Lock()
	chatID := c.chatID
	c.mu.Unlock()
	params := map[string]any{"name": name, "arguments": args}
	if chatID != "" {
		params["chat"] = chatID
	}
	raw, err := c.request(ctx, "tools/call", params)
	if rerr, ok := errors.AsType[*rpcError](err); ok {
		return rerr.Message, OutcomeError, nil
	}
	if err != nil {
		return "", OutcomeError, err
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool           `json:"isError"`
		Meta    map[string]any `json:"_meta"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", OutcomeError, err
	}
	text := ""
	for _, c := range out.Content {
		if c.Type == "text" {
			if text != "" {
				text += "\n"
			}
			text += c.Text
		}
	}
	if !out.IsError {
		return text, OutcomeOK, nil
	}
	outcome := OutcomeError
	if v, ok := out.Meta["lys.outcome"].(string); ok {
		switch Outcome(v) {
		case OutcomeDenied, OutcomeTimeout:
			outcome = Outcome(v)
		}
	}
	return text, outcome, nil
}

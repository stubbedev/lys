package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

type ClientTool struct {
	Name        string
	Description string
	InputSchema map[string]any
}

type Client struct {
	mu   sync.Mutex
	r    *bufio.Reader
	w    io.Writer
	next int64
}

func NewClient(r io.Reader, w io.Writer) *Client {
	return &Client{r: bufio.NewReaderSize(r, 1<<20), w: w}
}

func (c *Client) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	id := c.next
	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		rawParams = b
	}
	line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": rawParams})
	if err != nil {
		return nil, err
	}
	if _, err := c.w.Write(append(line, '\n')); err != nil {
		return nil, err
	}
	type readResult struct {
		line []byte
		err  error
	}
	for {
		done := make(chan readResult, 1)
		go func() {
			b, err := c.r.ReadBytes('\n')
			done <- readResult{b, err}
		}()
		var res readResult
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case res = <-done:
		}
		if res.err != nil && len(res.line) == 0 {
			return nil, res.err
		}
		var probe struct {
			ID     *int64 `json:"id"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(res.line, &probe); err != nil {
			return nil, err
		}
		if probe.ID == nil && probe.Method != "" {
			continue
		}
		var resp struct {
			ID     int64           `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *rpcError       `json:"error"`
		}
		if err := json.Unmarshal(res.line, &resp); err != nil {
			return nil, err
		}
		if resp.ID != id {
			return nil, fmt.Errorf("mcp: reply to request %d, want %d", resp.ID, id)
		}
		if resp.Error != nil {
			return nil, errors.New(resp.Error.Message)
		}
		return resp.Result, nil
	}
}

func (c *Client) Initialize(ctx context.Context) error {
	_, err := c.request(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "lys-shell", "version": "0.1.0"},
	})
	return err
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
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	tools := make([]ClientTool, len(out.Tools))
	for i, t := range out.Tools {
		tools[i] = ClientTool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema}
	}
	return tools, nil
}

func (c *Client) CallTool(ctx context.Context, name string, args json.RawMessage) (string, bool, error) {
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	raw, err := c.request(ctx, "tools/call", map[string]any{"name": name, "arguments": args})
	if err != nil {
		return "", false, err
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", false, err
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
	return text, out.IsError, nil
}

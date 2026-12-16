package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type Server struct {
	reg    *Registry
	policy func(chatID string) Policy
	out    io.Writer
	mu     sync.Mutex
}

// NewServer serves reg; policy returns the policy for the chat named by a
// tools/call request, or the server-wide policy when chatID is empty.
func NewServer(reg *Registry, policy func(chatID string) Policy) *Server {
	return &Server{reg: reg, policy: policy}
}

func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	s.mu.Lock()
	s.out = out
	s.mu.Unlock()
	reader := bufio.NewReaderSize(in, 1<<20)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			if herr := s.handleLine(ctx, line); herr != nil {
				return herr
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func (s *Server) NotifyToolsChanged() error {
	return s.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/tools/list_changed"})
}

func (s *Server) send(v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.out == nil {
		return errors.New("mcp: server not running")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.out.Write(append(b, '\n'))
	return err
}

func (s *Server) handleLine(ctx context.Context, line []byte) error {
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return s.send(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
	}
	if req.ID == nil {
		return nil
	}
	result, rerr := s.dispatch(ctx, &req)
	if rerr != nil {
		return s.send(rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: rerr})
	}
	return s.send(rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result})
}

func (s *Server) dispatch(ctx context.Context, req *rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := p.ProtocolVersion
		if version == "" {
			version = "2024-11-05"
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities": map[string]any{
				"tools":     map[string]any{"listChanged": true},
				"resources": map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{"name": "lys-mcp", "version": "0.1.0"},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		tools := s.reg.Tools()
		list := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			schema := t.InputSchema
			if schema == nil {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			list = append(list, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": schema})
		}
		return map[string]any{"tools": list}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
			Chat      string          `json:"chat,omitempty"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{Code: -32602, Message: "invalid params"}
		}
		if len(p.Arguments) == 0 {
			p.Arguments = json.RawMessage("{}")
		}
		callCtx := WithPolicy(ctx, s.policy(p.Chat))
		res, outcome, err := s.reg.Call(callCtx, p.Name, p.Arguments)
		if err != nil {
			return toolError(err, outcome), nil
		}
		out, err := toolResult(res)
		if err != nil {
			return toolError(fmt.Errorf("encode result of %s: %w", p.Name, err), outcome), nil
		}
		return out, nil
	case "resources/list":
		resources := s.reg.Resources(ctx, s.policy(""))
		list := make([]map[string]any, 0, len(resources))
		for _, r := range resources {
			item := map[string]any{"uri": r.URI, "name": r.Name}
			if r.MimeType != "" {
				item["mimeType"] = r.MimeType
			}
			list = append(list, item)
		}
		return map[string]any{"resources": list}, nil
	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.URI == "" {
			return nil, &rpcError{Code: -32602, Message: "invalid params"}
		}
		callCtx := WithPolicy(ctx, s.policy(""))
		res, _, err := s.reg.ReadResource(callCtx, p.URI)
		if err != nil {
			return nil, &rpcError{Code: -32002, Message: err.Error()}
		}
		mime := res.MimeType
		if mime == "" {
			mime = "text/plain"
		}
		contents := map[string]any{"uri": p.URI, "mimeType": mime}
		if len(res.Blob) > 0 {
			contents["blob"] = base64.StdEncoding.EncodeToString(res.Blob)
		} else {
			contents["text"] = res.Text
		}
		return map[string]any{"contents": []any{contents}}, nil
	default:
		return nil, &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
}

func toolError(err error, outcome Outcome) map[string]any {
	return map[string]any{
		"content": []any{map[string]any{"type": "text", "text": err.Error(), "_meta": map[string]any{"lys.untrusted": true}}},
		"isError": true,
		"_meta":   map[string]any{"lys.untrusted": true, "lys.outcome": outcome},
	}
}

func toolResult(res Result) (map[string]any, error) {
	var data json.RawMessage
	if res.Data != nil {
		b, err := json.Marshal(res.Data)
		if err != nil {
			return nil, err
		}
		data = b
	}
	text := res.Text
	if text == "" && data != nil {
		var indented bytes.Buffer
		if err := json.Indent(&indented, data, "", "  "); err != nil {
			return nil, err
		}
		text = indented.String()
	}
	if text == "" && len(res.Blob) > 0 {
		text = base64.StdEncoding.EncodeToString(res.Blob)
	}
	content := map[string]any{
		"type": "text", "text": text,
		"_meta": map[string]any{"lys.untrusted": true},
	}
	contents := []any{content}
	if len(res.Image) > 0 {
		mime := res.ImageMime
		if mime == "" {
			mime = "image/png"
		}
		contents = append(contents, map[string]any{
			"type": "image", "data": base64.StdEncoding.EncodeToString(res.Image), "mimeType": mime,
			"_meta": map[string]any{"lys.untrusted": true},
		})
	}
	out := map[string]any{
		"content": contents,
		"_meta":   map[string]any{"lys.untrusted": true},
		"isError": false,
	}
	if isJSONObject(data) {
		out["structuredContent"] = data
	}
	if res.NextCursor != "" {
		out["nextCursor"] = res.NextCursor
	}
	return out, nil
}

func isJSONObject(data json.RawMessage) bool {
	trimmed := bytes.TrimLeft(data, " \t\r\n")
	return len(trimmed) > 0 && trimmed[0] == '{'
}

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
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/jsonrpc"
	"github.com/stubbedev/lys/lib/mediatype"
	own "github.com/stubbedev/lys/mcp/identity"
)

const codeResourceNotFound = -32002

// LatestProtocolVersion is the version of MCP that lys speaks best.
const LatestProtocolVersion = "2025-06-18"

// supportedProtocolVersions are all that lys speaks.
var supportedProtocolVersions = []string{LatestProtocolVersion, "2025-03-26", "2024-11-05"}

// SpeaksProtocolVersion reports a version of MCP that lys speaks.
func SpeaksProtocolVersion(version string) bool {
	return slices.Contains(supportedProtocolVersions, version)
}

func negotiateProtocolVersion(requested string) string {
	if SpeaksProtocolVersion(requested) {
		return requested
	}
	return LatestProtocolVersion
}

var nullID = json.RawMessage("null")

type Server struct {
	reg    *Registry
	policy func(chatID string) Policy

	mu          sync.Mutex
	out         io.Writer
	initialized bool
	client      string
	inflight    map[string]context.CancelFunc
	fail        context.CancelCauseFunc
}

// NewServer serves reg; policy returns the policy for the chat named by a
// tools/call request, or the server-wide policy when chatID is empty.
func NewServer(reg *Registry, policy func(chatID string) Policy) *Server {
	return &Server{reg: reg, policy: policy, inflight: map[string]context.CancelFunc{}}
}

// Serve answers each request on its own goroutine, so a call waiting on a
// confirmation dialog holds up neither pings nor other calls, and returns
// once in has ended and every request has been answered. A message that
// cannot be written to out, or ctx ending, cancels the calls under way and
// ends Serve with that error; the read of in then under way ends with in.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	serving, fail := context.WithCancelCause(ctx)
	defer fail(nil)
	s.mu.Lock()
	s.out, s.fail = out, fail
	s.mu.Unlock()
	lines := linesOf(in, serving.Done())
	var wg sync.WaitGroup
	var readErr error
	for reading := true; reading; {
		select {
		case <-serving.Done():
			reading = false
		case line := <-lines:
			if trimmed := bytes.TrimSpace(line.text); len(trimmed) > 0 {
				s.handleLine(serving, &wg, trimmed)
			}
			if line.err != nil {
				reading = false
				if !errors.Is(line.err, io.EOF) {
					readErr = fmt.Errorf("read request: %w", line.err)
				}
			}
		}
	}
	wg.Wait()
	return errors.Join(readErr, context.Cause(serving))
}

type incomingLine struct {
	text []byte
	err  error
}

// linesOf reads the lines of in on a goroutine of its own, the last with the
// error that ended them, until in or stop ends.
func linesOf(in io.Reader, stop <-chan struct{}) <-chan incomingLine {
	lines := make(chan incomingLine)
	go func() {
		reader := bufio.NewReaderSize(in, 1<<20)
		for {
			text, err := reader.ReadBytes('\n')
			select {
			case lines <- incomingLine{text, err}:
			case <-stop:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	return lines
}

var toolsChanged = []byte(`{"jsonrpc":"2.0","method":"notifications/tools/list_changed"}`)

// NotifyToolsChanged tells an initialized client that the tool list
// changed; before the client has initialized there is nothing to tell.
func (s *Server) NotifyToolsChanged() {
	s.mu.Lock()
	initialized := s.initialized
	s.mu.Unlock()
	if initialized {
		s.write(toolsChanged)
	}
}

// write sends one message; one that cannot be written ends Serve.
func (s *Server) write(message []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.out.Write(slices.Concat(message, []byte{'\n'})); err != nil {
		s.fail(fmt.Errorf("write message: %w", err))
	}
}

// reply answers a request. A result that has no encoding is answered with
// that error, so that the client does not wait for it.
func (s *Server) reply(id json.RawMessage, result any) {
	data, err := json.Marshal(result)
	if err != nil {
		s.refuse(id, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "encode the reply: " + err.Error()})
		return
	}
	s.send(jsonrpc.Message{ID: id, Result: data})
}

func (s *Server) refuse(id json.RawMessage, why *jsonrpc.Error) {
	s.send(jsonrpc.Message{ID: id, Error: why})
}

func (s *Server) send(m jsonrpc.Message) {
	m.JSONRPC = jsonrpc.Version
	message, err := json.Marshal(m)
	if err != nil {
		s.fail(fmt.Errorf("encode message: %w", err))
		return
	}
	s.write(message)
}

func (s *Server) sendError(id json.RawMessage, code int, message string) {
	s.refuse(id, &jsonrpc.Error{Code: code, Message: message})
}

func (s *Server) handleLine(ctx context.Context, wg *sync.WaitGroup, line []byte) {
	if line[0] == '[' {
		s.sendError(nullID, jsonrpc.CodeInvalidRequest, "batch requests are not supported")
		return
	}
	var req jsonrpc.Message
	if err := json.Unmarshal(line, &req); err != nil {
		s.sendError(nullID, jsonrpc.CodeParseError, "parse error: "+err.Error())
		return
	}
	if req.ID == nil {
		s.handleNotification(&req)
		return
	}
	switch {
	case bytes.Equal(req.ID, nullID):
		s.sendError(nullID, jsonrpc.CodeInvalidRequest, "request id must not be null")
		return
	case req.JSONRPC != jsonrpc.Version:
		s.sendError(req.ID, jsonrpc.CodeInvalidRequest, `jsonrpc must be "2.0"`)
		return
	case req.Method == "":
		s.sendError(req.ID, jsonrpc.CodeInvalidRequest, "method is missing")
		return
	}
	key := string(req.ID)
	callCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.inflight[key] = cancel
	s.mu.Unlock()
	wg.Go(func() {
		defer cancel()
		result, rerr := s.dispatch(callCtx, &req)
		s.mu.Lock()
		_, live := s.inflight[key]
		delete(s.inflight, key)
		s.mu.Unlock()
		if !live {
			return
		}
		if rerr != nil {
			s.refuse(req.ID, rerr)
			return
		}
		s.reply(req.ID, result)
	})
}

// policyFor is the policy for the chat with the client's name on it.
func (s *Server) policyFor(chatID string) Policy {
	p := s.policy(chatID)
	s.mu.Lock()
	defer s.mu.Unlock()
	p.Client = s.client
	return p
}

func (s *Server) handleNotification(req *jsonrpc.Message) {
	switch req.Method {
	case "notifications/initialized":
		s.mu.Lock()
		s.initialized = true
		s.mu.Unlock()
	case "notifications/cancelled":
		var p struct {
			RequestID json.RawMessage `json:"requestId"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.RequestID == nil {
			return
		}
		s.mu.Lock()
		cancel, ok := s.inflight[string(p.RequestID)]
		delete(s.inflight, string(p.RequestID))
		s.mu.Unlock()
		if ok {
			cancel()
		}
	}
}

func (s *Server) dispatch(ctx context.Context, req *jsonrpc.Message) (any, *jsonrpc.Error) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct {
				Name string `json:"name"`
			} `json:"clientInfo"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "invalid initialize params: " + err.Error()}
		}
		s.mu.Lock()
		s.client = p.ClientInfo.Name
		s.mu.Unlock()
		return map[string]any{
			"protocolVersion": negotiateProtocolVersion(p.ProtocolVersion),
			"capabilities": map[string]any{
				"tools":     map[string]any{"listChanged": true},
				"resources": map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{"name": own.Name, "version": "0.1.0"},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		tools := s.reg.Tools()
		list := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			list = append(list, map[string]any{
				"name": t.Name, "description": t.Description, "inputSchema": t.InputSchema,
				"annotations": annotations(t.Effect), "_meta": toolMeta{Public: t.Public},
			})
		}
		return map[string]any{"tools": list}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
			Chat      string          `json:"chat,omitempty"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "tools/call needs a tool name"}
		}
		if len(p.Arguments) == 0 {
			p.Arguments = json.RawMessage("{}")
		}
		callCtx := WithPolicy(ctx, s.policyFor(p.Chat))
		res, outcome, err := s.reg.Call(callCtx, p.Name, p.Arguments)
		if errors.Is(err, ErrUnknownTool) {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		if err != nil {
			return toolError(err, outcome), nil
		}
		out, err := toolResult(res)
		if err != nil {
			return toolError(fmt.Errorf("encode result of %s: %w", p.Name, err), outcome), nil
		}
		return out, nil
	case "resources/list":
		resources := s.reg.Resources(WithPolicy(ctx, s.policyFor("")))
		list := make([]map[string]any, 0, len(resources))
		for _, r := range resources {
			list = append(list, map[string]any{"uri": r.URI, "name": r.Name, "mimeType": r.MimeType})
		}
		return map[string]any{"resources": list}, nil
	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.URI == "" {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "resources/read needs a uri"}
		}
		callCtx := WithPolicy(ctx, s.policyFor(""))
		res, err := s.reg.ReadResource(callCtx, p.URI)
		if err != nil {
			return nil, resourceError(err)
		}
		contents := map[string]any{"uri": p.URI, "mimeType": res.MimeType}
		if len(res.Blob) > 0 {
			contents["blob"] = base64.StdEncoding.EncodeToString(res.Blob)
		} else {
			contents["text"], _ = truncateText(res.Text)
		}
		all := []any{contents}
		if res.Note != "" {
			all = append(all, map[string]any{"uri": p.URI, "mimeType": mediatype.Text, "text": res.Note})
		}
		return map[string]any{"contents": all}, nil
	case "resources/templates/list":
		templates := s.reg.Templates()
		list := make([]map[string]any, len(templates))
		for i, t := range templates {
			list[i] = map[string]any{"uriTemplate": t.URI, "name": t.Name}
		}
		return map[string]any{"resourceTemplates": list}, nil
	default:
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: "method not found: " + req.Method}
	}
}

func resourceError(err error) *jsonrpc.Error {
	if errors.Is(err, ErrNotFound) {
		return &jsonrpc.Error{Code: codeResourceNotFound, Message: err.Error()}
	}
	return &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: err.Error()}
}

func toolError(err error, outcome Outcome) map[string]any {
	return map[string]any{
		"content": []any{untrusted(map[string]any{"type": "text", "text": err.Error()})},
		"isError": true,
		"_meta":   map[string]any{"lys.untrusted": true, "lys.outcome": outcome},
	}
}

const truncatedMarker = "\n[truncated]"

func truncateText(text string) (string, bool) {
	if len(text) <= maxResultBytes {
		return text, false
	}
	cut := maxResultBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + truncatedMarker, true
}

func untrusted(block map[string]any) map[string]any {
	block["_meta"] = map[string]any{"lys.untrusted": true}
	return block
}

// toolMeta is what the list tells of a tool beside what MCP has a field for.
type toolMeta struct {
	Public Public `json:"lys.public"`
}

// encode is the data of a result as JSON, which an operation has written
// already.
func encode(data any) (json.RawMessage, error) {
	if text, ok := data.(json.RawMessage); ok || data == nil {
		return text, nil
	}
	return json.Marshal(data)
}

// written is the text of a result and the data that it says whole, nil when it
// says less.
func (r Result) written() (string, json.RawMessage, error) {
	data, err := encode(r.Data)
	if err != nil {
		return "", nil, err
	}
	text := r.Text
	if text == "" && data != nil {
		var indented bytes.Buffer
		if err := json.Indent(&indented, data, "", "  "); err != nil {
			return "", nil, err
		}
		text = indented.String()
	}
	text, truncated := truncateText(text)
	if truncated {
		return text, nil, nil
	}
	return text, data, nil
}

// Plain is a result for a client that takes text alone.
func (r Result) Plain() (string, error) {
	text, _, err := r.written()
	if err != nil {
		return "", fmt.Errorf("encode the result: %w", err)
	}
	return strings.Join(slices.DeleteFunc([]string{text, r.Note}, func(part string) bool { return part == "" }), "\n"), nil
}

func toolResult(res Result) (map[string]any, error) {
	text, data, err := res.written()
	if err != nil {
		return nil, err
	}
	var contents []any
	if text != "" || len(res.Blob) == 0 {
		contents = append(contents, untrusted(map[string]any{"type": "text", "text": text}))
	}
	if len(res.Blob) > 0 {
		block, err := binaryBlock(res.Blob, res.MimeType)
		if err != nil {
			return nil, err
		}
		contents = append(contents, block)
	}
	if res.Note != "" {
		contents = append(contents, map[string]any{"type": "text", "text": res.Note})
	}
	out := map[string]any{
		"content": contents,
		"_meta":   map[string]any{"lys.untrusted": true},
		"isError": false,
	}
	if isJSONObject(data) {
		out["structuredContent"] = data
	}
	return out, nil
}

// binaryBlock is the image or audio content block for a binary tool
// result; MCP gives other binary content no block of its own.
func binaryBlock(blob []byte, mime string) (map[string]any, error) {
	kind, _, _ := strings.Cut(mime, "/")
	if kind != "image" && kind != "audio" {
		return nil, fmt.Errorf("binary result of type %q is neither an image nor audio", mime)
	}
	return untrusted(map[string]any{
		"type": kind, "data": base64.StdEncoding.EncodeToString(blob), "mimeType": mime,
	}), nil
}

func isJSONObject(data json.RawMessage) bool {
	trimmed := bytes.TrimLeft(data, " \t\r\n")
	return len(trimmed) > 0 && trimmed[0] == '{'
}

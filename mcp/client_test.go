package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
)

func TestClientInitializesListsAndCallsToolsOverAStream(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	c := NewClient(s2cR, c2sW)
	go func() {
		defer func() { _ = s2cW.Close() }()
		sc := bufio.NewScanner(c2sR)
		for sc.Scan() {
			var req struct {
				ID     int64           `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
				return
			}
			switch req.Method {
			case "initialize":
				_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","method":"notifications/tools/list_changed"}`+"\n")
				_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05"}}`+"\n")
			case "tools/list":
				_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"mail.list","description":"List mail","inputSchema":{"type":"object"}}]}}`+"\n")
			case "tools/call":
				var p struct {
					Name string `json:"name"`
				}
				_ = json.Unmarshal(req.Params, &p)
				if p.Name == "mail.list" {
					_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","id":`+strconv.FormatInt(req.ID, 10)+`,"result":{"content":[{"type":"text","text":"one message"}],"isError":false}}`+"\n")
				} else {
					_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","id":`+strconv.FormatInt(req.ID, 10)+`,"result":{"content":[{"type":"text","text":"denied"}],"isError":true}}`+"\n")
				}
			}
		}
		_ = sc.Err()
	}()
	ctx := context.Background()
	if err := c.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	tools, err := c.ListTools(ctx)
	if err != nil || len(tools) != 1 || tools[0].Name != "mail.list" || tools[0].InputSchema["type"] != "object" {
		t.Fatalf("tools %+v, %v", tools, err)
	}
	text, isError, err := c.CallTool(ctx, "mail.list", json.RawMessage(`{}`))
	if err != nil || isError || text != "one message" {
		t.Errorf("CallTool = %q, %v, %v", text, isError, err)
	}
	text, isError, err = c.CallTool(ctx, "secrets.read", nil)
	if err != nil || !isError || text != "denied" {
		t.Errorf("CallTool error result = %q, %v, %v", text, isError, err)
	}
	_ = c2sW.Close()
}

func TestClientReportsAnRPCErrorAndARequestAfterItsContextEnded(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	c := NewClient(s2cR, c2sW)
	go func() {
		sc := bufio.NewScanner(c2sR)
		for sc.Scan() {
			var req struct {
				ID int64 `json:"id"`
			}
			_ = json.Unmarshal(sc.Bytes(), &req)
			_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","id":`+string(rune('0'+req.ID))+`,"error":{"code":-32601,"message":"method not found"}}`+"\n")
		}
		_ = sc.Err()
	}()
	if _, err := c.ListTools(context.Background()); err == nil || !strings.Contains(err.Error(), "method not found") {
		t.Errorf("ListTools = %v, want the RPC error", err)
	}
	_ = c2sW.Close()
	_ = s2cW.Close()
	blockedR, blockedW := io.Pipe()
	_ = blockedW
	c = NewClient(blockedR, io.Discard)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.ListTools(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("ListTools after cancel = %v", err)
	}
}

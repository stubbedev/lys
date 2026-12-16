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
	"time"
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
					_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","id":`+strconv.FormatInt(req.ID, 10)+`,"result":{"content":[{"type":"text","text":"denied"}],"isError":true,"_meta":{"lys.outcome":"denied"}}}`+"\n")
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
	text, outcome, err := c.CallTool(ctx, "mail.list", json.RawMessage(`{}`))
	if err != nil || outcome != OutcomeOK || text != "one message" {
		t.Errorf("CallTool = %q, %v, %v", text, outcome, err)
	}
	text, outcome, err = c.CallTool(ctx, "secrets.read", nil)
	if err != nil || outcome != OutcomeDenied || text != "denied" {
		t.Errorf("CallTool error result = %q, %v, %v", text, outcome, err)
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

func TestClientReceivesNotificationsAndReadsResources(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	c := NewClient(s2cR, c2sW)
	notices := make(chan string, 4)
	c.OnNotification(func(method string) { notices <- method })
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
			id := strconv.FormatInt(req.ID, 10)
			switch req.Method {
			case "initialize":
				_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","id":`+id+`,"result":{"protocolVersion":"2024-11-05"}}`+"\n")
			case "tools/list":
				_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","method":"notifications/tools/list_changed"}`+"\n")
				_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","id":`+id+`,"result":{"tools":[]}}`+"\n")
			case "resources/list":
				_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","id":`+id+`,"result":{"resources":[{"uri":"mail://account/a","name":"Mail A","mimeType":"application/json"}]}}`+"\n")
			case "resources/read":
				_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","id":`+id+`,"result":{"contents":[{"uri":"mail://account/a","mimeType":"application/json","text":"{\"ok\":true}"}]}}`+"\n")
			}
		}
	}()
	ctx := context.Background()
	if err := c.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListTools(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case method := <-notices:
		if method != "notifications/tools/list_changed" {
			t.Errorf("notification = %q", method)
		}
	case <-time.After(time.Second):
		t.Fatal("no notification arrived")
	}
	resources, err := c.ListResources(ctx)
	if err != nil || len(resources) != 1 || resources[0].URI != "mail://account/a" || resources[0].MimeType != "application/json" {
		t.Fatalf("resources = %+v, %v", resources, err)
	}
	text, err := c.ReadResource(ctx, "mail://account/a")
	if err != nil || text != `{"ok":true}` {
		t.Errorf("ReadResource = %q, %v", text, err)
	}
	_ = c2sW.Close()
}

func TestClientCancelledRequestDoesNotStealTheNextReply(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	c := NewClient(s2cR, c2sW)
	go func() {
		defer func() { _ = s2cW.Close() }()
		sc := bufio.NewScanner(c2sR)
		for sc.Scan() {
			var req struct {
				ID     int64  `json:"id"`
				Method string `json:"method"`
				Params struct {
					Name string `json:"name"`
				} `json:"params"`
			}
			if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
				return
			}
			if req.Method == "tools/call" && req.Params.Name == "slow" {
				continue
			}
			id := strconv.FormatInt(req.ID, 10)
			_, _ = io.WriteString(s2cW, `{"jsonrpc":"2.0","id":`+id+`,"result":{"tools":[{"name":"mail.list","inputSchema":{"type":"object"}}]}}`+"\n")
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, _, err := c.CallTool(ctx, "slow", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("CallTool = %v, want deadline exceeded", err)
	}
	tools, err := c.ListTools(context.Background())
	if err != nil || len(tools) != 1 || tools[0].Name != "mail.list" {
		t.Fatalf("ListTools after a cancelled call = %+v, %v", tools, err)
	}
	_ = c2sW.Close()
}

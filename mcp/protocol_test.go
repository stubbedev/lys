package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func serveOne(t *testing.T, srv *Server, request string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(request+"\n"), &out); err != nil {
		t.Fatalf("serve %s: %v", request, err)
	}
	var resp map[string]any
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("decode response %q: %v", out.String(), err)
	}
	return resp
}

func dataServer(data any) *Server {
	settings := DefaultSettings()
	tool := Tool{Name: "mail.list", Call: func(context.Context, json.RawMessage) (Result, error) {
		return Result{Data: data}, nil
	}}
	reg := NewRegistry([]Group{testGroupWith("mail", tool)}, settings, nil, nil)
	return NewServer(reg, func(string) Policy { return Policy{Settings: settings} })
}

func callResult(t *testing.T, srv *Server) map[string]any {
	t.Helper()
	resp := serveOne(t, srv, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mail.list","arguments":{}}}`)
	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("tools/call response = %+v, want a result", resp)
	}
	if isErr, _ := result["isError"].(bool); isErr {
		t.Fatalf("tools/call result = %+v, want success", result)
	}
	return result
}

func TestToolResultStructuredContentIsAlwaysAnObject(t *testing.T) {
	for _, data := range []any{
		[]map[string]any{{"id": 1, "subject": "hello"}},
		[]string{},
		"plain",
		42,
	} {
		result := callResult(t, dataServer(data))
		if sc, present := result["structuredContent"]; present {
			t.Fatalf("data %#v: structuredContent = %#v, want absent for a non-object", data, sc)
		}
		want, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		text := result["content"].([]any)[0].(map[string]any)["text"]
		if text != string(want) {
			t.Fatalf("data %#v: text = %q, want %q", data, text, want)
		}
	}
}

func TestToolResultKeepsObjectDataAsStructuredContent(t *testing.T) {
	result := callResult(t, dataServer(map[string]any{"unread": 3}))
	sc, ok := result["structuredContent"].(map[string]any)
	if !ok || sc["unread"] != float64(3) {
		t.Fatalf("structuredContent = %#v, want {unread: 3}", result["structuredContent"])
	}
}

func TestToolResultReportsUnencodableData(t *testing.T) {
	resp := serveOne(t, dataServer(make(chan int)), `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mail.list","arguments":{}}}`)
	result := resp["result"].(map[string]any)
	if isErr, _ := result["isError"].(bool); !isErr {
		t.Fatalf("tools/call result = %+v, want an error result", result)
	}
}

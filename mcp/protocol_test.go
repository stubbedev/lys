package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/mediatype"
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
	tool := Tool{Name: "mail.list", Effect: op.Read, Call: func(context.Context, json.RawMessage) (Result, error) {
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

func TestServerNegotiatesTheProtocolVersion(t *testing.T) {
	for requested, want := range map[string]string{
		"2024-11-05": "2024-11-05",
		"2025-06-18": "2025-06-18",
		"9999-01-01": latestProtocolVersion,
		"":           latestProtocolVersion,
	} {
		resp := serveOne(t, dataServer(nil), `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"`+requested+`"}}`)
		got := resp["result"].(map[string]any)["protocolVersion"]
		if got != want {
			t.Errorf("requested %q: protocolVersion = %v, want %q", requested, got, want)
		}
	}
}

func TestAToolIsCalledInTheNameOfTheClient(t *testing.T) {
	settings := DefaultSettings()
	var clients []string
	tool := Tool{Name: "mail.list", Effect: op.Read, Call: func(ctx context.Context, _ json.RawMessage) (Result, error) {
		clients = append(clients, PolicyOf(ctx).Client)
		return Result{}, nil
	}}
	srv := NewServer(NewRegistry([]Group{testGroupWith("mail", tool)}, settings, nil, nil), func(string) Policy { return Policy{Settings: settings} })
	const call = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mail.list","arguments":{}}}`
	serveOne(t, srv, call)
	serveOne(t, srv, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"","clientInfo":{"name":"claude-code","version":"2"}}}`)
	serveOne(t, srv, call)
	if want := []string{"", "claude-code"}; !slices.Equal(clients, want) {
		t.Errorf("the tool was called for %q, want %q", clients, want)
	}
}

func TestServerRejectsMalformedRequests(t *testing.T) {
	for _, tc := range []struct {
		line string
		id   any
		code float64
	}{
		{`not json`, nil, codeParseError},
		{`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, nil, codeInvalidRequest},
		{`{"jsonrpc":"2.0","id":null,"method":"ping"}`, nil, codeInvalidRequest},
		{`{"jsonrpc":"1.0","id":1,"method":"ping"}`, float64(1), codeInvalidRequest},
		{`{"jsonrpc":"2.0","id":1}`, float64(1), codeInvalidRequest},
		{`{"jsonrpc":"2.0","id":1,"method":"nope"}`, float64(1), codeMethodNotFound},
		{`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mail.nope"}}`, float64(1), codeInvalidParams},
	} {
		resp := serveOne(t, dataServer(nil), tc.line)
		id, present := resp["id"]
		if !present || id != tc.id {
			t.Errorf("%s: id = %v (present %v), want %v", tc.line, id, present, tc.id)
		}
		rerr, _ := resp["error"].(map[string]any)
		if rerr["code"] != tc.code {
			t.Errorf("%s: error = %v, want code %v", tc.line, resp["error"], tc.code)
		}
	}
}

func TestServerIgnoresBlankLinesAndNotifications(t *testing.T) {
	var out bytes.Buffer
	in := "\r\n   \n" + `{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n"
	if err := dataServer(nil).Serve(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("output = %q, want none", out.String())
	}
}

func TestServerAnswersWhileACallWaitsAndCancelsIt(t *testing.T) {
	settings := DefaultSettings()
	cancelled := make(chan error, 1)
	tool := Tool{Name: "mail.list", Effect: op.Read, Call: func(ctx context.Context, _ json.RawMessage) (Result, error) {
		<-ctx.Done()
		cancelled <- ctx.Err()
		return Result{Text: "late"}, nil
	}}
	reg := NewRegistry([]Group{testGroupWith("mail", tool)}, settings, nil, nil)
	srv := NewServer(reg, func(string) Policy { return Policy{Settings: settings} })
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	served := make(chan error, 1)
	go func() {
		served <- srv.Serve(context.Background(), inR, outW)
		_ = outW.Close()
	}()
	write := func(line string) {
		t.Helper()
		if _, err := io.WriteString(inW, line+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	responses := bufio.NewScanner(outR)
	write(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mail.list"}}`)
	write(`{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if !responses.Scan() || !strings.Contains(responses.Text(), `"id":2`) {
		t.Fatalf("first response = %q, want the ping answered while the call waits", responses.Text())
	}
	write(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`)
	if err := <-cancelled; !errors.Is(err, context.Canceled) {
		t.Fatalf("tool context = %v, want cancelled", err)
	}
	_ = inW.Close()
	if responses.Scan() {
		t.Fatalf("response after cancellation = %q, want none", responses.Text())
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
}

func TestClientAndServerHandshakeAndReportUnknownToolsAsFailures(t *testing.T) {
	srv := dataServer(map[string]any{"ok": true})
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	go func() {
		_ = srv.Serve(context.Background(), c2sR, s2cW)
		_ = s2cW.Close()
	}()
	c := NewClient(s2cR, c2sW)
	changed := make(chan string, 1)
	c.OnNotification(func(method string) { changed <- method })
	ctx := context.Background()
	if err := c.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListTools(ctx); err != nil {
		t.Fatal(err)
	}
	if err := srv.NotifyToolsChanged(); err != nil {
		t.Fatal(err)
	}
	if method := <-changed; method != "notifications/tools/list_changed" {
		t.Fatalf("notification = %q", method)
	}
	text, outcome, err := c.CallTool(ctx, "mail.nope", nil)
	if err != nil || outcome != OutcomeError || !strings.Contains(text, "unknown tool") {
		t.Fatalf("CallTool unknown = %q, %v, %v, want a failed call on a live session", text, outcome, err)
	}
	if _, outcome, err := c.CallTool(ctx, "mail.list", nil); err != nil || outcome != OutcomeOK {
		t.Fatalf("CallTool after the failure = %v, %v", outcome, err)
	}
	_ = c2sW.Close()
}

func TestServerHoldsToolsChangedUntilInitialized(t *testing.T) {
	srv := dataServer(nil)
	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if err := srv.NotifyToolsChanged(); err != nil || out.Len() != 0 {
		t.Fatalf("notify before initialized = %v, output %q, want nothing sent", err, out.String())
	}
}

func TestToolResultTruncatesOnARuneBoundaryAndDropsStructuredContent(t *testing.T) {
	big := map[string]any{"text": strings.Repeat("é", maxResultBytes)}
	result := callResult(t, dataServer(big))
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.HasSuffix(text, truncatedMarker) || !utf8.ValidString(text) || len(text) > maxResultBytes+len(truncatedMarker) {
		t.Fatalf("text of %d bytes, valid %t, want a capped valid truncation", len(text), utf8.ValidString(text))
	}
	if _, present := result["structuredContent"]; present {
		t.Fatal("structuredContent kept for a truncated result")
	}
}

func TestToolResultWithOnlyAnImageHasNoEmptyText(t *testing.T) {
	out, err := toolResult(Result{Blob: []byte{1}, MimeType: mediatype.PNG})
	if err != nil {
		t.Fatal(err)
	}
	contents := out["content"].([]any)
	if len(contents) != 1 || contents[0].(map[string]any)["type"] != "image" {
		t.Fatalf("content = %+v, want the image alone", contents)
	}
}

func TestToolResultSendsAudioAsAnAudioBlockBesideItsText(t *testing.T) {
	out, err := toolResult(Result{Text: "clip", Blob: []byte{1, 2}, MimeType: "audio/ogg"})
	if err != nil {
		t.Fatal(err)
	}
	contents := out["content"].([]any)
	if len(contents) != 2 || contents[1].(map[string]any)["type"] != "audio" || contents[1].(map[string]any)["data"] != "AQI=" {
		t.Fatalf("content = %+v, want the text and an audio block", contents)
	}
}

func TestToolResultRefusesBinaryWithoutAContentBlock(t *testing.T) {
	if _, err := toolResult(Result{Blob: []byte{1}, MimeType: "application/octet-stream"}); err == nil {
		t.Fatal("octet-stream blob accepted, want an error instead of base64 text")
	}
}

func TestToolsListAnnotatesEachToolWithItsEffect(t *testing.T) {
	settings := DefaultSettings()
	reg := NewRegistry([]Group{testGroupWith("mail",
		Tool{Name: "mail.list", Effect: op.Read},
		Tool{Name: "mail.delete", Effect: op.Destructive},
	)}, settings, nil, nil)
	srv := NewServer(reg, func(string) Policy { return Policy{Settings: settings} })
	resp := serveOne(t, srv, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	want := map[string]map[string]any{
		"mail.list":   {"readOnlyHint": true},
		"mail.delete": {"readOnlyHint": false, "destructiveHint": true},
	}
	for _, raw := range resp["result"].(map[string]any)["tools"].([]any) {
		tool := raw.(map[string]any)
		got, _ := tool["annotations"].(map[string]any)
		for hint, value := range want[tool["name"].(string)] {
			if got[hint] != value {
				t.Errorf("%s annotations = %v, want %s=%v", tool["name"], got, hint, value)
			}
		}
	}
}

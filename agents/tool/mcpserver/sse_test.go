package mcpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/lib/jsonrpc"
)

func TestEvents(t *testing.T) {
	stream := newEvents(strings.NewReader(": hello\n\nevent: endpoint\ndata: /a\n\nevent: gone\n\ndata: one\ndata:two\nid: 4\n\ndata\n\ndata: last"))
	for _, want := range []event{{endpointEvent, []byte("/a")}, {usualEvent, []byte("one\ntwo")}, {usualEvent, nil}, {usualEvent, []byte("last")}} {
		if got, err := stream.next(); err != nil || got.name != want.name || string(got.data) != string(want.data) {
			t.Errorf("%s %q, %v, want %s %q", got.name, got.data, err, want.name, want.data)
		}
	}
	if _, err := stream.next(); !errors.Is(err, io.EOF) {
		t.Errorf("after the end: %v", err)
	}
}

// station is a server of the older transport.
type station struct {
	// first is the event it begins with, where SESSION is that of the stream.
	first string
	// pings has it ask something of its own before each answer.
	pings bool
	// deaf refuses what is posted.
	deaf  atomic.Bool
	heard chan string
	keys  chan string

	mu      sync.Mutex
	streams []chan string
}

func newStation(first string) *station {
	return &station{first: first, heard: make(chan string, 99), keys: make(chan string, 99)}
}

// stream is what the stream called session says, the last one for "".
func (s *station) stream(session string) chan string {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, err := strconv.Atoi(session)
	if err != nil {
		i = len(s.streams) - 1
	}
	return s.streams[i]
}

func (s *station) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		s.post(w, r)
		return
	}
	says := make(chan string, 99)
	s.mu.Lock()
	session := strconv.Itoa(len(s.streams))
	s.streams = append(s.streams, says)
	s.mu.Unlock()
	w.Header().Set("Content-Type", eventStream)
	fmt.Fprint(w, strings.ReplaceAll(s.first, "SESSION", session))
	_ = http.NewResponseController(w).Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case text := <-says:
			if text == "" {
				return
			}
			fmt.Fprint(w, text)
			_ = http.NewResponseController(w).Flush()
		}
	}
}

func (s *station) post(w http.ResponseWriter, r *http.Request) {
	if s.deaf.Load() {
		http.Error(w, "no", http.StatusInternalServerError)
		return
	}
	s.keys <- r.Header.Get("Authorization")
	var m jsonrpc.Message
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusAccepted)
	switch {
	case m.Method == "":
		s.heard <- string(m.Result)
	case m.ID != nil:
		got, _ := json.Marshal(jsonrpc.Answer(r.Context(), answers{}, m))
		text := "data: " + string(got) + "\n\n"
		if s.pings {
			text = "event: other\ndata: x\n\nevent: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":9,\"method\":\"ping\"}\n\n" + text
		}
		s.stream(r.URL.Query().Get("session")) <- text
	}
}

func TestAServerOfTheOlderTransport(t *testing.T) {
	s := newStation("event: endpoint\ndata: messages?session=SESSION\n\n")
	s.pings = true
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	u := newUser(t)
	u.open(`"old":{"transport":"sse","url":"`+server.URL+`/a/sse","headers":{"Authorization":"Bearer ${TOKEN}"}}`, "")
	call := callArgs{Server: "old", Tool: "echo", Arguments: json.RawMessage(`{"a":1}`)}
	if _, got := u.do("mcp_call", call); got != `{"a":1}` {
		t.Fatalf("it gives %q", got)
	}
	if got := <-s.heard; got != "{}" {
		t.Errorf("a ping was answered with %q", got)
	}
	if got := <-s.keys; got != "Bearer hunter2" {
		t.Errorf("the key it got is %q", got)
	}
	s.stream("") <- ""
	if _, got := u.do("mcp_call", call); strings.Contains(got, "error") {
		if _, got = u.do("mcp_call", call); got != `{"a":1}` {
			t.Errorf("after its stream ended: %q", got)
		}
	}
	s.deaf.Store(true)
	if _, got := u.do("mcp_call", call); !strings.Contains(got, "500 Internal Server Error: no") {
		t.Errorf("one that takes no message gives %q", got)
	}
}

func TestWhereMessagesMayGo(t *testing.T) {
	for first, want := range map[string]string{
		"event: endpoint\ndata: http://elsewhere.example/a\n\n": "another host, elsewhere.example",
		"event: endpoint\ndata: //elsewhere.example/a\n\n":      "another host, elsewhere.example",
		"event: endpoint\ndata: ftp://127.0.0.1/\n\n":           "another host",
		"event: endpoint\ndata: ::\n\n":                         "no address for messages",
		"data: {}\n\n":                                          `begins with the event "message"`,
	} {
		server := httptest.NewServer(newStation(first))
		u := newUser(t)
		u.open(`"old":{"transport":"sse","url":"`+server.URL+`"}`, "")
		if _, got := u.do("mcp_tools", listArgs{Server: "old"}); !strings.Contains(got, want) {
			t.Errorf("%q gives %q, want %q", first, got, want)
		}
		server.Close()
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "{}") }))
	t.Cleanup(server.Close)
	u := newUser(t)
	u.open(`"old":{"transport":"sse","url":"`+server.URL+`"}`, "")
	if _, got := u.do("mcp_tools", listArgs{Server: "old"}); !strings.Contains(got, "no stream of events") {
		t.Errorf("a server without a stream gives %q", got)
	}
}

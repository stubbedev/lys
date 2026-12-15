// Package lyswmtest is a fake lys-wm on a private IPC socket, advertised
// through wmipc.SocketEnv for the test's duration.
package lyswmtest

import (
	"bufio"
	"encoding/json"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
)

const (
	ack         = `{"version":1}`
	unknown     = `{"version":1,"error":"unknown request"}`
	stopGrace   = 2 * time.Second
	quietWindow = 200 * time.Millisecond
)

// WM is the fake. It answers each request by its name, records every
// request line, reports dispatched actions (a batch's one by one, in
// order), and streams Events to the
// watch connections.
type WM struct {
	mu       sync.Mutex
	answers  map[string]string
	requests []string
	holds    map[string]chan struct{}

	dispatched chan string
	layouts    chan wmipc.WorkspaceLayout
	watching   chan struct{}
	Events     chan string
	capture    *captureFake
}

// Start serves the fake and advertises it. It answers a lys-wm with no
// windows, the default binds, the one English (US) layout and every lock
// key off.
func Start(t *testing.T) *WM {
	t.Helper()
	path := filepath.Join(sockdir.Dir(t), "wayland-1.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("lyswmtest: listen on %s: %v", path, err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	w := &WM{
		answers:    map[string]string{},
		holds:      map[string]chan struct{}{},
		dispatched: make(chan string, 16),
		layouts:    make(chan wmipc.WorkspaceLayout, 16),
		watching:   make(chan struct{}, 16),
		Events:     make(chan string, 16),
	}
	for request, result := range map[string]string{
		"workspaces":    `[]`,
		"windows":       `[]`,
		"outputs":       `[]`,
		"activewindow":  `null`,
		"submap":        `""`,
		"locks":         `{"caps":false,"num":false,"scroll":false}`,
		"reducedmotion": `false`,
		"binds":         `[]`,

		string(wmipc.KindWorkspaceLayouts): `[]`,
	} {
		w.Result(request, result)
	}
	w.KeyboardLayouts(t, wmipc.KeyboardLayouts{Names: []string{"English (US)"}})
	w.Answer("dispatch", ack)
	w.Answer(string(wmipc.KindSetWorkspaceLayout), ack)
	w.Answer("watch", ack)
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go w.serve(conn, done)
		}
	}()
	t.Setenv(wmipc.SocketEnv, path)
	return w
}

// Answer sets the whole response line to a request.
func (w *WM) Answer(request, response string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.answers[request] = response
}

// KeyboardLayouts answers the keyboardlayouts query with layouts and the
// layout query with the active one.
func (w *WM) KeyboardLayouts(t *testing.T, layouts wmipc.KeyboardLayouts) {
	t.Helper()
	for kind, result := range map[wmipc.Kind]any{wmipc.KindKeyboardLayouts: layouts, wmipc.KindLayout: layouts.Layout()} {
		line, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("lyswmtest: encode the %s result %+v: %v", kind, result, err)
		}
		w.Result(string(kind), string(line))
	}
}

// Outputs answers the outputs query with outputs.
func (w *WM) Outputs(t *testing.T, outputs []wmipc.Output) {
	t.Helper()
	line, err := json.Marshal(outputs)
	if err != nil {
		t.Fatalf("lyswmtest: encode the outputs %+v: %v", outputs, err)
	}
	w.Result(string(wmipc.KindOutputs), string(line))
}

// WorkspaceLayouts answers the workspacelayouts query with layouts.
func (w *WM) WorkspaceLayouts(t *testing.T, layouts []wmipc.WorkspaceLayout) {
	t.Helper()
	line, err := json.Marshal(layouts)
	if err != nil {
		t.Fatalf("lyswmtest: encode the workspace layouts %+v: %v", layouts, err)
	}
	w.Result(string(wmipc.KindWorkspaceLayouts), string(line))
}

// ExpectWorkspaceLayout waits for the next setworkspacelayout request
// and returns the layout it sent.
func (w *WM) ExpectWorkspaceLayout(t *testing.T) wmipc.WorkspaceLayout {
	t.Helper()
	return waittest.For(t, w.layouts, "a setworkspacelayout request")
}

// Open streams the open event of win to a watch connection.
func (w *WM) Open(t *testing.T, win wmipc.Window) {
	t.Helper()
	line, err := json.Marshal(struct {
		Event  wmipc.EventKind `json:"event"`
		Window wmipc.Window    `json:"window"`
	}{wmipc.EventOpen, win})
	if err != nil {
		t.Fatalf("lyswmtest: encode the open event of %+v: %v", win, err)
	}
	w.Events <- string(line)
}

// Reject answers a request with err, as lys-wm refusing it does.
func (w *WM) Reject(t *testing.T, request string, err error) {
	t.Helper()
	line, merr := json.Marshal(wmipc.Response{Version: wmipc.Version, Error: err.Error()})
	if merr != nil {
		t.Fatalf("lyswmtest: encode the refusal %v: %v", err, merr)
	}
	w.Answer(request, string(line))
}

// Result answers a request with the given JSON result.
func (w *WM) Result(request, result string) {
	w.Answer(request, `{"version":1,"result":`+result+`}`)
}

// Hold keeps the answers to a request back until the returned free, which may
// run more than once, as a lys-wm too busy to answer does.
func (w *WM) Hold(request string) (free func()) {
	held := make(chan struct{})
	w.mu.Lock()
	defer w.mu.Unlock()
	w.holds[request] = held
	return sync.OnceFunc(func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		delete(w.holds, request)
		close(held)
	})
}

// Requests are the request lines received so far, in order.
func (w *WM) Requests() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.requests...)
}

func (w *WM) serve(conn net.Conn, done <-chan struct{}) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		return
	}
	var req struct {
		Request         string                 `json:"request"`
		Action          string                 `json:"action"`
		Actions         []string               `json:"actions"`
		WorkspaceLayout *wmipc.WorkspaceLayout `json:"workspace_layout"`
	}
	if err := json.Unmarshal(line, &req); err != nil {
		return
	}
	w.mu.Lock()
	w.requests = append(w.requests, string(line[:len(line)-1]))
	answer, ok := w.answers[req.Request]
	held := w.holds[req.Request]
	w.mu.Unlock()
	if held != nil {
		select {
		case <-held:
		case <-done:
			return
		}
	}
	if !ok {
		answer = unknown
	}
	if req.Request == "dispatch" {
		for _, action := range append([]string{req.Action}, req.Actions...) {
			if action != "" {
				w.dispatched <- action
			}
		}
	}
	if req.WorkspaceLayout != nil {
		w.layouts <- *req.WorkspaceLayout
	}
	if _, err := conn.Write([]byte(answer + "\n")); err != nil {
		return
	}
	if req.Request == "capture" && answer == ack {
		w.serveCapture(conn, reader, done)
		return
	}
	if req.Request != "watch" {
		return
	}
	w.watching <- struct{}{}
	for {
		select {
		case e := <-w.Events:
			if _, err := conn.Write([]byte(e + "\n")); err != nil {
				return
			}
		case <-done:
			return
		}
	}
}

// AwaitWatch waits for a watch connection.
func (w *WM) AwaitWatch(t *testing.T) {
	t.Helper()
	waittest.For(t, w.watching, "a watch of the event stream")
}

// ExpectDispatch waits for the next dispatched action and checks it.
func (w *WM) ExpectDispatch(t *testing.T, want string) {
	t.Helper()
	if got := waittest.For(t, w.dispatched, "the dispatch of "+want); got != want {
		t.Errorf("dispatched %q, want %q", got, want)
	}
}

// ExpectNoDispatch checks that no action is dispatched for a while.
func (w *WM) ExpectNoDispatch(t *testing.T) {
	t.Helper()
	select {
	case got := <-w.dispatched:
		t.Errorf("dispatched %q, want nothing", got)
	case <-time.After(quietWindow):
	}
}

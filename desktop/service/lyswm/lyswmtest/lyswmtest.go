// Package lyswmtest is a fake lys-wm on a private IPC socket, advertised
// through wmipc.SocketEnv for the test's duration.
package lyswmtest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

const (
	stopGrace   = 2 * time.Second
	quietWindow = 200 * time.Millisecond
)

var ack = answer(wmipc.Response[wmipc.None]{})

func answer[R any](r wmipc.Response[R]) string {
	r.Version = wmipc.Version
	line, err := json.Marshal(r)
	if err != nil {
		panic(fmt.Sprintf("lyswmtest: encode the answer %+v: %v", r, err))
	}
	return string(line)
}

// WM is the fake. It answers each request by its name, records every
// request line, reports dispatched actions (a batch's one by one, in
// order), and streams Events to the
// watch connections.
type WM struct {
	path     string
	mu       sync.Mutex
	answers  map[wmipc.Kind]string
	requests []string
	holds    map[wmipc.Kind]chan struct{}

	dispatched chan string
	layouts    chan wmipc.WorkspaceLayout
	watching   chan struct{}
	hangups    chan struct{}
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
		path:       path,
		answers:    map[wmipc.Kind]string{},
		holds:      map[wmipc.Kind]chan struct{}{},
		dispatched: make(chan string, 16),
		layouts:    make(chan wmipc.WorkspaceLayout, 16),
		watching:   make(chan struct{}, 16),
		hangups:    make(chan struct{}),
		Events:     make(chan string, 16),
	}
	for kind, result := range map[wmipc.Kind]string{
		wmipc.KindWorkspaces:       `[]`,
		wmipc.KindWindows:          `[]`,
		wmipc.KindOutputs:          `[]`,
		wmipc.KindSubmap:           `""`,
		wmipc.KindLocks:            `{"caps":false,"num":false,"scroll":false}`,
		wmipc.KindReducedMotion:    `false`,
		wmipc.KindBinds:            `[]`,
		wmipc.KindWorkspaceLayouts: `[]`,
	} {
		w.Result(kind, result)
	}
	w.Reject(wmipc.KindActiveWindow, wmipc.NotFound("no window has the focus"))
	w.KeyboardLayouts(t, wmipc.KeyboardLayouts{Names: []string{"English (US)"}})
	for _, kind := range []wmipc.Kind{wmipc.KindDispatch, wmipc.KindSetWorkspaceLayout, wmipc.KindWatch} {
		w.Accept(kind)
	}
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

// Client asks the fake.
func (w *WM) Client() *wmclient.Client { return wmclient.New(w.path) }

// Answer sets the whole response line to a request.
func (w *WM) Answer(kind wmipc.Kind, response string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.answers[kind] = response
}

// Accept answers a request that has no result.
func (w *WM) Accept(kind wmipc.Kind) { w.Answer(kind, ack) }

// KeyboardLayouts answers the keyboard_layouts query with layouts and the
// layout query with the active one.
func (w *WM) KeyboardLayouts(t *testing.T, layouts wmipc.KeyboardLayouts) {
	t.Helper()
	for kind, result := range map[wmipc.Kind]any{wmipc.KindKeyboardLayouts: layouts, wmipc.KindLayout: layouts.Layout()} {
		line, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("lyswmtest: encode the %s result %+v: %v", kind, result, err)
		}
		w.Result(kind, string(line))
	}
}

// Outputs answers the outputs query with outputs.
func (w *WM) Outputs(t *testing.T, outputs []wmipc.Output) {
	t.Helper()
	line, err := json.Marshal(outputs)
	if err != nil {
		t.Fatalf("lyswmtest: encode the outputs %+v: %v", outputs, err)
	}
	w.Result(wmipc.KindOutputs, string(line))
}

// WorkspaceLayouts answers the workspace_layouts query with layouts.
func (w *WM) WorkspaceLayouts(t *testing.T, layouts []wmipc.WorkspaceLayout) {
	t.Helper()
	line, err := json.Marshal(layouts)
	if err != nil {
		t.Fatalf("lyswmtest: encode the workspace layouts %+v: %v", layouts, err)
	}
	w.Result(wmipc.KindWorkspaceLayouts, string(line))
}

// ExpectWorkspaceLayout waits for the next set_workspace_layout request
// and returns the layout it sent.
func (w *WM) ExpectWorkspaceLayout(t *testing.T) wmipc.WorkspaceLayout {
	t.Helper()
	return waittest.For(t, w.layouts, "a set_workspace_layout request")
}

// Open streams the open event of win to a watch connection.
func (w *WM) Open(t *testing.T, win wmipc.Window) {
	t.Helper()
	line, err := wmipc.AppendEvent(nil, wmipc.OpenEvent{Window: wmipc.WindowDetails{Window: win}})
	if err != nil {
		t.Fatalf("lyswmtest: encode the open event of %+v: %v", win, err)
	}
	w.Events <- strings.TrimSpace(string(line))
}

// Reject answers a request with err, as lys-wm refusing it does.
func (w *WM) Reject(kind wmipc.Kind, err error) {
	w.Answer(kind, answer(wmipc.Response[wmipc.None]{Error: wmipc.Refusal(err)}))
}

// Result answers a request with the given JSON result.
func (w *WM) Result(kind wmipc.Kind, result string) {
	w.Answer(kind, answer(wmipc.Response[json.RawMessage]{Result: new(json.RawMessage(result))}))
}

// Hold keeps the answers to a request back until the returned free, which may
// run more than once, as a lys-wm too busy to answer does.
func (w *WM) Hold(kind wmipc.Kind) (free func()) {
	held := make(chan struct{})
	w.mu.Lock()
	defer w.mu.Unlock()
	w.holds[kind] = held
	return sync.OnceFunc(func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		delete(w.holds, kind)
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
	var req wmipc.Request[json.RawMessage]
	if err := json.Unmarshal(line, &req); err != nil {
		return
	}
	w.mu.Lock()
	w.requests = append(w.requests, string(line[:len(line)-1]))
	response, ok := w.answers[req.Request]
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
		response = answer(wmipc.Response[wmipc.None]{Error: wmipc.Refusal(wmipc.ErrUnknownRequest)})
	}
	if !w.record(req) {
		return
	}
	if _, err := conn.Write([]byte(response + "\n")); err != nil {
		return
	}
	if req.Request == wmipc.KindCapture && response == ack {
		w.serveCapture(conn, reader, done)
		return
	}
	if req.Request != wmipc.KindWatch {
		return
	}
	w.watching <- struct{}{}
	for {
		select {
		case e := <-w.Events:
			if _, err := conn.Write([]byte(e + "\n")); err != nil {
				return
			}
		case <-w.hangups:
			return
		case <-done:
			return
		}
	}
}

// HangUp ends a watch connection, as a lys-wm that restarts or drops a
// watcher that is behind does.
func (w *WM) HangUp(t *testing.T) {
	t.Helper()
	select {
	case w.hangups <- struct{}{}:
	case <-time.After(stopGrace):
		t.Fatal("lyswmtest: no watch to end")
	}
}

func (w *WM) record(req wmipc.Request[json.RawMessage]) bool {
	switch req.Request {
	case wmipc.KindDispatch:
		var p wmipc.DispatchParams
		if json.Unmarshal(req.Params, &p) != nil {
			return false
		}
		for _, action := range p.Actions {
			w.dispatched <- action
		}
	case wmipc.KindSetWorkspaceLayout:
		var l wmipc.WorkspaceLayout
		if json.Unmarshal(req.Params, &l) != nil {
			return false
		}
		w.layouts <- l
	}
	return true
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

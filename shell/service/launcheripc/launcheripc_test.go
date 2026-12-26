package launcheripc

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/ipcsock/ipcsocktest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
)

// dialRaw connects the socket without sending an open frame.
func dialRaw() (net.Conn, error) {
	path, err := SocketPath()
	if err != nil {
		return nil, err
	}
	return net.Dial("unix", path)
}

// Without an absolute runtime dir neither half places a socket anywhere
// else: both fail naming XDG_RUNTIME_DIR.
func TestNoRuntimeDirIsAnError(t *testing.T) {
	for _, dir := range []string{"", "relative"} {
		t.Setenv(xdg.RuntimeDirEnv, dir)
		if _, err := NewServer(newRecordingHandler()).Listen(); err == nil || !strings.Contains(err.Error(), xdg.RuntimeDirEnv) {
			t.Errorf(xdg.RuntimeDirEnv+"=%q: Listen = %v, want an error naming the variable", dir, err)
		}
		if _, err := Open(SessionOptions{}, false); err == nil || !strings.Contains(err.Error(), xdg.RuntimeDirEnv) {
			t.Errorf(xdg.RuntimeDirEnv+"=%q: Open = %v, want an error naming the variable", dir, err)
		}
	}
}

func TestOpenFrameRoundTrips(t *testing.T) {
	opts := SessionOptions{
		Run: new("apps/foot.desktop"), Mode: new("drun"), Prompt: new("apps"), MultiSelect: true, Urgent: []uint32{0, 3},
		Width: &Width{Unit: WidthPercent, Value: 60}, KbOverrides: map[string]string{"cancel": "Control+q"},
	}
	encoded, err := json.Marshal(ClientFrame{Type: FrameOpen, Options: &opts, Replace: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"type":"open"`) || !strings.Contains(string(encoded), `"width":{"percent":60}`) {
		t.Errorf("encoded = %s", encoded)
	}
	var decoded ClientFrame
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Replace || !reflect.DeepEqual(*decoded.Options, opts) {
		t.Errorf("decoded = %+v", decoded.Options)
	}
}

func TestRequiredFieldsAreAlwaysWritten(t *testing.T) {
	open, _ := json.Marshal(ClientFrame{Type: FrameOpen})
	if !strings.Contains(string(open), `"replace":false`) || !strings.Contains(string(open), `"options":{}`) {
		t.Errorf("open = %s", open)
	}
	rows, _ := json.Marshal(ClientFrame{Type: FrameRows})
	if string(rows) != `{"type":"rows","items":[]}` {
		t.Errorf("rows = %s", rows)
	}
	done, _ := json.Marshal(ClientFrame{Type: FrameRowsDone})
	if string(done) != `{"type":"rows-done"}` {
		t.Errorf("rows-done = %s", done)
	}
	if _, err := json.Marshal(ClientFrame{Type: "nope"}); err == nil {
		t.Error("an unknown frame must not marshal")
	}
}

func TestDefaultOptionsLoadBackAndUnknownFieldsAreLenient(t *testing.T) {
	var opts SessionOptions
	if err := json.Unmarshal([]byte(`{"mode":"run","future-field":true,"prompt":null}`), &opts); err != nil {
		t.Fatal(err)
	}
	if opts.Mode == nil || *opts.Mode != "run" || opts.Prompt != nil {
		t.Errorf("opts = %+v", opts)
	}
}

func TestServerFramesMatchTheWireFormat(t *testing.T) {
	for f, want := range map[*ServerFrame]string{
		{Type: FrameOpened}: `{"type":"opened"}`,
		new(Busy()):         `{"type":"busy"}`,
		new(Cancelled()):    `{"type":"cancelled","code":1}`,
		new(Result(10, []Selected{{Index: -1, Text: "custom text"}}, "quer")): `{"type":"result","code":10,"selected":[{"index":-1,"text":"custom text"}],"filter":"quer"}`,
		new(Result(0, nil, "")): `{"type":"result","code":0,"selected":[],"filter":""}`,
		new(Dump(nil)):          `{"type":"dump","items":[]}`,
		new(NoRow(NoRowGone)):   `{"type":"no-row","code":1,"reason":"gone"}`,
	} {
		got, err := json.Marshal(*f)
		if err != nil || string(got) != want {
			t.Errorf("%+v = %s %v, want %s", *f, got, err, want)
		}
	}
	var back ServerFrame
	_ = json.Unmarshal([]byte(`{"type":"result","code":10,"selected":[{"index":-1,"text":"x"}],"filter":"q"}`), &back)
	if back.Code != 10 || back.Selected[0].Index != -1 || back.Filter != "q" {
		t.Errorf("decoded = %+v", back)
	}
	var noRow ServerFrame
	if err := json.Unmarshal([]byte(`{"type":"no-row","code":1,"reason":"source-off"}`), &noRow); err != nil || !reflect.DeepEqual(noRow, NoRow(NoRowSourceOff)) {
		t.Errorf("decoded no-row = %+v, %v", noRow, err)
	}
}

func TestWidthTakesAllThreeRofiForms(t *testing.T) {
	for raw, want := range map[string]Width{
		"60":    {Unit: WidthPercent, Value: 60},
		"-30":   {Unit: WidthChars, Value: 30},
		"600px": {Unit: WidthPixels, Value: 600},
	} {
		got, err := ParseWidth(raw)
		if err != nil || got != want {
			t.Errorf("%q = %+v %v", raw, got, err)
		}
	}
	for _, bad := range []string{"wide", "12.5px", "px"} {
		if _, err := ParseWidth(bad); err == nil {
			t.Errorf("%q must be an error", bad)
		}
	}
	for w, want := range map[Width]string{
		{Unit: WidthChars, Value: 30}:   `{"chars":30}`,
		{Unit: WidthPixels, Value: 600}: `{"pixels":600}`,
	} {
		if got, _ := json.Marshal(w); string(got) != want {
			t.Errorf("%+v = %s", w, got)
		}
	}
	var w Width
	if err := json.Unmarshal([]byte(`{"inches":3}`), &w); err == nil {
		t.Error("an unknown width unit must be an error")
	}
}

// quietWindow is how long what must not happen gets to happen anyway
// before a test concludes it does not.
const quietWindow = 150 * time.Millisecond

// recordingHandler is a surface double.
type recordingHandler struct {
	opened chan *Session
	gone   chan uint64
}

func newRecordingHandler() *recordingHandler {
	return &recordingHandler{opened: make(chan *Session, 4), gone: make(chan uint64, 4)}
}

func (h *recordingHandler) Open(s *Session) { h.opened <- s }

func (h *recordingHandler) ClientGone(id uint64) { h.gone <- id }

func TestAStaleSocketThatCannotBeRemovedFailsTheListen(t *testing.T) {
	t.Setenv(xdg.RuntimeDirEnv, sockdir.Dir(t))
	path, err := SocketPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, "occupied"), 0o700); err != nil {
		t.Fatal(err)
	}
	if stop, err := NewServer(newRecordingHandler()).Listen(); err == nil {
		stop()
		t.Error("the server listens where a directory is")
	} else if !strings.Contains(err.Error(), "stale launcher socket") {
		t.Errorf("Listen = %v, want the removal named", err)
	}
}

func serve(t *testing.T) *recordingHandler {
	t.Helper()
	t.Setenv(xdg.RuntimeDirEnv, sockdir.Dir(t))
	h := newRecordingHandler()
	stop, err := NewServer(h).Listen()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return h
}

func TestASessionRepliesThroughTheSocket(t *testing.T) {
	h := serve(t)
	c, err := Open(SessionOptions{Mode: new("drun")}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	s := <-h.opened
	if s.Options.Mode == nil || *s.Options.Mode != "drun" {
		t.Fatalf("options = %+v", s.Options)
	}
	if f, _ := c.NextFrame(); f.Type != FrameOpened {
		t.Fatalf("first frame = %+v", f)
	}
	s.Reply(Result(0, []Selected{{Index: 2, Text: "c"}}, "q"))
	s.Reply(Cancelled()) // only the first reply counts
	f, err := c.NextFrame()
	if err != nil || f.Type != FrameResult || f.Selected[0].Text != "c" {
		t.Fatalf("result = %+v %v", f, err)
	}
	if _, err := c.NextFrame(); !errors.Is(err, ErrDisconnected) {
		t.Errorf("after the terminal frame the shell closes, got %v", err)
	}
}

func TestRowsStreamAndCloseOnRowsDone(t *testing.T) {
	h := serve(t)
	c, _ := Open(SessionOptions{Dmenu: true}, false)
	defer func() { _ = c.Close() }()
	s := <-h.opened
	_ = c.SendRows([]string{"alpha", "bravo"})
	_ = c.FinishRows()
	var got []string
	for chunk := range s.Rows {
		got = append(got, chunk...)
	}
	if !reflect.DeepEqual(got, []string{"alpha", "bravo"}) {
		t.Errorf("rows = %q", got)
	}
	// rows-done is not the client dying.
	select {
	case id := <-h.gone:
		t.Fatalf("rows-done read as a dead client %d", id)
	case <-time.After(quietWindow):
	}
	s.Reply(Cancelled())
}

func TestAClientThatDiesIsReportedGone(t *testing.T) {
	h := serve(t)
	c, _ := Open(SessionOptions{}, false)
	s := <-h.opened
	_, _ = c.NextFrame()
	_ = c.Close()
	if id := waittest.For(t, h.gone, "the closed client to be reported gone"); id != s.ID {
		t.Errorf("gone id = %d, want %d", id, s.ID)
	}
	s.Release()
}

func TestAConnectionWithoutAnOpenFrameIsDropped(t *testing.T) {
	h := serve(t)
	c, err := Open(SessionOptions{}, false)
	if err != nil {
		t.Fatal(err)
	}
	s := <-h.opened
	s.Release()
	_ = c.Close()
	// A rows frame first is not a session.
	raw, err := dialRaw()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Close() }()
	_, _ = raw.Write([]byte(`{"type":"rows","items":["x"]}` + "\n"))
	select {
	case <-h.opened:
		t.Fatal("a first frame that is not open must not start a session")
	case <-time.After(quietWindow):
	}
}

func TestASilentShellFailsTheFirstFrame(t *testing.T) {
	silentShell(t)
	c, err := open(ipcsocktest.Fast, SessionOptions{}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	ipcsocktest.GivesUp(t, func() error {
		_, err := c.NextFrame()
		return err
	}, "launcher socket")
}

func TestRowsToAShellThatNeverReadsFail(t *testing.T) {
	silentShell(t)
	c, err := open(ipcsocktest.Fast, SessionOptions{Dmenu: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	row := strings.Repeat("x", 1<<18)
	rows := make([]string, 16)
	for i := range rows {
		rows[i] = row
	}
	ipcsocktest.GivesUp(t, func() error { return c.SendRows(rows) }, "launcher socket")
}

func TestASessionWaitsPastTheDeadlineOnceTheShellAnswered(t *testing.T) {
	dir := sockdir.Dir(t)
	t.Setenv(xdg.RuntimeDirEnv, dir)
	path, err := SocketPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte(`{"type":"opened"}` + "\n"))
		time.Sleep(3 * time.Duration(ipcsocktest.Fast))
		_, _ = conn.Write([]byte(`{"type":"cancelled","code":1}` + "\n"))
		time.Sleep(time.Second)
	}()
	c, err := open(ipcsocktest.Fast, SessionOptions{}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	for _, want := range []string{FrameOpened, FrameCancelled} {
		f, err := c.NextFrame()
		if err != nil || f.Type != want {
			t.Fatalf("frame %q, %v, want %q", f.Type, err, want)
		}
	}
}

func TestRunRowSaysHowItEnded(t *testing.T) {
	const row = "apps/app:foot.desktop"
	for _, tc := range []struct {
		reply ServerFrame
		want  error
		text  string
	}{
		{reply: Result(0, nil, "")},
		{Cancelled(), dbusx.ErrCancelled, ""},
		{Busy(), dbusx.ErrBusy, "another launcher session"},
		{NoRow(NoRowMalformed), dbusx.ErrInvalidArgs, "read no row"},
		{NoRow(NoRowSourceOff), dbusx.ErrNotFound, "launcher.search.providers"},
		{NoRow(NoRowGone), dbusx.ErrNotFound, "row " + row + ": its source no longer lists it"},
		{NoRow(NoRowNothingToRun), dbusx.ErrUnavailable, "nothing to run"},
	} {
		h := serve(t)
		go func() {
			s := <-h.opened
			if s.Options.Run == nil || *s.Options.Run != row {
				s.Reply(Cancelled())
				return
			}
			s.Reply(tc.reply)
		}()
		err := RunRow(t.Context(), row)
		if tc.want == nil && err != nil || !errors.Is(err, tc.want) || err != nil && !strings.Contains(err.Error(), tc.text) {
			t.Errorf("%+v: %v, want %v", tc.reply, err, tc.want)
		}
	}
	for _, reply := range []ServerFrame{NoRow("tired"), Dump(nil)} {
		h := serve(t)
		go func() { (<-h.opened).Reply(reply) }()
		if err := RunRow(t.Context(), row); err == nil || !strings.Contains(err.Error(), "protocol error") {
			t.Errorf("%+v: %v, want a protocol error", reply, err)
		}
	}
}

func TestRunRowWithoutAShell(t *testing.T) {
	t.Setenv(xdg.RuntimeDirEnv, sockdir.Dir(t))
	if err := RunRow(t.Context(), "apps/a"); !errors.Is(err, dbusx.ErrNotRunning) || !strings.Contains(err.Error(), "launcher socket") {
		t.Errorf("without a socket: %v", err)
	}
}

func TestTheEndOfARunCancelsItsSession(t *testing.T) {
	h := serve(t)
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- RunRow(ctx, "apps/a") }()
	s := <-h.opened
	cancel()
	if err := waittest.For(t, ended, "the run to end"); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled run: %v", err)
	}
	if id := waittest.For(t, h.gone, "the session to be reported gone"); id != s.ID {
		t.Errorf("gone id = %d, want %d", id, s.ID)
	}
	s.Release()
}

func silentShell(t *testing.T) {
	t.Helper()
	silent := ipcsocktest.Silent(t)
	t.Setenv(xdg.RuntimeDirEnv, filepath.Dir(silent))
	path, err := SocketPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(silent, path); err != nil {
		t.Fatal(err)
	}
}

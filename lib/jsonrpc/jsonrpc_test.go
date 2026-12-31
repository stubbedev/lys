package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type framing func(in io.Reader, out io.Writer, most int) Framing

var framings = map[string]framing{"lines": Lines, "headers": Headers}

func TestAFramingReadsWhatItWrites(t *testing.T) {
	for name, make := range framings {
		var pipe bytes.Buffer
		f := make(&pipe, &pipe, 100_000)
		messages := []string{`{}`, `{"a":"` + strings.Repeat("ü", 40_000) + `"}`, `[1]`}
		for _, m := range messages {
			if err := f.Write([]byte(m)); err != nil {
				t.Fatal(err)
			}
		}
		for _, m := range messages {
			if got, err := f.Read(); err != nil || string(got) != m {
				t.Errorf("%s reads %.40q, %v, want %.40q", name, got, err, m)
			}
		}
		if _, err := f.Read(); !errors.Is(err, io.EOF) {
			t.Errorf("%s at the end: %v", name, err)
		}
	}
}

func TestWhatAFramingRefuses(t *testing.T) {
	for in, tc := range map[string]struct {
		make framing
		want string
	}{
		strings.Repeat("a", 101) + "\n":                   {Lines, "too long"},
		strings.Repeat("a", 10_000):                       {Lines, "too long"},
		"Content-Length: 101\r\n\r\n":                     {Headers, "too long"},
		"Content-Length: 99999999999999999999\r\n\r\n":    {Headers, "the length"},
		"Content-Length: -1\r\n\r\n":                      {Headers, "the length"},
		"Content-Type: x\r\n\r\n{}":                       {Headers, "without its length"},
		"Content-Length: 5\r\n\r\n{}":                     {Headers, "unexpected EOF"},
		"X: " + strings.Repeat("a", maxHeader) + "\r\n\r": {Headers, "too long"},
	} {
		if got, err := tc.make(strings.NewReader(in), io.Discard, 100).Read(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%.40q gives %.40q, %v, want %q", in, got, err, tc.want)
		}
	}
	in := "\r\n  \ncontent-length:2\r\nContent-Type: x\r\n\r\n{}"
	if got, err := Headers(strings.NewReader(in[5:]), io.Discard, 100).Read(); err != nil || string(got) != "{}" {
		t.Errorf("a header in lower case gives %q, %v", got, err)
	}
	if got, err := Lines(strings.NewReader(" \r\n\n{}\r\n"), io.Discard, 100).Read(); err != nil || string(got) != "{}" {
		t.Errorf("empty lines give %q, %v", got, err)
	}
}

func FuzzFraming(f *testing.F) {
	f.Add([]byte("Content-Length: 2\r\n\r\n{}"))
	f.Add([]byte("{}\n\n[]\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		const most = 64
		for name, make := range framings {
			in := make(bytes.NewReader(data), io.Discard, most)
			for {
				message, err := in.Read()
				if err != nil {
					break
				}
				if len(message) > most {
					t.Fatalf("%s let %d bytes through", name, len(message))
				}
			}
		}
	})
}

// side is one end of a connection with a handler made of functions.
type side struct {
	request  func(ctx context.Context, method string, params json.RawMessage) (any, error)
	notified chan string
}

func (s side) Request(ctx context.Context, method string, params json.RawMessage) (any, error) {
	return s.request(ctx, method, params)
}

func (s side) Notified(method string, params json.RawMessage) { s.notified <- method + string(params) }

func echo(ctx context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case "echo":
		return params, nil
	case "refuse":
		return nil, &Error{Code: CodeInvalidParams, Message: "no"}
	case "fail":
		return nil, errors.New("broken")
	case "nothing":
		return nil, nil
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func connect(t *testing.T) (here, there *Conn, heard chan string, cut func()) {
	inHere, outThere := io.Pipe()
	inThere, outHere := io.Pipe()
	heard = make(chan string, 10)
	cancel := func(id int64) (string, any) { return "cancel", id }
	here = Open(t.Context(), Lines(inHere, outHere, 1000), side{echo, heard}, cancel)
	there = Open(t.Context(), Lines(inThere, outThere, 1000), side{echo, heard}, cancel)
	cut = func() {
		for _, c := range []io.Closer{outHere, outThere, inHere, inThere} {
			_ = c.Close()
		}
	}
	t.Cleanup(func() { cut(); <-here.Done(); <-there.Done() })
	return here, there, heard, cut
}

func TestBothSidesAsk(t *testing.T) {
	here, there, heard, _ := connect(t)
	for _, c := range []*Conn{here, there} {
		for method, want := range map[string]string{"echo": "", "nothing": "", "refuse": "refuse: no", "fail": "fail: broken"} {
			got := 0
			err := c.Call(t.Context(), method, 7, &got)
			if (err == nil) != (want == "") || err != nil && err.Error() != want || method == "echo" && got != 7 {
				t.Errorf("%s gives %d, %v, want %q", method, got, err, want)
			}
		}
		refused, ok := errors.AsType[*Error](c.Call(t.Context(), "refuse", nil, nil))
		if !ok || refused.Code != CodeInvalidParams {
			t.Errorf("the code is lost: %v", refused)
		}
	}
	if err := here.Notify(t.Context(), "told", 1); err != nil {
		t.Fatal(err)
	}
	if got := <-heard; got != "told1" {
		t.Errorf("heard %q", got)
	}
	var wrong []string
	if err := here.Call(t.Context(), "echo", 7, &wrong); err == nil || !strings.Contains(err.Error(), "read the answer") {
		t.Errorf("an answer of another type: %v", err)
	}
}

// picky takes no message that has the word secret.
type picky struct{ Framing }

func (p picky) Write(message []byte) error {
	if strings.Contains(string(message), "secret") {
		return &Declined{errors.New("not that")}
	}
	return p.Framing.Write(message)
}

func TestAMessageThatIsDeclinedEndsNothing(t *testing.T) {
	inHere, outThere := io.Pipe()
	inThere, outHere := io.Pipe()
	here := Open(t.Context(), picky{Lines(inHere, outHere, 1000)}, side{echo, nil}, nil)
	there := Open(t.Context(), Lines(inThere, outThere, 1000), side{echo, nil}, nil)
	defer func() {
		_, _ = outHere.Close(), outThere.Close()
		<-here.Done()
		<-there.Done()
	}()
	if err := here.Call(t.Context(), "echo", "secret", nil); err == nil || !strings.Contains(err.Error(), "not that") {
		t.Errorf("a message that is declined gives %v", err)
	}
	if err := here.Call(t.Context(), "echo", 1, nil); err != nil || here.Err() != nil {
		t.Errorf("the next one gives %v, the connection %v", err, here.Err())
	}
}

func TestACallThatIsGivenUpIsToldOf(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		here, _, heard, _ := connect(t)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := here.Call(ctx, "hang", nil, nil); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%v", err)
		}
		if got := <-heard; got != "cancel1" {
			t.Errorf("heard %q", got)
		}
		if err := here.Call(t.Context(), "echo", 1, nil); err != nil {
			t.Errorf("the next call: %v", err)
		}
	})
}

func TestTheEndOfAConnectionEndsItsCalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		here, _, _, cut := connect(t)
		failed := make(chan error)
		go func() { failed <- here.Call(t.Context(), "hang", nil, nil) }()
		synctest.Wait()
		cut()
		if err := <-failed; err == nil {
			t.Error("the call was answered")
		}
		<-here.Done()
		if err := here.Notify(t.Context(), "told", nil); err == nil {
			t.Error("a connection that ended took a notification")
		}
	})
}

func TestASideThatReadsNothingIsNotWaitedFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		in, out := io.Pipe()
		_, stuck := io.Pipe()
		c := Open(t.Context(), Lines(in, stuck, 1000), side{echo, nil}, func(int64) (string, any) { return "cancel", nil })
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := c.Call(ctx, "echo", nil, nil); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%v", err)
		}
		_, _ = out.Close(), stuck.Close()
		<-c.Done()
	})
}

// once is a framing that takes one message.
type once struct {
	Framing
	err  error
	took chan struct{}
}

func (o once) Write(message []byte) error {
	select {
	case o.took <- struct{}{}:
		return o.Framing.Write(message)
	default:
		return o.err
	}
}

func TestOnlyWhoSentWhatWasNotTakenIsToldWhy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		in, out := io.Pipe()
		full := errors.New("full")
		c := Open(t.Context(), once{Lines(in, io.Discard, 100), full, make(chan struct{}, 1)}, side{echo, nil}, nil)
		first := make(chan error)
		go func() { first <- c.Call(t.Context(), "a", nil, nil) }()
		synctest.Wait()
		if err := c.Call(t.Context(), "b", nil, nil); !errors.Is(err, full) {
			t.Errorf("the one that was not sent: %v", err)
		}
		if err := <-first; errors.Is(err, full) || !errors.Is(err, ErrClosed) || !strings.Contains(err.Error(), "full") {
			t.Errorf("the one that was: %v", err)
		}
		_ = out.Close()
	})
}

func TestAMessageThatIsNoneEndsTheConnection(t *testing.T) {
	c := Open(t.Context(), Lines(strings.NewReader("{\n"), io.Discard, 100), side{echo, nil}, nil)
	<-c.Done()
	if err := c.Err(); err == nil || !strings.Contains(err.Error(), "read a message") {
		t.Errorf("%v", err)
	}
}

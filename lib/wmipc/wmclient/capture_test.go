package wmclient

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
)

func capturing(t *testing.T, serve func(*peer)) *Capture {
	t.Helper()
	c := listen(t, func(p *peer) {
		if got := p.read(); got != `{"request":"capture"}` {
			t.Errorf("asked %s", got)
		}
		p.send(acknowledged)
		serve(p)
	})
	capture, err := c.Capture(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = capture.Close() })
	return capture
}

func TestACaptureSendsItsCommandsAndDeliversItsEvents(t *testing.T) {
	commands := make(chan string, 8)
	c := capturing(t, func(p *peer) {
		p.send(`{"event":"keymap","keymap":"map"}`)
		for {
			line := p.read()
			if line == "" {
				close(commands)
				return
			}
			commands <- line
			p.send(`{"event":"applied"}`, `{"event":"moonrise"}`, `{"event":"motion","dx":1.5,"dy":-2}`)
		}
	})
	barrier := wmipc.Barrier{ID: 1, X1: 9, Y1: 0, X2: 9, Y2: 5}
	ctx := t.Context()
	if err := errors.Join(c.SetBarriers(ctx, []wmipc.Barrier{barrier}), c.SetBarriers(ctx, nil), c.Enable(ctx), c.Disable(ctx), c.Release(ctx, nil), c.Release(ctx, &wmipc.CapturePoint{X: 1.5, Y: 2})); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, c.Events(), "the keymap"); got != (wmipc.CaptureKeymapEvent{Keymap: "map"}) {
		t.Errorf("first event %+v", got)
	}
	if got := waittest.For(t, c.Events(), "a motion"); got != (wmipc.CaptureMotionEvent{DX: 1.5, DY: -2}) {
		t.Errorf("second event %+v", got)
	}
	if err := c.Err(); err != nil {
		t.Errorf("a running capture has ended: %v", err)
	}
	if err := errors.Join(c.Close(), c.Close()); err != nil {
		t.Error(err)
	}
	var got []string
	for line := range commands {
		got = append(got, line)
	}
	want := []string{
		`{"command":"barriers","barriers":[{"id":1,"x1":9,"y1":0,"x2":9,"y2":5}]}`, `{"command":"barriers","barriers":[]}`,
		`{"command":"enable"}`, `{"command":"disable"}`, `{"command":"release"}`, `{"command":"release","at":{"x":1.5,"y":2}}`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("sent %q, want %q", got, want)
	}
}

func drained(t *testing.T, c *Capture) {
	t.Helper()
	for {
		if _, open := waittest.Receive(t, c.Events(), "the capture to end"); !open {
			return
		}
	}
}

func TestARefusedCommandEndsTheCaptureSayingWhy(t *testing.T) {
	c := capturing(t, func(p *peer) {
		p.read()
		p.send(`{"event":"error","error":"barrier 2 is diagonal"}`)
		p.read()
	})
	if err := c.Enable(t.Context()); err == nil || !strings.Contains(err.Error(), "barrier 2 is diagonal") {
		t.Errorf("the refused command: %v", err)
	}
	drained(t, c)
	if err := c.Err(); err == nil || !strings.Contains(err.Error(), "barrier 2 is diagonal") {
		t.Errorf("the capture ended with %v", err)
	}
	if err := c.Enable(t.Context()); err == nil {
		t.Error("a command after the end passed")
	}
}

func TestACommandWhoseContextEndsEndsTheCapture(t *testing.T) {
	read := make(chan struct{})
	c := capturing(t, func(p *peer) {
		p.read()
		close(read)
		p.read()
	})
	ctx, cancel := context.WithCancel(t.Context())
	failed := make(chan error, 1)
	go func() { failed <- c.Enable(ctx) }()
	waittest.For(t, read, "the command")
	cancel()
	if err := waittest.For(t, failed, "the command to fail"); !errors.Is(err, context.Canceled) {
		t.Errorf("the command failed with %v", err)
	}
	drained(t, c)
}

func TestCapturesAreOfferedByALysWMThatKnowsTheRequest(t *testing.T) {
	for _, c := range []struct {
		answer  string
		offered bool
		fails   bool
	}{
		{acknowledged, true, false},
		{`{"version":2,"error":{"code":"unknown_request","message":"unknown request"}}`, false, false},
		{`{"version":2,"error":{"code":"refused","message":"shutting down"}}`, false, true},
	} {
		client, _ := answering(t, c.answer)
		if offered, err := client.OffersCapture(t.Context()); offered != c.offered || (err != nil) != c.fails {
			t.Errorf("%s: %v, %v", c.answer, offered, err)
		}
	}
}

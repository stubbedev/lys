package ipc

import (
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/wmipc"
)

type fakeCapture struct {
	send    func(wmipc.CaptureEvent)
	applied []CaptureCommand
	closed  bool
}

func (c *fakeCapture) Apply(cmd CaptureCommand) error {
	if _, ok := cmd.(DisableCapture); ok && c.closed {
		return errors.New("applied after close")
	}
	c.applied = append(c.applied, cmd)
	if r, ok := cmd.(ReleaseCapture); ok && r.At != nil && r.At.X < 0 {
		return errors.New("the fake refuses a release left of 0")
	}
	return nil
}

func (c *fakeCapture) Close() error {
	c.closed = true
	return nil
}

func (f *fake) Capture(send func(wmipc.CaptureEvent)) (CaptureSession, error) {
	c := &fakeCapture{send: send}
	f.captures = append(f.captures, c)
	return c, nil
}

func TestParseCaptureCommand(t *testing.T) {
	ok := map[string]CaptureCommand{
		`{"command":"enable"}`:                 EnableCapture{},
		`{"command":"disable"}`:                DisableCapture{},
		`{"command":"release"}`:                ReleaseCapture{},
		`{"command":"barriers","barriers":[]}`: SetBarriers{Barriers: []wmipc.Barrier{}},
		`{"command":"barriers","barriers":[{"id":1,"x1":1920,"y1":1079,"x2":1920,"y2":0},{"id":2,"x1":0,"y1":0,"x2":1919,"y2":0}]}`: SetBarriers{Barriers: []wmipc.Barrier{
			{ID: 1, X1: 1920, Y1: 0, X2: 1920, Y2: 1079}, {ID: 2, X1: 0, Y1: 0, X2: 1919, Y2: 0},
		}},
	}
	for line, want := range ok {
		got, err := parseCaptureCommand([]byte(line))
		if err != nil {
			t.Errorf("%s: %v", line, err)
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %#v, want %#v", line, got, want)
		}
	}
	release, err := parseCaptureCommand([]byte(`{"command":"release","at":{"x":10.5,"y":20}}`))
	if r, isRelease := release.(ReleaseCapture); err != nil || !isRelease || r.At == nil || *r.At != (wmipc.CapturePoint{X: 10.5, Y: 20}) {
		t.Errorf("release at a point = %#v, %v", release, err)
	}
	bad := map[string]string{
		`{"command":"enable","barriers":[]}`:      "only the barriers command takes barriers",
		`{"command":"barriers"}`:                  "only the barriers command takes barriers",
		`{"command":"enable","at":{"x":1,"y":1}}`: "only the release command takes a point",
		`{"command":"grab"}`:                      `unknown capture command "grab"`,
		`{"command":"enable","extra":1}`:          "unknown field",
		`{"command":"barriers","barriers":[{"id":0,"x1":0,"y1":0,"x2":0,"y2":9}]}`:                                      "has id 0",
		`{"command":"barriers","barriers":[{"id":3,"x1":0,"y1":0,"x2":9,"y2":9}]}`:                                      "barrier 3 from 0,0 to 9,9 is diagonal",
		`{"command":"barriers","barriers":[{"id":4,"x1":5,"y1":5,"x2":5,"y2":5}]}`:                                      "barrier 4 is a single point",
		`{"command":"barriers","barriers":[{"id":5,"x1":0,"y1":0,"x2":0,"y2":9},{"id":5,"x1":9,"y1":0,"x2":9,"y2":9}]}`: "barrier id 5 given twice",
	}
	for line, want := range bad {
		_, err := parseCaptureCommand([]byte(line))
		if !errors.Is(err, wmipc.ErrInvalid) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %v, want a bad request saying %q", line, err, want)
		}
	}
}

func (r *rig) capture() (net.Conn, <-chan string, *fakeCapture) {
	r.t.Helper()
	c, lines := r.follow(wmipc.KindCapture)
	r.t.Cleanup(func() { _ = c.Close() })
	var fc *fakeCapture
	r.do(func(f *fake) { fc = f.captures[len(f.captures)-1] })
	return c, lines, fc
}

func (r *rig) send(c net.Conn, lines ...string) {
	r.t.Helper()
	if _, err := c.Write([]byte(strings.Join(lines, "\n") + "\n")); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) applied(fc *fakeCapture, n int) []CaptureCommand {
	r.t.Helper()
	var got []CaptureCommand
	r.until(fmt.Sprintf("%d capture commands to apply", n), func(*fake) bool {
		got = append(got[:0], fc.applied...)
		return len(got) >= n
	})
	return got
}

func (r *rig) closedCapture(fc *fakeCapture) {
	r.t.Helper()
	r.until("the capture session to close", func(*fake) bool { return fc.closed })
}

func TestACaptureCarriesCommandsInAndEventsOut(t *testing.T) {
	r := start(t)
	c, lines, fc := r.capture()
	r.send(c, `{"command":"barriers","barriers":[{"id":1,"x1":9,"y1":0,"x2":9,"y2":5}]}`, `{"command":"enable"}`, `{"command":"release","at":{"x":3,"y":4}}`)
	for range 3 {
		if l := next(t, lines); l != `{"event":"applied"}` {
			t.Fatalf("event %s, want each command acknowledged", l)
		}
	}
	got := r.applied(fc, 3)
	if want := []CaptureCommand{SetBarriers{Barriers: []wmipc.Barrier{{ID: 1, X1: 9, Y1: 0, X2: 9, Y2: 5}}}, EnableCapture{}, ReleaseCapture{At: &wmipc.CapturePoint{X: 3, Y: 4}}}; !reflect.DeepEqual(got, want) {
		t.Errorf("applied %v", got)
	}
	r.do(func(*fake) {
		fc.send(wmipc.CaptureActivatedEvent{Activation: 4, At: wmipc.CapturePoint{X: 9.5, Y: 2}, Barrier: 1})
		fc.send(wmipc.CaptureKeyEvent{Key: evdev.KeyA, Pressed: true})
	})
	if l := next(t, lines); l != `{"event":"activated","activation":4,"at":{"x":9.5,"y":2},"barrier":1}` {
		t.Errorf("first event %s", l)
	}
	if l := next(t, lines); l != `{"event":"key","key":30,"pressed":true}` {
		t.Errorf("second event %s", l)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	r.closedCapture(fc)
}

func TestABadCaptureCommandEndsTheCaptureWithAnError(t *testing.T) {
	r := start(t)
	c, lines, fc := r.capture()
	r.send(c, `{"command":"enable"}`, `{"command":"barriers","barriers":[{"id":2,"x1":0,"y1":0,"x2":3,"y2":3}]}`)
	if l := next(t, lines); l != `{"event":"applied"}` {
		t.Errorf("event %s, want the enable acknowledged", l)
	}
	if l := next(t, lines); !strings.HasPrefix(l, `{"event":"error","error":"bad request: barrier 2 from 0,0 to 3,3 is diagonal"`) {
		t.Errorf("event %s, want the error", l)
	}
	if l, open := <-lines; open {
		t.Errorf("the stream went on after the error: %s", l)
	}
	r.closedCapture(fc)
	if got := r.applied(fc, 1); len(got) != 1 {
		t.Errorf("applied %v, want the enable alone", got)
	}
}

func TestARefusedCaptureCommandEndsTheCaptureWithItsError(t *testing.T) {
	r := start(t)
	c, lines, fc := r.capture()
	r.send(c, `{"command":"release","at":{"x":-1,"y":0}}`)
	if l := next(t, lines); l != `{"event":"error","error":"the fake refuses a release left of 0"}` {
		t.Errorf("event %s, want the session's error", l)
	}
	r.closedCapture(fc)
}

func TestACaptureOfManySmallCommandsPassesTheRequestCapAndALongOneIsRefused(t *testing.T) {
	r := start(t)
	c, lines, fc := r.capture()
	n := maxRequest/len(`{"command":"enable"}`+"\n") + 1
	for range n {
		r.send(c, `{"command":"enable"}`)
		if l := next(t, lines); l != `{"event":"applied"}` {
			t.Fatalf("event %s, want each command acknowledged", l)
		}
	}
	r.send(c, strings.Repeat(" ", maxRequest)+`{"command":"enable"}`)
	if l := next(t, lines); !strings.HasPrefix(l, `{"event":"error","error":"a capture command: bad request: longer than 65536 bytes"`) {
		t.Errorf("event %s, want the long command refused", l)
	}
	r.closedCapture(fc)
}

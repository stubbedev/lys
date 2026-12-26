package wl

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	unusedFD    = math.MaxInt32
	wakeTimeout = time.Minute
)

var errAny = errors.New("any error")

type failure struct {
	fail func(t *testing.T, ctx *Context, peer int)
	want error
	text string
}

// failures are the ways a request fails, each on a context of its own.
func failures() map[string]failure {
	return map[string]failure{
		"a closed context": {
			fail: func(t *testing.T, ctx *Context, _ int) {
				if err := ctx.Close(); err != nil {
					t.Fatal(err)
				}
				NewSurface(ctx).Commit()
			},
			want: ErrContextClosed,
		},
		"a peer that is gone": {
			fail: func(t *testing.T, ctx *Context, peer int) {
				if err := syscall.Shutdown(peer, syscall.SHUT_RDWR); err != nil {
					t.Fatal(err)
				}
				NewSurface(ctx).Commit()
			},
			want: syscall.EPIPE,
		},
		"a backlog past its bound": {
			fail: func(_ *testing.T, ctx *Context, _ int) {
				s := NewSurface(ctx)
				for ctx.Backlog() < maxBacklog {
					ctx.SendRequest(s, 2, strings.Repeat("x", 60000))
				}
				s.Commit()
			},
			want: ErrContextBacklogFull,
		},
		"an fd that cannot be duplicated": {
			fail: func(_ *testing.T, ctx *Context, _ int) { NewDataOffer(ctx).Receive("text/plain", unusedFD) },
			want: syscall.EBADF,
			text: "opcode 1: hold fd",
		},
		"an argument that cannot be encoded": {
			fail: func(_ *testing.T, ctx *Context, _ int) { ctx.SendRequest(NewSurface(ctx), 2, 3.5) },
			want: errAny,
			text: "float64",
		},
		"a request longer than the wire's sizes": {
			fail: func(_ *testing.T, ctx *Context, _ int) {
				NewDataSource(ctx).Offer(strings.Repeat("x", math.MaxUint16))
			},
			want: errAny,
			text: "16-bit size",
		},
	}
}

func isWanted(err, want error) bool {
	return err != nil && (want == errAny || errors.Is(err, want))
}

func TestAFailedRequestEndsTheConnectionWithItsFirstError(t *testing.T) {
	for name, c := range failures() {
		t.Run(name, func(t *testing.T) {
			ctx, peer := newSocketContext(t)
			if err := ctx.Err(); err != nil {
				t.Fatalf("a connection nothing failed on: %v", err)
			}
			c.fail(t, ctx, peer)
			first := ctx.Err()
			if !isWanted(first, c.want) || !strings.Contains(first.Error(), c.text) {
				t.Fatalf("the connection ended with %v, want %v naming %q", first, c.want, c.text)
			}
			sends := ctx.sends
			NewDataOffer(ctx).Receive("text/plain", unusedFD)
			ctx.SendRequest(NewSurface(ctx), 2, 3.5)
			NewSurface(ctx).Commit()
			if err := ctx.Err(); err != first {
				t.Errorf("later requests replaced the error with %v", err)
			}
			if pending, err := ctx.Flush(); pending || err != first {
				t.Errorf("Flush: pending %v, %v, want the first error", pending, err)
			}
			if ctx.sends != sends || ctx.Backlog() != 0 {
				t.Errorf("%d writes and %d bytes queued after the failure", ctx.sends-sends, ctx.Backlog())
			}
			if err := ctx.WaitWritable(); err != nil && !errors.Is(err, first) {
				t.Errorf("WaitWritable: %v, want the first error", err)
			}
			if err := ctx.Run(); !errors.Is(err, first) && !errors.Is(err, io.EOF) {
				t.Errorf("Run: %v, want the first error", err)
			}
		})
	}
}

func TestAnUnusableContextLatchesItsFirstRequestsError(t *testing.T) {
	ctx := &Context{}
	source := &DataSource{}
	source.SetContext(ctx)
	source.Offer("text/plain")
	if pending, err := ctx.Flush(); pending || !errors.Is(err, ErrContextConnNil) {
		t.Errorf("Flush: pending %v, %v, want %v", pending, err, ErrContextConnNil)
	}
}

type doneCounter int

func (n *doneCounter) HandleCallbackDone(CallbackDoneEvent) { *n++ }

// What the compositor sent before the failure is dispatched, then the reads
// fail with the request's error instead of waiting on a compositor that will
// not hear from this client again.
func TestReadsDispatchWhatIsLeftAndThenFailWithTheRequestsError(t *testing.T) {
	ctx, peer := newSocketContext(t)
	var done doneCounter
	cb := ctx.newDisplay().Sync()
	cb.AddDoneHandler(&done)
	event := binary.NativeEndian.AppendUint32(nil, uint32(cb.Id()))
	event = binary.NativeEndian.AppendUint32(event, 12<<16)
	event = binary.NativeEndian.AppendUint32(event, 0)
	if _, err := syscall.Write(peer, append(event, event...)); err != nil {
		t.Fatal(err)
	}
	ctx.SendRequest(NewSurface(ctx), 2, 3.5)
	failure := ctx.Err()
	if err := ctx.WaitReadable(); err != nil {
		t.Fatalf("WaitReadable with events left: %v", err)
	}
	if read, err := ctx.ReadReady(); !read || err != nil {
		t.Fatalf("ReadReady with events left: %v, %v", read, err)
	}
	for range 2 {
		if err := ctx.Run(); err != nil {
			t.Fatalf("Run with events left: %v", err)
		}
	}
	if done != 2 {
		t.Errorf("%d events dispatched, want 2", done)
	}
	for name, read := range map[string]func() error{
		"Run":          ctx.Run,
		"RunTill":      func() error { return ctx.RunTill(NewCallback(ctx)) },
		"WaitReadable": ctx.WaitReadable,
		"ReadReady":    func() error { _, err := ctx.ReadReady(); return err },
	} {
		if err := read(); !errors.Is(err, failure) {
			t.Errorf("%s with nothing left: %v, want %v", name, err, failure)
		}
	}
}

func TestAFailedRequestWakesAWaitOnAnotherGoroutine(t *testing.T) {
	for name, c := range map[string]struct {
		prepare func(*testing.T, *Context)
		wait    func(*Context) error
	}{
		"Run":          {wait: (*Context).Run},
		"WaitReadable": {wait: (*Context).WaitReadable},
		"WaitWritable": {prepare: fillSocket, wait: (*Context).WaitWritable},
		"Run under a deadline that is set again": {wait: func(ctx *Context) error {
			for {
				if err := ctx.SetReadDeadline(time.Now().Add(wakeTimeout)); err != nil {
					return err
				}
				if err := ctx.Run(); !errors.Is(err, ErrContextRunTimeout) {
					return err
				}
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, _ := newSocketContext(t)
			surface := NewSurface(ctx)
			ctx.forgetUnsent(surface.Id())
			if c.prepare != nil {
				c.prepare(t, ctx)
			}
			woke := make(chan error, 1)
			go func() { woke <- c.wait(ctx) }()
			select {
			case err := <-woke:
				t.Fatalf("the wait ended before anything failed: %v", err)
			case <-time.After(20 * time.Millisecond):
			}
			ctx.SendRequest(surface, 2, 3.5)
			select {
			case err := <-woke:
				if !errors.Is(err, ctx.Err()) {
					t.Errorf("the wait ended with %v, want %v", err, ctx.Err())
				}
			case <-time.After(wakeTimeout):
				t.Fatal("the wait slept through the failure")
			}
		})
	}
}

func TestClipStringEndsTheLongestStringOnAWholeCharacter(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"short", "title", "title"},
		{"the longest", strings.Repeat("a", MaxString), strings.Repeat("a", MaxString)},
		{"one past", strings.Repeat("a", MaxString+1), strings.Repeat("a", MaxString)},
		{"a character over the end", strings.Repeat("a", MaxString-1) + "é", strings.Repeat("a", MaxString-1)},
	} {
		if got := ClipString(tc.in); got != tc.want {
			t.Errorf("%s: %d bytes, want %d", tc.name, len(got), len(tc.want))
		}
	}
}

func TestCheckStringsCountsEveryStringOfTheRequest(t *testing.T) {
	half := strings.Repeat("a", MaxString/2)
	if err := CheckStrings(half, half); err != nil {
		t.Errorf("%d bytes in two strings: %v", MaxString, err)
	}
	if err := CheckStrings(half, half, "a"); err == nil {
		t.Errorf("%d bytes in three strings were accepted", MaxString+1)
	}
}

package wl

import (
	"encoding/binary"
	"errors"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/lib/testbuild"
)

func BenchmarkRunPointerMotion(b *testing.B) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		b.Fatal(err)
	}
	ctx, sock := socketContext(b, fds)
	p := NewPointer(ctx)
	const batch = 64
	msg := make([]byte, 20)
	binary.NativeEndian.PutUint32(msg[0:], uint32(p.Id()))
	binary.NativeEndian.PutUint32(msg[4:], uint32(len(msg))<<16|2)
	flush := make([]byte, 0, batch*len(msg))
	for range batch {
		flush = append(flush, msg...)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i += batch {
		if _, err := syscall.Write(sock, flush); err != nil {
			b.Fatal(err)
		}
		for range batch {
			if err := ctx.Run(); err != nil {
				b.Fatal(err)
			}
		}
	}
}

type targetRecorder []string

func (r *targetRecorder) HandleDataSourceTarget(ev DataSourceTargetEvent) {
	*r = append(*r, ev.MimeType)
}

func TestEventLargerThanTheReadBuffer(t *testing.T) {
	ctx, sock := newSocketContext(t)
	src := NewDataSource(ctx)
	var got targetRecorder
	src.AddTargetHandler(&got)
	mime := strings.Repeat("m", 3*inBufferSize)
	msg := dataSourceSend(src.Id(), mime)
	binary.NativeEndian.PutUint32(msg[4:], uint32(len(msg))<<16)
	short := dataSourceSend(src.Id(), "text/plain")
	binary.NativeEndian.PutUint32(short[4:], uint32(len(short))<<16)
	written := make(chan error, 1)
	go func() {
		_, err := syscall.Write(sock, append(msg, short...))
		written <- err
	}()
	for range 2 {
		if err := ctx.Run(); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-written; err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != mime || got[1] != "text/plain" {
		t.Fatalf("target events %d long, want the %d-byte mime type then text/plain", len(got), len(mime))
	}
}

func TestSizeBelowTheHeaderIsAnError(t *testing.T) {
	ctx, sock := newSocketContext(t)
	msg := make([]byte, 8)
	binary.NativeEndian.PutUint32(msg[0:], 1)
	binary.NativeEndian.PutUint32(msg[4:], 4<<16)
	if _, err := syscall.Write(sock, msg); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Run(); !errors.Is(err, ErrInvalidMsgSize) {
		t.Fatalf("run of a 4-byte message: %v, want %v", err, ErrInvalidMsgSize)
	}
}

func TestAReadDeadlineWakesARunWithoutLosingAPartEvent(t *testing.T) {
	ctx, sock := newSocketContext(t)
	src := NewDataSource(ctx)
	var got targetRecorder
	src.AddTargetHandler(&got)
	msg := make([]byte, 8+4+4)
	binary.NativeEndian.PutUint32(msg[0:], uint32(src.Id()))
	binary.NativeEndian.PutUint32(msg[4:], uint32(len(msg))<<16)
	binary.NativeEndian.PutUint32(msg[8:], 2)
	copy(msg[12:], "a\x00")
	if _, err := syscall.Write(sock, msg[:10]); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetReadDeadline(time.Now().Add(10 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Run(); !errors.Is(err, ErrContextRunTimeout) {
		t.Fatalf("Run past the deadline: %v", err)
	}
	if err := ctx.SetReadDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, err := syscall.Write(sock, msg[10:]); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Run(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "a" {
		t.Errorf("events %q after the deadline split one", got)
	}
}

func TestASetDeadlineReachesARunAlreadyParked(t *testing.T) {
	ctx, _ := newSocketContext(t)
	done := make(chan error, 1)
	go func() { done <- ctx.Run() }()
	time.Sleep(5 * time.Millisecond)
	if err := ctx.SetReadDeadline(time.Now()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrContextRunTimeout) {
			t.Errorf("Run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a parked Run never woke")
	}
}

// A loop parked until its next frame wakes on the read deadline every
// frame; that wake allocates nothing.
func TestADeadlineWakeAllocatesNothing(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector's instrumentation allocates")
	}
	ctx, _ := newSocketContext(t)
	wake := func() {
		if err := ctx.SetReadDeadline(time.Now().Add(time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		if err := ctx.Run(); !errors.Is(err, ErrContextRunTimeout) {
			t.Fatalf("Run past the deadline: %v", err)
		}
	}
	wake()
	if n := testbuild.AllocsPerRun(20, wake); n != 0 {
		t.Errorf("a deadline wake allocates %v times, want none", n)
	}
}

// A wait that starts after an event arrived returns at once, even when
// Go's poller already took the socket's edge for it before the wait: the
// poller reports a socket once per arrival, and a wait that only listens
// for the next one sleeps through what is already in.
func TestWaitingForEventsSeesOneThatArrivedBeforeTheWait(t *testing.T) {
	ctx, sock := newSocketContext(t)
	if ready, err := ctx.ReadReady(); err != nil || ready {
		t.Fatalf("an empty socket read ready %v (%v)", ready, err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(); _ = w.Close() })
	read := make(chan error, 1)
	go readOnePipeByte(r, read)
	waittest.Until(t, func() bool { return parkedInThePoller("wl.readOnePipeByte(") }, "the pipe's reader parked in the poller")
	if _, err := syscall.Write(sock, []byte{0}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte{0}); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, read, "the poller to wake the pipe's reader"); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- ctx.WaitReadable() }()
	if err := waittest.For(t, waited, "the wait for the event already in the socket"); err != nil {
		t.Fatal(err)
	}
}

// readOnePipeByte reads one byte of r, which Go's poller wakes it for
// once the pipe is written, and sends the read's error.
func readOnePipeByte(r *os.File, read chan<- error) {
	_, err := r.Read(make([]byte, 1))
	read <- err
}

// parkedInThePoller reports whether a goroutine running fn waits in Go's
// poller for its descriptor.
func parkedInThePoller(fn string) bool {
	buf := make([]byte, 1<<16)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	for g := range strings.SplitSeq(string(buf), "\n\n") {
		if strings.Contains(g, "[IO wait") && strings.Contains(g, fn) {
			return true
		}
	}
	return false
}

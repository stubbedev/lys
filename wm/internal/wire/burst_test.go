package wire

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/testbuild"
)

func requireAtRest(t testing.TB, when string, c *Conn) {
	t.Helper()
	if len(c.in) != initialBuffer || cap(c.out) != initialBuffer || len(c.fdsIn.buf) != initialFDsIn {
		t.Errorf("%s the connection holds %d bytes in, %d out and a queue of %d fds, want %d, %d and %d",
			when, len(c.in), cap(c.out), len(c.fdsIn.buf), initialBuffer, initialBuffer, initialFDsIn)
	}
}

func drain(t testing.TB, c *Conn, each func(*Message)) {
	t.Helper()
	for {
		m, err := c.Next()
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if m == nil {
			return
		}
		each(m)
		finish(t, m)
	}
}

func fill(t testing.TB, c *Conn) {
	t.Helper()
	if err := c.Fill(); err != nil {
		t.Fatalf("Fill: %v", err)
	}
}

func TestANewConnectionIsSmall(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const budget = 2*initialBuffer + 2560
	var c *Conn
	if got := testbuild.Allocated(func() { c = NewConn(-1) }).Bytes; got > budget {
		t.Errorf("a connection allocates %d bytes, want at most %d", got, budget)
	}
	requireAtRest(t, "when new", c)
}

func TestABurstEachWayLeavesNothingBehind(t *testing.T) {
	a, b := pair(t)
	payload := bytes.Repeat([]byte{0xcd}, maxMessageSize-headerSize-4)
	fd := pipe(t)
	for _, way := range []struct{ from, to *Conn }{{a, b}, {b, a}} {
		send(t, way.from, 1, 0, func(e *Encoder) {
			e.Array(payload)
			for range maxFDsOut {
				e.FD(fd)
			}
		})
		m := receive(t, way.to)
		if len(way.to.in) != bufferSize || len(way.to.fdsIn.buf) != maxFDsIn {
			t.Errorf("the burst came through %d bytes and a queue of %d fds, want the full %d and %d", len(way.to.in), len(way.to.fdsIn.buf), bufferSize, maxFDsIn)
		}
		if !bytes.Equal(m.Array(), payload) {
			t.Error("the burst arrived corrupted")
		}
		for range maxFDsOut {
			_ = unix.Close(m.FD())
		}
		finish(t, m)
		drain(t, way.to, func(*Message) { t.Error("a message nobody sent") })
	}
	requireAtRest(t, "after a burst each way", a)
	requireAtRest(t, "after a burst each way", b)
}

func TestBurstsAllocateNothingOnceWarm(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	a, b := pair(t)
	payload := make([]byte, 5*initialBuffer)
	fd := pipe(t)
	burst := func() {
		send(t, a, 1, 0, func(e *Encoder) {
			e.Array(payload)
			for range 2 * initialFDsIn {
				e.FD(fd)
			}
		})
		fill(t, b)
		m, err := b.Next()
		if err != nil || m == nil {
			t.Fatalf("Next: %v, %v", m, err)
		}
		for range 2 * initialFDsIn {
			_ = unix.Close(m.FD())
		}
		m.Skip()
		finish(t, m)
		if m, err := b.Next(); m != nil || err != nil {
			t.Fatalf("Next after the burst: %v, %v", m, err)
		}
	}
	if got := testbuild.SteadyMallocs(burst); got != 0 {
		t.Errorf("a repeated burst allocates %d times, want 0", got)
	}
}

func TestAnyMessageSizeSplitAnywhereArrivesWhole(t *testing.T) {
	rng := rand.New(rand.NewPCG(1041, 1))
	size := func() int {
		switch rng.IntN(4) {
		case 0:
			return rng.IntN(maxMessageSize - headerSize - 3)
		case 1:
			return initialBuffer - headerSize - 8 + rng.IntN(16)
		default:
			return rng.IntN(200)
		}
	}
	a, b := pair(t)
	var stream []byte
	var want [][]byte
	for i := range 300 {
		payload := bytes.Repeat([]byte{byte(i)}, size())
		want = append(want, payload)
		padded := append(bytes.Clone(payload), make([]byte, pad(len(payload))-len(payload))...)
		stream = append(stream, raw(1, Opcode(i), u32(uint32(len(payload))), padded)...)
	}
	next := 0
	for len(stream) > 0 {
		n := min(len(stream), 1+rng.IntN(3*initialBuffer))
		if rng.IntN(3) == 0 {
			n = min(len(stream), 1+rng.IntN(headerSize+2))
		}
		rawWrite(t, a, stream[:n])
		stream = stream[n:]
		fill(t, b)
		drain(t, b, func(m *Message) {
			if got := m.Array(); int(m.Opcode) != next || !bytes.Equal(got, want[next]) {
				t.Fatalf("message %d arrived as %d with %d bytes, want %d", next, m.Opcode, len(got), len(want[next]))
			}
			next++
		})
		if unread := b.w - b.r; len(b.in) != initialBuffer && unread <= initialBuffer || len(b.in) > bufferSize {
			t.Fatalf("%d unread bytes keep a buffer of %d", unread, len(b.in))
		}
	}
	if next != len(want) {
		t.Errorf("%d messages arrived, want %d", next, len(want))
	}
	requireAtRest(t, "after the stream", b)
}

func TestOutputAPeerReadsLateArrivesInOrder(t *testing.T) {
	rng := rand.New(rand.NewPCG(1041, 2))
	a, b := pair(t)
	if err := unix.SetsockoptInt(a.FD(), unix.SOL_SOCKET, unix.SO_SNDBUF, initialBuffer); err != nil {
		t.Fatal(err)
	}
	const messages = 400
	sizes := make([]int, messages)
	got := 0
	read := func() {
		fill(t, b)
		drain(t, b, func(m *Message) {
			if payload := m.Array(); int(m.Opcode) != got || !bytes.Equal(payload, bytes.Repeat([]byte{byte(got)}, sizes[got])) {
				t.Fatalf("message %d arrived as %d with %d bytes, want %d", got, m.Opcode, len(payload), sizes[got])
			}
			got++
		})
	}
	flush := func() bool {
		err := a.Flush()
		if err != nil && !errors.Is(err, ErrWouldBlock) {
			t.Fatalf("Flush: %v", err)
		}
		if len(a.out) <= initialBuffer && cap(a.out) != initialBuffer {
			t.Fatalf("%d pending bytes keep a buffer of %d", len(a.out), cap(a.out))
		}
		return err == nil
	}
	for i := range sizes {
		sizes[i] = rng.IntN(3 * initialBuffer)
		e := a.Begin(1, Opcode(i))
		e.Array(bytes.Repeat([]byte{byte(i)}, sizes[i]))
		if err := e.End(); err != nil {
			t.Fatalf("End %d: %v", i, err)
		}
		for flush(); len(a.out) > bufferSize/4; flush() {
			read()
		}
	}
	for !flush() {
		read()
	}
	read()
	if got != messages {
		t.Errorf("%d messages arrived, want %d", got, messages)
	}
	requireAtRest(t, "once all was read", a)
}

func TestTheFDQueueTakesItsLimitAndNoMore(t *testing.T) {
	a, b := pair(t)
	fd := pipe(t)
	sendFDs := func(n int) {
		for n > 0 {
			batch := min(n, maxFDsOut)
			send(t, a, 1, 0, func(e *Encoder) {
				for range batch {
					e.FD(fd)
				}
			})
			n -= batch
		}
	}
	sendFDs(maxFDsIn)
	fill(t, b)
	if b.fdsIn.n != maxFDsIn {
		t.Fatalf("%d fds are queued, want %d", b.fdsIn.n, maxFDsIn)
	}
	sendFDs(1)
	if err := b.Fill(); !errors.Is(err, ErrTooManyFDs) {
		t.Fatalf("Fill = %v with one fd past the limit, want ErrTooManyFDs", err)
	}
	last, _ := b.fdsIn.peek(maxFDsIn - 1)
	queued := fdtest.WatchFD(t, last)
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if queued.Open(t) {
		t.Error("closing the connection left an fd of the flood open")
	}
}

func TestTheFDQueueKeepsItsOrderAsItGrowsAndRests(t *testing.T) {
	rng := rand.New(rand.NewPCG(1041, 3))
	q := newFDQueue()
	pushed, dropped := 0, 0
	for range 2000 {
		for range rng.IntN(maxFDsIn) {
			full := q.n == maxFDsIn
			if q.push(pushed) == full {
				t.Fatalf("pushing to a queue of %d fds: taken %t", q.n, !full)
			}
			if !full {
				pushed++
			}
		}
		take := rng.IntN(q.n + 1)
		if rng.IntN(5) == 0 {
			take = q.n
		}
		for i := range take {
			if fd, ok := q.peek(i); !ok || fd != dropped+i {
				t.Fatalf("fd %d of the queue is %d (%t), want %d", i, fd, ok, dropped+i)
			}
		}
		q.drop(take)
		dropped += take
		if q.n == 0 && len(q.buf) != initialFDsIn {
			t.Fatalf("an empty queue holds room for %d fds", len(q.buf))
		}
	}
}

func TestFeedingARestoredConnectionLeavesItAtRest(t *testing.T) {
	c := NewConn(-1)
	const messages = 5000
	var stream []byte
	for i := range messages {
		stream = append(stream, raw(1, 0, u32(uint32(i)))...)
	}
	fds := make([]int, 2*maxFDsIn)
	for i := range fds {
		fds[i] = i
	}
	if err := c.Feed(stream, fds); err != nil {
		t.Fatal(err)
	}
	got := 0
	drain(t, c, func(m *Message) {
		if v := m.Uint(); v != uint32(got) {
			t.Fatalf("message %d carries %d", got, v)
		}
		if got < len(fds) {
			if fd := m.FD(); fd != got {
				t.Fatalf("message %d takes fd %d", got, fd)
			}
		}
		got++
	})
	if got != messages {
		t.Errorf("%d messages were fed, want %d", got, messages)
	}
	requireAtRest(t, "after the restored stream", c)
}

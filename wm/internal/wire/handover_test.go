package wire

import (
	"encoding/binary"
	"errors"
	"testing"

	"golang.org/x/sys/unix"
)

func queueFDEvents(t *testing.T, c *Conn, counts ...int) []uint64 {
	t.Helper()
	var inodes []uint64
	for i, n := range counts {
		e := c.Begin(ObjectID(i+1), 0)
		for range n {
			fd := pipe(t)
			inodes = append(inodes, inode(t, fd))
			e.FD(fd)
		}
		if err := e.End(); err != nil {
			t.Fatalf("End %d: %v", i, err)
		}
	}
	return inodes
}

func readFDEvents(t *testing.T, c *Conn, want []uint64, counts ...int) {
	t.Helper()
	for i, n := range counts {
		m, err := c.Next()
		if err != nil || m == nil {
			t.Fatalf("event %d: %v, %v", i, m, err)
		}
		if m.ID != ObjectID(i+1) {
			t.Fatalf("event %d is of object %d", i, m.ID)
		}
		for k := range n {
			fd := m.FD()
			if got := inode(t, fd); got != want[0] {
				t.Fatalf("event %d: fd %d is another event's", i, k)
			}
			want = want[1:]
			_ = unix.Close(fd)
		}
		finish(t, m)
	}
	if m, err := c.Next(); m != nil || err != nil {
		t.Fatalf("after the last event: %v, %v", m, err)
	}
	if left := c.fdsIn.n; left != 0 {
		t.Fatalf("%d fds left that no event names", left)
	}
}

func keepAll(fds ...int) func(ObjectID, Opcode) (bool, int) {
	return func(id ObjectID, _ Opcode) (bool, int) { return true, fds[id-1] }
}

func repeated(n, count int) []int {
	counts := make([]int, count)
	for i := range counts {
		counts[i] = n
	}
	return counts
}

func TestEventsHeldOverAHandoverArriveWithTheirFDs(t *testing.T) {
	for name, counts := range map[string][]int{
		"one batch":                   repeated(1, maxFDsOut),
		"one more than a batch":       repeated(1, maxFDsOut+1),
		"several batches":             repeated(1, 3*maxFDsOut+5),
		"events that fill a batch":    repeated(maxFDsOut, 4),
		"fds only at the end":         {0, 0, 0, maxFDsOut, maxFDsOut, 1},
		"batches that split an event": {maxFDsOut - 1, 5, maxFDsOut, 0, 3},
	} {
		t.Run(name, func(t *testing.T) {
			a, b := pair(t)
			a.Mute()
			want := queueFDEvents(t, a, counts...)
			if err := a.Unmute(keepAll(counts...), nil, nil); err != nil {
				t.Fatalf("Unmute: %v", err)
			}
			if err := a.Flush(); err != nil {
				t.Fatalf("Flush: %v", err)
			}
			if err := b.Fill(); err != nil {
				t.Fatalf("Fill: %v", err)
			}
			readFDEvents(t, b, want, counts...)
		})
	}
}

func TestAnFDEventAfterAHandoverFollowsTheHeldOnes(t *testing.T) {
	a, b := pair(t)
	a.Mute()
	counts := repeated(1, maxFDsOut+1)
	want := queueFDEvents(t, a, counts...)
	if err := a.Unmute(keepAll(counts...), nil, nil); err != nil {
		t.Fatalf("Unmute: %v", err)
	}
	fd := pipe(t)
	e := a.Begin(ObjectID(len(counts)+1), 0)
	e.FD(fd)
	if err := e.End(); err != nil {
		t.Fatalf("End: %v", err)
	}
	if err := a.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if err := b.Fill(); err != nil {
		t.Fatalf("Fill: %v", err)
	}
	readFDEvents(t, b, append(want, inode(t, fd)), append(counts, 1)...)
}

func TestHeldFDsWaitForAPeerThatDoesNotRead(t *testing.T) {
	a, b := pair(t)
	filler := make([]byte, 1<<10)
	filled := 0
	for {
		n, err := unix.SendmsgN(a.fd, filler, nil, nil, unix.MSG_DONTWAIT)
		if errors.Is(err, unix.EAGAIN) {
			break
		}
		if err != nil {
			t.Fatalf("fill the socket: %v", err)
		}
		filled += n
	}
	a.Mute()
	counts := repeated(1, 2*maxFDsOut+1)
	want := queueFDEvents(t, a, counts...)
	if err := a.Unmute(keepAll(counts...), nil, nil); err != nil {
		t.Fatalf("Unmute: %v", err)
	}
	if err := a.Flush(); !errors.Is(err, ErrWouldBlock) {
		t.Fatalf("Flush = %v, want ErrWouldBlock", err)
	}
	if len(a.fdsOut) != len(counts) {
		t.Fatalf("%d fds held after a flush that sent nothing, want %d", len(a.fdsOut), len(counts))
	}
	for filled > 0 {
		n, err := unix.Read(b.fd, filler[:min(len(filler), filled)])
		if err != nil {
			t.Fatalf("drain the socket: %v", err)
		}
		filled -= n
	}
	if err := a.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if err := b.Fill(); err != nil {
		t.Fatalf("Fill: %v", err)
	}
	readFDEvents(t, b, want, counts...)
}

func TestAMutedConnectionRefusesAnEventOfMoreFDsThanOneBatch(t *testing.T) {
	c := NewRecorder()
	fd := pipe(t)
	e := c.Begin(1, 0)
	for range maxFDsOut + 1 {
		e.FD(fd)
	}
	if err := e.End(); !errors.Is(err, ErrTooManyFDs) {
		t.Fatalf("End = %v, want ErrTooManyFDs", err)
	}
	if out, fds := c.Recorded(); len(out) != 0 || len(fds) != 0 {
		t.Fatalf("refused event left %d bytes and %d fds", len(out), len(fds))
	}
}

func TestArgWalkResolvesAnUntypedNewIDToTheInterfaceItsRequestNames(t *testing.T) {
	data := make([]byte, headerSize)
	data = binary.NativeEndian.AppendUint32(data, 7)
	data = binary.NativeEndian.AppendUint32(data, uint32(len("wl_seat")+1))
	data = append(data, "wl_seat\x00"...)
	data = binary.NativeEndian.AppendUint32(data, 9)
	data = binary.NativeEndian.AppendUint32(data, 42)
	args := []Arg{{Name: "name", Type: ArgUint}, {Name: "id", Type: ArgNewID}}
	type seen struct {
		arg Arg
		id  ObjectID
	}
	var got []seen
	if err := ArgWalk(data, args, func(a Arg, off int) { got = append(got, seen{a, ObjectAt(data, off)}) }); err != nil {
		t.Fatal(err)
	}
	want := []seen{{Arg{Name: "name", Type: ArgUint}, 7}, {Arg{Name: "id", Type: ArgNewID, Interface: "wl_seat"}, 42}}
	if len(got) != len(want) {
		t.Fatalf("walked %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("argument %d walked as %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestArgWalkKeepsATypedNewIDsOwnInterface(t *testing.T) {
	data := binary.NativeEndian.AppendUint32(make([]byte, headerSize), 5)
	var got []Arg
	if err := ArgWalk(data, []Arg{{Name: "id", Type: ArgNewID, Interface: "wl_surface"}}, func(a Arg, _ int) { got = append(got, a) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Interface != "wl_surface" {
		t.Fatalf("walked %+v, want one new_id of wl_surface", got)
	}
}

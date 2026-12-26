package peergone_test

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/peergone"
)

func left(t *testing.T, kind int, unread bool) int {
	t.Helper()
	pair, err := unix.Socketpair(unix.AF_UNIX, kind|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(pair[0]) })
	if unread {
		if err := unix.Send(pair[0], []byte("unread"), 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := unix.Close(pair[1]); err != nil {
		t.Fatal(err)
	}
	return pair[0]
}

func TestAPeerThatClosedItsEndIsGone(t *testing.T) {
	write := func(fd int) error { return unix.Send(fd, []byte("late"), unix.MSG_NOSIGNAL) }
	read := func(fd int) error {
		_, err := unix.Read(fd, make([]byte, 1))
		return err
	}
	for name, c := range map[string]struct {
		kind   int
		unread bool
		use    func(int) error
		want   error
	}{
		"a write":                               {unix.SOCK_STREAM, false, write, unix.EPIPE},
		"a read after it left something unread": {unix.SOCK_STREAM, true, read, unix.ECONNRESET},
		"a message":                             {unix.SOCK_SEQPACKET, false, write, unix.EPIPE},
		"a message after it left something unread": {unix.SOCK_SEQPACKET, true, write, unix.ECONNRESET},
	} {
		t.Run(name, func(t *testing.T) {
			err := c.use(left(t, c.kind, c.unread))
			if !errors.Is(err, c.want) {
				t.Fatalf("the socket failed with %v, want %v", err, c.want)
			}
			if !peergone.Is(err) || !peergone.Is(fmt.Errorf("answer: %w", os.NewSyscallError("sendmsg", err))) {
				t.Errorf("%v, bare or wrapped, is not a peer that is gone", err)
			}
		})
	}
}

func TestAnyOtherFailureIsNotAPeerThatIsGone(t *testing.T) {
	for _, err := range []error{nil, io.EOF, net.ErrClosed, unix.EBADF, unix.EAGAIN, unix.ENOTCONN, os.ErrDeadlineExceeded, errors.New("broken pipe")} {
		if peergone.Is(err) {
			t.Errorf("%v is taken for a peer that is gone", err)
		}
	}
}

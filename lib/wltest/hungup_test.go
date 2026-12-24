package wltest

import (
	"net"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func socketPair(t *testing.T) (server, client *net.UnixConn) {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	conns := make([]*net.UnixConn, len(fds))
	for i, fd := range fds {
		f := os.NewFile(uintptr(fd), "socketpair")
		conn, err := net.FileConn(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		conns[i] = conn.(*net.UnixConn)
	}
	return conns[0], conns[1]
}

func TestAWriteToAClientThatIsGoneIsAHangUp(t *testing.T) {
	for name, leave := range map[string]func(server, client *net.UnixConn) error{
		"it read everything": func(_, client *net.UnixConn) error { return client.Close() },
		"it left something unread": func(server, client *net.UnixConn) error {
			if _, err := server.Write([]byte("unread")); err != nil {
				return err
			}
			return client.Close()
		},
		"this side closed": func(server, _ *net.UnixConn) error { return server.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			server, client := socketPair(t)
			if err := leave(server, client); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if _, err := server.Write([]byte("event")); err == nil || !HungUp(err) {
					t.Errorf("writing to it: %v, want a hang-up", err)
				}
			}
		})
	}
}

func TestAnotherWriteErrorIsNoHangUp(t *testing.T) {
	for _, err := range []error{nil, unix.EAGAIN, unix.EBADF, os.ErrDeadlineExceeded} {
		if HungUp(err) {
			t.Errorf("%v counts as a hang-up", err)
		}
	}
}

package helper

import (
	"bytes"
	"errors"
	"log/slog"
	"net"
	"os/exec"
	"strings"
	"testing"
)

func TestAnAbortedSocketStillTellsWhyItDidNotClose(t *testing.T) {
	for name, tc := range map[string]struct {
		before func(net.Conn) error
		want   error
	}{
		"open":           {func(net.Conn) error { return nil }, nil},
		"closed already": {net.Conn.Close, net.ErrClosed},
	} {
		t.Run(name, func(t *testing.T) {
			listener, err := net.Listen("unix", "")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = listener.Close() }()
			conn, err := net.Dial("unix", listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			if err := tc.before(conn); err != nil {
				t.Fatal(err)
			}
			l := newSocketLink(conn)
			l.abort()
			if err := l.finish(); !errors.Is(err, tc.want) {
				t.Errorf("finish = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAHelperThatCannotBeStoppedIsLogged(t *testing.T) {
	for name, tc := range map[string]struct {
		end    func(*exec.Cmd) error
		logged bool
	}{
		"ended by itself": {(*exec.Cmd).Wait, false},
		"out of reach":    {func(c *exec.Cmd) error { return c.Process.Release() }, true},
	} {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })
			cmd := exec.Command("true")
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if err := tc.end(cmd); err != nil {
				t.Fatal(err)
			}
			(&processLink{cmd: cmd, stdin: stdin}).abort()
			if got := strings.Contains(logs.String(), "stop it"); got != tc.logged {
				t.Errorf("logged %v, want %v: %s", got, tc.logged, logs.String())
			}
		})
	}
}

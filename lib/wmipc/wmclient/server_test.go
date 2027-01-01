package wmclient

import (
	"bufio"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

type peer struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

func (p *peer) read() string {
	line, err := p.r.ReadString('\n')
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(line, "\n")
}

func (p *peer) send(lines ...string) {
	if _, err := p.conn.Write([]byte(strings.Join(lines, "\n") + "\n")); err != nil {
		p.errorf("send %q: %v", lines, err)
	}
}

// errorf fails the test, unless it ended: its clients hang up then, whatever
// the server was doing for them.
func (p *peer) errorf(format string, args ...any) {
	p.t.Helper()
	if p.t.Context().Err() == nil {
		p.t.Errorf(format, args...)
	}
}

func listen(t *testing.T, serve func(*peer)) *Client {
	t.Helper()
	path := filepath.Join(sockdir.Dir(t), "wm.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				serve(&peer{t: t, conn: conn, r: bufio.NewReader(conn)})
			}()
		}
	}()
	return New(path)
}

func answering(t *testing.T, answers ...string) (*Client, func() []string) {
	t.Helper()
	var (
		mu       sync.Mutex
		requests []string
	)
	client := listen(t, func(p *peer) {
		request := p.read()
		mu.Lock()
		answer := answers[min(len(requests), len(answers)-1)]
		requests = append(requests, request)
		mu.Unlock()
		p.send(answer)
	})
	return client, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(requests)
	}
}

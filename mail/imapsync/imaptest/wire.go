package imaptest

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/mail/third_party/goimap/imapserver"
)

type Command struct {
	Conn int
	Line string
}

type command struct {
	tag  string
	name string
}

type segmentKind int

const (
	untagged segmentKind = iota
	prompt
	completion
	tagged
)

type segment struct {
	kind  segmentKind
	head  []byte
	line  []byte
	first bool
	final bool
}

type extension interface {
	rewrite(cmd command, final []byte) []byte
	respond(seg segment) ([]byte, error)
	session(imapserver.SessionIMAP4rev2) imapserver.SessionIMAP4rev2
}

type offer interface {
	connection() extension
}

type plain struct{}

func (plain) connection() extension { return plain{} }

func (plain) rewrite(_ command, final []byte) []byte { return final }

func (plain) respond(seg segment) ([]byte, error) { return seg.line, nil }

func (plain) session(s imapserver.SessionIMAP4rev2) imapserver.SessionIMAP4rev2 { return s }

const idleCmd = "IDLE"

var (
	crlf    = []byte("\r\n")
	doneCmd = []byte("DONE\r\n")
)

type serverConn struct {
	net.Conn
	s   *Server
	n   int
	ext extension

	mu       sync.Mutex
	turn     *sync.Cond
	in       []byte
	ready    []byte
	rbuf     []byte
	literal  int64
	cmd      *command
	running  bool
	prompted bool
	readErr  error
	closed   bool

	wmu      sync.Mutex
	partial  []byte
	wliteral int64
	head     []byte
}

func newServerConn(c net.Conn, s *Server, n int, ext extension) *serverConn {
	sc := &serverConn{Conn: c, s: s, n: n, ext: ext, rbuf: make([]byte, 4096)}
	sc.turn = sync.NewCond(&sc.mu)
	return sc
}

func (c *serverConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.ready) == 0 {
		if err := c.frame(); err != nil {
			c.s.gone(c)
			return 0, err
		}
	}
	n := copy(p, c.ready)
	c.ready = c.ready[n:]
	return n, nil
}

func (c *serverConn) frame() error {
	if c.closed {
		return net.ErrClosed
	}
	if c.literal > 0 && len(c.in) > 0 {
		n := min(c.literal, int64(len(c.in)))
		c.ready = append(c.ready, c.in[:n]...)
		c.in = c.in[n:]
		c.literal -= n
		return nil
	}
	if c.literal == 0 {
		if i := bytes.Index(c.in, crlf); i >= 0 {
			c.line(i + len(crlf))
			return nil
		}
	}
	if c.readErr != nil {
		return c.readErr
	}
	c.mu.Unlock()
	n, err := c.Conn.Read(c.rbuf)
	c.mu.Lock()
	c.in = append(c.in, c.rbuf[:n]...)
	c.readErr = err
	return nil
}

func (c *serverConn) line(n int) {
	line := c.in[:n]
	switch {
	case c.running && !c.prompted:
		c.turn.Wait()
		return
	case c.running:
		c.prompted = false
		if bytes.EqualFold(line, doneCmd) {
			c.s.wakes(c)
		}
		c.deliver(n, line)
		return
	case c.cmd == nil && n == len(crlf):
		c.deliver(n, line)
		return
	case c.cmd == nil:
		cmd := parseCommand(line)
		c.cmd = &cmd
		c.s.record(Command{Conn: c.n, Line: strings.TrimSuffix(strings.TrimPrefix(string(line), cmd.tag+" "), "\r\n")})
	}
	if size, ok := literalSize(line); ok {
		c.literal = size
		c.deliver(n, line)
		return
	}
	c.running = true
	if c.cmd.name == idleCmd {
		c.s.idles(c)
	}
	c.deliver(n, c.ext.rewrite(*c.cmd, line))
}

func (c *serverConn) deliver(consumed int, out []byte) {
	c.ready = append(c.ready, out...)
	c.in = c.in[consumed:]
}

func parseCommand(line []byte) command {
	fields := strings.Fields(string(line))
	if len(fields) < 2 {
		return command{tag: strings.Join(fields, " ")}
	}
	name := strings.ToUpper(fields[1])
	if name == "UID" && len(fields) > 2 {
		name += " " + strings.ToUpper(fields[2])
	}
	return command{tag: fields[0], name: name}
}

func literalSize(line []byte) (int64, bool) {
	body := bytes.TrimSuffix(line, crlf)
	if !bytes.HasSuffix(body, []byte("}")) {
		return 0, false
	}
	open := bytes.LastIndexByte(body, '{')
	if open < 0 {
		return 0, false
	}
	size, err := strconv.ParseInt(strings.TrimSuffix(string(body[open+1:len(body)-1]), "+"), 10, 64)
	if err != nil || size < 0 {
		return 0, false
	}
	return size, true
}

func (c *serverConn) Write(p []byte) (int, error) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	var out []byte
	for rest := p; len(rest) > 0; {
		if c.wliteral > 0 {
			n := min(c.wliteral, int64(len(rest)))
			out = append(out, rest[:n]...)
			rest = rest[n:]
			c.wliteral -= n
			continue
		}
		i := bytes.IndexByte(rest, '\n')
		if i < 0 {
			c.partial = append(c.partial, rest...)
			break
		}
		c.partial = append(c.partial, rest[:i+1]...)
		rest = rest[i+1:]
		seg, err := c.respond(c.partial)
		if err != nil {
			return 0, fmt.Errorf("answer on connection %d: %w", c.n, err)
		}
		out = append(out, seg...)
		c.partial = c.partial[:0]
	}
	if len(out) == 0 {
		return len(p), nil
	}
	if _, err := c.Conn.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *serverConn) respond(line []byte) ([]byte, error) {
	first := c.head == nil
	if first {
		c.head = bytes.Clone(line)
	}
	size, continues := literalSize(line)
	seg := segment{head: c.head, line: line, first: first, final: !continues}
	seg.kind = c.classify(c.head)
	out, err := c.ext.respond(seg)
	if err != nil {
		return nil, err
	}
	if continues {
		c.wliteral = size
		return out, nil
	}
	c.head = nil
	c.settle(seg.kind)
	return out, nil
}

func (c *serverConn) classify(head []byte) segmentKind {
	tag, _, _ := bytes.Cut(head, []byte(" "))
	switch {
	case bytes.Equal(tag, []byte("*")):
		return untagged
	case bytes.HasPrefix(head, []byte("+")):
		return prompt
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cmd != nil && string(tag) == c.cmd.tag {
		return completion
	}
	return tagged
}

func (c *serverConn) settle(kind segmentKind) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch kind {
	case prompt:
		c.prompted = true
	case completion:
		c.cmd, c.running, c.prompted, c.literal = nil, false, false, 0
	case untagged, tagged:
		return
	}
	c.turn.Broadcast()
}

func (c *serverConn) Close() error {
	c.mu.Lock()
	c.closed = true
	c.turn.Broadcast()
	c.mu.Unlock()
	c.s.gone(c)
	return c.Conn.Close()
}

var errNotServed = errors.New("the IMAP connection is not one the test server accepted")

func served(conn *imapserver.Conn) (*serverConn, error) {
	sc, ok := conn.NetConn().(*serverConn)
	if !ok {
		return nil, errNotServed
	}
	return sc, nil
}

package greeting

import (
	"bytes"
	"net"
	"strings"
	"sync"
)

const maxLine = 1024

type Conn struct {
	net.Conn
	mu   sync.Mutex
	line []byte
	done bool
}

func Watch(c net.Conn) *Conn { return &Conn{Conn: c} }

func (c *Conn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done {
		return n, err
	}
	read := p[:n]
	if at := bytes.IndexByte(read, '\n'); at >= 0 {
		read, c.done = read[:at], true
	}
	c.line = append(c.line, read[:min(len(read), maxLine-len(c.line))]...)
	c.done = c.done || len(c.line) >= maxLine
	return n, err
}

func (c *Conn) Text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.TrimRight(string(c.line), "\r")
}

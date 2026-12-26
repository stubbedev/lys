// Package x11 is a minimal X11 client for xkb.SetupX11: a connection to an X
// server over its Unix socket, authenticated from the Xauthority file, that
// carries requests with one reply each. It exists so that reading a keymap
// from an X server needs no C library and no X client library.
package x11

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/xdisplay"
)

const (
	replyError   = 0
	replyReply   = 1
	headerLen    = 32
	authProtocol = "MIT-MAGIC-COOKIE-1"
	familyLocal  = 256
	dialTimeout  = 5 * time.Second
	replyTimeout = 30 * time.Second
)

// Conn is a connection to an X server. Safe for concurrent use.
type Conn struct {
	mu   sync.Mutex
	conn net.Conn
	seq  uint16
}

// Error is an X protocol error.
type Error struct {
	Code        byte
	Sequence    uint16
	BadValue    uint32
	MinorOpcode uint16
	MajorOpcode byte
}

func (e *Error) Error() string {
	return fmt.Sprintf("x11: error %d on request %d.%d (value %#x)", e.Code, e.MajorOpcode, e.MinorOpcode, e.BadValue)
}

// Dial connects to a display such as ":0", or to $DISPLAY when display is
// empty. getenv reads DISPLAY, XAUTHORITY and HOME.
func Dial(display string, getenv func(string) string) (*Conn, error) {
	if display == "" {
		display = getenv(xdisplay.Env)
	}
	number, err := xdisplay.Parse(display)
	if err != nil {
		return nil, fmt.Errorf("x11: %w", err)
	}
	path := filepath.Join(xdisplay.SocketDir, number.SocketName())
	nc, err := net.DialTimeout("unix", path, dialTimeout)
	if err != nil {
		return nil, fmt.Errorf("x11: connect to %s: %w", display, err)
	}
	c := &Conn{conn: nc}
	if err := c.setup(strconv.Itoa(int(number)), getenv); err != nil {
		return nil, errors.Join(fmt.Errorf("x11: set up %s: %w", display, err), nc.Close())
	}
	return c, nil
}

// Close closes the connection.
func (c *Conn) Close() error {
	if err := c.conn.Close(); err != nil {
		return fmt.Errorf("x11: close: %w", err)
	}
	return nil
}

var errCutShort = errors.New("an entry is cut short")

func pad4(n int) int { return (4 - n%4) % 4 }

func (c *Conn) setup(display string, getenv func(string) string) error {
	name, data, cookieErr := authCookie(display, getenv)
	req := make([]byte, 12, 12+len(name)+pad4(len(name))+len(data)+pad4(len(data)))
	req[0] = 'l'
	binary.LittleEndian.PutUint16(req[2:], 11)
	binary.LittleEndian.PutUint16(req[6:], uint16(len(name))) //nolint:gosec // a fixed protocol name
	binary.LittleEndian.PutUint16(req[8:], uint16(len(data))) //nolint:gosec // a cookie from the file
	req = append(req, name...)
	req = append(req, make([]byte, pad4(len(name)))...)
	req = append(req, data...)
	req = append(req, make([]byte, pad4(len(data)))...)
	if err := c.conn.SetDeadline(time.Now().Add(dialTimeout)); err != nil {
		return fmt.Errorf("deadline: %w", err)
	}
	defer func() { _ = c.conn.SetDeadline(time.Time{}) }()
	if _, err := c.conn.Write(req); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	var head [8]byte
	if _, err := io.ReadFull(c.conn, head[:]); err != nil {
		return fmt.Errorf("read: %w", err)
	}
	rest := make([]byte, int(binary.LittleEndian.Uint16(head[6:]))*4)
	if _, err := io.ReadFull(c.conn, rest); err != nil {
		return fmt.Errorf("read: %w", err)
	}
	if head[0] != 1 {
		reason := rest
		if n := int(head[1]); n <= len(rest) {
			reason = rest[:n]
		}
		return errors.Join(fmt.Errorf("refused: %s", reason), cookieErr)
	}
	return nil
}

// authCookie is the cookie the authority file holds for display, none for a
// display it does not name. The server may let the user in without one, so why
// the file was not read matters only once it refuses.
func authCookie(display string, getenv func(string) string) (name string, data []byte, err error) {
	path := getenv("XAUTHORITY")
	if path == "" {
		home := getenv("HOME")
		if home == "" {
			return "", nil, nil
		}
		path = filepath.Join(home, ".Xauthority")
	}
	src, err := os.ReadFile(path) //nolint:gosec // the file X11 names for this purpose
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("the cookie of display %s: %w", display, err)
	}
	hostname, err := os.Hostname()
	if err != nil {
		return "", nil, fmt.Errorf("the cookie of display %s in %s: %w", display, path, err)
	}
	name, data, err = findCookie(src, display, hostname)
	if err != nil {
		return "", nil, fmt.Errorf("the cookie of display %s in %s: %w", display, path, err)
	}
	return name, data, nil
}

func findCookie(src []byte, display, hostname string) (string, []byte, error) {
	field := func() ([]byte, bool) {
		if len(src) < 2 {
			return nil, false
		}
		n := int(binary.BigEndian.Uint16(src))
		if len(src) < 2+n {
			return nil, false
		}
		out := src[2 : 2+n]
		src = src[2+n:]
		return out, true
	}
	for len(src) > 0 {
		if len(src) < 2 {
			return "", nil, errCutShort
		}
		family := binary.BigEndian.Uint16(src)
		src = src[2:]
		address, ok1 := field()
		number, ok2 := field()
		name, ok3 := field()
		data, ok4 := field()
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return "", nil, errCutShort
		}
		if string(name) != authProtocol || (len(number) > 0 && string(number) != display) {
			continue
		}
		if family == familyLocal && string(address) != hostname {
			continue
		}
		return string(name), data, nil
	}
	return "", nil, nil
}

// RoundTrip sends one request that has a reply and returns the reply. Events
// that arrive meanwhile are dropped.
func (c *Conn) RoundTrip(request []byte) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.conn.SetDeadline(time.Now().Add(replyTimeout)); err != nil {
		return nil, fmt.Errorf("x11: deadline: %w", err)
	}
	if _, err := c.conn.Write(request); err != nil {
		return nil, fmt.Errorf("x11: write request: %w", err)
	}
	c.seq++
	for {
		var head [headerLen]byte
		if _, err := io.ReadFull(c.conn, head[:]); err != nil {
			return nil, fmt.Errorf("x11: read reply: %w", err)
		}
		switch head[0] {
		case replyError:
			return nil, &Error{
				Code:        head[1],
				Sequence:    binary.LittleEndian.Uint16(head[2:]),
				BadValue:    binary.LittleEndian.Uint32(head[4:]),
				MinorOpcode: binary.LittleEndian.Uint16(head[8:]),
				MajorOpcode: head[10],
			}
		case replyReply:
			extra := int(binary.LittleEndian.Uint32(head[4:])) * 4
			reply := make([]byte, headerLen+extra)
			copy(reply, head[:])
			if _, err := io.ReadFull(c.conn, reply[headerLen:]); err != nil {
				return nil, fmt.Errorf("x11: read reply: %w", err)
			}
			return reply, nil
		}
	}
}

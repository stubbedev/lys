package launcheripc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/stubbedev/lys/desktop/ipcsock"
	"github.com/stubbedev/lys/lib/dbusx"
)

// ErrDisconnected is the shell closing the connection without a
// terminal frame.
var ErrDisconnected = errors.New("launcher session ended unexpectedly")

// Client is the CLI's connection to the launcher surface. The write
// half must stay open for the whole session: closing it half-closes
// the socket, and the shell reads that EOF as the client dying and
// tears the surface down.
type Client struct {
	conn     net.Conn
	reader   *bufio.Reader
	timeout  ipcsock.Timeout
	answered bool
	mu       sync.Mutex
}

// Open connects the launcher socket and sends the open frame. Its error is
// dbusx.ErrNotRunning while no shell listens on the socket.
func Open(options SessionOptions, replace bool) (*Client, error) {
	return open(ipcsock.Standard, options, replace)
}

func open(timeout ipcsock.Timeout, options SessionOptions, replace bool) (*Client, error) {
	path, err := SocketPath()
	if err != nil {
		return nil, err
	}
	conn, err := ipcsock.Dial(path)
	if err != nil {
		err = fmt.Errorf("cannot connect to lys-shell launcher socket at %s: %w", path, err)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
			err = dbusx.ErrNotRunning.Errorf("%v", err)
		}
		return nil, err
	}
	if err := timeout.ArmRead(conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("launcher socket I/O failed: %w", err)
	}
	c := &Client{conn: conn, reader: bufio.NewReaderSize(conn, 64*1024), timeout: timeout}
	if err := c.send(ClientFrame{Type: FrameOpen, Options: &options, Replace: replace}); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return c, nil
}

// SendRows sends one chunk of dmenu rows.
func (c *Client) SendRows(items []string) error {
	return c.send(ClientFrame{Type: FrameRows, Items: items})
}

// FinishRows signals stdin EOF. It does not close the write half.
func (c *Client) FinishRows() error { return c.send(ClientFrame{Type: FrameRowsDone}) }

func (c *Client) send(f ClientFrame) error {
	line, err := json.Marshal(f)
	if err != nil {
		return fmt.Errorf("launcher socket protocol error: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.timeout.ArmWrite(c.conn); err != nil {
		return fmt.Errorf("launcher socket I/O failed: %w", err)
	}
	if _, err := c.conn.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("launcher socket I/O failed: %w", err)
	}
	return nil
}

// NextFrame reads the next shell frame; EOF is ErrDisconnected.
// The shell owes its first frame at once, and the rest whenever the person acts.
func (c *Client) NextFrame() (ServerFrame, error) {
	line, err := c.reader.ReadString('\n')
	if errors.Is(err, io.EOF) && strings.TrimSpace(line) == "" {
		return ServerFrame{}, ErrDisconnected
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return ServerFrame{}, fmt.Errorf("launcher socket I/O failed: %w", err)
	}
	var f ServerFrame
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &f); err != nil {
		return ServerFrame{}, fmt.Errorf("launcher socket protocol error: %w", err)
	}
	if !c.answered {
		c.answered = true
		if err := c.conn.SetReadDeadline(time.Time{}); err != nil {
			return ServerFrame{}, fmt.Errorf("launcher socket I/O failed: %w", err)
		}
	}
	return f, nil
}

// Outcome is the frame that ends the session: the first that is not opened.
// The end of ctx closes the connection, which cancels the session.
func (c *Client) Outcome(ctx context.Context) (ServerFrame, error) {
	defer context.AfterFunc(ctx, func() { _ = c.Close() })()
	for {
		f, err := c.NextFrame()
		if ctx.Err() != nil {
			return ServerFrame{}, ctx.Err()
		}
		if err != nil || f.Type != FrameOpened {
			return f, err
		}
	}
}

// RunRow has the shell run the default action of the row called id, a
// rowid.ID, and returns once it is done. A row that asks for more opens the
// panel on it. Its error is ErrNotFound for a row that is not there,
// ErrUnavailable for one with nothing to run, ErrCancelled for one the user
// called off, ErrBusy while another session is open and ErrNotRunning
// without a shell, all of dbusx.
func RunRow(ctx context.Context, id string) error {
	client, err := Open(SessionOptions{Run: &id}, false)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	f, err := client.Outcome(ctx)
	if err != nil {
		return err
	}
	switch f.Type {
	case FrameResult:
		return nil
	case FrameCancelled:
		return dbusx.ErrCancelled
	case FrameBusy:
		return dbusx.ErrBusy.Errorf("another launcher session is open")
	case FrameNoRow:
		if why, ok := notRun[f.Reason]; ok {
			return why.refusal.Errorf("row %s: %s", id, why.text)
		}
	}
	return fmt.Errorf("launcher socket protocol error: frame %q %s to a session that runs a row", f.Type, f.Reason)
}

// Close closes the connection: the one EOF the shell should see.
func (c *Client) Close() error { return c.conn.Close() }

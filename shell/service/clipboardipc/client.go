package clipboardipc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Client asks the running shell.
type Client struct{ remote dbusx.Remote }

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client { return &Client{remote: dbusx.NewRemote(conn, Address)} }

func (c *Client) call(ctx context.Context, doing, method string, out []any, args ...any) error {
	if err := c.remote.Call(ctx, method, out, args...); err != nil {
		return fmt.Errorf("%s: %w", doing, err)
	}
	return nil
}

// Copy puts text on the clipboard.
func (c *Client) Copy(ctx context.Context, text string) error {
	return c.call(ctx, "copy to the clipboard", "Copy", nil, text)
}

// All is the limit that lists every entry.
const All uint32 = math.MaxUint32

// List is what the clipboard remembers, most recent first, at most limit
// entries of it.
func (c *Client) List(ctx context.Context, limit uint32) ([]Entry, error) {
	var entries []Entry
	if err := c.call(ctx, "list the clipboard history", "List", []any{&entries}, limit); err != nil {
		return nil, err
	}
	return entries, nil
}

// Newest is the most recent entries of kind, of any for "", at most limit
// of them, out of what list, a Client's List, answers.
func Newest(ctx context.Context, list func(ctx context.Context, limit uint32) ([]Entry, error), kind Kind, limit uint32) ([]Entry, error) {
	if kind == "" {
		return list(ctx, limit)
	}
	entries, err := list(ctx, All)
	if err != nil {
		return nil, err
	}
	entries = slices.DeleteFunc(entries, func(e Entry) bool { return e.Kind != kind })
	return entries[:min(len(entries), int(limit))], nil
}

// Read is the content of the entry with this id.
func (c *Client) Read(ctx context.Context, id string) ([]byte, error) {
	const doing = "read the clipboard entry"
	var fd dbus.UnixFD
	if err := c.call(ctx, doing, "Read", []any{&fd}, id); err != nil {
		return nil, err
	}
	if err := unix.SetNonblock(int(fd), true); err != nil {
		return nil, errors.Join(fmt.Errorf("%s: %w", doing, err), unix.Close(int(fd)))
	}
	content, err := dbusx.File(fd, "clipboard entry")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", doing, err)
	}
	defer func() { _ = content.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = content.SetReadDeadline(time.Unix(1, 0)) })
	defer stop()
	data, err := io.ReadAll(content)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		err = context.Cause(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", doing, err)
	}
	return data, nil
}

// CopyEntry puts the entry back on the clipboard, where it is once this
// returns.
func (c *Client) CopyEntry(ctx context.Context, id string) error {
	return c.call(ctx, "copy the clipboard entry", "CopyEntry", nil, id)
}

// Pin keeps the entry for good.
func (c *Client) Pin(ctx context.Context, id string) error {
	return c.call(ctx, "pin the clipboard entry", "Pin", nil, id)
}

// Unpin lets the entry make way for newer ones again.
func (c *Client) Unpin(ctx context.Context, id string) error {
	return c.call(ctx, "unpin the clipboard entry", "Unpin", nil, id)
}

// Remove forgets the entry, pinned or not.
func (c *Client) Remove(ctx context.Context, id string) error {
	return c.call(ctx, "remove the clipboard entry", "Remove", nil, id)
}

// Clear forgets every entry that is not pinned.
func (c *Client) Clear(ctx context.Context) error {
	return c.call(ctx, "clear the clipboard history", "Clear", nil)
}

// Count is how many entries the clipboard remembers.
func (c *Client) Count(ctx context.Context) (uint32, error) {
	n, err := dbusx.Read(ctx, c.remote, count)
	if err != nil {
		return 0, fmt.Errorf("count the clipboard history: %w", err)
	}
	return n, nil
}

// Follow has handle take the count now and after each change, and failed
// each reason that there is none to tell.
func (c *Client) Follow(ctx context.Context, handle func(uint32), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, count, handle, failed)
}

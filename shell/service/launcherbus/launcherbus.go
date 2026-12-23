// Package launcherbus is dev.stubbe.lys.Launcher1: the search and the
// history of the running shell's launcher, for another process (lys-mcp)
// that shows no launcher.
package launcherbus

import (
	"context"
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the launcher's interface.
const Interface = "dev.stubbe.lys.Launcher1"

// Address is where the shell serves the launcher.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.LauncherPath, Interface: Interface}

// Row is one row that a search found.
type Row struct {
	// ID names the row as rowid does, `<source>/<entry>`. It is empty for
	// a row that only answers the query, and Run finds only a row that its
	// source lists whatever is typed.
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Section  string `json:"section,omitempty"`
}

// Did is what running a row did.
type Did string

// What a row does. Closed is one that did its work and would have closed
// the launcher, Done one that would have left it open.
const (
	Closed Did = "closed"
	Copied Did = "copied"
	Typed  Did = "typed"
	Pasted Did = "pasted"
	Done   Did = "done"
)

// Result is what running a row came to, Message what the launcher says of
// it, empty for nothing.
type Result struct {
	Did     Did    `json:"action"`
	Message string `json:"message,omitempty"`
}

// Launcher is the shell's launcher.
type Launcher interface {
	// Search is what the launcher lists for query, at most limit rows of
	// it, but for the rows only the user is to see.
	Search(ctx context.Context, query string, limit uint32) ([]Row, error)
	// Run runs the default action of the row called id. It is
	// ErrInvalidArgs for what is no id, ErrNotFound for a row that is not
	// there, ErrCancelled for one the user called off and ErrUnavailable
	// for one that needs the launcher's window.
	Run(ctx context.Context, id string) (Result, error)
	// History is what was launched in the mode, the last first.
	History(ctx context.Context, mode string) ([]string, error)
	// ClearHistory forgets what was launched in every mode, and what the
	// search learned from it.
	ClearHistory(ctx context.Context) error
}

// Export serves launcher on conn until the returned func runs.
func Export(conn *dbus.Conn, launcher Launcher) (unexport func(), err error) {
	return dbusx.Export(conn, Address.Path, dbusx.Interface{Name: Address.Interface, Methods: methods{launcher}})
}

type methods struct{ launcher Launcher }

// Search is what the launcher lists for query, once every source has
// answered or its time is up, at most limit rows of it.
func (m methods) Search(query string, limit uint32) ([]Row, *dbus.Error) {
	ctx, cancel := dbusx.Answering()
	defer cancel()
	rows, err := m.launcher.Search(ctx, query, limit)
	return rows, dbusx.Refuse(err)
}

// Run runs the default action of the row called id.
func (m methods) Run(id string) (Result, *dbus.Error) {
	ctx, cancel := dbusx.Answering()
	defer cancel()
	result, err := m.launcher.Run(ctx, id)
	return result, dbusx.Refuse(err)
}

// History is what was launched in the mode, the last first.
func (m methods) History(mode string) ([]string, *dbus.Error) {
	if mode == "" {
		return nil, dbusx.InvalidArgs("no mode to tell the history of")
	}
	ctx, cancel := dbusx.Answering()
	defer cancel()
	entries, err := m.launcher.History(ctx, mode)
	return entries, dbusx.Refuse(err)
}

// ClearHistory forgets what was launched in every mode.
func (m methods) ClearHistory() *dbus.Error {
	ctx, cancel := dbusx.Answering()
	defer cancel()
	return dbusx.Refuse(m.launcher.ClearHistory(ctx))
}

// All is the limit that keeps every row.
const All uint32 = math.MaxUint32

// Client asks the running shell.
type Client struct{ remote dbusx.Remote }

var _ Launcher = (*Client)(nil)

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client { return &Client{remote: dbusx.NewRemote(conn, Address)} }

// Search implements Launcher.
func (c *Client) Search(ctx context.Context, query string, limit uint32) ([]Row, error) {
	rows, err := dbusx.Ask[[]Row](ctx, c.remote, "Search", query, limit)
	if err != nil {
		return nil, fmt.Errorf("search with the launcher: %w", err)
	}
	return rows, nil
}

// Run implements Launcher.
func (c *Client) Run(ctx context.Context, id string) (Result, error) {
	result, err := dbusx.Ask[Result](ctx, c.remote, "Run", id)
	if err != nil {
		return Result{}, fmt.Errorf("run the launcher row: %w", err)
	}
	return result, nil
}

// History implements Launcher.
func (c *Client) History(ctx context.Context, mode string) ([]string, error) {
	entries, err := dbusx.Ask[[]string](ctx, c.remote, "History", mode)
	if err != nil {
		return nil, fmt.Errorf("read the launcher history: %w", err)
	}
	return entries, nil
}

// ClearHistory implements Launcher.
func (c *Client) ClearHistory(ctx context.Context) error {
	if err := c.remote.Call(ctx, "ClearHistory", nil); err != nil {
		return fmt.Errorf("clear the launcher history: %w", err)
	}
	return nil
}

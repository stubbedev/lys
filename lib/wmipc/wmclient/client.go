// Package wmclient is the client of lys-wm's IPC socket: a method per
// request, each on a connection of its own, the watch stream, which the
// followers of one client share, and the capture stream
// (docs/wm/ipc.md). A refusal is a *wmipc.Error in the
// returned error, and a lys-wm of another protocol version a
// *VersionError.
package wmclient

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/stubbedev/lys/lib/peercred"
	"github.com/stubbedev/lys/lib/procstat"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	ioTimeout   = 5 * time.Second
	pickTimeout = 2 * time.Minute
)

// UpgradeTimeout is how long Upgrade waits for each answer of lys-wm.
const UpgradeTimeout = 2 * time.Minute

// ErrNotRunning is a request without a lys-wm to answer it: no socket is
// named or found, or nothing listens on it.
var ErrNotRunning = errors.New("lys-wm is not running")

var errNoResult = errors.New("the answer holds no result")

// VersionError is an answer from a lys-wm that speaks another version of
// the protocol, as one that is older or newer than this program does
// until both have been upgraded.
type VersionError struct {
	Server int
}

func (e *VersionError) Error() string {
	return fmt.Sprintf("the running lys-wm speaks IPC version %d, this program version %d", e.Server, wmipc.Version)
}

// Find is the path of the lys-wm socket: the one wmipc.SocketEnv names,
// or else the only one in the runtime directory.
func Find(getenv func(string) string) (string, error) {
	if path := getenv(wmipc.SocketEnv); path != "" {
		return path, nil
	}
	runtime := getenv(xdg.RuntimeDirEnv)
	if !filepath.IsAbs(runtime) {
		return "", fmt.Errorf("%w: neither %s nor XDG_RUNTIME_DIR is set", ErrNotRunning, wmipc.SocketEnv)
	}
	dir := filepath.Join(runtime, wmipc.Program)
	sockets, err := filepath.Glob(filepath.Join(dir, "*.sock"))
	if err != nil {
		return "", fmt.Errorf("lys-wm: look for sockets in %s: %w", dir, err)
	}
	if len(sockets) == 0 {
		return "", fmt.Errorf("%w: %s is unset and %s holds no socket", ErrNotRunning, wmipc.SocketEnv, dir)
	}
	if len(sockets) > 1 {
		return "", fmt.Errorf("lys-wm: %s is unset and %s holds %d sockets %v", wmipc.SocketEnv, dir, len(sockets), sockets)
	}
	return sockets[0], nil
}

// Client asks the lys-wm behind one socket. It holds no connection but
// the watch stream its followers share, and is safe for concurrent use.
type Client struct {
	addr   net.UnixAddr
	idle   time.Duration
	reopen []time.Duration
	shared shared
}

// New is the client of the lys-wm that listens at path.
func New(path string) *Client {
	return &Client{addr: net.UnixAddr{Name: path, Net: "unix"}, idle: ioTimeout, reopen: reopenDelays}
}

// Session is the client of the lys-wm this process runs under, the one
// wmipc.SocketEnv names. In the session of another compositor it is not
// Found, and every request fails with ErrNotRunning.
func Session(getenv func(string) string) *Client { return New(getenv(wmipc.SocketEnv)) }

// Found reports whether there is a socket to ask, which says nothing of
// whether a lys-wm still listens on it.
func (c *Client) Found() bool { return c.addr.Name != "" }

type conn struct {
	ctx     context.Context //nolint:containedctx // it bounds the connection's life, which outlasts the call that opens a stream
	release func() bool
	idle    time.Duration
	c       *net.UnixConn
	r       *bufio.Reader
	part    []byte
	pid     int32
}

func (c *Client) open(ctx context.Context, request any) (*conn, error) {
	if !c.Found() {
		return nil, fmt.Errorf("%w: %s is not set", ErrNotRunning, wmipc.SocketEnv)
	}
	line, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("encode the request: %w", err)
	}
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	uc, err := net.DialUnix("unix", nil, &c.addr)
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
		return nil, fmt.Errorf("%w: %w", ErrNotRunning, err)
	}
	if err != nil {
		return nil, err
	}
	cn := &conn{ctx: ctx, idle: c.idle, c: uc, r: bufio.NewReader(uc)}
	if ctx.Done() != nil {
		cn.release = context.AfterFunc(ctx, func() { _ = uc.Close() })
	}
	if err := cn.write(append(line, '\n')); err != nil {
		return nil, errors.Join(fmt.Errorf("send the request: %w", err), cn.close())
	}
	return cn, nil
}

func (cn *conn) close() error {
	if cn.release != nil {
		cn.release()
	}
	if err := cn.c.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		return fmt.Errorf("close the connection: %w", err)
	}
	return nil
}

func (cn *conn) failure(err error) error {
	if cause := context.Cause(cn.ctx); cause != nil {
		return cause
	}
	return err
}

func (cn *conn) write(line []byte) error {
	if err := cn.c.SetWriteDeadline(time.Now().Add(ioTimeout)); err != nil {
		return cn.failure(err)
	}
	if _, err := cn.c.Write(line); err != nil {
		return cn.failure(err)
	}
	return nil
}

func (cn *conn) readLine() ([]byte, error) {
	for {
		frag, err := cn.r.ReadSlice('\n')
		if err == nil && len(cn.part) == 0 {
			return frag, nil
		}
		cn.part = append(cn.part, frag...)
		if err == nil {
			line := cn.part
			cn.part = cn.part[:0]
			return line, nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return nil, cn.failure(err)
		}
	}
}

func (cn *conn) answerWithin(wait time.Duration) ([]byte, error) {
	if err := cn.c.SetReadDeadline(time.Now().Add(wait)); err != nil {
		return nil, cn.failure(err)
	}
	return cn.readLine()
}

func (cn *conn) answerWhileWorking() ([]byte, error) {
	var worked uint64
	for sampled := false; ; sampled = true {
		line, err := cn.answerWithin(cn.idle)
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			return line, err
		}
		work, werr := cn.peerWork()
		if werr != nil {
			return nil, errors.Join(err, werr)
		}
		if sampled && work == worked {
			return nil, fmt.Errorf("lys-wm (pid %d) did no work in %v: %w", cn.pid, cn.idle, err)
		}
		worked = work
	}
}

func (cn *conn) peerWork() (uint64, error) {
	if cn.pid == 0 {
		cred, err := peercred.Of(cn.c)
		if err != nil {
			return 0, fmt.Errorf("find the lys-wm process behind the socket: %w", err)
		}
		if cred.PID <= 0 {
			return 0, fmt.Errorf("lys-wm has no pid in this program's pid namespace (%d), so whether it is working cannot be read", cred.PID)
		}
		cn.pid = cred.PID
	}
	st, err := procstat.Of(int(cn.pid))
	if err != nil {
		return 0, fmt.Errorf("read how much work lys-wm has done: %w", err)
	}
	return st.CPUTicks, nil
}

func decode[R any](line []byte) (*R, error) {
	var resp wmipc.Response[R]
	err := json.Unmarshal(line, &resp)
	if resp.Version != 0 && resp.Version != wmipc.Version {
		return nil, &VersionError{Server: resp.Version}
	}
	if err != nil {
		return nil, fmt.Errorf("decode the answer %.200q: %w", line, err)
	}
	if resp.Version == 0 {
		return nil, fmt.Errorf("the answer %.200q names no protocol version", line)
	}
	if resp.Error != nil {
		return nil, resp.Error
	}
	return resp.Result, nil
}

type wait func(*conn) ([]byte, error)

func within(limit time.Duration) wait {
	return func(cn *conn) ([]byte, error) { return cn.answerWithin(limit) }
}

func (c *Client) ask(ctx context.Context, request any, answer wait) (line []byte, err error) {
	cn, err := c.open(ctx, request)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, cn.close()) }()
	line, err = answer(cn)
	if err != nil {
		return nil, fmt.Errorf("read the answer: %w", err)
	}
	return line, nil
}

func about(kind wmipc.Kind, err error) error {
	return fmt.Errorf("lys-wm: %s: %w", kind, err)
}

func call[R, P any](ctx context.Context, c *Client, kind wmipc.Kind, params P, answer wait) (*R, error) {
	line, err := c.ask(ctx, wmipc.Request[P]{Request: kind, Params: params}, answer)
	if err != nil {
		return nil, about(kind, err)
	}
	result, err := decode[R](line)
	if err != nil {
		return nil, about(kind, err)
	}
	return result, nil
}

func query[R, P any](ctx context.Context, c *Client, kind wmipc.Kind, params P, answer wait) (R, error) {
	result, err := call[R](ctx, c, kind, params, answer)
	if err == nil && result == nil {
		err = about(kind, errNoResult)
	}
	if err != nil {
		var none R
		return none, err
	}
	return *result, nil
}

func state[R any](ctx context.Context, c *Client, kind wmipc.Kind) (R, error) {
	return query[R](ctx, c, kind, wmipc.None{}, (*conn).answerWhileWorking)
}

func command[P any](ctx context.Context, c *Client, kind wmipc.Kind, params P) error {
	_, err := call[wmipc.None](ctx, c, kind, params, (*conn).answerWhileWorking)
	return err
}

func stream[R any](ctx context.Context, c *Client, request any) (_ *conn, result *R, err error) {
	cn, err := c.open(ctx, request)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, cn.close())
		}
	}()
	line, err := cn.answerWhileWorking()
	if err != nil {
		return nil, nil, fmt.Errorf("read the answer: %w", err)
	}
	if result, err = decode[R](line); err != nil {
		return nil, nil, err
	}
	if err := cn.c.SetReadDeadline(time.Time{}); err != nil {
		return nil, nil, cn.failure(err)
	}
	return cn, result, nil
}

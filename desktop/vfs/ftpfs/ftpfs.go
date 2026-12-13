// Package ftpfs is a network location over FTP (ftp://) and explicit
// FTPS (ftps://, AUTH TLS on the control port) through
// github.com/jlaffaye/ftp, behind vfs.FS. An FTP control connection
// does one thing at a time, so the location keeps a few, logged in as
// they are needed: a file read or written holds one until it is closed.
package ftpfs

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/textproto"
	"path"
	"sync"
	"time"

	"github.com/jlaffaye/ftp"
	"github.com/stubbedev/lys/lib/intconv"

	"github.com/stubbedev/lys/desktop/vfs"
)

// maxConns bounds the control connections a location keeps.
const maxConns = 4

// Dial connects to the FTP server srv as cred says, an anonymous login
// without a user: refused credentials are vfs.ErrAuth, a certificate
// that does not verify a *vfs.CertificateError, a server not reached a
// *vfs.UnreachableError.
func Dial(ctx context.Context, srv vfs.Server, cred vfs.Credentials, trust *vfs.Trust) (vfs.Conn, error) {
	return connect(ctx, srv, cred, trust, serverGoodbye())
}

func connect(ctx context.Context, srv vfs.Server, cred vfs.Credentials, trust *vfs.Trust, bye goodbye) (vfs.Conn, error) {
	c := &conn{srv: srv, user: cmpOr(cmpOr(cred.User, srv.User), "anonymous"), password: cred.Password, slots: make(chan struct{}, maxConns), bye: bye}
	if srv.Scheme == vfs.FTPS {
		c.tls = trust.TLSConfig(srv.Host)
	}
	sc, err := c.dial(ctx)
	if err != nil {
		return nil, err
	}
	c.slots <- struct{}{}
	c.put(sc)
	return c, nil
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// conn is an FTP server and the control connections idle on it.
type conn struct {
	srv            vfs.Server
	user, password string
	tls            *tls.Config
	bye            goodbye
	slots          chan struct{}
	mu             sync.Mutex
	idle           []control
	closed         bool
}

// control is one logged-in control connection and the socket under it,
// c.tls having wrapped that when the server speaks TLS.
type control struct {
	sc  *ftp.ServerConn
	tcp net.Conn
}

// goodbye is how a control connection is let go: quit says goodbye,
// QUIT and its socket's close, within bound.
type goodbye struct {
	bound time.Duration
	quit  func(control) error
}

// serverGoodbye is QUIT within vfs.CloseTimeout.
func serverGoodbye() goodbye {
	return goodbye{bound: vfs.CloseTimeout, quit: func(ctl control) error { return ctl.sc.Quit() }}
}

// say quits one control connection within the bound, its socket closed
// when the bound passes: a server that stops answering holds up neither
// the close that dropped the connection nor a cancelled operation that
// no longer trusts it.
func (g goodbye) say(ctl control) error {
	return vfs.CloseWithin(g.bound, func(context.Context) error { return g.quit(ctl) }, ctl.tcp.Close)
}

// dial opens and logs in one control connection.
func (c *conn) dial(ctx context.Context) (control, error) {
	dialer := net.Dialer{Timeout: vfs.DialTimeout}
	// The library keeps its sockets to itself and dials the control
	// connection plain, TLS only once AUTH TLS answers: the first
	// connection a dial makes is the control one, and the only one
	// kept, for a teardown that gives up to close.
	var tcp net.Conn
	dial := func(network, address string) (net.Conn, error) {
		nc, err := dialer.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		if tcp == nil {
			tcp = nc
			return nc, nil
		}
		if c.tls != nil {
			return tls.Client(nc, c.tls), nil
		}
		return nc, nil
	}
	opts := []ftp.DialOption{ftp.DialWithContext(ctx), ftp.DialWithDialFunc(dial)}
	if c.tls != nil {
		opts = append(opts, ftp.DialWithExplicitTLS(c.tls))
	}
	sc, err := vfs.Call(ctx, func() (*ftp.ServerConn, error) { return ftp.Dial(c.srv.Address(), opts...) })
	if err != nil {
		return control{}, c.connectError(err)
	}
	if _, err := vfs.Call(ctx, func() (struct{}, error) { return struct{}{}, sc.Login(c.user, c.password) }); err != nil {
		_ = sc.Quit()
		return control{}, c.connectError(err)
	}
	return control{sc: sc, tcp: tcp}, nil
}

// connectError is why connecting failed, typed.
func (c *conn) connectError(err error) error {
	var ce *vfs.CertificateError
	var te *textproto.Error
	var oe *net.OpError
	switch {
	case errors.As(err, &ce):
		return ce
	case errors.As(err, &te) && te.Code == ftp.StatusNotLoggedIn:
		return fmt.Errorf("log in to %s: %w: %w", c.srv, vfs.ErrAuth, err)
	case errors.As(err, &oe), errors.Is(err, context.DeadlineExceeded):
		return &vfs.UnreachableError{Host: c.srv.Address(), Err: err}
	}
	return fmt.Errorf("connect to %s: %w", c.srv, err)
}

// get is a control connection to use alone, an idle one or a new one
// once fewer than maxConns are out.
func (c *conn) get(ctx context.Context) (control, error) {
	select {
	case c.slots <- struct{}{}:
	case <-ctx.Done():
		return control{}, ctx.Err()
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		<-c.slots
		return control{}, fs.ErrClosed
	}
	if n := len(c.idle); n > 0 {
		ctl := c.idle[n-1]
		c.idle = c.idle[:n-1]
		c.mu.Unlock()
		return ctl, nil
	}
	c.mu.Unlock()
	ctl, err := c.dial(ctx)
	if err != nil {
		<-c.slots
		return control{}, err
	}
	return ctl, nil
}

// put hands a control connection back.
func (c *conn) put(ctl control) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		_ = c.bye.say(ctl)
	} else {
		c.idle = append(c.idle, ctl)
		c.mu.Unlock()
	}
	<-c.slots
}

// drop lets go of a control connection a failure left in a state
// nothing can trust.
func (c *conn) drop(ctl control) {
	_ = c.bye.say(ctl)
	<-c.slots
}

// attempt runs fn on ctl under ctx: false when ctx ended first, and ctl
// is no longer the caller's, dropped once fn is done with it.
func attempt[T any](ctx context.Context, c *conn, ctl control, fn func(control) (T, error)) (T, bool, error) {
	type result struct {
		v   T
		err error
	}
	done := make(chan result, 1)
	go func() {
		v, err := fn(ctl)
		done <- result{v, err}
	}()
	select {
	case r := <-done:
		return r.v, true, r.err
	case <-ctx.Done():
		go func() {
			<-done
			c.drop(ctl)
		}()
		var zero T
		return zero, false, ctx.Err()
	}
}

// with runs fn on a control connection of its own, under ctx.
func with[T any](ctx context.Context, c *conn, fn func(control) (T, error)) (T, error) {
	ctl, err := c.get(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	v, ours, err := attempt(ctx, c, ctl, fn)
	if ours {
		c.put(ctl)
	}
	return v, err
}

// Close quits every idle control connection, within its goodbye's bound:
// the connections are closed when the bound passes, whether or not the
// server said goodbye.
func (c *conn) Close() error {
	c.mu.Lock()
	c.closed = true
	idle := c.idle
	c.idle = nil
	c.mu.Unlock()
	return vfs.CloseWithin(c.bye.bound, func(context.Context) error {
		var errs []error
		for _, ctl := range idle {
			errs = append(errs, c.bye.quit(ctl))
		}
		return errors.Join(errs...)
	}, func() error {
		var errs []error
		for _, ctl := range idle {
			errs = append(errs, ctl.tcp.Close())
		}
		return errors.Join(errs...)
	})
}

// pathErr types what the server answered of op on p.
func pathErr(op, p string, err error) error {
	if err == nil {
		return nil
	}
	var te *textproto.Error
	if errors.As(err, &te) && te.Code == ftp.StatusFileUnavailable {
		err = fs.ErrNotExist
	}
	return &fs.PathError{Op: op, Path: p, Err: err}
}

func infoOf(e *ftp.Entry) vfs.Info {
	return vfs.Info{Name: e.Name, IsDir: e.Type == ftp.EntryTypeFolder, Link: e.Type == ftp.EntryTypeLink, Size: intconv.Clamp[int64](e.Size), Modified: e.Time}
}

func list(sc *ftp.ServerConn, dir string) ([]vfs.Info, error) {
	entries, err := sc.List(dir)
	if err != nil {
		return nil, err
	}
	infos := make([]vfs.Info, 0, len(entries))
	for _, e := range entries {
		if e.Name == "." || e.Name == ".." {
			continue
		}
		infos = append(infos, infoOf(e))
	}
	return infos, nil
}

// ReadDir implements vfs.FS.
func (c *conn) ReadDir(ctx context.Context, dir string) ([]vfs.Info, error) {
	return with(ctx, c, func(ctl control) ([]vfs.Info, error) {
		if _, err := stat(ctl.sc, dir); err != nil {
			return nil, pathErr("readdir", dir, err)
		}
		infos, err := list(ctl.sc, dir)
		return infos, pathErr("readdir", dir, err)
	})
}

// stat states p from its folder's listing, which every server has.
func stat(sc *ftp.ServerConn, p string) (vfs.Info, error) {
	p = path.Clean(p)
	if p == "/" {
		return vfs.Info{Name: "/", IsDir: true}, nil
	}
	infos, err := list(sc, path.Dir(p))
	if err != nil {
		return vfs.Info{}, err
	}
	for _, info := range infos {
		if info.Name == path.Base(p) {
			return info, nil
		}
	}
	return vfs.Info{}, fs.ErrNotExist
}

// Stat implements vfs.FS.
func (c *conn) Stat(ctx context.Context, p string) (vfs.Info, error) {
	return with(ctx, c, func(ctl control) (vfs.Info, error) {
		info, err := stat(ctl.sc, p)
		return info, pathErr("stat", p, err)
	})
}

// Open implements vfs.FS: the file read as it comes, holding a control
// connection until it is closed.
func (c *conn) Open(ctx context.Context, p string) (vfs.File, error) {
	ctl, err := c.get(ctx)
	if err != nil {
		return nil, err
	}
	resp, ours, err := attempt(ctx, c, ctl, func(ctl control) (*ftp.Response, error) {
		if info, err := stat(ctl.sc, p); err != nil || info.IsDir {
			return nil, errors.Join(err, errors.New("not a file"))
		}
		return ctl.sc.Retr(p)
	})
	if err != nil {
		if ours {
			c.put(ctl)
		}
		return nil, pathErr("open", p, err)
	}
	return &download{c: c, ctl: ctl, resp: resp}, nil
}

type download struct {
	c    *conn
	ctl  control
	resp *ftp.Response
	once sync.Once
	// whole is set once the file was read to its end.
	whole bool
}

func (d *download) Read(b []byte) (int, error) {
	n, err := d.resp.Read(b)
	if errors.Is(err, io.EOF) {
		d.whole = true
	}
	return n, err
}

// Close ends the transfer: the server's failure is the file's when it
// was read whole, and the abort of a transfer stopped early otherwise.
func (d *download) Close() error {
	var err error
	d.once.Do(func() {
		err = d.resp.Close()
		switch {
		case err == nil:
			d.c.put(d.ctl)
		case d.whole:
			d.c.drop(d.ctl)
		default:
			d.c.drop(d.ctl)
			err = nil
		}
	})
	return err
}

// Create implements vfs.FS: what is written streams to the server,
// holding a control connection until it is closed.
func (c *conn) Create(ctx context.Context, p string) (io.WriteCloser, error) {
	ctl, err := c.get(ctx)
	if err != nil {
		return nil, err
	}
	if _, ours, err := attempt(ctx, c, ctl, func(ctl control) (struct{}, error) { return struct{}{}, c.free(ctl.sc, p) }); err != nil {
		if ours {
			c.put(ctl)
		}
		return nil, pathErr("create", p, err)
	}
	pr, pw := io.Pipe()
	u := &upload{pw: pw, done: make(chan error, 1)}
	go func() {
		err := ctl.sc.Stor(p, pr)
		_ = pr.CloseWithError(err)
		if err != nil {
			c.drop(ctl)
		} else {
			c.put(ctl)
		}
		u.done <- pathErr("create", p, err)
	}()
	return u, nil
}

// free fails with fs.ErrExist when something is at p, and with
// fs.ErrNotExist when its folder is not there: STOR replaces, and says
// nothing of why it fails.
func (c *conn) free(sc *ftp.ServerConn, p string) error {
	if dir, err := stat(sc, path.Dir(p)); err != nil || !dir.IsDir {
		return fs.ErrNotExist
	}
	if _, err := stat(sc, p); err == nil {
		return fs.ErrExist
	}
	return nil
}

type upload struct {
	pw   *io.PipeWriter
	done chan error
}

func (u *upload) Write(b []byte) (int, error) { return u.pw.Write(b) }

func (u *upload) Close() error {
	_ = u.pw.Close()
	return <-u.done
}

// Mkdir implements vfs.FS.
func (c *conn) Mkdir(ctx context.Context, p string) error {
	_, err := with(ctx, c, func(ctl control) (struct{}, error) {
		if err := c.free(ctl.sc, p); err != nil {
			return struct{}{}, pathErr("mkdir", p, err)
		}
		return struct{}{}, pathErr("mkdir", p, ctl.sc.MakeDir(p))
	})
	return err
}

// Rename implements vfs.FS: RNFR and RNTO, once nothing is at to.
func (c *conn) Rename(ctx context.Context, from, to string) error {
	_, err := with(ctx, c, func(ctl control) (struct{}, error) {
		if err := c.free(ctl.sc, to); err != nil {
			return struct{}{}, pathErr("rename", to, err)
		}
		return struct{}{}, pathErr("rename", from, ctl.sc.Rename(from, to))
	})
	return err
}

// Remove implements vfs.FS.
func (c *conn) Remove(ctx context.Context, p string) error {
	_, err := with(ctx, c, func(ctl control) (struct{}, error) {
		info, err := stat(ctl.sc, p)
		if err != nil {
			return struct{}{}, pathErr("remove", p, err)
		}
		if info.IsDir {
			if held, err := list(ctl.sc, p); err != nil || len(held) > 0 {
				return struct{}{}, pathErr("remove", p, errors.Join(err, errors.New("directory not empty")))
			}
			return struct{}{}, pathErr("remove", p, ctl.sc.RemoveDir(p))
		}
		return struct{}{}, pathErr("remove", p, ctl.sc.Delete(p))
	})
	return err
}

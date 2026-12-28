// Package davfs is a network location over WebDAV (dav:// over HTTP,
// davs:// over HTTPS): PROPFIND lists and states, GET reads, with a
// Range for a read at an offset, PUT writes, MKCOL makes a folder, MOVE
// renames and DELETE removes, through net/http, behind vfs.FS.
package davfs

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/intconv"
)

// headerTimeout bounds how long a server may take to answer a request.
const headerTimeout = 30 * time.Second

// Dial connects to the WebDAV server srv as cred says, stating probe,
// the location first opened, to check it answers: refused credentials
// are vfs.ErrAuth, a certificate that does not verify a
// *vfs.CertificateError, a server not reached a *vfs.UnreachableError.
func Dial(ctx context.Context, srv vfs.Server, a vfs.Access, probe string) (vfs.Conn, error) {
	cred, trust := a.Credentials, a.Trust
	scheme := "http"
	transport := &http.Transport{
		DialContext:           func(ctx context.Context, _, addr string) (net.Conn, error) { return vfs.Dial(ctx, addr) },
		ResponseHeaderTimeout: headerTimeout,
		ForceAttemptHTTP2:     true,
	}
	if srv.Scheme == vfs.DAVS {
		scheme = "https"
		transport.TLSClientConfig = trust.TLSConfig(srv.Host)
	}
	c := &conn{
		base: url.URL{Scheme: scheme, Host: srv.Address()},
		srv:  srv,
	}
	var auth dav.Authorizer
	if user := cmp.Or(cred.User, srv.User); user != "" || cred.Password != "" {
		auth = dav.NewPassword(user, func(context.Context) ([]byte, error) { return []byte(cred.Password), nil }, rand.Reader)
	}
	var err error
	c.client, err = dav.NewCleartext(dav.Config{
		URL: &c.base, HTTP: &http.Client{Transport: transport}, Auth: auth,
		Limits: dav.Limits{Bytes: maxListing, Time: listTimeout},
	})
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", srv, err)
	}
	if _, err := c.Stat(ctx, probe); err != nil && !errors.Is(err, fs.ErrNotExist) {
		transport.CloseIdleConnections()
		return nil, fmt.Errorf("connect to %s: %w", srv, err)
	}
	return c, nil
}

// conn is a WebDAV server.
type conn struct {
	base   url.URL
	client *dav.Client
	srv    vfs.Server
}

// Close drops the idle connections.
func (c *conn) Close() error {
	c.client.Close()
	return nil
}

// href is p's URL on the server, percent-encoded.
func (c *conn) href(p string) *url.URL { return dav.At(&c.base, p) }

// do sends a request for p and returns its response; a status the
// request may not answer with is an error, typed as io/fs and vfs
// type them.
func (c *conn) do(ctx context.Context, op, method, p string, body io.Reader, header http.Header, ok ...int) (*http.Response, error) {
	resp, err := c.client.Do(ctx, dav.Request{Method: method, URL: c.href(p), Header: header, Body: body, Accept: ok})
	if err != nil {
		return nil, c.failure(op, p, err)
	}
	return resp, nil
}

// failure is what err, of a request for p, means for op.
func (c *conn) failure(op, p string, err error) error {
	if refused, ok := errors.AsType[*dav.StatusError](err); ok {
		return statusError(op, p, c.srv, refused.Code)
	}
	sending, ok := errors.AsType[*url.Error](err)
	if !ok {
		return &fs.PathError{Op: op, Path: p, Err: err}
	}
	err = sending.Err
	var ce *vfs.CertificateError
	var unreachable *vfs.UnreachableError
	if errors.As(err, &ce) || errors.As(err, &unreachable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &vfs.UnreachableError{Host: c.srv.Address(), Err: err}
}

// statusError is what an HTTP status means for op on p.
func statusError(op, p string, srv vfs.Server, code int) error {
	var err error
	switch code {
	case http.StatusUnauthorized:
		return fmt.Errorf("%s %s on %s: %w", op, p, srv, vfs.ErrAuth)
	case http.StatusForbidden:
		err = fs.ErrPermission
	case http.StatusNotFound, http.StatusConflict:
		err = fs.ErrNotExist
	case http.StatusMethodNotAllowed, http.StatusPreconditionFailed:
		err = fs.ErrExist
	case http.StatusNotImplemented:
		err = vfs.ErrUnsupported
	default:
		err = fmt.Errorf("the server answered %d %s", code, http.StatusText(code))
	}
	return &fs.PathError{Op: op, Path: p, Err: err}
}

// stated is one entry of an answer: what the server states of it, or why
// that cannot be understood.
type stated struct {
	info vfs.Info
	err  error
}

// maxListing and listTimeout bound a listing read.
const (
	maxListing  = 64 << 20
	listTimeout = 5 * time.Minute
)

// propfind states p, and with depth 1 what the folder p holds, each by
// its path.
func (c *conn) propfind(ctx context.Context, op, p string, depth int) (map[string]stated, error) {
	ms, err := c.client.Propfind(ctx, c.href(p), depth, dav.PropResourceType, dav.PropLength, dav.PropModified)
	if err != nil {
		return nil, c.failure(op, p, err)
	}
	entries := make(map[string]stated, len(ms.Responses))
	for _, r := range ms.Responses {
		at, err := r.URL()
		if err != nil {
			log.Printf("webdav: leave out an entry of %s: %v", p, err)
			continue
		}
		rp := path.Clean(at.Path)
		info, err := infoOf(r, path.Base(rp))
		if err != nil {
			err = &fs.PathError{Op: op, Path: rp, Err: err}
		}
		entries[rp] = stated{info: info, err: err}
	}
	return entries, nil
}

// infoOf is what r states of the entry called name.
func infoOf(r dav.Response, name string) (vfs.Info, error) {
	info := vfs.Info{Name: name}
	types, _ := r.Prop(dav.PropResourceType)
	info.IsDir = types.Has(dav.ElemCollection)
	length, _ := r.Prop(dav.PropLength)
	if text := length.Trimmed(); text != "" && !info.IsDir {
		size, err := strconv.ParseUint(text, 10, 63)
		if err != nil {
			return vfs.Info{}, fmt.Errorf("the server's getcontentlength: %w", err)
		}
		info.Size = intconv.Must[int64](size)
	}
	modified, _ := r.Prop(dav.PropModified)
	if t, err := http.ParseTime(modified.Trimmed()); err == nil {
		info.Modified = t
	}
	return info, nil
}

// ReadDir implements vfs.FS. An entry the server states in a way that
// cannot be understood is logged and left out.
func (c *conn) ReadDir(ctx context.Context, dir string) ([]vfs.Info, error) {
	entries, err := c.propfind(ctx, "readdir", dir, 1)
	if err != nil {
		return nil, err
	}
	self := path.Clean(dir)
	folder, ok := entries[self]
	if folder.err != nil {
		return nil, folder.err
	}
	if ok && !folder.info.IsDir {
		return nil, &fs.PathError{Op: "readdir", Path: dir, Err: errors.New("not a folder")}
	}
	list := make([]vfs.Info, 0, len(entries))
	for p, entry := range entries {
		switch {
		case p == self:
		case entry.err != nil:
			log.Printf("webdav: leave out an entry of %s: %v", dir, entry.err)
		default:
			list = append(list, entry.info)
		}
	}
	return list, nil
}

// Stat implements vfs.FS.
func (c *conn) Stat(ctx context.Context, p string) (vfs.Info, error) {
	entries, err := c.propfind(ctx, "stat", p, 0)
	if err != nil {
		return vfs.Info{}, err
	}
	if entry, ok := entries[path.Clean(p)]; ok {
		return entry.info, entry.err
	}
	if len(entries) == 1 {
		for _, entry := range entries {
			return entry.info, entry.err
		}
	}
	return vfs.Info{}, &fs.PathError{Op: "stat", Path: p, Err: fs.ErrNotExist}
}

// Open implements vfs.FS: a GET read as it comes, and a Range GET for
// a read at an offset.
func (c *conn) Open(ctx context.Context, p string) (vfs.File, error) {
	resp, err := c.do(ctx, "open", http.MethodGet, p, nil, nil, http.StatusOK) //nolint:bodyclose // the file closes it
	if err != nil {
		return nil, err
	}
	return &file{c: c, ctx: ctx, p: p, body: resp.Body}, nil
}

type file struct {
	c    *conn
	ctx  context.Context
	p    string
	body io.ReadCloser
}

func (f *file) Read(b []byte) (int, error) { return f.body.Read(b) }

func (f *file) Close() error { return f.body.Close() }

// ReadAt reads len(b) bytes from off through a Range request.
func (f *file) ReadAt(b []byte, off int64) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	h := http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", off, off+int64(len(b))-1)}}
	resp, err := f.c.do(f.ctx, "read", http.MethodGet, f.p, nil, h, http.StatusPartialContent, http.StatusRequestedRangeNotSatisfiable)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return 0, io.EOF
	}
	n, err := io.ReadFull(resp.Body, b)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = io.EOF
	}
	return n, err
}

// Create implements vfs.FS: a PUT whose body streams what is written,
// asking the server to refuse it when the name is taken.
func (c *conn) Create(ctx context.Context, p string) (io.WriteCloser, error) {
	if _, err := c.Stat(ctx, p); err == nil {
		return nil, &fs.PathError{Op: "create", Path: p, Err: fs.ErrExist}
	}
	if _, err := c.Stat(ctx, path.Dir(p)); err != nil {
		return nil, &fs.PathError{Op: "create", Path: p, Err: fs.ErrNotExist}
	}
	pr, pw := io.Pipe()
	w := &upload{pw: pw, done: make(chan error, 1)}
	go func() {
		resp, err := c.do(ctx, "create", http.MethodPut, p, pr, http.Header{dav.HeaderIfNoneMatch: {"*"}}, http.StatusCreated, http.StatusNoContent, http.StatusOK)
		if err == nil {
			_ = resp.Body.Close()
		}
		_ = pr.CloseWithError(err)
		w.done <- err
	}()
	return w, nil
}

type upload struct {
	pw   *io.PipeWriter
	done chan error
}

func (u *upload) Write(b []byte) (int, error) { return u.pw.Write(b) }

// Close ends the body and waits for the server to take the file.
func (u *upload) Close() error {
	_ = u.pw.Close()
	return <-u.done
}

// Mkdir implements vfs.FS.
func (c *conn) Mkdir(ctx context.Context, p string) error {
	resp, err := c.do(ctx, "mkdir", dav.MethodMkcol, p, nil, nil, http.StatusCreated)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Rename implements vfs.FS: a MOVE that does not overwrite.
func (c *conn) Rename(ctx context.Context, from, to string) error {
	h := http.Header{dav.HeaderDestination: {c.href(to).String()}, dav.HeaderOverwrite: {"F"}}
	resp, err := c.do(ctx, "rename", dav.MethodMove, from, nil, h, http.StatusCreated, http.StatusNoContent)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Remove implements vfs.FS: a folder only once it is empty, as a
// DELETE would remove all it holds.
func (c *conn) Remove(ctx context.Context, p string) error {
	info, err := c.Stat(ctx, p)
	if err != nil {
		return err
	}
	if info.IsDir {
		held, err := c.ReadDir(ctx, p)
		if err != nil {
			return err
		}
		if len(held) > 0 {
			return &fs.PathError{Op: "remove", Path: p, Err: errors.New("directory not empty")}
		}
	}
	resp, err := c.do(ctx, "remove", http.MethodDelete, p, nil, nil, http.StatusNoContent, http.StatusOK)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

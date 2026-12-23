package mtp

import (
	"context"
	"errors"
	"fmt"
	"io"
	ioFS "io/fs"
	"sync"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Client calls the MTP daemon over D-Bus.
type Client struct {
	conn   *dbus.Conn
	remote dbusx.Remote
}

// NewClient returns a client for the MTP service on conn.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{conn: conn, remote: dbusx.NewRemote(conn, Address)}
}

// Devices lists the connected MTP devices.
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	var out []Device
	if err := c.remote.Call(ctx, "Devices", []any{&out}); err != nil {
		return nil, clientError(err)
	}
	return out, nil
}

// Mount mounts the named MTP device.
func (c *Client) Mount(ctx context.Context, name string) error {
	if err := c.remote.Call(ctx, "Mount", nil, name); err != nil {
		return clientError(err)
	}
	return nil
}

// Unmount unmounts the named MTP device.
func (c *Client) Unmount(ctx context.Context, name string) error {
	if err := c.remote.Call(ctx, "Unmount", nil, name); err != nil {
		return clientError(err)
	}
	return nil
}

// Eject ejects the named MTP device.
func (c *Client) Eject(ctx context.Context, name string) error {
	if err := c.remote.Call(ctx, "Eject", nil, name); err != nil {
		return clientError(err)
	}
	return nil
}

// Open mounts the named MTP device and returns its filesystem connection.
func (c *Client) Open(ctx context.Context, name string) (vfs.Conn, error) {
	if err := c.Mount(ctx, name); err != nil {
		return nil, err
	}
	return &remoteConn{c: c, name: name}, nil
}

// Watch calls changed when the MTP device list changes until ctx ends.
func (c *Client) Watch(ctx context.Context, changed func()) error {
	watch, err := dbusx.WatchSignals(ctx, c.conn, dbusx.FromOwner(Address.Name),
		logutil.Logged("mtp"),
		dbusx.On(Changed, Address.Path, func(struct{}, dbus.Sequence) error {
			changed()
			return nil
		}),
		dbusx.OnOwnerChange(Address.Name, func(_, _ string, _ dbus.Sequence) error {
			changed()
			return nil
		}))
	if err != nil {
		return err
	}
	changed()
	<-ctx.Done()
	_ = watch.Stop()
	return ctx.Err()
}

func clientError(err error) error {
	if err == nil {
		return nil
	}
	de, ok := errors.AsType[dbus.Error](err)
	if !ok {
		return err
	}
	switch de.Name {
	case ErrLockedName:
		return fmt.Errorf("%w: %s", vfs.ErrLocked, de.Error())
	case ErrGoneName:
		return fmt.Errorf("%w: %s", ErrGone, de.Error())
	case ErrNotExistName:
		return fmt.Errorf("%w: %s", ioFS.ErrNotExist, de.Error())
	case ErrExistName:
		return fmt.Errorf("%w: %s", ioFS.ErrExist, de.Error())
	case ErrPermissionName:
		return fmt.Errorf("%w: %s", ioFS.ErrPermission, de.Error())
	case ErrUnsupportedName:
		return fmt.Errorf("%w: %s", errors.ErrUnsupported, de.Error())
	}
	return err
}

type remoteConn struct {
	c      *Client
	name   string
	mu     sync.Mutex
	closed bool
}

func (r *remoteConn) ReadDir(ctx context.Context, dir string) ([]vfs.Info, error) {
	var out []Info
	if err := r.c.remote.Call(ctx, "ReadDir", []any{&out}, r.name, dir); err != nil {
		return nil, clientError(err)
	}
	infos := make([]vfs.Info, len(out))
	for i, info := range out {
		infos[i] = vfsInfo(info)
	}
	return infos, nil
}

func (r *remoteConn) Stat(ctx context.Context, path string) (vfs.Info, error) {
	var out Info
	if err := r.c.remote.Call(ctx, "Stat", []any{&out}, r.name, path); err != nil {
		return vfs.Info{}, clientError(err)
	}
	return vfsInfo(out), nil
}

func (r *remoteConn) Open(ctx context.Context, path string) (vfs.File, error) {
	var id uint64
	if err := r.c.remote.Call(ctx, "Open", []any{&id}, r.name, path); err != nil {
		return nil, clientError(err)
	}
	return &remoteFile{c: r.c, ctx: ctx, name: r.name, id: id}, nil
}

func (r *remoteConn) Create(ctx context.Context, path string) (io.WriteCloser, error) {
	var id uint64
	if err := r.c.remote.Call(ctx, "Create", []any{&id}, r.name, path); err != nil {
		return nil, clientError(err)
	}
	return &remoteWriter{c: r.c, ctx: ctx, name: r.name, id: id}, nil
}

func (r *remoteConn) Mkdir(ctx context.Context, path string) error {
	if err := r.c.remote.Call(ctx, "Mkdir", nil, r.name, path); err != nil {
		return clientError(err)
	}
	return nil
}

func (r *remoteConn) Rename(ctx context.Context, from, to string) error {
	if err := r.c.remote.Call(ctx, "Rename", nil, r.name, from, to); err != nil {
		return clientError(err)
	}
	return nil
}

func (r *remoteConn) Remove(ctx context.Context, path string) error {
	if err := r.c.remote.Call(ctx, "Remove", nil, r.name, path); err != nil {
		return clientError(err)
	}
	return nil
}

func (r *remoteConn) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	r.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if err := r.c.Unmount(ctx, r.name); err != nil && !errors.Is(err, ErrGone) {
		return err
	}
	return nil
}

type remoteFile struct {
	c      *Client
	ctx    context.Context
	name   string
	id     uint64
	eof    bool
	closed bool
}

func (f *remoteFile) Read(p []byte) (int, error) {
	if f.eof {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	max := min(len(p), readChunk)
	var data []byte
	var eof bool
	if err := f.c.remote.Call(f.ctx, "Read", []any{&data, &eof}, f.name, f.id, uint32(max)); err != nil {
		return 0, clientError(err)
	}
	if len(data) == 0 {
		f.eof = true
		return 0, io.EOF
	}
	n := copy(p, data)
	f.eof = eof
	return n, nil
}

func (f *remoteFile) Close() error {
	if f.closed {
		return nil
	}
	f.closed = true
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if err := f.c.remote.Call(ctx, "CloseFile", nil, f.name, f.id); err != nil {
		return clientError(err)
	}
	return nil
}

type remoteWriter struct {
	c      *Client
	ctx    context.Context
	name   string
	id     uint64
	closed bool
}

func (w *remoteWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if err := w.c.remote.Call(w.ctx, "Write", nil, w.name, w.id, p); err != nil {
		return 0, clientError(err)
	}
	return len(p), nil
}

func (w *remoteWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if err := w.c.remote.Call(ctx, "CloseFile", nil, w.name, w.id); err != nil {
		return clientError(err)
	}
	return nil
}

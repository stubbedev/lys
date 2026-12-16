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
	conn *dbus.Conn
	obj  dbus.BusObject
}

// NewClient returns a client for the MTP service on conn.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{conn: conn, obj: conn.Object(BusName, Path)}
}

// Devices lists the connected MTP devices.
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	var out []Device
	if err := c.obj.CallWithContext(ctx, Interface+".Devices", 0).Store(&out); err != nil {
		return nil, clientError(err)
	}
	return out, nil
}

// Mount mounts the named MTP device.
func (c *Client) Mount(ctx context.Context, name string) error {
	if err := c.obj.CallWithContext(ctx, Interface+".Mount", 0, name).Err; err != nil {
		return clientError(err)
	}
	return nil
}

// Unmount unmounts the named MTP device.
func (c *Client) Unmount(ctx context.Context, name string) error {
	if err := c.obj.CallWithContext(ctx, Interface+".Unmount", 0, name).Err; err != nil {
		return clientError(err)
	}
	return nil
}

// Eject ejects the named MTP device.
func (c *Client) Eject(ctx context.Context, name string) error {
	if err := c.obj.CallWithContext(ctx, Interface+".Eject", 0, name).Err; err != nil {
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
	watch, err := dbusx.WatchSignals(ctx, c.conn, dbusx.FromOwner(BusName),
		logutil.Logged("mtp"),
		dbusx.On(Changed, Path, func(struct{}, dbus.Sequence) error {
			changed()
			return nil
		}),
		dbusx.OnOwnerChange(BusName, func(_, _ string, _ dbus.Sequence) error {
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
	if err := r.c.obj.CallWithContext(ctx, Interface+".ReadDir", 0, r.name, dir).Store(&out); err != nil {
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
	if err := r.c.obj.CallWithContext(ctx, Interface+".Stat", 0, r.name, path).Store(&out); err != nil {
		return vfs.Info{}, clientError(err)
	}
	return vfsInfo(out), nil
}

func (r *remoteConn) Open(ctx context.Context, path string) (vfs.File, error) {
	var id uint64
	if err := r.c.obj.CallWithContext(ctx, Interface+".Open", 0, r.name, path).Store(&id); err != nil {
		return nil, clientError(err)
	}
	return &remoteFile{c: r.c, ctx: ctx, name: r.name, id: id}, nil
}

func (r *remoteConn) Create(ctx context.Context, path string) (io.WriteCloser, error) {
	var id uint64
	if err := r.c.obj.CallWithContext(ctx, Interface+".Create", 0, r.name, path).Store(&id); err != nil {
		return nil, clientError(err)
	}
	return &remoteWriter{c: r.c, ctx: ctx, name: r.name, id: id}, nil
}

func (r *remoteConn) Mkdir(ctx context.Context, path string) error {
	if err := r.c.obj.CallWithContext(ctx, Interface+".Mkdir", 0, r.name, path).Err; err != nil {
		return clientError(err)
	}
	return nil
}

func (r *remoteConn) Rename(ctx context.Context, from, to string) error {
	if err := r.c.obj.CallWithContext(ctx, Interface+".Rename", 0, r.name, from, to).Err; err != nil {
		return clientError(err)
	}
	return nil
}

func (r *remoteConn) Remove(ctx context.Context, path string) error {
	if err := r.c.obj.CallWithContext(ctx, Interface+".Remove", 0, r.name, path).Err; err != nil {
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
	call := f.c.obj.CallWithContext(f.ctx, Interface+".Read", 0, f.name, f.id, uint32(max))
	if err := call.Store(&data, &eof); err != nil {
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
	if err := f.c.obj.CallWithContext(ctx, Interface+".CloseFile", 0, f.name, f.id).Err; err != nil {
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
	if err := w.c.obj.CallWithContext(w.ctx, Interface+".Write", 0, w.name, w.id, p).Err; err != nil {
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
	if err := w.c.obj.CallWithContext(ctx, Interface+".CloseFile", 0, w.name, w.id).Err; err != nil {
		return clientError(err)
	}
	return nil
}

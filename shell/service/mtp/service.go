package mtp

import (
	"context"
	"errors"
	"io"
	ioFS "io/fs"
	"log"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/urischeme"
)

// The MTP D-Bus interface and its error names.
const (
	Interface = "dev.stubbe.lys.MTP1"

	ErrLockedName      = Interface + ".Error.Locked"
	ErrGoneName        = Interface + ".Error.Gone"
	ErrNotExistName    = Interface + ".Error.NotExist"
	ErrExistName       = Interface + ".Error.Exist"
	ErrPermissionName  = Interface + ".Error.Permission"
	ErrUnsupportedName = Interface + ".Error.Unsupported"
)

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.MTPPath, Interface: Interface}

const (
	callTimeout = 30 * time.Second
	openTimeout = 30 * time.Second
	readChunk   = 256 << 10
)

// Changed is emitted when mounted devices or their contents change.
var Changed = dbusx.NewSignal[struct{}](Interface, "Changed")

// ErrGone is when the named MTP device is no longer plugged in.
var ErrGone = errors.New("mtp: the device is no longer plugged in")

// Device is one connected MTP device as the service reports it.
type Device struct {
	Name    string
	Label   string
	Camera  bool
	Mounted bool
}

// Info is one entry of an MTP directory.
type Info struct {
	Name     string
	IsDir    bool
	Size     int64
	Modified int64
}

type session struct {
	mu      sync.Mutex
	name    string
	conn    vfs.Conn
	readers map[uint64]vfs.File
	writers map[uint64]io.WriteCloser
	next    uint64
}

func newSession(name string, conn vfs.Conn) *session {
	return &session{name: name, conn: conn, readers: map[uint64]vfs.File{}, writers: map[uint64]io.WriteCloser{}}
}

func (s *session) close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var errs []error
	for id, f := range s.readers {
		errs = append(errs, f.Close())
		delete(s.readers, id)
	}
	for id, w := range s.writers {
		errs = append(errs, w.Close())
		delete(s.writers, id)
	}
	errs = append(errs, s.conn.Close())
	return errors.Join(errs...)
}

// Daemon is the MTP D-Bus service and its open sessions.
type Daemon struct {
	src      mtpfs.Source
	mu       sync.Mutex
	sessions map[string]*session
	conn     *dbus.Conn
}

// NewDaemon returns an MTP service reading devices from src.
func NewDaemon(src mtpfs.Source) *Daemon {
	return &Daemon{src: src, sessions: map[string]*session{}}
}

// Export serves the daemon on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	unexport, err := dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name:    Address.Interface,
		Methods: d,
		Signals: []dbusx.SignalDecl{Changed},
	})
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.conn = conn
	d.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	if d.src.Watch != nil {
		go func() {
			err := d.src.Watch(ctx, func() {
				d.prune()
				d.emitChanged()
			})
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("mtp: watch devices: %v", err)
			}
		}()
	}
	return func() {
		cancel()
		unexport()
		d.closeAll()
		d.mu.Lock()
		d.conn = nil
		d.mu.Unlock()
	}, nil
}

func (d *Daemon) emitChanged() {
	d.mu.Lock()
	conn := d.conn
	d.mu.Unlock()
	if conn == nil {
		return
	}
	if err := Changed.Emit(conn, Address.Path, struct{}{}); err != nil {
		log.Printf("mtp: %v", err)
	}
}

func (d *Daemon) prune() {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	found, err := d.list(ctx)
	if err != nil {
		return
	}
	present := make(map[string]bool, len(found))
	for _, dev := range found {
		present[dev.Server().Host] = true
	}
	d.mu.Lock()
	var gone []*session
	for name, s := range d.sessions {
		if !present[name] {
			gone = append(gone, s)
			delete(d.sessions, name)
		}
	}
	d.mu.Unlock()
	for _, s := range gone {
		_ = s.close()
	}
}

func (d *Daemon) closeAll() {
	d.mu.Lock()
	all := make([]*session, 0, len(d.sessions))
	for name, s := range d.sessions {
		all = append(all, s)
		delete(d.sessions, name)
	}
	d.mu.Unlock()
	for _, s := range all {
		_ = s.close()
	}
}

func (d *Daemon) list(ctx context.Context) ([]mtpfs.Device, error) {
	if d.src.Find == nil {
		return nil, errors.New("mtp: no device source")
	}
	return d.src.Find(ctx)
}

func (d *Daemon) find(ctx context.Context, name string) (mtpfs.Device, error) {
	found, err := d.list(ctx)
	if err != nil {
		return mtpfs.Device{}, err
	}
	for _, dev := range found {
		if dev.Server().Host == name {
			return dev, nil
		}
	}
	return mtpfs.Device{}, ErrGone
}

func (d *Daemon) lookup(name string) (*session, *dbus.Error) {
	d.mu.Lock()
	s := d.sessions[name]
	d.mu.Unlock()
	if s == nil {
		return nil, dbusError(ErrGoneName, ErrGone.Error())
	}
	return s, nil
}

func serverURI(name string) string { return urischeme.MTP + name + "/" }

func dbusError(name, msg string) *dbus.Error { return dbus.NewError(name, []any{msg}) }

func dbusErr(err error) *dbus.Error {
	switch {
	case errors.Is(err, vfs.ErrLocked):
		return dbusError(ErrLockedName, err.Error())
	case errors.Is(err, ErrGone):
		return dbusError(ErrGoneName, err.Error())
	case errors.Is(err, ioFS.ErrNotExist):
		return dbusError(ErrNotExistName, err.Error())
	case errors.Is(err, ioFS.ErrExist):
		return dbusError(ErrExistName, err.Error())
	case errors.Is(err, ioFS.ErrPermission):
		return dbusError(ErrPermissionName, err.Error())
	case errors.Is(err, errors.ErrUnsupported):
		return dbusError(ErrUnsupportedName, err.Error())
	}
	return dbusx.Failed(err.Error())
}

// Devices lists the connected MTP devices and whether each is mounted.
func (d *Daemon) Devices() ([]Device, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	found, err := d.list(ctx)
	if err != nil {
		return nil, dbusErr(err)
	}
	d.mu.Lock()
	mounted := make(map[string]bool, len(d.sessions))
	for name := range d.sessions {
		mounted[name] = true
	}
	d.mu.Unlock()
	out := make([]Device, len(found))
	for i, dev := range found {
		name := dev.Server().Host
		out[i] = Device{Name: name, Label: dev.Label(), Camera: dev.Camera(), Mounted: mounted[name]}
	}
	return out, nil
}

// Mount mounts the named device and returns its URI.
func (d *Daemon) Mount(name string) (string, *dbus.Error) {
	d.mu.Lock()
	if s := d.sessions[name]; s != nil {
		d.mu.Unlock()
		return serverURI(name), nil
	}
	d.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()
	dev, err := d.find(ctx, name)
	if err != nil {
		return "", dbusErr(err)
	}
	if d.src.Open == nil {
		return "", dbusErr(errors.New("mtp: no device opener"))
	}
	conn, err := d.src.Open(ctx, dev)
	if err != nil {
		return "", dbusErr(err)
	}
	d.mu.Lock()
	if s := d.sessions[name]; s != nil {
		d.mu.Unlock()
		_ = conn.Close()
		return serverURI(name), nil
	}
	d.sessions[name] = newSession(name, conn)
	d.mu.Unlock()
	d.emitChanged()
	return serverURI(name), nil
}

// Unmount closes the named device's session.
func (d *Daemon) Unmount(name string) *dbus.Error {
	d.mu.Lock()
	s := d.sessions[name]
	if s != nil {
		delete(d.sessions, name)
	}
	d.mu.Unlock()
	if s != nil {
		err := s.close()
		d.emitChanged()
		if err != nil {
			return dbusErr(err)
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if _, err := d.find(ctx, name); err != nil {
		return dbusErr(err)
	}
	return nil
}

// Eject unmounts the named device.
func (d *Daemon) Eject(name string) *dbus.Error { return d.Unmount(name) }

func infoOf(i vfs.Info) Info {
	var modified int64
	if !i.Modified.IsZero() {
		modified = i.Modified.UnixNano()
	}
	return Info{Name: i.Name, IsDir: i.IsDir, Size: i.Size, Modified: modified}
}

func vfsInfo(i Info) vfs.Info {
	out := vfs.Info{Name: i.Name, IsDir: i.IsDir, Size: i.Size}
	if i.Modified != 0 {
		out.Modified = time.Unix(0, i.Modified)
	}
	return out
}

func opContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), callTimeout)
}

// ReadDir lists the named device's directory at dir.
func (d *Daemon) ReadDir(name, dir string) ([]Info, *dbus.Error) {
	s, derr := d.lookup(name)
	if derr != nil {
		return nil, derr
	}
	ctx, cancel := opContext()
	defer cancel()
	s.mu.Lock()
	infos, err := s.conn.ReadDir(ctx, dir)
	s.mu.Unlock()
	if err != nil {
		return nil, dbusErr(err)
	}
	out := make([]Info, len(infos))
	for i, info := range infos {
		out[i] = infoOf(info)
	}
	return out, nil
}

// Stat returns the information of the path on the named device.
func (d *Daemon) Stat(name, path string) (Info, *dbus.Error) {
	s, derr := d.lookup(name)
	if derr != nil {
		return Info{}, derr
	}
	ctx, cancel := opContext()
	defer cancel()
	s.mu.Lock()
	info, err := s.conn.Stat(ctx, path)
	s.mu.Unlock()
	if err != nil {
		return Info{}, dbusErr(err)
	}
	return infoOf(info), nil
}

// Open opens the path on the named device for reading and returns its handle.
func (d *Daemon) Open(name, path string) (uint64, *dbus.Error) {
	s, derr := d.lookup(name)
	if derr != nil {
		return 0, derr
	}
	ctx, cancel := opContext()
	defer cancel()
	s.mu.Lock()
	f, err := s.conn.Open(ctx, path)
	if err != nil {
		s.mu.Unlock()
		return 0, dbusErr(err)
	}
	s.next++
	id := s.next
	s.readers[id] = f
	s.mu.Unlock()
	return id, nil
}

// Read reads up to max bytes of the open handle on the named device.
func (d *Daemon) Read(name string, id uint64, max uint32) ([]byte, bool, *dbus.Error) {
	if max == 0 || max > readChunk {
		max = readChunk
	}
	s, derr := d.lookup(name)
	if derr != nil {
		return nil, false, derr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.readers[id]
	if f == nil {
		return nil, false, dbusError(ErrNotExistName, "no open file")
	}
	buf := make([]byte, int(max))
	n, err := f.Read(buf)
	eof := errors.Is(err, io.EOF)
	if err != nil && !eof && n == 0 {
		delete(s.readers, id)
		_ = f.Close()
		return nil, false, dbusErr(err)
	}
	if eof {
		delete(s.readers, id)
		_ = f.Close()
	}
	return buf[:n], eof, nil
}

// CloseFile closes an open reading or writing handle on the named device.
func (d *Daemon) CloseFile(name string, id uint64) *dbus.Error {
	s, derr := d.lookup(name)
	if derr != nil {
		return derr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if f := s.readers[id]; f != nil {
		delete(s.readers, id)
		if err := f.Close(); err != nil {
			return dbusErr(err)
		}
		return nil
	}
	if w := s.writers[id]; w != nil {
		delete(s.writers, id)
		if err := w.Close(); err != nil {
			return dbusErr(err)
		}
		return nil
	}
	return nil
}

// Create creates a file on the named device for writing and returns its handle.
func (d *Daemon) Create(name, path string) (uint64, *dbus.Error) {
	s, derr := d.lookup(name)
	if derr != nil {
		return 0, derr
	}
	ctx, cancel := opContext()
	defer cancel()
	s.mu.Lock()
	w, err := s.conn.Create(ctx, path)
	if err != nil {
		s.mu.Unlock()
		return 0, dbusErr(err)
	}
	s.next++
	id := s.next
	s.writers[id] = w
	s.mu.Unlock()
	return id, nil
}

// Write appends data to an open writing handle on the named device.
func (d *Daemon) Write(name string, id uint64, data []byte) *dbus.Error {
	s, derr := d.lookup(name)
	if derr != nil {
		return derr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.writers[id]
	if w == nil {
		return dbusError(ErrNotExistName, "no open file")
	}
	n, err := w.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return dbusErr(err)
	}
	return nil
}

// Mkdir creates a directory on the named device.
func (d *Daemon) Mkdir(name, path string) *dbus.Error {
	s, derr := d.lookup(name)
	if derr != nil {
		return derr
	}
	ctx, cancel := opContext()
	defer cancel()
	s.mu.Lock()
	err := s.conn.Mkdir(ctx, path)
	s.mu.Unlock()
	if err != nil {
		return dbusErr(err)
	}
	return nil
}

// Rename moves from to to on the named device.
func (d *Daemon) Rename(name, from, to string) *dbus.Error {
	s, derr := d.lookup(name)
	if derr != nil {
		return derr
	}
	ctx, cancel := opContext()
	defer cancel()
	s.mu.Lock()
	err := s.conn.Rename(ctx, from, to)
	s.mu.Unlock()
	if err != nil {
		return dbusErr(err)
	}
	return nil
}

// Remove deletes the path on the named device.
func (d *Daemon) Remove(name, path string) *dbus.Error {
	s, derr := d.lookup(name)
	if derr != nil {
		return derr
	}
	ctx, cancel := opContext()
	defer cancel()
	s.mu.Lock()
	err := s.conn.Remove(ctx, path)
	s.mu.Unlock()
	if err != nil {
		return dbusErr(err)
	}
	return nil
}

package files

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/shell/service/mtp"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
)

const mtpOpenTimeout = 30 * time.Second

type mtpClient interface {
	Devices(ctx context.Context) ([]mtp.Device, error)
	Open(ctx context.Context, name string) (vfs.Conn, error)
	Watch(ctx context.Context, changed func()) error
}

type serviceDevices struct{ client mtpClient }

func (s serviceDevices) List(ctx context.Context) ([]filebrowser.Device, error) {
	found, err := s.client.Devices(ctx)
	if err != nil {
		return nil, err
	}
	devices := make([]filebrowser.Device, len(found))
	for i, d := range found {
		name := d.Name
		devices[i] = filebrowser.Device{
			Server: vfs.Server{Scheme: vfs.MTP, Host: name}, Label: d.Label, Camera: d.Camera,
			Open: func(ctx context.Context) (vfs.Conn, string, error) {
				conn, err := s.client.Open(ctx, name)
				return conn, "", err
			},
		}
	}
	return devices, nil
}

func (s serviceDevices) Watch(changed func()) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := s.client.Watch(ctx, changed); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("files: mtp devices: %v", err)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func openMTPDirect(ctx context.Context, server vfs.Server) (vfs.Conn, error) {
	found, err := mtpfs.Devices(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range found {
		if d.Server() == server {
			return mtpfs.Open(ctx, d)
		}
	}
	return nil, fmt.Errorf("%w: %s", mtp.ErrGone, server.Host)
}

func isTrashArg(p string) bool {
	switch strings.ToLower(strings.TrimSuffix(p, "/")) {
	case "trash:", "trash:/", urischeme.Trash, "trash:///":
		return true
	}
	return false
}

func isMTPArg(p string) bool {
	return strings.HasPrefix(strings.ToLower(p), urischeme.MTP)
}

func (f *Files) locateMTP(p string) location {
	uri, ok := vfs.FromURI(p)
	if !ok {
		return location{path: p, err: fmt.Errorf("open %q: not an mtp location", p)}
	}
	loc, err := vfs.Parse(uri)
	if err != nil {
		return location{path: p, err: err}
	}
	if loc.Server.Scheme != vfs.MTP {
		return location{path: p, err: fmt.Errorf("open %q: not an mtp location", p)}
	}
	target := loc.String()
	mounts := f.mounts()
	if mounts == nil {
		return location{path: p, err: errors.New("mtp: no filesystem mounts")}
	}
	if !mounts.Mounted(loc.Server) {
		if f.cfg.OpenMTP == nil {
			return location{path: p, err: errors.New("mtp: no mtp service")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), mtpOpenTimeout)
		defer cancel()
		conn, err := f.cfg.OpenMTP(ctx, loc.Server)
		if err != nil {
			return location{path: p, err: err}
		}
		if err := mounts.Add(vfs.Mount{Server: loc.Server, Label: loc.Server.Host, Home: urischeme.MTP + loc.Server.Host + "/", Conn: conn}); err != nil {
			_ = conn.Close()
			if !mounts.Mounted(loc.Server) {
				return location{path: p, err: err}
			}
		}
	}
	if loc.Path != "/" {
		fsys, path, err := mounts.Resolve(target)
		if err != nil {
			return location{path: p, err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), mtpOpenTimeout)
		defer cancel()
		info, err := fsys.Stat(ctx, path)
		if err != nil {
			return location{path: p, err: err}
		}
		return location{path: target, isDir: info.IsDir}
	}
	return location{path: target, isDir: true}
}

func (f *Files) openLocations(paths []string) []location {
	found := make([]location, 0, len(paths))
	for _, p := range paths {
		switch {
		case isTrashArg(p):
			found = append(found, location{path: filebrowser.TrashLocation, isDir: true})
		case isMTPArg(p):
			found = append(found, f.locateMTP(p))
		default:
			found = append(found, locate([]string{p})...)
		}
	}
	return found
}

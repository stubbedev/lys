package groups

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/fileuri"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/udisks"
)

type fileObserver struct{}

func (fileObserver) Progress(fileops.Progress) {}
func (fileObserver) Resolve(c fileops.Conflict) fileops.Resolution {
	return fileops.Resolution{Action: fileops.KeepBoth, All: true}
}

func runFileOp(op fileops.Op) error {
	_, err := fileops.Start(op, fileObserver{}).Wait()
	return err
}

type RealFiles struct {
	conn   *dbus.Conn
	system *dbus.Conn

	indexOnce sync.Once
	index     *fileindex.Index
	indexErr  error

	resolverOnce sync.Once
	resolver     opener.Resolver
	spawner      *spawn.Spawner
}

func NewRealFiles(conn, system *dbus.Conn) *RealFiles {
	return &RealFiles{conn: conn, system: system}
}

func (r *RealFiles) searchIndex() (*fileindex.Index, error) {
	r.indexOnce.Do(func() {
		home, ok := xdg.OS.Home()
		if !ok {
			r.indexErr = errors.New("files: no home directory")
			return
		}
		r.index, r.indexErr = fileindex.Open(fileindex.Config{Roots: []string{home}})
	})
	return r.index, r.indexErr
}

func (r *RealFiles) Search(ctx context.Context, query string, limit int) ([]FileHit, error) {
	index, err := r.searchIndex()
	if err != nil {
		return nil, err
	}
	snap := index.Snapshot()
	if !snap.Ready {
		deadline := time.NewTimer(2 * time.Second)
		defer deadline.Stop()
		for !snap.Ready {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-deadline.C:
				break
			default:
				time.Sleep(10 * time.Millisecond)
				snap = index.Snapshot()
			}
			if snap.Ready {
				break
			}
			select {
			case <-deadline.C:
				snap = index.Snapshot()
				if snap.Ready {
					break
				}
				goto ready
			default:
			}
		}
	}
ready:
	hits, err := fileindex.Search(ctx, snap, fileindex.ParseQuery(query, 0), limit)
	if err != nil {
		return nil, err
	}
	out := make([]FileHit, len(hits))
	for i, h := range hits {
		out[i] = FileHit{Path: h.Path, Name: h.Name, Dir: h.Dir, Recent: h.Recent}
	}
	return out, nil
}

func (r *RealFiles) Read(ctx context.Context, path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return data, nil
}

func (r *RealFiles) Write(ctx context.Context, path string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func (r *RealFiles) List(ctx context.Context, dir string) ([]FileEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]FileEntry, 0, len(ents))
	for _, e := range ents {
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, FileEntry{Name: e.Name(), Dir: e.IsDir(), Size: info.Size()})
	}
	return out, nil
}

func (r *RealFiles) Move(ctx context.Context, paths []string, dest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return runFileOp(fileops.Move{Sources: paths, Dest: dest})
}

func (r *RealFiles) Copy(ctx context.Context, paths []string, dest string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return runFileOp(fileops.Copy{Sources: paths, Dest: dest})
}

func (r *RealFiles) Trash(ctx context.Context, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	bin, err := fileops.SystemBin()
	if err != nil {
		return err
	}
	return runFileOp(fileops.Trash{Bin: bin, Paths: paths})
}

func (r *RealFiles) trashDirs() ([]string, error) {
	data, ok := xdg.OS.DataHome()
	if !ok {
		return nil, errors.New("files: no XDG data home")
	}
	return []string{filepath.Join(data, "Trash")}, nil
}

func (r *RealFiles) TrashList(ctx context.Context) ([]TrashItem, error) {
	dirs, err := r.trashDirs()
	if err != nil {
		return nil, err
	}
	items, err := fileops.List(dirs)
	if err != nil {
		return nil, err
	}
	out := make([]TrashItem, len(items))
	for i, it := range items {
		row := TrashItem{Name: it.Name, Original: it.Original}
		if !it.Deleted.IsZero() {
			row.Deleted = it.Deleted.Format(time.RFC3339)
		}
		out[i] = row
	}
	return out, nil
}

func (r *RealFiles) Restore(ctx context.Context, name string) error {
	dirs, err := r.trashDirs()
	if err != nil {
		return err
	}
	items, err := fileops.List(dirs)
	if err != nil {
		return err
	}
	for _, it := range items {
		if it.Name == name || it.Original == name {
			return fileops.Restore(it)
		}
	}
	return fmt.Errorf("files: no trash item %q", name)
}

func (r *RealFiles) EmptyTrash(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dirs, err := r.trashDirs()
	if err != nil {
		return err
	}
	return runFileOp(fileops.EmptyTrash{Dirs: dirs})
}

func (r *RealFiles) Reveal(ctx context.Context, path string) error {
	if r.conn == nil {
		return errors.New("files: no session bus")
	}
	err := r.conn.Object("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1").
		CallWithContext(ctx, "org.freedesktop.FileManager1.ShowItems", 0, []string{fileuri.FromPath(path)}, "").Err
	if err != nil {
		return fmt.Errorf("files: reveal %s: %w", path, err)
	}
	return nil
}

func (r *RealFiles) resolve(ctx context.Context) opener.Resolver {
	r.resolverOnce.Do(func() {
		r.resolver = opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
		r.spawner = spawn.New()
	})
	_ = ctx
	return r.resolver
}

func (r *RealFiles) launchContext() desktopentry.LaunchContext {
	return desktopentry.LaunchContext{
		Spawner:  r.spawner,
		Terminal: func() (string, error) { return terminal.Detect("", os.Getenv) },
	}
}

func (r *RealFiles) Open(ctx context.Context, target, app string) error {
	res := r.resolve(ctx)
	lc := r.launchContext()
	if app == "" {
		return res.Open(target, lc)
	}
	for _, id := range desktopentry.FileIDsOf(app) {
		if a, ok := res.App(id); ok {
			parsed, err := opener.ParseTarget(target)
			if err != nil {
				return err
			}
			return a.Open(parsed.URI(), lc)
		}
	}
	return fmt.Errorf("files: no app %q", app)
}

func (r *RealFiles) udisks() *udisks.Client {
	if r.system == nil {
		return nil
	}
	return udisks.New(r.system)
}

func (r *RealFiles) Drives(ctx context.Context) ([]Drive, error) {
	client := r.udisks()
	if client == nil {
		return nil, errors.New("files: no system bus")
	}
	vols, err := client.Volumes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Drive, len(vols))
	for i, v := range vols {
		out[i] = Drive{
			Object: string(v.Object), Label: v.Label, MountPoints: v.MountPoints,
			Removable: v.Removable, Locked: v.Locked,
		}
	}
	return out, nil
}

func (r *RealFiles) Mount(ctx context.Context, object string) (string, error) {
	client := r.udisks()
	if client == nil {
		return "", errors.New("files: no system bus")
	}
	return client.Mount(ctx, dbus.ObjectPath(object))
}

func (r *RealFiles) Unmount(ctx context.Context, object string) error {
	client := r.udisks()
	if client == nil {
		return errors.New("files: no system bus")
	}
	return client.Unmount(ctx, dbus.ObjectPath(object))
}

func (r *RealFiles) Eject(ctx context.Context, object string) error {
	client := r.udisks()
	if client == nil {
		return errors.New("files: no system bus")
	}
	vols, err := client.Volumes(ctx)
	if err != nil {
		return err
	}
	for _, v := range vols {
		if strings.EqualFold(string(v.Object), object) {
			return client.Eject(ctx, v)
		}
	}
	return fmt.Errorf("files: no volume %s", object)
}

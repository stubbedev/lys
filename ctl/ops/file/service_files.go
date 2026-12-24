package file

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/filemanager"
	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/mounttable"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/netfs"
	"github.com/stubbedev/lys/desktop/vfs/passwords"
	"github.com/stubbedev/lys/lib/recentfiles"
	"github.com/stubbedev/lys/lib/sshagent"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/mtp"
)

// files is what the operations need of files. A location is a path, or the
// URL of one on a server or a phone, whose password is empty when none was
// given.
type files interface {
	Search(context.Context, Query) ([]Found, error)
	// Openings gives each of the targets the app called name, or its own when
	// that is empty.
	Openings(ctx context.Context, targets []launch.Target, name string) ([]Opening, error)
	Open(context.Context, []Opening) error
	Reveal(ctx context.Context, locations []string) error
	List(ctx context.Context, location, password string) ([]Entry, error)
	Read(ctx context.Context, part Part, password string) (Read, error)
	// Write puts text in place of all that the file holds.
	Write(ctx context.Context, path, text string) error
	Copy(context.Context, Transfer) (Transferred, error)
	Move(context.Context, Transfer) (Transferred, error)
	Trash(ctx context.Context, paths []string) error
	Trashed(context.Context) ([]Trashed, error)
	Restore(context.Context, Trashed) error
	EmptyTrash(context.Context) error
}

func onDisk(c *dial.Connections) op.Service[files] {
	session := sessionBus(c)
	return op.Service[files]{
		Kind: session.Kind,
		Dial: func(context.Context) (files, error) {
			home, ok := xdg.OS.Home()
			if !ok {
				return nil, errors.New("there is no home directory")
			}
			return filesService{
				home: home, session: session.Dial,
				trashes: func() []string { return fileops.SystemDirs(home, mounttable.CurrentUser()) },
			}, nil
		},
	}
}

// filesService works on the files itself, and asks the session bus only
// for a password, a phone or the file manager.
type filesService struct {
	home    string
	session func(context.Context) (*dbus.Conn, error)
	// trashes are the folders of the trashes, one for each drive.
	trashes func() []string
}

func (s filesService) Search(ctx context.Context, q Query) ([]Found, error) {
	in := s.home
	if q.In != "" {
		in = q.In
		if info, err := os.Stat(in); err != nil {
			return nil, err
		} else if !info.IsDir() {
			return nil, fmt.Errorf("%s is no folder", in)
		}
	}
	recent, err := recentfiles.DefaultPath(xdg.OS)
	if err != nil {
		return nil, err
	}
	index, err := fileindex.Read(ctx, fileindex.Config{Roots: []string{in}, Rules: fileindex.Rules{ShowHidden: q.Hidden}, RecentPath: recent})
	if err != nil {
		return nil, err
	}
	index.Recent = slices.DeleteFunc(index.Recent, func(path string) bool { return !vfs.Within(path, in) })
	hits, err := fileindex.Search(ctx, index, fileindex.ParseQuery(q.Words, 0), q.Limit)
	if err != nil {
		return nil, err
	}
	found := make([]Found, len(hits))
	for i, hit := range hits {
		found[i] = Found{Path: hit.Path, Folder: hit.Dir, Recent: hit.Recent}
	}
	return found, nil
}

func (s filesService) Openings(_ context.Context, targets []launch.Target, name string) ([]Opening, error) {
	apps := launch.On(s.session)
	with := apps.Opener
	if name != "" {
		app, err := apps.Find(name)
		if err != nil {
			return nil, err
		}
		with = func(launch.Target) (desktopentry.App, error) { return app, nil }
	}
	openings := make([]Opening, len(targets))
	for i, target := range targets {
		app, err := with(target)
		if err != nil {
			return nil, err
		}
		openings[i] = Opening{Target: target, App: app}
	}
	return openings, nil
}

// Open starts each app once, on all the targets that it opens.
func (s filesService) Open(_ context.Context, openings []Opening) error {
	var order []desktopentry.App
	each := map[string][]launch.Target{}
	for _, o := range openings {
		if len(each[o.App.ID]) == 0 {
			order = append(order, o.App)
		}
		each[o.App.ID] = append(each[o.App.ID], o.Target)
	}
	apps := launch.On(s.session)
	for _, app := range order {
		if err := apps.Launch(app, each[app.ID]); err != nil {
			return err
		}
	}
	return nil
}

func (s filesService) Reveal(ctx context.Context, locations []string) error {
	shown := make([]string, len(locations))
	for i, location := range locations {
		if shown[i] = location; vfs.IsRemote(location) {
			shown[i] = vfs.URI(location)
			continue
		}
		if _, err := os.Lstat(location); err != nil {
			return err
		}
	}
	conn, err := s.session(ctx)
	if err != nil {
		return err
	}
	return filemanager.ShowItems(ctx, conn, shown, os.Getenv(xdg.ActivationTokenEnv))
}

// reach connects to every server among locations. Closing what it returns
// disconnects them.
func (s filesService) reach(ctx context.Context, password string, locations ...string) (*vfs.Mounts, error) {
	mounts := vfs.NewMounts()
	for _, location := range locations {
		at, err := vfs.Parse(location)
		if err != nil || at.IsLocal() || mounts.Mounted(at.Server) {
			if err != nil {
				return nil, errors.Join(err, mounts.Close())
			}
			continue
		}
		conn, err := s.server(ctx, at, password)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("connect to %s: %w", at.Server, err), mounts.Close())
		}
		if err := mounts.Add(vfs.Mount{Server: at.Server, Conn: conn}); err != nil {
			return nil, errors.Join(err, conn.Close(), mounts.Close())
		}
	}
	return mounts, nil
}

func (s filesService) server(ctx context.Context, at vfs.Location, password string) (vfs.Conn, error) {
	if at.Server.Scheme == vfs.MTP {
		return s.phone(ctx, at.Server.Host)
	}
	login := vfs.Credentials{User: at.Server.User, Domain: at.Server.Domain, Password: password}
	var unread error
	if password == "" {
		var kept vfs.Credentials
		var found bool
		if kept, found, unread = s.kept(ctx, at.Server); found {
			login = kept
		}
	}
	conn, err := netfs.Connect(ctx, at, vfs.Access{Credentials: login, Trust: netfs.SystemTrust(s.home)}, netfs.Options{AgentSocket: os.Getenv(sshagent.SocketEnv)})
	if errors.Is(err, vfs.ErrAuth) {
		return nil, op.Errorf(op.Refused, "%w; give the password, or let the file manager keep it", errors.Join(err, unread))
	}
	if key, ok := errors.AsType[*vfs.HostKeyError](err); ok && !key.Changed {
		return nil, fmt.Errorf("%w; connect with the file manager first to trust it", err)
	}
	if _, ok := errors.AsType[*vfs.CertificateError](err); ok {
		return nil, fmt.Errorf("%w; connect with the file manager instead to trust it", err)
	}
	return conn, err
}

// kept is the login the file manager keeps for srv.
func (s filesService) kept(ctx context.Context, srv vfs.Server) (vfs.Credentials, bool, error) {
	conn, err := s.session(ctx)
	if err != nil {
		return vfs.Credentials{}, false, err
	}
	return passwords.Lookup(ctx, client.NewKeychain(conn), srv)
}

// sharedConn is a phone the desktop has mounted already, which it keeps.
type sharedConn struct{ vfs.Conn }

func (sharedConn) Close() error { return nil }

func (s filesService) phone(ctx context.Context, name string) (vfs.Conn, error) {
	bus, err := s.session(ctx)
	if err != nil {
		return nil, err
	}
	phones := mtp.NewClient(bus)
	devices, err := phones.Devices(ctx)
	if err != nil {
		return nil, err
	}
	conn, err := phones.Open(ctx, name)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(devices, func(d mtp.Device) bool { return d.Name == name && d.Mounted }) {
		return sharedConn{conn}, nil
	}
	return conn, nil
}

func (s filesService) List(ctx context.Context, location, password string) (entries []Entry, err error) {
	mounts, err := s.reach(ctx, password, location)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, mounts.Close()) }()
	fsys, path, err := mounts.Resolve(location)
	if err != nil {
		return nil, err
	}
	infos, err := fsys.ReadDir(ctx, path)
	if err != nil {
		return nil, err
	}
	entries = make([]Entry, len(infos))
	for i, info := range infos {
		entries[i] = Entry{
			Name: info.Name, Location: vfs.Join(location, info.Name),
			Folder: info.IsDir, Link: info.Link, Size: info.Size, Modified: info.Modified,
		}
	}
	slices.SortFunc(entries, func(a, b Entry) int { return strings.Compare(a.Name, b.Name) })
	return entries, nil
}

// job answers the conflicts of a file operation and keeps what it skips.
type job struct {
	existing fileops.Action
	skipped  []string
}

func (*job) Progress(fileops.Progress) {}

func (j *job) Resolve(c fileops.Conflict) fileops.Resolution {
	if j.existing == fileops.Skip {
		j.skipped = append(j.skipped, c.Source)
	}
	return fileops.Resolution{Action: j.existing}
}

// run does o until it is done or ctx ends.
func (j *job) run(ctx context.Context, o fileops.Op) error {
	running := fileops.Start(o, j)
	defer context.AfterFunc(ctx, running.Cancel)()
	_, err := running.Wait()
	return err
}

func actionFor(e Existing) fileops.Action {
	switch e {
	case Replace:
		return fileops.Replace
	case Skip:
		return fileops.Skip
	default:
		return fileops.KeepBoth
	}
}

func (s filesService) transfer(ctx context.Context, t Transfer, operation func(*vfs.Mounts) fileops.Op) (done Transferred, err error) {
	mounts, err := s.reach(ctx, t.Password, append(slices.Clone(t.Sources), t.To)...)
	if err != nil {
		return Transferred{}, err
	}
	defer func() { err = errors.Join(err, mounts.Close()) }()
	j := &job{existing: actionFor(t.Existing)}
	err = j.run(ctx, operation(mounts))
	done = Transferred{To: t.To, Skipped: j.skipped}
	for _, source := range t.Sources {
		if !slices.Contains(j.skipped, source) {
			done.Files = append(done.Files, source)
		}
	}
	return done, err
}

func (s filesService) Copy(ctx context.Context, t Transfer) (Transferred, error) {
	return s.transfer(ctx, t, func(mounts *vfs.Mounts) fileops.Op {
		return fileops.Copy{Sources: t.Sources, Dest: t.To, Mounts: mounts}
	})
}

func (s filesService) Move(ctx context.Context, t Transfer) (Transferred, error) {
	return s.transfer(ctx, t, func(mounts *vfs.Mounts) fileops.Op {
		return fileops.Move{Sources: t.Sources, Dest: t.To, Mounts: mounts}
	})
}

func (s filesService) Trash(ctx context.Context, paths []string) error {
	bin, err := fileops.SystemBin()
	if err != nil {
		return err
	}
	return new(job).run(ctx, fileops.Trash{Bin: bin, Paths: paths})
}

func (s filesService) Trashed(context.Context) ([]Trashed, error) {
	items, err := fileops.List(s.trashes())
	if err != nil {
		return nil, err
	}
	trashed := make([]Trashed, len(items))
	for i, item := range items {
		trashed[i] = Trashed{Name: item.Name, Path: item.Original, Trashed: item.Deleted, Trash: item.Dir}
	}
	return trashed, nil
}

func (s filesService) Restore(_ context.Context, t Trashed) error {
	return fileops.Restore(fileops.Item{Dir: t.Trash, Name: t.Name, Original: t.Path, Deleted: t.Trashed})
}

func (s filesService) EmptyTrash(ctx context.Context) error {
	return new(job).run(ctx, fileops.EmptyTrash{Dirs: s.trashes()})
}

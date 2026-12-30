// Package notestest is a notes service for the tests of what asks one: a real
// one over a folder and a trash of the test's own.
package notestest

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fileops"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/notes/history"
	"github.com/stubbedev/lys/notes/home"
	"github.com/stubbedev/lys/notes/index"
	"github.com/stubbedev/lys/notes/internal/bin"
	"github.com/stubbedev/lys/notes/internal/client/clientbus"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notesbus"
	"github.com/stubbedev/lys/notes/service"
)

// Silent is a service.Signals that tells nobody.
type Silent struct{}

func (Silent) Notes(notesapi.NotesEvent) {}

// Notes is a service of a test and where its files are.
type Notes struct {
	*service.Service
	// Dir is the folder of the notes, Trash that of the files deleted from it.
	Dir, Trash string
	// Chosen is the choice of a folder that was kept, and KeepErr why the next one
	// is not.
	Chosen  string
	KeepErr error
	// Keeping runs before a choice is kept, and Following before deleted files
	// follow the notes to another folder.
	Keeping, Following func()
	// Disk is what the service has of the file system.
	Disk home.Disk
	// Now is what time it is for the service.
	Now  time.Time
	data string
	t    testing.TB
}

// Put writes the file of a note as another program does.
func (n *Notes) Put(id notesapi.ID, text string) {
	n.t.Helper()
	at := filepath.Join(n.Dir, string(id))
	if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o700), os.WriteFile(at, []byte(text), 0o600)); err != nil {
		n.t.Fatal(err)
	}
	if err := n.Refresh(n.t.Context()); err != nil {
		n.t.Fatal(err)
	}
}

// Text is what the file of a note holds, false for one that is not there.
func (n *Notes) Text(id notesapi.ID) (string, bool) {
	n.t.Helper()
	text, err := os.ReadFile(filepath.Join(n.Dir, string(id)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		n.t.Fatal(err)
	}
	return string(text), err == nil
}

// Restart is the service started again, over what the one before left on the disk.
func (n *Notes) Restart() {
	n.t.Helper()
	n.Service = n.open(Silent{})
}

type followed struct {
	n *Notes
	bin.Bin
}

func (f followed) Follow(from, to string) error {
	f.n.Following()
	return f.Bin.Follow(from, to)
}

func (n *Notes) disk() home.Disk {
	return home.Disk{
		One:   func(a, b string) (bool, error) { return n.Disk.One(a, b) },
		Room:  func(dir string) (uint64, error) { return n.Disk.Room(dir) },
		Link:  func(old, name string) error { return n.Disk.Link(old, name) },
		Place: func(old, name string) error { return n.Disk.Place(old, name) },
	}
}

// New is a service of no notes at the time of now, that tells signals. It is
// closed when the test ends.
func New(t testing.TB, now time.Time, signals service.Signals) *Notes {
	t.Helper()
	data := t.TempDir()
	n := &Notes{Dir: filepath.Join(data, "notes"), Trash: filepath.Join(data, "Trash", "files"), Now: now, Disk: home.SystemDisk(), Keeping: func() {}, Following: func() {}, data: data, t: t}
	n.Service = n.open(signals)
	return n
}

func (n *Notes) open(signals service.Signals) *service.Service {
	n.t.Helper()
	homes := home.Chosen{Usual: n.Dir, Save: func(choice string) error {
		n.Keeping()
		if n.KeepErr == nil {
			n.Chosen = choice
		}
		return n.KeepErr
	}}
	found, err := index.Open(n.t.Context(), filepath.Join(n.data, "index.db"))
	if err != nil {
		n.t.Fatal(err)
	}
	versions, err := history.Open(n.t.Context(), filepath.Join(n.data, "versions.db"))
	if err != nil {
		n.t.Fatal(err)
	}
	n.t.Cleanup(func() {
		if err := errors.Join(found.Close(), versions.Close()); err != nil {
			n.t.Error(err)
		}
	})
	s, err := service.New(n.t.Context(), service.Config{
		Homes: homes, Home: n.Chosen, Disk: n.disk(), Index: found, History: versions, Signals: signals,
		Bin: followed{n, bin.Bin{To: fileops.Bin{DataHome: n.data, UID: os.Getuid(), Volume: fileops.SystemVolume, Now: func() time.Time { return n.Now }}}},
		Now: func() time.Time { return n.Now }, After: func(time.Duration) <-chan time.Time { return nil }, Log: func(err error) { n.t.Log(err) },
	})
	if err != nil {
		n.t.Fatal(err)
	}
	return s
}

// Window is a Notes window that only writes down what it is asked.
type Window struct {
	*Notes
	mu    sync.Mutex
	asked []string
}

// Asked are what the window was, each with the token that came with it.
func (w *Window) Asked() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.asked)
}

func (w *Window) ask(what ...string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.asked = append(w.asked, strings.Join(what, " "))
}

// Open implements clientbus.Host.
func (w *Window) Open(id notesapi.ID, token string) { w.ask("open", string(id), token) }

// OpenSmall implements clientbus.Host.
func (w *Window) OpenSmall(id notesapi.ID, token string) { w.ask("open small", string(id), token) }

// Search implements clientbus.Host.
func (w *Window) Search(words, token string) { w.ask("search", words, token) }

// Write implements clientbus.Host.
func (w *Window) Write(token string) { w.ask("write", token) }

// WriteSmall implements clientbus.Host.
func (w *Window) WriteSmall(token string) { w.ask("write small", token) }

// ServeWindow serves a window over the notes of n on conn until the test ends.
func ServeWindow(t testing.TB, conn *dbus.Conn, n *Notes) *Window {
	t.Helper()
	w := &Window{Notes: n}
	release, err := clientbus.Serve(conn, w)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return w
}

// Serve serves a New service on conn until the test ends.
func Serve(t testing.TB, conn *dbus.Conn, now time.Time) *Notes {
	t.Helper()
	n := New(t, now, notesbus.Signals{Conn: conn, Failed: func(err error) { t.Log(err) }})
	release, err := notesbus.Serve(conn, n.Service)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return n
}

package opener

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/xdg"
)

// indexHang stops a test whose index never builds again; it bounds a
// hang, never the work counted.
const indexHang = 10 * time.Second

// indexDirs points the XDG directories and $PATH of the process at fresh
// directories, the data home's applications directory not made yet.
func indexDirs(t *testing.T) (apps, config, bin string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "in*dex[1]{a,b}?")
	data, config, bin := filepath.Join(root, "data"), filepath.Join(root, "config"), filepath.Join(root, "bin")
	for _, dir := range []string{config, bin} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(xdg.DataHomeEnv, data)
	t.Setenv(xdg.DataDirsEnv, filepath.Join(root, "nodata"))
	t.Setenv(xdg.ConfigHomeEnv, config)
	t.Setenv(xdg.ConfigDirsEnv, filepath.Join(root, "noconfig"))
	t.Setenv("PATH", bin)
	if err := os.WriteFile(filepath.Join(bin, "prog"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(data, "applications"), config, bin
}

func writeEntry(t *testing.T, dir, id, exec string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := "[Desktop Entry]\nType=Application\nName=" + id + "\nExec=" + exec + "\nMimeType=text/plain;\n"
	if err := os.WriteFile(filepath.Join(dir, id+".desktop"), []byte(entry), 0o644); err != nil {
		t.Fatal(err)
	}
}

// countingIndex is the system index, counting its builds.
func countingIndex(t *testing.T) (*Index, *atomic.Int32) {
	t.Helper()
	builds := &atomic.Int32{}
	ix := watchIndex(func() indexSources { return sourcesOf(xdg.OS) }, func() built { builds.Add(1); return scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())) })
	t.Cleanup(ix.Close)
	return ix, builds
}

func ids(r Resolver) []string {
	var out []string
	for _, a := range r.All() {
		out = append(out, a.ID)
	}
	return out
}

// awaitApps waits for builds until the index lists want, failing past
// indexHang.
func awaitApps(t *testing.T, ix *Index, want []string) {
	t.Helper()
	deadline := time.After(indexHang)
	for {
		if r, ok := ix.Resolver(); ok && slices.Equal(ids(r), want) {
			return
		}
		select {
		case <-ix.landed:
		case <-deadline:
			r, _ := ix.Resolver()
			t.Fatalf("the index lists %q, want %q", ids(r), want)
		}
	}
}

// Every lookup rescanned the application directories and $PATH (#765):
// lookups now read the index's last build, and only a change builds it
// again.
func TestIndexLookupsReadTheLastBuild(t *testing.T) {
	apps, _, _ := indexDirs(t)
	writeEntry(t, apps, "one", "prog")
	ix, builds := countingIndex(t)
	awaitApps(t, ix, []string{"one.desktop"})
	for range 10 {
		if r, ok := ix.Resolver(); !ok || len(r.Apps(mediatype.Text)) != 1 {
			t.Fatal("a lookup after the first build found no app for text/plain")
		}
	}
	if n := builds.Load(); n != 1 {
		t.Fatalf("ten lookups built the index %d times, want the one first build", n)
	}
}

// An app installed after the index was built, in an applications
// directory that did not exist yet, and one installed later in it, are
// listed once they land.
func TestIndexFollowsAppsInstalledLater(t *testing.T) {
	apps, _, _ := indexDirs(t)
	ix, _ := countingIndex(t)
	awaitApps(t, ix, nil)
	writeEntry(t, apps, "one", "prog")
	awaitApps(t, ix, []string{"one.desktop"})
	writeEntry(t, filepath.Join(apps, "sub"), "two", "prog")
	awaitApps(t, ix, []string{"one.desktop", "sub-two.desktop"})
	if err := os.Remove(filepath.Join(apps, "one.desktop")); err != nil {
		t.Fatal(err)
	}
	awaitApps(t, ix, []string{"sub-two.desktop"})
}

// An applications directory reached through a symlink, swapped for one
// to another tree, as a system switch swaps its profile, lists the new
// tree's apps.
func TestIndexFollowsASwappedSymlink(t *testing.T) {
	apps, _, _ := indexDirs(t)
	data := filepath.Dir(apps)
	root := filepath.Dir(data)
	first, second := filepath.Join(root, "first"), filepath.Join(root, "second")
	writeEntry(t, filepath.Join(first, "applications"), "one", "prog")
	writeEntry(t, filepath.Join(second, "applications"), "two", "prog")
	if err := os.Symlink(first, data); err != nil {
		t.Fatal(err)
	}
	ix, _ := countingIndex(t)
	awaitApps(t, ix, []string{"one.desktop"})
	swap := filepath.Join(root, "swap")
	if err := os.Symlink(second, swap); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(swap, data); err != nil {
		t.Fatal(err)
	}
	awaitApps(t, ix, []string{"two.desktop"})
}

// indexed is an index over one app that runs prog and one that waits
// for tool to be installed, and the directories it reads.
type indexed struct {
	*testing.T
	ix                *Index
	builds            *atomic.Int32
	apps, config, bin string
}

func startIndexed(t *testing.T) *indexed {
	t.Helper()
	apps, config, bin := indexDirs(t)
	writeEntry(t, apps, "one", "prog")
	writeEntry(t, apps, "tooled", "tool")
	ix, builds := countingIndex(t)
	awaitApps(t, ix, []string{"one.desktop"})
	return &indexed{T: t, ix: ix, builds: builds, apps: apps, config: config, bin: bin}
}

// install writes a program and renames it into $PATH.
func (x *indexed) install(name string, mode os.FileMode) {
	x.Helper()
	tmp := filepath.Join(x.TempDir(), name)
	x.write(tmp, mode)
	if err := os.Rename(tmp, filepath.Join(x.bin, name)); err != nil {
		x.Fatal(err)
	}
}

func (x *indexed) write(path string, mode os.FileMode) {
	x.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
		x.Fatal(err)
	}
}

func (x *indexed) chmod(path string, mode os.FileMode) {
	x.Helper()
	if err := os.Chmod(path, mode); err != nil {
		x.Fatal(err)
	}
}

func (x *indexed) remove(path string) {
	x.Helper()
	if err := os.Remove(path); err != nil {
		x.Fatal(err)
	}
}

// wantBuilds waits for the changes made to settle and for the index to
// list want, and checks how often that built it.
func (x *indexed) wantBuilds(builds int32, want ...string) {
	x.Helper()
	awaitApps(x.T, x.ix, want)
	time.Sleep(2 * changesSettle)
	if got := x.builds.Swap(0); got != builds {
		x.Errorf("%d builds, want %d", got, builds)
	}
	if r, _ := x.ix.Resolver(); !slices.Equal(ids(r), want) {
		x.Errorf("the index lists %q, want %q", ids(r), want)
	}
}

func TestTheIndexIsBuiltOnceForEachChangeThatCanChangeIt(t *testing.T) {
	for name, change := range map[string]struct {
		make   func(x *indexed)
		builds int32
		want   []string
	}{
		"writing to an installed program": {
			make: func(x *indexed) {
				f, err := os.OpenFile(filepath.Join(x.bin, "prog"), os.O_WRONLY|os.O_APPEND, 0)
				if err != nil {
					x.Fatal(err)
				}
				defer f.Close()
				for range 100 {
					if _, err := f.Write(make([]byte, 4096)); err != nil {
						x.Fatal(err)
					}
				}
			},
			want: []string{"one.desktop"},
		},
		"replacing an installed program": {
			make: func(x *indexed) { x.remove(filepath.Join(x.bin, "prog")); x.install("prog", 0o755) },
			want: []string{"one.desktop"},
		},
		"a program no app names": {
			make: func(x *indexed) { x.install("other", 0o755) },
			want: []string{"one.desktop"},
		},
		"a missing program installed": {
			make:   func(x *indexed) { x.install("tool", 0o755) },
			builds: 1,
			want:   []string{"one.desktop", "tooled.desktop"},
		},
		"a missing program written, then made executable": {
			make: func(x *indexed) {
				x.write(filepath.Join(x.bin, "tool"), 0o600)
				x.wantBuilds(0, "one.desktop")
				x.chmod(filepath.Join(x.bin, "tool"), 0o755)
			},
			builds: 1,
			want:   []string{"one.desktop", "tooled.desktop"},
		},
		"a program no longer executable": {
			make:   func(x *indexed) { x.chmod(filepath.Join(x.bin, "prog"), 0o644) },
			builds: 1,
		},
		"a program removed": {
			make:   func(x *indexed) { x.remove(filepath.Join(x.bin, "prog")) },
			builds: 1,
		},
		"a burst of new entries": {
			make: func(x *indexed) {
				for _, id := range []string{"a", "b", "c", "d"} {
					writeEntry(x.T, x.apps, id, "prog")
				}
			},
			builds: 1,
			want:   []string{"a.desktop", "b.desktop", "c.desktop", "d.desktop", "one.desktop"},
		},
		"an entry changed in place": {
			make:   func(x *indexed) { writeEntry(x.T, x.apps, "tooled", "prog") },
			builds: 1,
			want:   []string{"one.desktop", "tooled.desktop"},
		},
		"a mimeapps.list written": {
			make:   func(x *indexed) { x.write(filepath.Join(x.config, desktopentry.MimeAppsList), 0o600) },
			builds: 1,
			want:   []string{"one.desktop"},
		},
		"a desktop's mimeapps.list written": {
			make:   func(x *indexed) { x.write(filepath.Join(x.config, "sway-"+desktopentry.MimeAppsList), 0o600) },
			builds: 1,
			want:   []string{"one.desktop"},
		},
		"another file of a configuration directory": {
			make: func(x *indexed) { x.write(filepath.Join(x.config, "zsh_history"), 0o600) },
			want: []string{"one.desktop"},
		},
		"the applications directory gone and made anew": {
			make: func(x *indexed) {
				if err := os.RemoveAll(x.apps); err != nil {
					x.Fatal(err)
				}
				x.wantBuilds(1)
				writeEntry(x.T, x.apps, "back", "prog")
			},
			builds: 1,
			want:   []string{"back.desktop"},
		},
		"a $PATH directory gone and made anew": {
			make: func(x *indexed) {
				if err := os.RemoveAll(x.bin); err != nil {
					x.Fatal(err)
				}
				x.wantBuilds(1)
				if err := os.Mkdir(x.bin, 0o755); err != nil {
					x.Fatal(err)
				}
				x.install("prog", 0o755)
			},
			builds: 1,
			want:   []string{"one.desktop"},
		},
		"the first of a configuration directory's missing parents made": {
			make: func(x *indexed) {
				dir := filepath.Join(filepath.Dir(x.config), "noconfig")
				if err := os.Mkdir(dir, 0o755); err != nil {
					x.Fatal(err)
				}
				x.wantBuilds(1, "one.desktop")
				x.write(filepath.Join(dir, desktopentry.MimeAppsList), 0o600)
			},
			builds: 1,
			want:   []string{"one.desktop"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			x := startIndexed(t)
			x.builds.Store(0)
			change.make(x)
			x.wantBuilds(change.builds, change.want...)
		})
	}
}

func TestABurstThatNeverSettlesIsBuiltForAtItsLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		events := make(chan fsd.Event)
		go func() {
			for {
				select {
				case events <- fsd.Event{}:
					time.Sleep(changesSettle / 2)
				case <-t.Context().Done():
					return
				}
			}
		}()
		start := time.Now()
		c, ok := waitOn(nil, sourceFeeds{files: feed{events: events}}, sourceDirs{}, nil)
		if !ok || !c.read {
			t.Fatalf("wait = %+v, %v; want a file read whole", c, ok)
		}
		if waited := time.Since(start); waited != changesLimit {
			t.Errorf("waited %v for a burst that never settles, want %v", waited, changesLimit)
		}
	})
}

func TestLostEventsSetTheWatchesUpAnew(t *testing.T) {
	for name, of := range map[string]func(errs <-chan error) sourceFeeds{
		"files":    func(errs <-chan error) sourceFeeds { return sourceFeeds{files: feed{errs: errs}} },
		"programs": func(errs <-chan error) sourceFeeds { return sourceFeeds{programs: feed{errs: errs}} },
		"anchors":  func(errs <-chan error) sourceFeeds { return sourceFeeds{anchors: feed{errs: errs}} },
	} {
		synctest.Test(t, func(t *testing.T) {
			errs := make(chan error)
			go func() {
				errs <- errors.New("watch broke")
				errs <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
			}()
			if c, ok := waitOn(nil, of(errs), sourceDirs{}, nil); !ok || !c.moved {
				t.Errorf("%s losing events = %+v, %v; want the watches set up anew", name, c, ok)
			}
		})
	}
}

func TestAWatchErrorThatLostNoEventsIsNoChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		errs, stop := make(chan error), make(chan struct{})
		go func() {
			errs <- errors.New("watch broke")
			time.Sleep(time.Hour)
			close(stop)
		}()
		if c, ok := waitOn(stop, sourceFeeds{files: feed{errs: errs}}, sourceDirs{}, nil); ok {
			t.Errorf("a watch error alone = %+v", c)
		}
	})
}

// A watched directory itself coming or going, or a name a source path
// goes through, may lead a source path elsewhere; any other name does not.
func TestWhatMovesASourcePath(t *testing.T) {
	dirs := sourceDirs{
		roots:    map[string]struct{}{"/usr/bin": {}},
		anchored: map[string][]string{"/run": {"current-system"}},
	}
	for path, want := range map[string]bool{
		"/usr/bin":                true,
		"/run/current-system":     true,
		"/usr/bin/prog":           false,
		"/run/media":              false,
		"/run/current-system/bin": false,
		"/usr":                    false,
	} {
		if got := dirs.moved(fsd.Event{Kind: fsd.Delete, Path: path}); got != want {
			t.Errorf("a change at %s moves = %t, want %t", path, got, want)
		}
	}
}

func TestWaitWaitsForTheFirstBuildAndResolverNever(t *testing.T) {
	apps, _, _ := indexDirs(t)
	writeEntry(t, apps, "one", "prog")
	release := make(chan struct{})
	ix := watchIndex(func() indexSources { return sourcesOf(xdg.OS) }, func() built { <-release; return scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())) })
	t.Cleanup(ix.Close)
	if _, ok := ix.Resolver(); ok {
		t.Fatal("Resolver answered before the first build landed")
	}
	waited := make(chan Resolver, 1)
	go func() { waited <- ix.Wait() }()
	select {
	case <-waited:
		t.Fatal("Wait answered before the first build landed")
	case <-time.After(10 * time.Millisecond):
	}
	close(release)
	select {
	case r := <-waited:
		if got := ids(r); !slices.Equal(got, []string{"one.desktop"}) {
			t.Fatalf("Wait answered %q, want the first build's one.desktop", got)
		}
	case <-time.After(indexHang):
		t.Fatal("Wait never answered after the first build landed")
	}
}

func TestOpenerOverTheIndexScansOnce(t *testing.T) {
	apps, _, _ := indexDirs(t)
	writeEntry(t, apps, "one", "prog")
	ix, builds := countingIndex(t)
	open := Opener(ix.Wait, func() (string, error) { return "", os.ErrNotExist }, testSpawner(t))
	for range 3 {
		if handled, err := open("gopher://example.com", ""); handled || err != nil {
			t.Fatalf("a scheme no app declares = %v %v, want unhandled", handled, err)
		}
	}
	if n := builds.Load(); n != 1 {
		t.Fatalf("three opens built the index %d times, want the one first build", n)
	}
}

func TestAnIndexWatchesTheSourcesItsEnvironmentNames(t *testing.T) {
	env := func(name string) string {
		return map[string]string{
			"HOME": "/home/ada", "PATH": "/opt/bin:/usr/bin",
			xdg.DataHomeEnv: "/data", xdg.DataDirsEnv: "/share",
			xdg.ConfigHomeEnv: "/config", xdg.ConfigDirsEnv: "/etc/xdg",
		}[name]
	}
	got := sourcesOf(env)
	want := indexSources{
		trees:    []string{"/data/applications", "/share/applications"},
		programs: []string{"/opt/bin", "/usr/bin"},
		lists:    []string{"/config", "/etc/xdg"},
	}
	if !slices.Equal(got.trees, want.trees) || !slices.Equal(got.programs, want.programs) || !slices.Equal(got.lists, want.lists) {
		t.Errorf("sources = %+v, want %+v", got, want)
	}
}

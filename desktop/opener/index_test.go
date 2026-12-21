package opener

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/lib/waittest"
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
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_DATA_DIRS", filepath.Join(root, "nodata"))
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_CONFIG_DIRS", filepath.Join(root, "noconfig"))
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
	ix := watchIndex(func() indexSources { return sourcesOf(xdg.OS) }, func() Resolver { builds.Add(1); return Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())) })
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
		case <-ix.built:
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
		if r, ok := ix.Resolver(); !ok || len(r.Apps("text/plain")) != 1 {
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

// A program appearing on $PATH, or a mimeapps.list changing, builds the
// index again; another file of a configuration directory does not.
func TestIndexRebuildsOnlyForWhatABuildReads(t *testing.T) {
	_, config, bin := indexDirs(t)
	w, err := watchSources(sourcesOf(xdg.OS))
	if err != nil {
		t.Fatal(err)
	}
	defer w.close()
	for _, tc := range []struct {
		path string
		want bool
	}{
		{filepath.Join(bin, "foot"), true},
		{filepath.Join(config, desktopentry.MimeAppsList), true},
		{filepath.Join(config, "sway-"+desktopentry.MimeAppsList), true},
		{filepath.Join(config, "zsh_history"), false},
		{filepath.Join(filepath.Dir(config), "data"), true},
		{filepath.Join(filepath.Dir(config), "unrelated"), false},
	} {
		if got := w.relevant(fsd.Event{Path: tc.path, Kind: fsd.Create}); got != tc.want {
			t.Errorf("%s changing rebuilds %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestLostEventsBuildTheIndexAgain(t *testing.T) {
	w := &sourceWatch{}
	for name, lose := range map[string]func(trees, flat chan error) chan error{
		"trees": func(trees, _ chan error) chan error { return trees },
		"flat":  func(_, flat chan error) chan error { return flat },
	} {
		trees, flat := make(chan error), make(chan error)
		stop := make(chan struct{})
		changed := make(chan bool, 1)
		go func() { changed <- w.waitOn(stop, nil, trees, nil, flat) }()
		lost := lose(trees, flat)
		lost <- errors.New("watch broke")
		lost <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
		if !waittest.For(t, changed, name+" losing events to end the wait") {
			t.Errorf("%s losing events did not build the index again", name)
		}
		close(stop)
	}
	trees, stop := make(chan error), make(chan struct{})
	changed := make(chan bool, 1)
	go func() { changed <- w.waitOn(stop, nil, trees, nil, nil) }()
	trees <- errors.New("watch broke")
	close(stop)
	if waittest.For(t, changed, "stop to end the wait") {
		t.Error("a watch error that lost no events built the index again")
	}
}

func TestWaitWaitsForTheFirstBuildAndResolverNever(t *testing.T) {
	apps, _, _ := indexDirs(t)
	writeEntry(t, apps, "one", "prog")
	release := make(chan struct{})
	ix := watchIndex(func() indexSources { return sourcesOf(xdg.OS) }, func() Resolver { <-release; return Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())) })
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
			"XDG_DATA_HOME": "/data", "XDG_DATA_DIRS": "/share",
			"XDG_CONFIG_HOME": "/config", "XDG_CONFIG_DIRS": "/etc/xdg",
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

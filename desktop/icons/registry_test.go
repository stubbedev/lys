package icons

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/icons/iconname"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
)

const quietWindow = 300 * time.Millisecond

func TestDefaultPath(t *testing.T) {
	t.Setenv(xdg.DataHomeEnv, "/data")
	t.Setenv("HOME", "/home/u")
	if got, _ := DefaultPath(); got != "/data/lys-shell/icons" {
		t.Errorf("with XDG_DATA_HOME: %q", got)
	}
	// Empty or relative is ignored, as the XDG spec says.
	for _, ignored := range []string{"", "relative/data"} {
		t.Setenv(xdg.DataHomeEnv, ignored)
		if got, _ := DefaultPath(); got != "/home/u/.local/share/lys-shell/icons" {
			t.Errorf("with XDG_DATA_HOME %q: %q, want the HOME fallback", ignored, got)
		}
	}
	_ = os.Unsetenv(xdg.DataHomeEnv)
	if got, _ := DefaultPath(); got != "/home/u/.local/share/lys-shell/icons" {
		t.Errorf("from HOME: %q", got)
	}
	_ = os.Unsetenv("HOME")
	if _, err := DefaultPath(); !errors.Is(err, ErrHomeNotSet) {
		t.Errorf("neither set: err = %v, want ErrHomeNotSet", err)
	}
}

func TestEnsureSetup(t *testing.T) {
	base := t.TempDir()
	r := RegistryAt(base)
	if r.IsValid() {
		t.Fatal("an empty base is valid")
	}
	if err := r.EnsureSetup(); err != nil {
		t.Fatal(err)
	}
	if !r.IsValid() {
		t.Error("not valid after EnsureSetup")
	}
	if got := readFile(t, filepath.Join(base, "index.theme")); got != indexThemeContent {
		t.Errorf("index.theme = %q", got)
	}
	// An existing index.theme is the user's and stays.
	writeIcon(t, base, "index.theme", "mine")
	if err := r.EnsureSetup(); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(base, "index.theme")); got != "mine" {
		t.Errorf("index.theme overwritten: %q", got)
	}

	file := writeIcon(t, t.TempDir(), "file", "")
	if err := RegistryAt(file).EnsureSetup(); !isDirectoryError(err) {
		t.Errorf("under a file: err = %v, want a DirectoryError", err)
	}
}

func TestThemeSearchPaths(t *testing.T) {
	data := t.TempDir()
	system := filepath.Join(data, identity.Name, "icons")
	if err := os.MkdirAll(system, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(xdg.DataDirsEnv, data+"::/nonexistent")
	r := RegistryAt("/user/icons")

	got := r.ThemeSearchPaths([]string{"/usr/share/icons", system, "/user/icons", "/home/u/.icons"})
	want := []string{"/user/icons", system, "/usr/share/icons", "/home/u/.icons"}
	if !slices.Equal(got, want) {
		t.Errorf("ThemeSearchPaths = %v, want %v (the roots first, never twice)", got, want)
	}
	// A refresh over its own output changes nothing.
	if again := r.ThemeSearchPaths(got); !slices.Equal(again, want) {
		t.Errorf("refreshed = %v, want %v", again, want)
	}
}

func TestRegistryWatchStopWaitsForARunningCallback(t *testing.T) {
	r := RegistryAt(t.TempDir())
	if err := r.EnsureSetup(); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 16)
	var finished atomic.Int32
	stop, err := r.Watch(func() {
		started <- struct{}{}
		time.Sleep(100 * time.Millisecond)
		finished.Add(1)
	})
	if err != nil {
		t.Fatal(err)
	}
	writeIcon(t, r.IconsDir(), "ld-a-symbolic.svg", "")
	waittest.For(t, started, "a change reported for an installed icon")
	stop()
	done := finished.Load()
	if done == 0 {
		t.Fatal("stop returned while the callback was still running")
	}
	writeIcon(t, r.IconsDir(), "ld-b-symbolic.svg", "")
	time.Sleep(quietWindow)
	if got := finished.Load(); got != done {
		t.Errorf("%d callbacks ran after stop returned", got-done)
	}
}

func TestRegistryWatchRunsAfterLostEvents(t *testing.T) {
	events := make(chan fsd.Event)
	errs := make(chan error)
	var changes atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		followChanges(events, errs, func() { changes.Add(1) })
	}()
	errs <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
	errs <- errors.New("watch broke")
	close(events)
	waittest.For(t, done, "the watch to end once its events close")
	if got := changes.Load(); got != 1 {
		t.Errorf("lost events then a watch error ran onChange %d times, want once", got)
	}
}

func TestRegistryWatch(t *testing.T) {
	r := RegistryAt(t.TempDir())
	if err := r.EnsureSetup(); err != nil {
		t.Fatal(err)
	}
	dir := r.IconsDir()
	existing := writeIcon(t, dir, "ld-a-symbolic.svg", "")
	changes := make(chan struct{}, 16)
	stop, err := r.Watch(func() { changes <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	// One operation can tick more than once (a rename's MOVED_FROM and
	// MOVED_TO may straddle two reads), so a step consumes its whole
	// burst: everything until the watch has been quiet for a while.
	quiet := func() {
		for {
			select {
			case <-changes:
			case <-time.After(quietWindow):
				return
			}
		}
	}
	changed := func(what string) {
		t.Helper()
		waittest.For(t, changes, "a change reported for "+what)
		quiet()
	}
	unchanged := func(what string) {
		t.Helper()
		select {
		case <-changes:
			t.Errorf("%s: a change was reported", what)
			quiet()
		case <-time.After(quietWindow):
		}
	}

	// Rewriting an icon in place resolves the same file: no refresh.
	if err := os.WriteFile(existing, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	unchanged("rewrite in place")

	writeIcon(t, dir, "ld-b-symbolic.svg", "")
	changed("install")
	if err := os.Rename(filepath.Join(dir, "ld-b-symbolic.svg"), filepath.Join(dir, "ld-c-symbolic.svg")); err != nil {
		t.Fatal(err)
	}
	changed("rename")
	if err := os.Remove(existing); err != nil {
		t.Fatal(err)
	}
	changed("remove")

	stop()
	writeIcon(t, dir, "ld-d-symbolic.svg", "")
	unchanged("after stop")

	if _, err := RegistryAt(filepath.Join(t.TempDir(), "absent")).Watch(func() {}); err == nil {
		t.Error("watching a missing directory succeeded")
	}
}

func TestErrorTexts(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&FetchError{Slug: "x", Source: "cdn", Status: 404}, "cannot fetch icon 'x' from cdn: HTTP 404 Not Found"},
		{&FetchError{Slug: "x", Source: "cdn", Status: 413}, "cannot fetch icon 'x' from cdn: HTTP 413 Payload Too Large"},
		{&FetchError{Slug: "x", Source: "cdn", Status: 599}, "cannot fetch icon 'x' from cdn: HTTP 599 <unknown status code>"},
		{&WriteError{Path: "/p", Err: syscall.EACCES}, "cannot write icon to '/p': permission denied"},
		{&DeleteError{Name: "n", Err: syscall.EACCES}, "cannot delete icon 'n': permission denied"},
		{&InvalidSourceError{Name: "nope", Available: "a, b"}, "unknown icon source 'nope', expected one of: a, b"},
	} {
		if got := tc.err.Error(); got != tc.want {
			t.Errorf("%T: %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestSources(t *testing.T) {
	if s, err := SourceByCLIName("tabler-filled"); err != nil || s.Prefix != "tbf" {
		t.Errorf("tabler-filled = %+v %v", s, err)
	}
	_, err := SourceByCLIName("nope")
	if want := "unknown icon source 'nope', expected one of: tabler, tabler-filled, simple-icons, material, lucide"; err == nil || err.Error() != want {
		t.Errorf("unknown source: %v, want %q", err, want)
	}
	for _, tc := range []struct {
		source       Source
		url, install string
	}{
		{Tabler, "https://unpkg.com/@tabler/icons@latest/icons/outline/home.svg", "tb-home-symbolic"},
		{TablerFilled, "https://unpkg.com/@tabler/icons@latest/icons/filled/home.svg", "tbf-home-symbolic"},
		{SimpleIcons, "https://unpkg.com/simple-icons@latest/icons/home.svg", "si-home-symbolic"},
		{Material, "https://cdn.jsdelivr.net/npm/@material-symbols/svg-400/outlined/home.svg", "md-home-symbolic"},
		{Lucide, "https://unpkg.com/lucide-static@latest/icons/home.svg", "ld-home-symbolic"},
	} {
		if got := tc.source.CDNURL("home"); got != tc.url {
			t.Errorf("%s url = %q", tc.source.CLIName, got)
		}
		if got := tc.source.InstalledName("home"); got != tc.install {
			t.Errorf("%s installed name = %q", tc.source.CLIName, got)
		}
		if release, ok := tc.source.PinnedRelease("home"); ok {
			t.Errorf("%s pins home to %s, which its latest release has", tc.source.CLIName, release)
		}
	}
	if got := AllPrefixes(); !slices.Equal(got, []string{"tb", "tbf", "si", "md", "ld", "lys", "cm"}) {
		t.Errorf("AllPrefixes = %v", got)
	}
}

func isDirectoryError(err error) bool {
	_, ok := errors.AsType[*DirectoryError](err)
	return ok
}

func TestSystemIconRootsFollowTheSystemDataDirectories(t *testing.T) {
	for _, c := range []struct {
		name, dataDirs string
		want           []string
	}{
		{"unset, the spec's defaults", "", []string{"/usr/local/share/lys-shell/icons", "/usr/share/lys-shell/icons"}},
		{"the absolute entries, then /usr/share", "/a:relative::/b", []string{"/a/lys-shell/icons", "/b/lys-shell/icons", "/usr/share/lys-shell/icons"}},
		{"/usr/share named, once", "/usr/share:/a", []string{"/usr/share/lys-shell/icons", "/a/lys-shell/icons"}},
		{"relative entries alone", "relative", []string{"/usr/local/share/lys-shell/icons", "/usr/share/lys-shell/icons"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			env := func(name string) string {
				if name == xdg.DataDirsEnv {
					return c.dataDirs
				}
				return ""
			}
			if got := systemIconRoots(env); !slices.Equal(got, c.want) {
				t.Errorf("systemIconRoots = %q, want %q", got, c.want)
			}
		})
	}
}

func TestSystemIconPathsAreTheExistingAbsoluteRoots(t *testing.T) {
	cwd, data := t.TempDir(), t.TempDir()
	system := filepath.Join(data, identity.Name, "icons")
	for _, dir := range []string{system, filepath.Join(cwd, "relative", identity.Name, "icons")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(cwd)
	t.Setenv(xdg.DataDirsEnv, "relative:/nonexistent:"+data)
	got := SystemIconPaths()
	if len(got) == 0 || got[0] != system {
		t.Fatalf("SystemIconPaths = %q, want %s first", got, system)
	}
	for _, root := range got {
		if !filepath.IsAbs(root) || !exists(root) {
			t.Errorf("SystemIconPaths lists %q, which is relative or missing", root)
		}
	}
}

func TestADroppedSlugIsFetchedFromTheLastReleaseWithIt(t *testing.T) {
	for slug, url := range map[string]string{
		"microsoft":        "https://unpkg.com/simple-icons@12.4.0/icons/microsoft.svg",
		"microsoftoutlook": "https://unpkg.com/simple-icons@12.4.0/icons/microsoftoutlook.svg",
		"slack":            "https://unpkg.com/simple-icons@15.22.0/icons/slack.svg",
		"yahoo":            "https://unpkg.com/simple-icons@9.21.0/icons/yahoo.svg",
	} {
		if got := SimpleIcons.CDNURL(slug); got != url {
			t.Errorf("%s url = %q, want %q", slug, got, url)
		}
		if got := SimpleIcons.InstalledName(slug); got != iconname.Symbolic("si-"+slug) {
			t.Errorf("%s installs as %q", slug, got)
		}
	}
	if got, want := Lucide.CDNURL("slack"), "https://unpkg.com/lucide-static@latest/icons/slack.svg"; got != want {
		t.Errorf("a pin of Simple Icons reached Lucide: %q, want %q", got, want)
	}
}

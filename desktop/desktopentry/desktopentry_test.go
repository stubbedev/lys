package desktopentry

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/posixlocale"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func write(t *testing.T, dir, rel, body string) string {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func setLocale(t *testing.T, env map[string]string) {
	t.Helper()
	for _, k := range []string{"LANGUAGE", posixlocale.AllEnv, posixlocale.Messages, posixlocale.LangEnv} {
		t.Setenv(k, env[k])
	}
}

// localizedName is the Name of an entry of body read for the locales an
// environment of env asks for.
func localizedName(t *testing.T, env map[string]string, body string) string {
	t.Helper()
	locales := i18n.LocalesOf(i18n.Languages(func(k string) string { return env[k] }))
	kf, err := ParseKeyFile([]byte("[Desktop Entry]\nName=Files\n"+body), locales)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := kf.LocaleString(DesktopGroup, "Name")
	return v
}

func TestKeyFileStringsListsAndLocales(t *testing.T) {
	if v := localizedName(t, map[string]string{posixlocale.LangEnv: "de_DE.UTF-8"}, "Name[de]=Dateien\n"); v != "Dateien" {
		t.Errorf("localized name = %q", v)
	}
	if v := localizedName(t, map[string]string{posixlocale.LangEnv: "fr_FR"}, "Name[de]=Dateien\n"); v != "Files" {
		t.Errorf("fallback name = %q", v)
	}
	kf, err := ParseKeyFile([]byte("# c\n[Desktop Entry]\nComment=a\\sb\\nc\nKeywords=one;two\\;half;three;\nNoDisplay=true\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := kf.String(DesktopGroup, "Comment"); v != "a b\nc" {
		t.Errorf("escapes = %q", v)
	}
	if got := kf.List(DesktopGroup, "Keywords"); !reflect.DeepEqual(got, []string{"one", "two;half", "three"}) {
		t.Errorf("list = %q", got)
	}
	if !kf.Bool(DesktopGroup, "NoDisplay") || kf.Bool(DesktopGroup, "Missing") {
		t.Error("booleans")
	}
}

func TestMalformedKeyFilesAreRefused(t *testing.T) {
	for _, body := range []string{"Name=x\n", "[Desktop Entry]\nnot a pair\n", "[Desktop Entry\n"} {
		if _, err := ParseKeyFile([]byte(body), nil); err == nil {
			t.Errorf("%q must not parse", body)
		}
	}
}

func TestLanguagesWiden(t *testing.T) {
	localesOf := func(lang string) []string {
		return i18n.LocalesOf(i18n.Languages(func(k string) string { return map[string]string{posixlocale.LangEnv: lang}[k] }))
	}
	if got := localesOf("sr_RS.UTF-8@latin"); !reflect.DeepEqual(got, []string{"sr_RS@latin", "sr_RS", "sr@latin", "sr"}) {
		t.Errorf("got %q", got)
	}
	for _, l := range []string{"", "C", "C.UTF-8", "POSIX"} {
		if got := localesOf(l); got != nil {
			t.Errorf("%q = %q, want none", l, got)
		}
	}
}

func TestEntryNamesFollowLANGUAGEBeforeLANG(t *testing.T) {
	const names = "Name[de]=Dateien\nName[en_US]=Files (US)\nName[nl]=Bestanden\n"
	if v := localizedName(t, map[string]string{"LANGUAGE": "de:en", posixlocale.LangEnv: "en_US.UTF-8"}, names); v != "Dateien" {
		t.Errorf("LANGUAGE=de:en, LANG=en_US: name = %q, want the German one", v)
	}
	if v := localizedName(t, map[string]string{"LANGUAGE": "ja:nl_BE", posixlocale.LangEnv: "en_US.UTF-8"}, names); v != "Bestanden" {
		t.Errorf("LANGUAGE=ja:nl_BE, LANG=en_US: name = %q, want the Dutch one", v)
	}
	if v := localizedName(t, map[string]string{"LANGUAGE": "ja", posixlocale.LangEnv: "en_US.UTF-8"}, names); v != "Files (US)" {
		t.Errorf("LANGUAGE=ja, LANG=en_US: name = %q, want LANG's after the untranslated ja", v)
	}
}

func TestEntryNamesWithoutLANGUAGEFollowTheFirstSetCategory(t *testing.T) {
	const names = "Name[de]=Dateien\nName[en_US]=Files (US)\nName[nl]=Bestanden\n"
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{posixlocale.AllEnv: "nl_NL.UTF-8", posixlocale.Messages: "de_DE.UTF-8", posixlocale.LangEnv: "en_US.UTF-8"}, "Bestanden"},
		{map[string]string{posixlocale.Messages: "de_DE.UTF-8", posixlocale.LangEnv: "en_US.UTF-8"}, "Dateien"},
		{map[string]string{posixlocale.LangEnv: "en_US.UTF-8"}, "Files (US)"},
		{map[string]string{posixlocale.AllEnv: "C", posixlocale.LangEnv: "de_DE.UTF-8"}, "Files"},
		{map[string]string{}, "Files"},
	} {
		if v := localizedName(t, c.env, names); v != c.want {
			t.Errorf("%v: name = %q, want %q", c.env, v, c.want)
		}
	}
}

func appsFixture(t *testing.T) (string, string) {
	t.Helper()
	bin := t.TempDir()
	tool := filepath.Join(bin, "mytool")
	fdtest.WriteExecutable(t, tool, []byte("#!/bin/sh\n"))
	t.Setenv("PATH", bin)
	dir := t.TempDir()
	write(t, dir, "mytool.desktop", "[Desktop Entry]\nType=Application\nName=My Tool\nExec=mytool %U\nIcon=mytool\nActions=new;ghost;\n\n[Desktop Action new]\nName=New Window\nExec=mytool --new\n")
	write(t, dir, "kde/sub.desktop", "[Desktop Entry]\nType=Application\nName=Sub\nExec=mytool\n")
	write(t, dir, "missing.desktop", "[Desktop Entry]\nType=Application\nName=Gone\nExec=not-installed-anywhere\n")
	write(t, dir, "tryexec.desktop", "[Desktop Entry]\nType=Application\nName=Try\nTryExec=not-installed-anywhere\nExec=mytool\n")
	write(t, dir, "hidden.desktop", "[Desktop Entry]\nType=Application\nName=Hidden\nHidden=true\nExec=mytool\n")
	write(t, dir, "link.desktop", "[Desktop Entry]\nType=Link\nName=Example\nURL=https://example.com\n")
	write(t, dir, "nodisplay.desktop", "[Desktop Entry]\nType=Application\nName=NoDisplay\nNoDisplay=true\nExec=mytool\n")
	return dir, tool
}

func TestAllAppsAppliesGioLoadRules(t *testing.T) {
	dir, _ := appsFixture(t)
	var ids []string
	for _, a := range AllApps([]string{dir}, nil) {
		ids = append(ids, a.ID)
	}
	want := map[string]bool{"mytool.desktop": true, "kde-sub.desktop": true, "nodisplay.desktop": true}
	if len(ids) != len(want) {
		t.Fatalf("ids = %v", ids)
	}
	for _, id := range ids {
		if !want[id] {
			t.Errorf("unexpected app %s (hidden, missing Exec/TryExec, and links are not apps)", id)
		}
	}
}

func TestAnEarlierDirWinsADesktopID(t *testing.T) {
	dir, _ := appsFixture(t)
	user := t.TempDir()
	write(t, user, "mytool.desktop", "[Desktop Entry]\nType=Application\nName=User Tool\nExec=mytool\n")
	a, ok := FindApp([]string{user, dir}, "mytool.desktop", nil)
	if !ok || a.DisplayName() != "User Tool" {
		t.Errorf("found %q", a.DisplayName())
	}
	// A Hidden entry in the earlier dir still claims the id.
	write(t, user, "mytool.desktop", "[Desktop Entry]\nType=Application\nName=U\nHidden=true\nExec=mytool\n")
	if _, ok := FindApp([]string{user, dir}, "mytool.desktop", nil); ok {
		t.Error("a Hidden override must mask the system entry")
	}
}

func TestShouldShowAndShownIn(t *testing.T) {
	dir, _ := appsFixture(t)
	nd, _ := FindApp([]string{dir}, "nodisplay.desktop", nil)
	if nd.ShouldShow(nil) {
		t.Error("NoDisplay must not show")
	}
	kf, _ := ParseKeyFile([]byte("[Desktop Entry]\nOnlyShowIn=GNOME;\nNotShowIn=KDE;\n"), nil)
	a := App{file: kf}
	if !a.ShownIn([]string{"GNOME"}) || a.ShownIn([]string{"KDE"}) || a.ShownIn([]string{"sway"}) {
		t.Error("OnlyShowIn/NotShowIn")
	}
	kf, _ = ParseKeyFile([]byte("[Desktop Entry]\nNotShowIn=KDE;\n"), nil)
	a = App{file: kf}
	if !a.ShownIn([]string{"sway"}) || a.ShownIn([]string{"KDE"}) {
		t.Error("NotShowIn only")
	}
}

func TestExpandExecFieldCodes(t *testing.T) {
	dir, _ := appsFixture(t)
	a, _ := FindApp([]string{dir}, "mytool.desktop", nil)
	for execLine, want := range map[string][]string{
		"mytool %U":              {"mytool"},
		"mytool %i --name %c":    {"mytool", "--icon", "mytool", "--name", "My Tool"},
		"mytool 100%% --file=%f": {"mytool", "100%", "--file="},
		"mytool %k":              {"mytool", a.Path},
		"'my tool' \"a b\"":      {"my tool", "a b"},
	} {
		got, err := a.ExpandExec(execLine)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("ExpandExec(%q) = %q %v, want %q", execLine, got, err, want)
		}
	}
	if _, err := a.ExpandExec("mytool 'unbalanced"); err == nil {
		t.Error("an unparseable Exec must be an error")
	}
}

// Files given to an Exec go where its codes say: a list code takes
// them all, one argument each, and a word around it keeps its text at
// either end; a single code, or none, takes the first alone, the rest
// left for another launch. A path code given a remote URI is an error
// for every target the launch would take.
func TestExpandExecOverFiles(t *testing.T) {
	dir, _ := appsFixture(t)
	a, _ := FindApp([]string{dir}, "mytool.desktop", nil)
	targets := func(uris ...string) []launchTarget {
		out := make([]launchTarget, len(uris))
		for i, u := range uris {
			out[i] = newLaunchTarget(u)
		}
		return out
	}
	for _, tc := range []struct {
		exec string
		uris []string
		want []string
		took int
	}{
		{"app %F", []string{"file:///a", "file:///b%20c"}, []string{"app", "/a", "/b c"}, 2},
		{"app --files=%F. end", []string{"file:///a", "file:///b", "file:///c"}, []string{"app", "--files=/a", "/b", "/c.", "end"}, 3},
		{"app %U", []string{"file:///a", "https://x/y"}, []string{"app", "file:///a", "https://x/y"}, 2},
		{"app %f", []string{"file:///a", "file:///b"}, []string{"app", "/a"}, 1},
		{"app --uri=%u", []string{"https://x/y", "file:///b"}, []string{"app", "--uri=https://x/y"}, 1},
		{"app", []string{"file:///a", "file:///b"}, []string{"app", "/a"}, 1},
		{"app %U", nil, []string{"app"}, 0},
	} {
		got, took, err := a.expandExec(tc.exec, targets(tc.uris...))
		if err != nil || !slices.Equal(got, tc.want) || took != tc.took {
			t.Errorf("expandExec(%q, %q) = %q took %d, %v; want %q took %d", tc.exec, tc.uris, got, took, err, tc.want, tc.took)
		}
	}
	for _, tc := range []struct {
		exec string
		uris []string
		took int
	}{
		{"app %f", []string{"https://x/y", "file:///b"}, 1},
		{"app %F", []string{"file:///a", "https://x/y", "file:///b"}, 3},
		{"app", []string{"sftp://h/a"}, 1},
	} {
		if got, took, err := a.expandExec(tc.exec, targets(tc.uris...)); err == nil || took != tc.took || got != nil {
			t.Errorf("expandExec(%q, %q) = %q took %d, %v; want an error taking %d", tc.exec, tc.uris, got, took, err, tc.took)
		}
	}
}

// OpenAll runs an app whose Exec takes a list once with every file,
// and one that takes a single file once for each; a file a launch
// cannot take fails that launch alone, named in the error.
func TestOpenAllRunsOnceForAListAndOnceAFileOtherwise(t *testing.T) {
	dbustest.Session(t)
	sp := testSpawner(t)
	bin, out := t.TempDir(), t.TempDir()
	fdtest.WriteExecutable(t, filepath.Join(bin, "rectool"), []byte("#!/bin/sh\nfor a; do printf '[%s]' \"$a\"; done > \""+out+"/$$\"\n"))
	t.Setenv("PATH", bin+":/bin:/usr/bin:"+os.Getenv("PATH"))
	dir := t.TempDir()
	write(t, dir, "list.desktop", "[Desktop Entry]\nType=Application\nName=List\nExec=rectool %F\n")
	write(t, dir, "single.desktop", "[Desktop Entry]\nType=Application\nName=Single\nExec=rectool %f\n")
	runs := func(want int) []string {
		t.Helper()
		var lines []string
		waittest.Until(t, func() bool {
			des, err := os.ReadDir(out)
			if err != nil || len(des) != want {
				return false
			}
			lines = lines[:0]
			for _, de := range des {
				data, err := os.ReadFile(filepath.Join(out, de.Name()))
				if err != nil || len(data) == 0 {
					return false
				}
				lines = append(lines, string(data))
			}
			return true
		}, "the launched app to record its arguments")
		slices.Sort(lines)
		for _, de := range must(os.ReadDir(out)) {
			if err := os.Remove(filepath.Join(out, de.Name())); err != nil {
				t.Fatal(err)
			}
		}
		return lines
	}
	uris := []string{"file:///tmp/a", "file:///tmp/b%20c"}
	list, _ := FindApp([]string{dir}, "list.desktop", nil)
	if err := list.OpenAll(uris, LaunchContext{Spawner: sp}); err != nil {
		t.Fatal(err)
	}
	if got := runs(1); !slices.Equal(got, []string{"[/tmp/a][/tmp/b c]"}) {
		t.Errorf("a list Exec ran %q, want one run with both files", got)
	}
	single, _ := FindApp([]string{dir}, "single.desktop", nil)
	err := single.OpenAll(append(uris, "https://example.com/x"), LaunchContext{Spawner: sp})
	if err == nil || !strings.Contains(err.Error(), "https://example.com/x") {
		t.Errorf("a single-file Exec given a remote URI = %v, want an error naming it", err)
	}
	if got := runs(2); !slices.Equal(got, []string{"[/tmp/a]", "[/tmp/b c]"}) {
		t.Errorf("a single-file Exec ran %q, want one run per local file", got)
	}
	if err := single.OpenAll(nil, LaunchContext{Spawner: sp}); err == nil {
		t.Error("opening nothing ran the app")
	}
}

func testSpawner(t *testing.T) *spawn.Spawner {
	t.Helper()
	sp := spawn.New()
	t.Cleanup(sp.Settle)
	return sp
}

// An entry that has to run its Exec opens nothing with no Spawner to
// start it, and says so.
func TestLaunchWithNoSpawnerRunsNothing(t *testing.T) {
	dbustest.Session(t)
	bin := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	fdtest.WriteExecutable(t, filepath.Join(bin, "marktool"), []byte("#!/bin/sh\ntouch \""+marker+"\"\n"))
	t.Setenv("PATH", bin+":/bin:/usr/bin:"+os.Getenv("PATH"))
	dir := t.TempDir()
	write(t, dir, "mark.desktop", "[Desktop Entry]\nType=Application\nName=Mark\nExec=marktool\n")
	a, ok := FindApp([]string{dir}, "mark.desktop", nil)
	if !ok {
		t.Fatal("fixture app not found")
	}
	for name, launch := range map[string]func() error{
		"Launch":     func() error { return a.Launch(LaunchContext{}) },
		"LaunchArgs": func() error { return a.LaunchArgs([]string{"-x"}, LaunchContext{}) },
		"OpenAll":    func() error { return a.OpenAll([]string{"file:///tmp/a"}, LaunchContext{}) },
	} {
		if err := launch(); !errors.Is(err, ErrNoSpawner) || !strings.Contains(err.Error(), "mark.desktop") {
			t.Errorf("%s with no spawner = %v, want ErrNoSpawner naming the entry", name, err)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("an entry with no spawner ran: %v", err)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestActions(t *testing.T) {
	dir, _ := appsFixture(t)
	a, _ := FindApp([]string{dir}, "mytool.desktop", nil)
	if got := a.Actions(); !reflect.DeepEqual(got, []string{"new"}) {
		t.Errorf("actions = %q (an action without a group is dropped)", got)
	}
	if a.ActionName("new") != "New Window" {
		t.Errorf("action name = %q", a.ActionName("new"))
	}
	if err := a.LaunchAction("ghost", LaunchContext{}); err == nil {
		t.Error("an unknown action must be an error")
	}
}

// Installed lists the apps AllApps does and the top-level links a
// launcher shows; a nested link, a hidden one and one without a URL are
// not.
func TestInstalledListsAppsAndLinks(t *testing.T) {
	dir, _ := appsFixture(t)
	write(t, dir, "kde/nested.desktop", "[Desktop Entry]\nType=Link\nName=Nested\nURL=https://nested.example\n")
	write(t, dir, "hiddenlink.desktop", "[Desktop Entry]\nType=Link\nName=Hidden\nHidden=true\nURL=https://hidden.example\n")
	write(t, dir, "nourl.desktop", "[Desktop Entry]\nType=Link\nName=No URL\n")
	got := Installed([]string{dir}, nil)
	if len(got.Links) != 1 || got.Links[0].URL != "https://example.com" || got.Links[0].ID != "link.desktop" || got.Links[0].Name != "Example" {
		t.Errorf("links = %+v, want the one top-level link", got.Links)
	}
	if apps := AllApps([]string{dir}, nil); len(got.Apps) != len(apps) {
		t.Errorf("Installed lists %d apps, AllApps %d", len(got.Apps), len(apps))
	}
}

func TestLaunchRunsTheExecDetached(t *testing.T) {
	dbustest.Session(t)
	sp := testSpawner(t)
	bin := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	script := filepath.Join(bin, "marktool")
	fdtest.WriteExecutable(t, script, []byte("#!/bin/sh\necho \"$GIO_LAUNCHED_DESKTOP_FILE\" > \""+marker+"\"\n"))
	t.Setenv("PATH", bin+":/bin:/usr/bin:"+os.Getenv("PATH"))
	dir := t.TempDir()
	path := write(t, dir, "mark.desktop", "[Desktop Entry]\nType=Application\nName=Mark\nExec=marktool %u\n")
	a, ok := FindApp([]string{dir}, "mark.desktop", nil)
	if !ok {
		t.Fatal("fixture app not found")
	}
	if err := a.Launch(LaunchContext{Spawner: sp}); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool {
		data, err := os.ReadFile(marker)
		return err == nil && string(data) == path+"\n"
	}, "the launched app to record its desktop file")
}

// activated is an app that the session bus starts, recording what asks it to.
type activated struct{ asks dbustest.Var[asks] }

// asks is what an activated app was asked, and by whom last.
type asks struct {
	asked  []string
	sender dbus.Sender
}

func (a *activated) record(sender dbus.Sender, what string) *dbus.Error {
	a.asks.Update(func(was asks) asks { return asks{append(was.asked, what), sender} })
	return nil
}

func (a *activated) Activate(sender dbus.Sender, platform map[string]dbus.Variant) *dbus.Error {
	return a.record(sender, fmt.Sprint("activate ", platform["activation-token"].Value()))
}

func (a *activated) Open(sender dbus.Sender, uris []string, _ map[string]dbus.Variant) *dbus.Error {
	return a.record(sender, fmt.Sprint("open ", uris))
}

func (a *activated) ActivateAction(sender dbus.Sender, action string, _ []dbus.Variant, _ map[string]dbus.Variant) *dbus.Error {
	return a.record(sender, "action "+action)
}

func TestAnActivatedAppIsAskedOnTheSpawnersConnection(t *testing.T) {
	bus := dbustest.Start(t)
	app, owner := &activated{}, bus.Conn(t)
	if err := owner.Export(app, "/org/example/Mark", "org.freedesktop.Application"); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.RequestName("org.example.Mark", dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write(t, dir, "org.example.Mark.desktop", "[Desktop Entry]\nType=Application\nName=Mark\nDBusActivatable=true\nActions=new;\n\n[Desktop Action new]\nName=New\n")
	a, ok := FindApp([]string{dir}, "org.example.Mark.desktop", nil)
	if !ok {
		t.Fatal("fixture app not found")
	}
	given := bus.Conn(t)
	launch := LaunchContext{
		Spawner:         spawn.On(func(context.Context) (*dbus.Conn, error) { return given, nil }),
		ActivationToken: "tok",
	}
	if err := errors.Join(a.Launch(launch), a.OpenAll([]string{"file:///a"}, launch), a.LaunchAction("new", launch)); err != nil {
		t.Fatal(err)
	}
	if got, want := app.asks.Load(), []string{"activate tok", "open [file:///a]", "action new"}; !slices.Equal(got.asked, want) || got.sender != dbus.Sender(given.Names()[0]) {
		t.Errorf("%s asked %q, want %s to ask %q", got.sender, got.asked, given.Names()[0], want)
	}
	if err := a.Launch(LaunchContext{}); !errors.Is(err, ErrNoSpawner) || len(app.asks.Load().asked) != 3 {
		t.Errorf("without a spawner: %v, asked %q", err, app.asks.Load().asked)
	}
}

// A Terminal=true entry launches inside the context's terminal as
// `<terminal> -e <command>`, its field codes expanded with no files, in
// its Path and raised by the token; with no terminal it is refused,
// never run bare.
func TestLaunchRunsATerminalEntryInTheTerminal(t *testing.T) {
	dbustest.Session(t)
	sp := testSpawner(t)
	bin := t.TempDir()
	work := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	fdtest.WriteExecutable(t, filepath.Join(bin, "termtool"), []byte("#!/bin/sh\nfor a; do printf '[%s]' \"$a\"; done > \""+marker+"\"\necho \"|$PWD|$XDG_ACTIVATION_TOKEN\" >> \""+marker+"\"\n"))
	fdtest.WriteExecutable(t, filepath.Join(bin, "top"), []byte("#!/bin/sh\n"))
	t.Setenv("PATH", bin+":/bin:/usr/bin:"+os.Getenv("PATH"))
	dir := t.TempDir()
	path := write(t, dir, "top.desktop", "[Desktop Entry]\nType=Application\nName=Top\nTerminal=true\nIcon=top-icon\nPath="+work+"\nExec=top --file=%f %i %c %k %U\n")
	a, ok := FindApp([]string{dir}, "top.desktop", nil)
	if !ok {
		t.Fatal("fixture app not found")
	}
	ctx := LaunchContext{Spawner: sp, ActivationToken: "tok", Terminal: func() (string, error) { return "termtool", nil }}
	if err := a.Launch(ctx); err != nil {
		t.Fatal(err)
	}
	want := "[-e][top][--file=][--icon][top-icon][Top][" + path + "]|" + work + "|tok\n"
	waittest.Until(t, func() bool {
		data, err := os.ReadFile(marker)
		return err == nil && string(data) == want
	}, "the terminal to record the expanded command")

	if err := a.Launch(LaunchContext{Spawner: sp}); err == nil {
		t.Error("a terminal entry ran with no terminal to run in")
	}
	refused := errors.New("no terminal here")
	if err := a.Launch(LaunchContext{Spawner: sp, Terminal: func() (string, error) { return "", refused }}); !errors.Is(err, refused) {
		t.Errorf("a terminal that cannot be found launched with %v, want %v", err, refused)
	}
}

// A Terminal=true entry's desktop action runs inside the context's
// terminal as Launch runs the entry, in its Path and raised by the
// token; with no terminal it is refused, never run bare. Another entry's
// action runs bare.
func TestLaunchActionRunsATerminalEntrysActionInTheTerminal(t *testing.T) {
	dbustest.Session(t)
	sp := testSpawner(t)
	bin := t.TempDir()
	work := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	record := []byte("#!/bin/sh\nfor a; do printf '[%s]' \"$a\"; done > \"" + marker + "\"\necho \"|$PWD|$XDG_ACTIVATION_TOKEN\" >> \"" + marker + "\"\n")
	fdtest.WriteExecutable(t, filepath.Join(bin, "termtool"), record)
	fdtest.WriteExecutable(t, filepath.Join(bin, "top"), record)
	t.Setenv("PATH", bin+":/bin:/usr/bin:"+os.Getenv("PATH"))
	dir := t.TempDir()
	write(t, dir, "top.desktop", "[Desktop Entry]\nType=Application\nName=Top\nTerminal=true\nPath="+work+"\nExec=top\nActions=tree;\n\n[Desktop Action tree]\nName=Tree\nExec=top --tree %f\n")
	write(t, dir, "bare.desktop", "[Desktop Entry]\nType=Application\nName=Bare\nPath="+work+"\nExec=top\nActions=tree;\n\n[Desktop Action tree]\nName=Tree\nExec=top --tree\n")
	ran := func(want, what string) {
		t.Helper()
		waittest.Until(t, func() bool {
			data, err := os.ReadFile(marker)
			return err == nil && string(data) == want
		}, what)
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
	}
	a, ok := FindApp([]string{dir}, "top.desktop", nil)
	if !ok {
		t.Fatal("fixture app not found")
	}
	ctx := LaunchContext{Spawner: sp, ActivationToken: "tok", Terminal: func() (string, error) { return "termtool", nil }}
	if err := a.LaunchAction("tree", ctx); err != nil {
		t.Fatal(err)
	}
	ran("[-e][top][--tree]|"+work+"|tok\n", "the terminal to record the action's command")

	if err := a.LaunchAction("tree", LaunchContext{Spawner: sp}); err == nil || !strings.Contains(err.Error(), "none was given to run its action tree in") {
		t.Errorf("a terminal entry's action ran with no terminal to run in: %v", err)
	}
	refused := errors.New("no terminal here")
	if err := a.LaunchAction("tree", LaunchContext{Spawner: sp, Terminal: func() (string, error) { return "", refused }}); !errors.Is(err, refused) {
		t.Errorf("a terminal that cannot be found ran the action with %v, want %v", err, refused)
	}

	bare, ok := FindApp([]string{dir}, "bare.desktop", nil)
	if !ok {
		t.Fatal("fixture app not found")
	}
	if err := bare.LaunchAction("tree", ctx); err != nil {
		t.Fatal(err)
	}
	ran("[--tree]|"+work+"|tok\n", "the action to run bare")
}

// LaunchArgs runs the Exec with its file codes dropped and the caller's
// arguments after it, raised by the token, each argument one word; a
// terminal entry with no terminal to run in is refused, never run bare.
func TestLaunchArgsAppendsArgumentsToTheExec(t *testing.T) {
	dbustest.Session(t)
	sp := testSpawner(t)
	bin := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	fdtest.WriteExecutable(t, filepath.Join(bin, "argtool"), []byte("#!/bin/sh\nfor a; do printf '[%s]' \"$a\"; done > \""+marker+"\"\necho \"|$XDG_ACTIVATION_TOKEN\" >> \""+marker+"\"\n"))
	t.Setenv("PATH", bin+":/bin:/usr/bin:"+os.Getenv("PATH"))
	dir := t.TempDir()
	write(t, dir, "arg.desktop", "[Desktop Entry]\nType=Application\nName=Arg\nExec=argtool --name x %U\n")
	write(t, dir, "argterm.desktop", "[Desktop Entry]\nType=Application\nName=ArgTerm\nTerminal=true\nExec=argtool %u\n")
	a, ok := FindApp([]string{dir}, "arg.desktop", nil)
	if !ok {
		t.Fatal("fixture app not found")
	}
	if err := a.LaunchArgs([]string{"-compose", "to='a b',x=1"}, LaunchContext{Spawner: sp, ActivationToken: "tok"}); err != nil {
		t.Fatal(err)
	}
	want := "[--name][x][-compose][to='a b',x=1]|tok\n"
	waittest.Until(t, func() bool {
		data, err := os.ReadFile(marker)
		return err == nil && string(data) == want
	}, "the launched app to record its arguments")

	term, ok := FindApp([]string{dir}, "argterm.desktop", nil)
	if !ok {
		t.Fatal("terminal fixture app not found")
	}
	if err := term.LaunchArgs([]string{"-x"}, LaunchContext{Spawner: sp}); err == nil {
		t.Error("a terminal entry ran with no terminal to run in")
	}
}

// A portal request names its app by the entry's name and icon; an
// unknown id stands for itself, and no id is a host app.
func TestDescribe(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "applications/org.example.Viewer.desktop", "[Desktop Entry]\nType=Application\nName=Viewer\nIcon=viewer-icon\nExec=true\n")
	dirs := []string{filepath.Join(dir, "applications")}
	find := func(id string) (App, bool) { return FindApp(dirs, id, nil) }
	if name, icon := Describe(find, "org.example.Viewer"); name != "Viewer" || icon != "viewer-icon" {
		t.Errorf("known app = %q %q", name, icon)
	}
	if name, icon := Describe(find, "org.unknown.App"); name != "org.unknown.App" || icon != "" {
		t.Errorf("unknown app = %q %q", name, icon)
	}
	if name, _ := Describe(find, ""); name != "" {
		t.Errorf("host app = %q", name)
	}
}

// The portal's application id is the desktop id without ".desktop",
// and maps back to the same desktop id.
func TestAppIDRoundTrip(t *testing.T) {
	a := App{ID: "org.example.Viewer.desktop"}
	if got := a.AppID(); got != "org.example.Viewer" {
		t.Errorf("AppID = %q", got)
	}
	if got := FileID(a.AppID()); got != a.ID {
		t.Errorf("FileID = %q, want %q", got, a.ID)
	}
	if got := (App{ID: "desktop.desktop"}).AppID(); got != "desktop" {
		t.Errorf("AppID strips more than the suffix: %q", got)
	}
}

// An app id's entry is tried as the id is and then lowercased, and a
// lowercase id is tried once.
func TestFileIDsOfTriesTheIDThenItsLowercase(t *testing.T) {
	if got, want := FileIDsOf("Slack"), []string{"Slack.desktop", "slack.desktop"}; !slices.Equal(got, want) {
		t.Errorf("FileIDsOf(Slack) = %q, want %q", got, want)
	}
	if got, want := FileIDsOf("firefox"), []string{"firefox.desktop"}; !slices.Equal(got, want) {
		t.Errorf("FileIDsOf(firefox) = %q, want %q", got, want)
	}
}

// FindApps answers the ids in the order asked, the earlier dir winning,
// and skips the ids with no loadable entry.
func TestFindAppsKeepsTheOrderAsked(t *testing.T) {
	dir, _ := appsFixture(t)
	user := t.TempDir()
	write(t, user, "mytool.desktop", "[Desktop Entry]\nType=Application\nName=User Tool\nExec=mytool\n")
	write(t, user, "gone.desktop", "[Desktop Entry]\nType=Application\nName=Gone\nHidden=true\nExec=mytool\n")
	apps := FindApps([]string{user, dir}, []string{"nodisplay.desktop", "missing.desktop", "gone.desktop", "mytool.desktop"}, nil)
	var got []string
	for _, a := range apps {
		got = append(got, a.ID+"="+a.DisplayName())
	}
	if want := []string{"nodisplay.desktop=NoDisplay", "mytool.desktop=User Tool"}; !reflect.DeepEqual(got, want) {
		t.Errorf("FindApps = %q, want %q", got, want)
	}
}

func TestListedProgramsAreThoseAPathScanFinds(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), nil, mode); err != nil {
			t.Fatal(err)
		}
	}
	write("runs", 0o755)
	write("notexec", 0o644)
	if err := os.Mkdir(filepath.Join(dir, "adir"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(dir, "absent")+":"+dir)
	programs := listPrograms()
	want := Programs{"runs": true, "notexec": false, "adir": false, "absent": false, filepath.Join(dir, "runs"): true, filepath.Join(dir, "absent"): false}
	for program, want := range want {
		if got := programs.installed(program); got != want {
			t.Errorf("listed lookup of %q = %v, want %v", program, got, want)
		}
		if got := ProgramInstalled(program); got != want {
			t.Errorf("scan of %q = %v, want %v", program, got, want)
		}
	}
	if !maps.Equal(programs.known, want) {
		t.Errorf("the programs asked for are kept as %v, want %v", programs.known, want)
	}
}

func TestInstalledSaysWhichProgramsItsEntriesDependOn(t *testing.T) {
	dir, bin := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	if err := os.WriteFile(filepath.Join(bin, "here"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	for id, body := range map[string]string{
		"one":    "TryExec=missing\nExec=unasked\n",
		"two":    "TryExec=here\nExec=here --new\n",
		"three":  "Path=" + bin + "\nExec=./here\n",
		"hidden": "Hidden=true\nExec=ignored\n",
	} {
		write(t, dir, id+".desktop", "[Desktop Entry]\nType=Application\nName="+id+"\n"+body)
	}
	got := Installed([]string{dir}, nil).Programs
	if want := (Programs{"missing": false, "here": true, filepath.Join(bin, "here"): true}); !maps.Equal(got, want) {
		t.Errorf("programs %v, want %v", got, want)
	}
}

func TestKeyFileLinesEndAsBufioScansThem(t *testing.T) {
	for _, data := range []string{
		"[Desktop Entry]\nName=Files\nExec=nautilus\n",
		"[Desktop Entry]\r\nName=Files\r\nExec=nautilus\r\n",
		"[Desktop Entry]\nName=Files\nExec=nautilus",
	} {
		kf, err := ParseKeyFile([]byte(data), nil)
		if err != nil {
			t.Fatalf("%q: %v", data, err)
		}
		for key, want := range map[string]string{"Name": "Files", "Exec": "nautilus"} {
			if got, ok := kf.String(DesktopGroup, key); !ok || got != want {
				t.Errorf("%q: %s is %q, %v; want %q", data, key, got, ok, want)
			}
		}
	}
	if _, err := ParseKeyFile([]byte("[Desktop Entry]\r\nName\r\n"), nil); !errors.Is(err, ErrMalformed) {
		t.Errorf("a CRLF line without = parsed: %v", err)
	}
}

func TestASymlinkedApplicationsDirIsListedUnderItsOwnPath(t *testing.T) {
	root := t.TempDir()
	write(t, root, "store/apps/viewer.desktop", "[Desktop Entry]\nType=Application\nName=Viewer\nExec=true\n")
	write(t, root, "store/apps/sub/editor.desktop", "[Desktop Entry]\nType=Application\nName=Editor\nExec=true\n")
	profile := filepath.Join(root, "profile", "applications")
	if err := os.MkdirAll(filepath.Dir(profile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "store", "apps"), profile); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range AllApps([]string{profile}, nil) {
		got = append(got, a.ID+"="+a.Path)
	}
	want := []string{"sub-editor.desktop=" + filepath.Join(profile, "sub", "editor.desktop"), "viewer.desktop=" + filepath.Join(profile, "viewer.desktop")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the symlinked applications dir lists %q, want %q", got, want)
	}
}

func TestSymlinkLoopsListNothingAndEnd(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	if err := os.Symlink(b, a); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(a, b); err != nil {
		t.Fatal(err)
	}
	apps := filepath.Join(root, "apps")
	write(t, apps, "viewer.desktop", "[Desktop Entry]\nType=Application\nName=Viewer\nExec=true\n")
	if err := os.Symlink(apps, filepath.Join(apps, "again")); err != nil {
		t.Fatal(err)
	}
	if got := AllApps([]string{a}, nil); len(got) != 0 {
		t.Errorf("a symlink loop lists %d apps", len(got))
	}
	var ids []string
	for _, app := range AllApps([]string{apps}, nil) {
		ids = append(ids, app.ID)
	}
	if !reflect.DeepEqual(ids, []string{"viewer.desktop"}) {
		t.Errorf("a dir linking to itself lists %q, want its one app once", ids)
	}
}

// A group's entries are localized for locales named outright, most
// specific first, their escapes decoded, else the key's own value;
// neither is false.
func TestLocalizedChoosesAmongLocalesNamedOutright(t *testing.T) {
	entries := map[string]string{"Name": "Site", "Name[de]": "Seite", "Name[de_AT]": "Seite\\sin Wien", "Name[fr]": "Page"}
	for _, c := range []struct {
		locales []string
		want    string
	}{
		{[]string{"de_AT", "de"}, "Seite in Wien"},
		{[]string{"de_CH", "de"}, "Seite"},
		{[]string{"it", "fr"}, "Page"},
		{nil, "Site"},
	} {
		if got, ok := Localized(entries, "Name", c.locales); !ok || got != c.want {
			t.Errorf("for %v the name is %q, %v, want %q", c.locales, got, ok, c.want)
		}
	}
	if _, ok := Localized(entries, "Comment", []string{"de"}); ok {
		t.Error("a key with no value was found")
	}
}

// A key file reads its localized keys for the locales it is given, never
// the environment's: given none, it reads each key's own value whatever
// the environment asks for, and given German, German, under an English
// environment.
func TestAKeyFileReadsTheLocalesItIsGiven(t *testing.T) {
	setLocale(t, map[string]string{"LANGUAGE": "de", posixlocale.LangEnv: "de_DE.UTF-8"})
	body := []byte("[Desktop Entry]\nName=Files\nName[de]=Dateien\n")
	kf, err := ParseKeyFile(body, nil)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := kf.LocaleString(DesktopGroup, "Name"); v != "Files" {
		t.Errorf("read for no locales the name is %q, want Files", v)
	}
	setLocale(t, map[string]string{posixlocale.LangEnv: "en_US.UTF-8"})
	kf, err = ParseKeyFile(body, []string{"de"})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := kf.LocaleString(DesktopGroup, "Name"); v != "Dateien" {
		t.Errorf("read for German the name is %q, want Dateien", v)
	}
}

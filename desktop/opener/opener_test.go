package opener

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
)

type fixture struct {
	openertest.Desktop
	tools map[string]openertest.Tool
}

func (f fixture) app(t *testing.T, id, mimes, extra string) {
	t.Helper()
	f.Write(t, filepath.Join("data", "applications", id), "[Desktop Entry]\nType=Application\nName="+id+"\n"+extra+"MimeType="+mimes+"\n")
}

func testSpawner(t *testing.T) *spawn.Spawner {
	t.Helper()
	sp := spawn.New()
	t.Cleanup(sp.Settle)
	return sp
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{Desktop: openertest.New(t), tools: map[string]openertest.Tool{}}
	t.Setenv(xdg.CurrentDesktopEnv, wmipc.Program)
	f.Write(t, "data/mime/globs2", "50:text/x-python:*.py\n50:image/png:*.png\n")
	f.Write(t, "data/mime/subclasses", "text/x-python text/x-script\n")
	for _, name := range []string{"browser", "otherbrowser", "files", "editor", "viewer", "term", "notes", "contacts"} {
		f.tools[name] = f.Tool(t, name)
	}
	f.app(t, "browser.desktop", "x-scheme-handler/https;", "Exec=browser %u\n")
	f.app(t, "otherbrowser.desktop", "x-scheme-handler/https;", "Exec=otherbrowser --new-tab=%u\n")
	f.app(t, "files.desktop", "inode/directory;", "Exec=files %F\n")
	f.app(t, "editor.desktop", "text/plain;", "Exec=editor\n")
	f.app(t, "notes.desktop", mediatype.NoteLink+";", "Exec=notes %u\n")
	f.app(t, "contacts.desktop", mediatype.ContactLink+";", "Exec=contacts %U\n")
	f.app(t, "viewer.desktop", "image/png;", "Exec=viewer %f\nTerminal=true\n")
	f.Write(t, "config/lys-wm-mimeapps.list", "[Default Applications]\nx-scheme-handler/https=otherbrowser.desktop;\n")
	f.Write(t, "config/mimeapps.list", "[Default Applications]\nx-scheme-handler/https=browser.desktop;\n")
	return f
}

func (f fixture) ran(t *testing.T, name string) string {
	t.Helper()
	return f.tools[name].Ran(t)
}

func testResolver() Resolver {
	return NewResolver(xdg.OS, mime.Load([]string{os.Getenv(xdg.DataHomeEnv)}), desktopentry.AllApps(desktopentry.ApplicationDirs(xdg.OS), nil))
}

func TestParseTarget(t *testing.T) {
	for in, want := range map[string]Target{
		"/home/u/a b.txt":             {path: "/home/u/a b.txt"},
		"file:///home/u/a%20b.txt":    {path: "/home/u/a b.txt"},
		"https://example.com/?q=1":    {uri: "https://example.com/?q=1", scheme: "https"},
		"mailto:someone@example.com":  {uri: "mailto:someone@example.com", scheme: "mailto"},
		"x-scheme+1.a-b:rest":         {uri: "x-scheme+1.a-b:rest", scheme: "x-scheme+1.a-b"},
		"HTTPS://EXAMPLE.COM/Mixed":   {uri: "HTTPS://EXAMPLE.COM/Mixed", scheme: "https"},
		"file:///":                    {path: "/"},
		"/path/with:colon/in/it:here": {path: "/path/with:colon/in/it:here"},
	} {
		got, err := ParseTarget(in)
		if err != nil || got != want {
			t.Errorf("ParseTarget(%q) = %+v %v, want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "relative/path", "notes.txt", "1http://x", ":nothing", "has space:x", "file://host"} {
		if got, err := ParseTarget(in); err == nil {
			t.Errorf("ParseTarget(%q) = %+v, want an error", in, got)
		}
	}
}

func TestParseTargetInTakesARelativePathUnderTheDirectory(t *testing.T) {
	asked := 0
	dir := func() (string, error) {
		asked++
		return "/home/u/docs", nil
	}
	for in, want := range map[string]Target{
		"notes.md":                 {path: "/home/u/docs/notes.md"},
		"sub/../a b.txt":           {path: "/home/u/docs/a b.txt"},
		"/etc/hosts":               {path: "/etc/hosts"},
		"file:///home/u/a%20b.txt": {path: "/home/u/a b.txt"},
		"https://example.com/":     {uri: "https://example.com/", scheme: "https"},
		"a:b.txt":                  {uri: "a:b.txt", scheme: "a"},
	} {
		got, err := ParseTargetIn(in, dir)
		if err != nil || got != want {
			t.Errorf("ParseTargetIn(%q) = %+v %v, want %+v", in, got, err, want)
		}
	}
	if asked != 2 {
		t.Errorf("the directory was asked for %d times, want once for each of the 2 relative paths", asked)
	}
}

func TestParseTargetInRefusesWhatNamesNoTarget(t *testing.T) {
	gone := errors.New("getwd: no such file or directory")
	for _, c := range []struct {
		in   string
		dir  func() (string, error)
		want string
	}{
		{"", func() (string, error) { t.Error("the directory was asked for an empty target"); return "/", nil }, "neither an absolute path nor a URI"},
		{"file://host", func() (string, error) { return "/", nil }, "names no path"},
		{"notes.md", func() (string, error) { return "", gone }, gone.Error()},
		{"notes.md", func() (string, error) { return "docs", nil }, `"docs" is not an absolute directory`},
	} {
		got, err := ParseTargetIn(c.in, c.dir)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("ParseTargetIn(%q) = %+v %v, want an error saying %q", c.in, got, err, c.want)
		}
	}
}

func TestURIIsAPathsFileURIOrTheURIAsGiven(t *testing.T) {
	for in, want := range map[string]string{
		"/home/u/a b.txt":          "file:///home/u/a%20b.txt",
		"file:///home/u/a%20b.txt": "file:///home/u/a%20b.txt",
		"HTTPS://EXAMPLE.COM/x":    "HTTPS://EXAMPLE.COM/x",
	} {
		target, err := ParseTarget(in)
		if err != nil || target.URI() != want {
			t.Errorf("ParseTarget(%q).URI() = %q %v, want %q", in, target.URI(), err, want)
		}
	}
}

func TestHandlerFollowsTheListsAndTheTypeLineage(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(f.Root, "some dir")
	script := filepath.Join(f.Root, "run.py")
	f.Write(t, "run.py", "print(1)\n")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r := testResolver()
	for target, want := range map[string]struct{ app, mime string }{
		"https://example.com":   {"otherbrowser.desktop", "x-scheme-handler/https"},
		"lys:note/work/plan.md": {"notes.desktop", mediatype.NoteLink},
		"lys:contact/b7/ada":    {"contacts.desktop", mediatype.ContactLink},
		dir:                     {"files.desktop", mediatype.Directory},
		script:                  {"editor.desktop", "text/x-python"},
	} {
		tgt, err := ParseTarget(target)
		if err != nil {
			t.Fatal(err)
		}
		app, mimeType, err := r.Handler(tgt)
		if err != nil || app.ID != want.app || mimeType != want.mime {
			t.Errorf("handler(%s) = %s %s %v, want %s %s", target, app.ID, mimeType, err, want.app, want.mime)
		}
	}
	t.Setenv(xdg.CurrentDesktopEnv, "")
	if app, _, err := testResolver().Handler(Target{uri: "https://example.com", scheme: "https"}); err != nil || app.ID != "browser.desktop" {
		t.Errorf("outside lys-wm https = %s %v, want the plain mimeapps.list default", app.ID, err)
	}
}

func TestNoHandlerNamesTheTargetAndItsType(t *testing.T) {
	newFixture(t)
	for target, mimeType := range map[string]string{
		"gopher://example.com": "x-scheme-handler/gopher",
		"lys:event/1":          mediatype.EventLink,
		"lys:day/2026-12-30":   mediatype.DayLink,
		"lys:":                 "",
		"/nonexistent-dir":     "",
	} {
		tgt, err := ParseTarget(target)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = testResolver().Handler(tgt)
		var none *NoHandlerError
		if mimeType == "" {
			if err == nil || errors.As(err, &none) || !strings.Contains(err.Error(), target) {
				t.Errorf("what leads nowhere = %v, want an error naming it", err)
			}
			continue
		}
		if !errors.As(err, &none) || none.MIMEType != mimeType || none.Target.String() != target {
			t.Fatalf("handler(%s) = %v, want a NoHandlerError for %s", target, err, mimeType)
		}
		if msg := err.Error(); !strings.Contains(msg, target) || !strings.Contains(msg, mimeType) {
			t.Errorf("message %q names neither the target nor the type", msg)
		}
	}
}

func TestOpenLaunchesTheHandlerWithTheTarget(t *testing.T) {
	sp := testSpawner(t)
	f := newFixture(t)
	dir := filepath.Join(f.Root, "a dir")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(f.Root, "run.py")
	f.Write(t, "run.py", "print(1)\n")

	unasked := func() (string, error) {
		t.Error("a handler that runs in no terminal asked for one")
		return "term", nil
	}
	if err := testResolver().Open("https://example.com/?q=a b", desktopentry.LaunchContext{Spawner: sp, ActivationToken: "tok", Terminal: unasked}); err != nil {
		t.Fatal(err)
	}
	if got := f.ran(t, "otherbrowser"); got != "--new-tab=https://example.com/?q=a b|tok" {
		t.Errorf("browser ran with %q, want the URI inline and the token", got)
	}
	if err := testResolver().Open(urischeme.File+dir, desktopentry.LaunchContext{Spawner: sp}); err != nil {
		t.Fatal(err)
	}
	if got := f.ran(t, "files"); got != dir+"|" {
		t.Errorf("file manager ran with %q, want the local path for %%F", got)
	}
	if err := testResolver().Open(script, desktopentry.LaunchContext{Spawner: sp}); err != nil {
		t.Fatal(err)
	}
	if got := f.ran(t, "editor"); got != script+"|" {
		t.Errorf("editor without a field code ran with %q, want the path appended", got)
	}
}

func TestOpenRunsTerminalHandlersInTheGivenTerminal(t *testing.T) {
	sp := testSpawner(t)
	f := newFixture(t)
	img := filepath.Join(f.Root, "pic.png")
	f.Write(t, "pic.png", "\x89PNG")
	if err := testResolver().Open(img, desktopentry.LaunchContext{Spawner: sp}); err == nil || !strings.Contains(err.Error(), "terminal") || !strings.Contains(err.Error(), img) {
		t.Errorf("a terminal handler with no terminal = %v, want an error naming the terminal and the file", err)
	}
	none := errors.New("no terminal installed")
	err := testResolver().Open(img, desktopentry.LaunchContext{Spawner: sp, Terminal: func() (string, error) { return "", none }})
	if !errors.Is(err, none) || !strings.Contains(err.Error(), "viewer.desktop") || !strings.Contains(err.Error(), img) {
		t.Errorf("a terminal handler whose terminal is not found = %v, want the reason wrapped, naming the app and the file", err)
	}
	if f.tools["viewer"].HasRun() || f.tools["term"].HasRun() {
		t.Error("a terminal handler ran without a terminal")
	}
	if err := testResolver().Open(img, desktopentry.LaunchContext{Spawner: sp, Terminal: func() (string, error) { return "term", nil }}); err != nil {
		t.Fatal(err)
	}
	if got := f.ran(t, "term"); got != "-e viewer "+img+"|" {
		t.Errorf("terminal ran with %q, want -e and the viewer's command", got)
	}
}

func TestOpenRefusesAURIForAnAppTakingOnlyFiles(t *testing.T) {
	sp := testSpawner(t)
	f := newFixture(t)
	f.app(t, "local.desktop", "x-scheme-handler/sftp;", "Exec=viewer %f\n")
	err := testResolver().Open("sftp://host/file", desktopentry.LaunchContext{Spawner: sp})
	if err == nil || !strings.Contains(err.Error(), "local.desktop") || !strings.Contains(err.Error(), "sftp://host/file") {
		t.Errorf("a remote URI for a %%f app = %v, want an error naming the app and the URI", err)
	}
}

// Opener opens what has an app, raised by the token; what has none it
// leaves to the portal, unhandled; a launch that fails is its error.
func TestOpenerLeavesWhatNoAppOpensToThePortal(t *testing.T) {
	sp := testSpawner(t)
	f := newFixture(t)
	open := Opener(testResolver, func() (string, error) { return "", errors.New("no terminal installed") }, sp)
	if handled, err := open("https://example.com", "tok"); !handled || err != nil {
		t.Fatalf("an https link = %v %v, want opened", handled, err)
	}
	if got := f.ran(t, "otherbrowser"); got != "--new-tab=https://example.com|tok" {
		t.Errorf("browser ran with %q, want the link and the token", got)
	}
	if handled, err := open("gopher://example.com", ""); handled || err != nil {
		t.Errorf("a scheme no app opens = %v %v, want unhandled without an error", handled, err)
	}
	img := f.Write(t, "pic.png", "\x89PNG")
	if handled, err := open(img, ""); !handled || err == nil || !strings.Contains(err.Error(), "no terminal installed") {
		t.Errorf("a terminal app without a terminal = %v %v, want handled with the failure", handled, err)
	}
}

func TestFileAppsOfferWhatOpensTheFilesType(t *testing.T) {
	f := newFixture(t)
	f.app(t, "pyide.desktop", "text/x-python;", "Exec=editor\n")
	f.Write(t, "run.py", "print(1)\n")
	apps, err := testResolver().FileApps(filepath.Join(f.Root, "run.py"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(appIDs(apps), " "); got != "pyide.desktop editor.desktop" {
		t.Errorf("Open With offers %q, want the script's own app then its parent type's", got)
	}
	missing := filepath.Join(f.Root, "gone.py")
	if _, err := testResolver().FileApps(missing); err == nil || !strings.Contains(err.Error(), missing) {
		t.Errorf("a missing file = %v, want an error naming it", err)
	}
}

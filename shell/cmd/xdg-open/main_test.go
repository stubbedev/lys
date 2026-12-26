package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/portalrequest"
	"github.com/stubbedev/lys/lib/systemd1"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

// untouched is a session every use of which fails the test: what a run
// that ends at its command line must not reach.
func untouched(t *testing.T) session {
	return session{
		resolve: func() opener.Resolver {
			t.Error("the opener was asked")
			return opener.Resolver{}
		},
		terminal: func() (string, error) {
			t.Error("the terminal was asked")
			return "", errors.New("no terminal")
		},
		portal: func(string) error {
			t.Error("the portal was asked")
			return nil
		},
		dir: func() (string, error) {
			t.Error("the working directory was asked")
			return "/", nil
		},
	}
}

func runCaptured(args []string, s session) (stdout, stderr string, code status) {
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut, s)
	return out.String(), errOut.String(), code
}

type closedPipe struct{}

func (closedPipe) Write([]byte) (int, error) { return 0, fs.ErrClosed }

func TestACommonOptionThatCannotPrintFails(t *testing.T) {
	var stderr bytes.Buffer
	if code := run([]string{"--version"}, closedPipe{}, &stderr, untouched(t)); code != statusFailed || !strings.Contains(stderr.String(), fs.ErrClosed.Error()) {
		t.Errorf("--version onto a closed output = %d, stderr %q", code, stderr.String())
	}
}

func TestTheCommonOptionsPrintAndSucceedBeforeAnythingElse(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--help"}, usage},
		{[]string{"--manual"}, manual},
		{[]string{"--version"}, "xdg-open (lys) " + buildinfo.Version() + "\n"},
		{[]string{"/a", "/b", "--version", "--help"}, "xdg-open (lys) " + buildinfo.Version() + "\n"},
		{[]string{"-x", "--help"}, usage},
	} {
		stdout, stderr, code := runCaptured(c.args, untouched(t))
		if code != statusOK || stdout != c.want || stderr != "" {
			t.Errorf("xdg-open %q = %d, stdout %q, stderr %q; want 0 and stdout %q", c.args, code, stdout, stderr, c.want)
		}
	}
}

func TestABadCommandLineIsASyntaxError(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "xdg-open: file or URL argument missing\n"},
		{[]string{""}, "xdg-open: file or URL argument missing\n"},
		{[]string{"-v"}, "xdg-open: unexpected option '-v'\n"},
		{[]string{"/a", "--new-window"}, "xdg-open: unexpected option '--new-window'\n"},
		{[]string{"/a", "/b"}, "xdg-open: unexpected argument '/b'\n"},
	} {
		stdout, stderr, code := runCaptured(c.args, untouched(t))
		want := c.want + "Try 'xdg-open --help' for more information.\n"
		if code != statusSyntax || stdout != "" || stderr != want {
			t.Errorf("xdg-open %q = %d, stdout %q, stderr %q; want 1 and stderr %q", c.args, code, stdout, stderr, want)
		}
	}
}

func TestATargetThatNamesNothingIsASyntaxError(t *testing.T) {
	s := untouched(t)
	s.dir = func() (string, error) { return "", errors.New("getwd: no such file or directory") }
	for args, want := range map[string]string{
		"file://host": "names no path",
		"notes.md":    "getwd: no such file or directory",
	} {
		_, stderr, code := runCaptured([]string{args}, s)
		if code != statusSyntax || !strings.Contains(stderr, want) {
			t.Errorf("xdg-open %q = %d, stderr %q; want 1 saying %q", args, code, stderr, want)
		}
	}
}

// desktop is a scratch desktop with a private session bus: Markdown
// typed by its glob as a kind of plain text, a plain text editor, and
// the session xdg-open runs in there.
type desktop struct {
	openertest.Desktop
	session  session
	portaled []string
}

func newDesktop(t *testing.T) *desktop {
	t.Helper()
	d := &desktop{Desktop: openertest.New(t)}
	t.Setenv(xdg.CurrentDesktopEnv, wmipc.Program)
	d.Write(t, "data/mime/globs2", "50:text/markdown:*.md\n50:text/plain:*.txt\n")
	d.Write(t, "data/mime/subclasses", "text/markdown text/plain\n")
	d.session = session{
		resolve: func() opener.Resolver {
			return opener.NewResolver(xdg.OS, mime.Load([]string{os.Getenv(xdg.DataHomeEnv)}), desktopentry.AllApps(desktopentry.ApplicationDirs(xdg.OS), nil))
		},
		terminal: func() (string, error) {
			t.Error("the terminal was asked")
			return "", errors.New("no terminal")
		},
		spawner: spawn.New(),
		portal: func(uri string) error {
			d.portaled = append(d.portaled, uri)
			return nil
		},
		dir: func() (string, error) { return d.Root, nil },
	}
	return d
}

func (d *desktop) run(t *testing.T, args ...string) (string, status) {
	t.Helper()
	stdout, stderr, code := runCaptured(args, d.session)
	if stdout != "" {
		t.Errorf("xdg-open %q printed %q on stdout", args, stdout)
	}
	return stderr, code
}

func TestTheDefaultAppOpensARelativePathTypedByItsGlob(t *testing.T) {
	d := newDesktop(t)
	reader := d.Handler(t, "reader", mediatype.Markdown)
	editor := d.Handler(t, "editor", mediatype.Text)
	d.Write(t, "config/mimeapps.list", "[Default Applications]\ntext/markdown=reader.desktop;\ntext/plain=editor.desktop;\n")
	path := d.Write(t, "docs/notes.md", "# notes\n")

	stderr, code := d.run(t, "docs/notes.md")
	if code != statusOK || stderr != "" {
		t.Fatalf("xdg-open docs/notes.md = %d, stderr %q; want 0", code, stderr)
	}
	if got, want := reader.Ran(t), fileuri.FromPath(path)+"|"; got != want {
		t.Errorf("reader ran with %q, want %q", got, want)
	}
	if editor.HasRun() || len(d.portaled) > 0 {
		t.Errorf("the plain text editor ran (%v) or the portal was asked (%q) for a file with a default", editor.HasRun(), d.portaled)
	}
}

func TestAURLOpensWithItsSchemesDefault(t *testing.T) {
	d := newDesktop(t)
	browser := d.Handler(t, "browser", "x-scheme-handler/https")
	stderr, code := d.run(t, "https://example.com/a?b=c")
	if code != statusOK || stderr != "" {
		t.Fatalf("xdg-open a URL = %d, stderr %q; want 0", code, stderr)
	}
	if got := browser.Ran(t); got != "https://example.com/a?b=c|" {
		t.Errorf("browser ran with %q", got)
	}
}

func TestATerminalAppRunsInTheConfiguredTerminal(t *testing.T) {
	d := newDesktop(t)
	term := d.Tool(t, "term")
	d.Tool(t, "pager")
	d.Write(t, "data/applications/pager.desktop", "[Desktop Entry]\nType=Application\nName=pager\nExec=pager %f\nTerminal=true\nMimeType=text/plain;\n")
	path := d.Write(t, "a.txt", "text\n")
	d.session.terminal = func() (string, error) { return "term", nil }

	stderr, code := d.run(t, path)
	if code != statusOK || stderr != "" {
		t.Fatalf("xdg-open %s = %d, stderr %q; want 0", path, code, stderr)
	}
	if got, want := term.Ran(t), "-e pager "+path+"|"; got != want {
		t.Errorf("the terminal ran with %q, want %q", got, want)
	}
}

func TestATypeWithNoDefaultGoesToThePortal(t *testing.T) {
	d := newDesktop(t)
	path := d.Write(t, "notes.md", "# notes\n")
	for _, target := range []string{path, "lys-test:thing"} {
		stderr, code := d.run(t, target)
		if code != statusOK || stderr != "" {
			t.Errorf("xdg-open %s = %d, stderr %q; want 0", target, code, stderr)
		}
	}
	if want := []string{fileuri.FromPath(path), "lys-test:thing"}; strings.Join(d.portaled, " ") != strings.Join(want, " ") {
		t.Errorf("the portal was asked for %q, want %q", d.portaled, want)
	}
}

func TestAMissingFileIsItsOwnStatus(t *testing.T) {
	d := newDesktop(t)
	d.Handler(t, "reader", mediatype.Markdown)
	stderr, code := d.run(t, "gone.md")
	want := "xdg-open: file '" + filepath.Join(d.Root, "gone.md") + "' does not exist"
	if code != statusMissingFile || !strings.HasPrefix(stderr, want) {
		t.Errorf("xdg-open gone.md = %d, stderr %q; want 2 and %q", code, stderr, want)
	}
	if len(d.portaled) > 0 {
		t.Errorf("the portal was asked for a missing file: %q", d.portaled)
	}
}

func TestAnAppThatFailsToStartIsAFailedActionNotAMissingFile(t *testing.T) {
	d := newDesktop(t)
	d.Tool(t, "pager")
	d.Write(t, "data/applications/pager.desktop", "[Desktop Entry]\nType=Application\nName=pager\nExec=pager %f\nTerminal=true\nMimeType=text/plain;\n")
	d.session.terminal = func() (string, error) { return "", fmt.Errorf("read the terminal setting: %w", fs.ErrNotExist) }
	path := d.Write(t, "a.txt", "text\n")
	stderr, code := d.run(t, path)
	if code != statusFailed || !strings.Contains(stderr, "with pager.desktop") {
		t.Errorf("xdg-open with a default app that does not start = %d, stderr %q; want 4", code, stderr)
	}
	if len(d.portaled) > 0 {
		t.Errorf("the portal was asked for a file with a default: %q", d.portaled)
	}
}

// fakePortal is an OpenURI portal on the test's session bus that
// answers every request with code, or leaves the bus instead when
// leave is set.
type fakePortal struct {
	conn  *dbus.Conn
	code  uint32
	leave bool
	mu    sync.Mutex
	asked []string
	// errs are what answering a request failed with, kept for the test to
	// report rather than reported from the connection's own goroutine.
	errs []error
}

func startFakePortal(t *testing.T, code uint32, leave bool) *fakePortal {
	t.Helper()
	p := &fakePortal{conn: dbustest.SessionConn(t), code: code, leave: leave}
	if err := p.conn.Export(p, portalrequest.Path, "org.freedesktop.portal.OpenURI"); err != nil {
		t.Fatal(err)
	}
	if reply, err := p.conn.RequestName(portalrequest.Name, 0); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v %v", portalrequest.Name, reply, err)
	}
	t.Cleanup(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		for _, err := range p.errs {
			t.Error(err)
		}
	})
	return p
}

// OpenURI answers in the call itself rather than from a goroutine: a
// goroutine answering it outlives the call, and the connection's is not waited
// for when the test's bus closes, so a request still being answered raced the
// test's own end (run 48285308029).
func (p *fakePortal) OpenURI(sender dbus.Sender, parent, uri string, opts map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	token, _ := opts["handle_token"].Value().(string)
	handle := portalrequest.HandleOf(string(sender), token)
	p.mu.Lock()
	p.asked = append(p.asked, parent+"|"+uri)
	p.mu.Unlock()
	if p.leave {
		if _, err := p.conn.ReleaseName(portalrequest.Name); err != nil {
			p.failed(err)
		}
		return handle, nil
	}
	if err := p.conn.Emit(handle, portalrequest.Interface+".Response", p.code, map[string]dbus.Variant{}); err != nil {
		p.failed(err)
	}
	return handle, nil
}

func (p *fakePortal) failed(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.errs = append(p.errs, err)
}

func TestThePortalIsAskedAndItsVerdictIsTheStatus(t *testing.T) {
	for _, c := range []struct {
		name  string
		code  uint32
		leave bool
		want  status
		says  string
	}{
		{"picked", 0, false, statusOK, ""},
		{"cancelled", 1, false, statusFailed, portalrequest.ErrCancelled.Error()},
		{"ended", 2, false, statusFailed, "the portal ended the request (response 2)"},
		{"left", 0, true, statusFailed, "the portal left the bus before it answered"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := newDesktop(t)
			p := startFakePortal(t, c.code, c.leave)
			d.session.portal = func(uri string) error { return portalOpen(t.Context(), uri) }
			path := d.Write(t, "notes.md", "# notes\n")
			stderr, code := d.run(t, path)
			if code != c.want || !strings.Contains(stderr, c.says) {
				t.Errorf("xdg-open %s = %d, stderr %q; want %d saying %q", path, code, stderr, c.want, c.says)
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if want := "|" + fileuri.FromPath(path); len(p.asked) != 1 || p.asked[0] != want {
				t.Errorf("the portal was asked %q, want once for %q", p.asked, want)
			}
		})
	}
}

func TestNoPortalIsAMissingTool(t *testing.T) {
	d := newDesktop(t)
	d.session.portal = func(uri string) error { return portalOpen(t.Context(), uri) }
	stderr, code := d.run(t, "lys-test:thing")
	if code != statusNoTool || !strings.Contains(stderr, errNoPortal.Error()) {
		t.Errorf("xdg-open without a portal = %d, stderr %q; want 3 saying %q", code, stderr, errNoPortal)
	}

	t.Setenv(dbusx.SessionBusEnv, "unix:path="+filepath.Join(d.Root, "no-such-bus"))
	stderr, code = d.run(t, "lys-test:thing")
	if code != statusNoTool || !strings.Contains(stderr, errNoPortal.Error()) {
		t.Errorf("xdg-open without a session bus = %d, stderr %q; want 3 saying %q", code, stderr, errNoPortal)
	}
}

// fakeManager is the systemd user manager on the test's session bus:
// it holds every StartTransientUnit until released, then records the
// unit.
type fakeManager struct {
	entered chan struct{}
	hold    chan struct{}
	mu      sync.Mutex
	units   []string
}

type unitProperty struct {
	Name  string
	Value dbus.Variant
}

type auxUnit struct {
	Name  string
	Props []unitProperty
}

func (m *fakeManager) StartTransientUnit(name, _ string, _ []unitProperty, _ []auxUnit) (dbus.ObjectPath, *dbus.Error) {
	m.entered <- struct{}{}
	<-m.hold
	m.mu.Lock()
	defer m.mu.Unlock()
	m.units = append(m.units, name)
	return "/org/freedesktop/systemd1/job/1", nil
}

func TestTheOpenedAppIsInAScopeOfItsOwnBeforeXdgOpenExits(t *testing.T) {
	d := newDesktop(t)
	m := &fakeManager{entered: make(chan struct{}, 1), hold: make(chan struct{})}
	conn := dbustest.SessionConn(t)
	if err := conn.Export(m, systemd1.Path, systemd1.ManagerInterface); err != nil {
		t.Fatal(err)
	}
	if reply, err := conn.RequestName(systemd1.BusName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v %v", systemd1.BusName, reply, err)
	}
	reader := d.Handler(t, "reader", mediatype.Markdown)
	d.Write(t, "config/mimeapps.list", "[Default Applications]\ntext/markdown=reader.desktop;\n")
	path := d.Write(t, "notes.md", "# notes\n")
	go func() {
		<-m.entered
		close(m.hold)
	}()

	stderr, code := d.run(t, path)
	if code != statusOK || stderr != "" {
		t.Fatalf("xdg-open %s = %d, stderr %q; want 0", path, code, stderr)
	}
	m.mu.Lock()
	units := slices.Clone(m.units)
	m.mu.Unlock()
	if len(units) != 1 || !strings.HasPrefix(units[0], `app-lys\x2dshell-reader-`) {
		t.Errorf("xdg-open exited with scopes %q made, want the reader's", units)
	}
	reader.Ran(t)
}

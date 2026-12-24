package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// portal is a permission store that remembers nothing and keeps what it
// is told.
type portal struct{ told chan []string }

func (p portal) Lookup(string, string) (map[string][]string, dbus.Variant, *dbus.Error) {
	return nil, dbus.MakeVariant(""), dbus.NewError(portalrequest.NameNotFound, nil)
}

func (p portal) SetPermission(_ string, _ bool, kind, _ string, choice []string) *dbus.Error {
	p.told <- []string{kind, choice[0]}
	return nil
}

func servePortal(t *testing.T) portal {
	t.Helper()
	p := portal{told: make(chan []string, 1)}
	conn := dbustest.SessionConn(t)
	if err := conn.Export(p, permissions.StorePath, permissions.StoreIface); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.RequestName(permissions.StoreName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestTheAppsOfADesktop runs the commands on desktop entries and programs
// of its own.
func TestTheAppsOfADesktop(t *testing.T) {
	desktop := openertest.New(t)
	desktop.Write(t, "data/mime/globs2", "50:image/png:*.png\n")
	viewer := desktop.Handler(t, "viewer", mediatype.PNG)
	browser := desktop.Handler(t, "browser", "image/png;x-scheme-handler/https")
	desktop.Write(t, "data/applications/tool.desktop", "[Desktop Entry]\nType=Application\nName=viewer\nNoDisplay=true\nExec=tool\nActions=again;\n[Desktop Action again]\nName=Again\nExec=browser again\n")
	desktop.Tool(t, "tool")
	tool := desktop.Tool(t, "plain")
	portal := servePortal(t)

	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	run := func(want clitest.Outcome, args ...string) {
		t.Helper()
		if got := clitest.Run(Noun(connections), append([]string{"app"}, args...)...); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
	ran := func(tool openertest.Tool, want string) {
		t.Helper()
		if got := strings.TrimSuffix(tool.Ran(t), "|"); got != want {
			t.Errorf("%s ran with %q, want %q", tool.Name, got, want)
		}
	}

	run(clitest.Outcome{Out: "browser\tbrowser\t\nviewer\tviewer\t\n"}, "list")
	run(clitest.Outcome{Out: "App\tviewer\nID\ttool\nComment\t\nCommand\ttool\nOpens\t\nIcon\t\nFile\t" + filepath.Join(desktop.Applications(), "tool.desktop") + "\nagain\tAgain\n"}, "show", "tool")

	run(clitest.Outcome{Out: "viewer\tviewer\n"}, "start", "viewer", "/tmp/a.png")
	ran(viewer, "file:///tmp/a.png")
	run(clitest.Outcome{Out: "viewer\ttool\n"}, "start", "tool", "--action", "again")
	ran(browser, "again")
	run(clitest.Outcome{Status: 1, Err: "lysctl app start: desktopentry: viewer.desktop has no action \"again\"\n"}, "start", "viewer", "--action", "again")
	run(clitest.Outcome{}, "run", "--", "plain", "--loud", "a b")
	ran(tool, "--loud a b")
	run(clitest.Outcome{Status: 1, Err: "lysctl app run: exec: \"nothing\": executable file not found in $PATH\n"}, "run", "nothing")

	run(clitest.Outcome{Out: "browser\tbrowser\n"}, "default", "https:")
	run(clitest.Outcome{Out: "viewer\tviewer\n"}, "default", ".png", "viewer")
	if got, want := <-portal.told, []string{mediatype.PNG, "viewer"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the portal was told %q, want %q", got, want)
	}
	run(clitest.Outcome{Out: "*\tviewer\tviewer\t\n-\tbrowser\tbrowser\t\n"}, "openers", mediatype.PNG)
	run(clitest.Outcome{Out: "browser\tbrowser\n"}, "reset-default", ".png")
	if list, err := os.ReadFile(filepath.Join(desktop.Root, "config", "mimeapps.list")); err != nil || strings.Contains(string(list), mediatype.PNG) {
		t.Errorf("the choice is still kept: %q, %v", list, err)
	}

	run(clitest.Outcome{Status: 1, Err: "lysctl app openers: no type of file is known to end in .odd\n"}, "openers", ".odd")
	run(clitest.Outcome{Status: 2, Err: "lysctl app openers: \"png\" is not a type such as image/png, .png or https:\nRun 'lysctl app openers --help' for how to use it.\n"}, "openers", "png")
}

func TestAnAppIsFoundByItsIDThenByItsName(t *testing.T) {
	desktop := openertest.New(t)
	entry := func(id, name string) {
		desktop.Write(t, "data/applications/"+id+".desktop", "[Desktop Entry]\nType=Application\nName="+name+"\nExec=true\n")
	}
	entry("one", "two")
	entry("two", "Three")
	entry("four", "Same")
	entry("five", "same")
	s, err := onDesktopEntries(dial.New()).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"two": "two", "TWO": "two", "three": "two", "one": "one"} {
		if got, err := s.Show(t.Context(), name); err != nil || got.ID != want {
			t.Errorf("%q is %q, %v; want %q", name, got.ID, err, want)
		}
	}
	for name, want := range map[string]string{
		"six":  `no app is called "six"`,
		"same": `2 apps are called "same"; name one of them by its id`,
	} {
		if _, err := s.Show(t.Context(), name); err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %s", name, err, want)
		}
	}
}

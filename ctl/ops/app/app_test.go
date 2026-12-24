package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/urischeme"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

var (
	browser = App{ID: "browser", Name: "Browser", Comment: "Browse the web", Icon: "web", Actions: []Action{{ID: "private", Name: "New Private Window"}}}
	viewer  = App{ID: "org.example.Viewer", Name: "Viewer"}
	helper  = App{ID: "helper", Name: "Link Helper", Hidden: true}
)

// fakeApps is a browser, a viewer and a hidden helper, all of which open
// PNG files, keeping what was started and chosen.
type fakeApps struct {
	usual   string
	did     []string
	failure error
}

func (f *fakeApps) Installed(context.Context) ([]App, error) {
	return []App{browser, helper, viewer}, f.failure
}

func (f *fakeApps) find(name string) (App, error) {
	for _, app := range []App{browser, helper, viewer} {
		if app.ID == name {
			return app, f.failure
		}
	}
	return App{}, fmt.Errorf("no app is called %q", name)
}

func (f *fakeApps) Show(_ context.Context, name string) (Details, error) {
	app, err := f.find(name)
	return Details{App: app, Command: name + " %u", Opens: []string{mediatype.PNG, mediatype.HTML}, File: "/apps/" + name + ".desktop"}, err
}

func (f *fakeApps) Start(_ context.Context, name string, targets []launch.Target) (App, error) {
	app, err := f.find(name)
	f.did = append(f.did, fmt.Sprintf("start %s %q", name, targets))
	return app, err
}

func (f *fakeApps) StartAction(_ context.Context, name, action string) (App, error) {
	app, err := f.find(name)
	f.did = append(f.did, "start "+name+" to "+action)
	return app, err
}

func (f *fakeApps) Run(_ context.Context, command []string) error {
	f.did = append(f.did, fmt.Sprintf("run %q", command))
	return f.failure
}

func (f *fakeApps) Handlers(_ context.Context, kind string) (Handlers, error) {
	if kind != ".png" {
		return Handlers{Type: kind}, f.failure
	}
	handlers := Handlers{Type: mediatype.PNG}
	for _, app := range []App{viewer, browser} {
		app.Default = app.ID == f.usual
		handlers.Apps = append(handlers.Apps, app)
	}
	return handlers, f.failure
}

func (f *fakeApps) SetDefault(ctx context.Context, kind, name string) (Default, error) {
	if _, err := f.find(name); err != nil {
		return Default{}, err
	}
	f.usual = name
	return currentDefault(ctx, f, kind)
}

func (f *fakeApps) ResetDefault(ctx context.Context, kind string) (Default, error) {
	f.usual = viewer.ID
	return currentDefault(ctx, f, kind)
}

func TestCommands(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		want  clitest.Outcome
		usual string
		did   []string
	}{
		{args: []string{"list"}, want: clitest.Outcome{Out: "Browser\tbrowser\tBrowse the web\nViewer\torg.example.Viewer\t\n"}},
		{args: []string{"list", "--all"}, want: clitest.Outcome{Out: "Browser\tbrowser\tBrowse the web\nLink Helper\thelper\t\nViewer\torg.example.Viewer\t\n"}},
		{args: []string{"list", "--json"}, want: clitest.Outcome{Out: `[{"id":"browser","name":"Browser","comment":"Browse the web","icon":"web","actions":[{"id":"private","name":"New Private Window"}],"hidden":false},{"id":"org.example.Viewer","name":"Viewer","hidden":false}]` + "\n"}},

		{args: []string{"show", "browser"}, want: clitest.Outcome{Out: "App\tBrowser\nID\tbrowser\nComment\tBrowse the web\nCommand\tbrowser %u\nOpens\timage/png text/html\nIcon\tweb\nFile\t/apps/browser.desktop\nprivate\tNew Private Window\n"}},
		{args: []string{"show", "helper", "--json"}, want: clitest.Outcome{Out: `{"id":"helper","name":"Link Helper","hidden":true,"command":"helper %u","opens":["image/png","text/html"],"file":"/apps/helper.desktop"}` + "\n"}},
		{args: []string{"show", "nothing"}, want: clitest.Outcome{Status: 1, Err: "lysctl app show: the fake service: no app is called \"nothing\"\n"}},

		{args: []string{"start", "browser"}, want: clitest.Outcome{Out: "Browser\tbrowser\n"}, did: []string{`start browser []`}},
		{args: []string{"start", "browser", "https://example.org", "/tmp/a b"}, want: clitest.Outcome{Out: "Browser\tbrowser\n"}, did: []string{`start browser ["https://example.org" "file:///tmp/a%20b"]`}},
		{args: []string{"start", "browser", "--action", "private"}, want: clitest.Outcome{Out: "Browser\tbrowser\n"}, did: []string{"start browser to private"}},
		{args: []string{"start", "browser", "/tmp/a", "--action", "private"}, want: clitest.Outcome{Status: 2, Err: "lysctl app start: an action opens no files: give a target or an action, not both\nRun 'lysctl app start --help' for how to use it.\n"}},

		{args: []string{"run", "--", "mpv", "--loop", "a b.ogg"}, did: []string{`run ["mpv" "--loop" "a b.ogg"]`}},
		{args: []string{"run", "true", "--json"}, want: clitest.Outcome{Out: `{"command":["true"]}` + "\n"}, did: []string{`run ["true"]`}},

		{args: []string{"openers", ".png"}, want: clitest.Outcome{Out: "*\tViewer\torg.example.Viewer\t\n-\tBrowser\tbrowser\tBrowse the web\n"}},
		{args: []string{"openers", "text/x-odd", "--json"}, want: clitest.Outcome{Out: "[]\n"}},

		{args: []string{"default", ".png"}, want: clitest.Outcome{Out: "Viewer\torg.example.Viewer\n"}},
		{args: []string{"default", ".png", "browser"}, want: clitest.Outcome{Out: "Browser\tbrowser\n"}, usual: "browser"},
		{args: []string{"default", ".png", "nothing"}, want: clitest.Outcome{Status: 1, Err: "lysctl app default: the fake service: no app is called \"nothing\"\n"}},
		{args: []string{"default", "text/x-odd"}, want: clitest.Outcome{Out: "no app opens text/x-odd\n"}},
		{args: []string{"default", "text/x-odd", "--json"}, want: clitest.Outcome{Out: `{"type":"text/x-odd","app":null}` + "\n"}},
		{args: []string{"reset-default", ".png", "--json"}, want: clitest.Outcome{Out: `{"type":"image/png","app":{"id":"org.example.Viewer","name":"Viewer","hidden":false,"default":true}}` + "\n"}},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			fake := &fakeApps{usual: viewer.ID}
			if got := clitest.Run(noun(clitest.Service[apps](fake)), append([]string{"app"}, tc.args...)...); got != tc.want {
				t.Errorf("%q: got %+v, want %+v", tc.args, got, tc.want)
			}
			if !slices.Equal(fake.did, tc.did) {
				t.Errorf("%q did %q, want %q", tc.args, fake.did, tc.did)
			}
			if tc.usual == "" {
				tc.usual = viewer.ID
			}
			if fake.usual != tc.usual {
				t.Errorf("%q left %s the default, want %s", tc.args, fake.usual, tc.usual)
			}
		})
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{
		{"list"},
		{"show", "browser"},
		{"start", "browser"},
		{"start", "browser", "--action", "private"},
		{"run", "true"},
		{"openers", ".png"},
		{"default", ".png"},
		{"default", ".png", "browser"},
		{"reset-default", ".png"},
	} {
		fake := &fakeApps{failure: errors.New("the disk is gone")}
		got := clitest.Run(noun(clitest.Service[apps](fake)), append([]string{"app"}, args...)...)
		want := clitest.Outcome{Status: 1, Err: "lysctl app " + args[0] + ": the fake service: the disk is gone\n"}
		if got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestCompletions(t *testing.T) {
	const (
		all    = "browser\tBrowser\nhelper\tLink Helper\norg.example.Viewer\tViewer\n:4\n"
		opener = "org.example.Viewer\tViewer\nbrowser\tBrowser\n:4\n"
		files  = ":0\n"
	)
	for _, tc := range []struct {
		args string
		want string
	}{
		{"show ", all},
		{"start ", all},
		{"start browser ", files},
		{"start browser --action ", "private\tNew Private Window\n:4\n"},
		{"default .png ", opener},
	} {
		args := append([]string{"__complete", "app"}, strings.Split(tc.args, " ")...)
		if got := clitest.Run(noun(clitest.Service[apps](&fakeApps{})), args...); got.Out != tc.want {
			t.Errorf("%q: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"list"}, {"show", "browser"}, {"openers", ".png"}, {"default", ".png"}} {
		got := clitest.Terminal.Run(noun(clitest.Service[apps](&fakeApps{usual: viewer.ID})), append([]string{"app"}, args...)...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}

func TestATargetIsMadeAURI(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for text, want := range map[string]launch.Target{
		"a b.png":              launch.Target(urischeme.File + dir + "/a%20b.png"),
		"/tmp/x":               "file:///tmp/x",
		"https://example.org/": "https://example.org/",
	} {
		var got launch.Target
		if err := got.UnmarshalText([]byte(text)); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %q, %v; want %q", text, got, err, want)
		}
	}
	if err := new(launch.Target).UnmarshalText(nil); err == nil {
		t.Error("an empty target was taken")
	}
}

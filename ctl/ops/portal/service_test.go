package portal

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/filechooseripc"
	"github.com/stubbedev/lys/shell/service/printipc"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// asking is a user who answers every dialog alike, and what they were
// asked.
type asking struct {
	yes    dbustest.Var[bool]
	auth   dbustest.Var[portaldialogs.AuthReply]
	got    dbustest.Var[any]
	caller dbustest.Var[portaldialogs.Caller]
	// dismissed is the last request whose dialog was taken down.
	dismissed dbustest.Var[string]
}

func (a *asking) asked(c portaldialogs.Caller, r any) bool {
	a.caller.Store(c)
	a.got.Store(r)
	return a.yes.Load()
}

func (a *asking) Dismiss(handle string) { a.dismissed.Store(handle) }

type files struct{ *asking }

func (f files) answer(yes bool) filechooseripc.Result {
	if !yes {
		return filechooseripc.Result{}
	}
	return filechooseripc.Result{URIs: []string{"file:///a", "file:///b"}}
}

func (f files) Open(c portaldialogs.Caller, r filechooseripc.OpenRequest) filechooseripc.Result {
	return f.answer(f.asked(c, r))
}

func (f files) Save(c portaldialogs.Caller, r filechooseripc.SaveRequest) filechooseripc.Result {
	return f.answer(f.asked(c, r))
}

type printer struct{ *asking }

func (p printer) Prepare(c portaldialogs.Caller, r printipc.PrepareRequest) (bool, []printipc.Setting, printipc.PageSetup, uint32) {
	return p.asked(c, r), nil, printipc.PageSetup{}, 7
}

func (printer) Print(portaldialogs.Caller, string, *os.File, uint32) bool { return false }

type sources struct{ *asking }

func (s sources) Pick(c portaldialogs.Caller, r sharepickeripc.Request) string {
	if !s.asked(c, r) {
		return ""
	}
	return "/screen:DP-1"
}

func (sources) PickWindow(portaldialogs.Caller, sharepickeripc.WindowRequest) (string, error) {
	return "", nil
}

// screen takes screenshots for apps alone; any other call panics.
type screen struct {
	screenshotipc.Screenshots
	*asking
}

func (s screen) Dismiss(handle string) { s.asking.Dismiss(handle) }

func (s screen) CapturePrivate(c portaldialogs.Caller, shot screenshotipc.PrivateShot) (string, error) {
	if !s.asked(c, shot) {
		return "", dbusx.ErrCancelled.Errorf("the selection was cancelled")
	}
	return "/tmp/shot.png", nil
}

func (s screen) PickColor(c portaldialogs.Caller) (screenshotipc.Color, error) {
	if !s.asked(c, "color") {
		return screenshotipc.Color{}, dbusx.ErrCancelled.Errorf("no color was picked")
	}
	return screenshotipc.Color{R: 0.25, G: 0.5, B: 1}, nil
}

// prompts answers the dialogs that show-dialog shows; any other panics.
type prompts struct {
	portaldialogs.Host
	*asking
}

func (p prompts) Dismiss(handle string) { p.asking.Dismiss(handle) }

func (p prompts) Access(c portaldialogs.Caller, r portaldialogs.AccessRequest) (bool, []portaldialogs.Selection) {
	return p.asked(c, r), nil
}

func (p prompts) Account(c portaldialogs.Caller, reason string, info portaldialogs.AccountInfo) (bool, portaldialogs.AccountInfo) {
	return p.asked(c, reason), info
}

func (p prompts) ConfirmWallpaper(c portaldialogs.Caller, uri string) bool { return p.asked(c, uri) }

func (p prompts) ChooseApplication(c portaldialogs.Caller, r portaldialogs.ChooserRequest) string {
	if !p.asked(c, r.ContentType) {
		return ""
	}
	return "org.example.Editor"
}

func (p prompts) ConfirmInstall(c portaldialogs.Caller, r portaldialogs.LauncherRequest) (bool, string) {
	return p.asked(c, r.Name), r.Name
}

func (p prompts) Authenticate(c portaldialogs.Caller, r portaldialogs.AuthRequest) portaldialogs.AuthReply {
	p.asked(c, r)
	return p.auth.Load()
}

func onABus(t *testing.T) func(args ...string) clitest.Outcome {
	t.Helper()
	dbustest.Session(t)
	t.Setenv(xdg.StateHomeEnv, t.TempDir())
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return func(args ...string) clitest.Outcome {
		return clitest.Run(Noun(connections), append([]string{"portal"}, args...)...)
	}
}

func serveDialogs(t *testing.T) *asking {
	t.Helper()
	user := &asking{}
	shellbustest.Serve(t, dbustest.SessionConn(t),
		filechooseripc.NewDaemon(files{user}).Export,
		printipc.NewDaemon(printer{user}).Export,
		sharepickeripc.NewDaemon(sources{user}).Export,
		portaldialogs.NewDaemon(prompts{asking: user}).Export,
		screenshotipc.NewDaemon(screen{asking: user}).Export)
	return user
}

func TestEveryDialogOfTheShell(t *testing.T) {
	run := onABus(t)
	user := serveDialogs(t)
	const opened = "file:///a\nfile:///b\n"
	all := sharepickeripc.AllSources
	empty := []filechooseripc.Filter{}
	none := []portaldialogs.Choice{}
	cases := map[string]struct {
		flags []string
		yes   string
		asked any
	}{
		"access": {yes: "accepted\n", asked: portaldialogs.AccessRequest{
			Title: "Preview: Access", Subtitle: "An application is requesting access",
			Body: "This is a preview of the generic access prompt.", GrantLabel: "Allow", DenyLabel: "Deny",
			Icon: symbolic.KeyRound, Choices: none,
		}},
		"account":          {yes: "accepted\n", asked: "This is a preview of the account-sharing consent prompt."},
		"app-chooser":      {yes: "org.example.Editor\n", asked: mediatype.Text},
		"color":            {yes: "rgb(0.250, 0.500, 1.000)\n", asked: "color"},
		"install-launcher": {yes: "accepted\n", asked: "Preview Launcher"},
		"open-file":        {yes: opened, asked: filechooseripc.OpenRequest{Title: "Preview: Open File", Filters: empty, Choices: none}},
		"open-files":       {yes: opened, asked: filechooseripc.OpenRequest{Title: "Preview: Open Files", Multiple: true, Filters: empty, Choices: none}},
		"open-folder":      {yes: opened, asked: filechooseripc.OpenRequest{Title: "Preview: Open Folder", Directory: true, Filters: empty, Choices: none}},
		"open-folders":     {yes: opened, asked: filechooseripc.OpenRequest{Title: "Preview: Open Folders", Directory: true, Multiple: true, Filters: empty, Choices: none}},
		"print":            {yes: "accepted\n", asked: printipc.PrepareRequest{Title: "Preview: Print", Settings: []printipc.Setting{}, OutputFormats: []string{}}},
		"save-file":        {yes: opened, asked: filechooseripc.SaveRequest{Title: "Preview: Save File", CurrentName: "untitled.txt", Filters: empty, Choices: none}},
		"screenshot":       {yes: "/tmp/shot.png\n", asked: screenshotipc.PrivateShot{Mode: config.ScreenshotRegion}},
		"share-source":     {yes: "/screen:DP-1\n", asked: sharepickeripc.Request{Sources: all}},
		"share-sources":    {yes: "/screen:DP-1\n", asked: sharepickeripc.Request{Sources: all, Multiple: true}},
		"wallpaper":        {flags: []string{"--image", "/w x.png"}, yes: "accepted\n", asked: "file:///w%20x.png"},
	}
	for _, name := range dialog("").Values() {
		tc, ok := cases[name]
		if !ok {
			if name != "authenticate" {
				t.Errorf("the dialog %s has no test", name)
			}
			continue
		}
		for _, answer := range []struct {
			yes  bool
			want string
		}{{true, tc.yes}, {false, "declined\n"}} {
			user.yes.Store(answer.yes)
			if got := run(append([]string{"show-dialog", name}, tc.flags...)...); got != done(answer.want) {
				t.Errorf("%s answered %v: got %+v, want %q", name, answer.yes, got, answer.want)
			}
		}
		if got := user.got.Load(); !reflect.DeepEqual(got, tc.asked) {
			t.Errorf("%s asked %+v, want %+v", name, got, tc.asked)
		}
	}
	user.yes.Store(true)
	if got := run("show-dialog", "open-file", "--json"); got != done(`{"accepted":true,"chosen":["file:///a","file:///b"]}`+"\n") {
		t.Errorf("as JSON: %+v", got)
	}
	if got := run("show-dialog", "wallpaper"); got != done("accepted\n") || user.got.Load() != any("") {
		t.Errorf("the wallpaper dialog without an image: %+v, asked %v", got, user.got.Load())
	}
}

func TestTheAuthenticationIsTakenDownAndTellsNoPassword(t *testing.T) {
	run := onABus(t)
	user := serveDialogs(t)
	for _, tc := range []struct {
		reply portaldialogs.AuthReply
		want  string
	}{
		{portaldialogs.AuthAnswer{Response: portaldialogs.NewResponse("hunter2")}, "accepted\n"},
		{portaldialogs.AuthSwitch{UID: 1000}, "uid 1000\n"},
		{portaldialogs.AuthCancel{}, "declined\n"},
	} {
		user.auth.Store(tc.reply)
		user.dismissed.Store("")
		if got := run("show-dialog", "authenticate"); got != done(tc.want) {
			t.Errorf("%T: got %+v, want %q", tc.reply, got, tc.want)
		}
		if got := user.got.Load(); !reflect.DeepEqual(got, authentication()) {
			t.Errorf("%T: asked %+v", tc.reply, got)
		}
		if asked, dismissed := user.caller.Load().Handle, user.dismissed.Load(); asked != authenticationHandle || dismissed != asked {
			t.Errorf("%T: asked for %q and dismissed %q", tc.reply, asked, dismissed)
		}
	}
}

func TestADialogWithoutAnImageTakesNone(t *testing.T) {
	run := onABus(t)
	user := serveDialogs(t)
	if got := run("show-dialog", "access", "--image", "/w.png"); got.Status != 2 || !strings.Contains(got.Err, "the access dialog shows no image") {
		t.Errorf("got %+v, want status 2", got)
	}
	if got := run("show-dialog", "toast"); got.Status != 2 {
		t.Errorf("a dialog that there is not: %+v, want status 2", got)
	}
	if got := user.got.Load(); got != nil {
		t.Errorf("it showed %+v", got)
	}
}

func TestADialogStartsAStoppedShell(t *testing.T) {
	service, started := dbustest.Unstartable(t, shellbus.Name)
	dbustest.Start(t, service).UseAsSessionBus(t)
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	if got := clitest.Run(Noun(connections), "portal", "show-dialog", "access"); got.Status == 0 {
		t.Errorf("with a shell that fails to start: %+v", got)
	}
	if !started() {
		t.Error("it did not start the shell")
	}
}

// storedCamera is a permission store in which org.app has the camera.
type storedCamera struct{ deleted chan string }

func (storedCamera) List(table string) ([]string, *dbus.Error) {
	if table != string(permissions.Devices) {
		return []string{}, nil
	}
	return []string{"camera"}, nil
}

func (storedCamera) Lookup(string, string) (map[string][]string, dbus.Variant, *dbus.Error) {
	return map[string][]string{"org.app": {"yes"}}, dbus.MakeVariant(byte(0)), nil
}

func (s storedCamera) Delete(table, id string) *dbus.Error {
	s.deleted <- table + " " + id
	return nil
}

func TestTheServiceOverThePermissionStore(t *testing.T) {
	run := onABus(t)
	if got := run("list-permissions"); got.Status != 3 || !strings.Contains(got.Err, "the permission store is not running") {
		t.Errorf("without a store: %+v, want status 3", got)
	}
	conn := dbustest.SessionConn(t)
	stored := storedCamera{deleted: make(chan string, 1)}
	stop, err := dbusx.Export(conn, permissions.StorePath, dbusx.Interface{Name: permissions.StoreIface, Methods: stored})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	if _, err := conn.RequestName(permissions.StoreName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	if err := permissions.UpdateShortcuts(permissions.ShortcutsPath(), func(all map[string][]permissions.Shortcut) {
		all["org.app"] = []permissions.Shortcut{{ID: "record", Description: "Start or stop recording"}}
	}); err != nil {
		t.Fatal(err)
	}
	if got := run("list-permissions"); got != done("org.app\tdevices\tcamera\tyes\norg.app\tglobal-shortcuts\trecord\tStart or stop recording\n") {
		t.Errorf("list-permissions: %+v", got)
	}
	if got := run("revoke-permission", "org.app", "devices"); got != done("revoked\t1\tpermission\n") || <-stored.deleted != "devices camera" {
		t.Errorf("revoke-permission: %+v", got)
	}
	if got := run("revoke-permission", "org.app", "global-shortcuts", "record"); got != done("revoked\t1\tpermission\n") {
		t.Errorf("revoke a shortcut: %+v", got)
	}
	want := failed(1, "revoke-permission", "the permission store: revoke global-shortcuts record for org.app: not granted")
	if got := run("revoke-permission", "org.app", "global-shortcuts", "record"); got != want {
		t.Errorf("revoke it again: got %+v, want %+v", got, want)
	}
}

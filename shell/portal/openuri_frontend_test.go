package portal

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/portal/permissions/permstoretest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	lystestType = "application/x-lystest"
	lyspickType = "application/x-lyspick"
)

// openDesktop is the frontend's data home for an OpenURI test: two
// https apps, org.a.App and org.chosen.App, of which mimeapps.list
// makes org.chosen.App the default; the same two for the lystest
// scheme, org.a.App its default; lystestType, *.lystest, opened by
// org.only.App alone; lyspickType, *.lyspick, opened by org.a.App and
// org.chosen.App, no default named. Each app records "<its id> <its
// %u>" in the file opened names; GIO hands a local file over by its
// path.
func openDesktop(t *testing.T) (data, opened string) {
	t.Helper()
	data = t.TempDir()
	opened = filepath.Join(t.TempDir(), "opened")
	script := filepath.Join(t.TempDir(), "open")
	fdtest.WriteExecutable(t, script, []byte("#!/bin/sh\nprintf '%s %s' \"$1\" \"$2\" > '"+opened+"'\n"))
	apps := filepath.Join(data, "applications")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for id, types := range map[string]string{
		"org.a.App":      "x-scheme-handler/https;x-scheme-handler/lystest;" + lyspickType + ";",
		"org.chosen.App": "x-scheme-handler/https;x-scheme-handler/lystest;" + lystestType + ";" + lyspickType + ";",
		"org.only.App":   lystestType + ";",
	} {
		write(filepath.Join(apps, id+".desktop"), "[Desktop Entry]\nType=Application\nName="+id+"\nExec="+script+" "+id+" %u\nMimeType="+types+"\n")
	}
	// GIO looks handlers up in mimeinfo.cache, never in the entries.
	write(filepath.Join(apps, "mimeinfo.cache"), "[MIME Cache]\n"+
		"x-scheme-handler/https=org.a.App.desktop;org.chosen.App.desktop;\n"+
		"x-scheme-handler/lystest=org.a.App.desktop;org.chosen.App.desktop;\n"+
		lystestType+"=org.only.App.desktop;\n"+
		lyspickType+"=org.a.App.desktop;org.chosen.App.desktop;\n")
	write(filepath.Join(apps, "mimeapps.list"), "[Default Applications]\nx-scheme-handler/https=org.chosen.App.desktop;\nx-scheme-handler/lystest=org.a.App.desktop;\n")
	write(filepath.Join(data, "mime", "globs2"), "50:"+lystestType+":*.lystest\n50:"+lyspickType+":*.lyspick\n")
	return data, opened
}

func openedBy(t *testing.T, opened, want string) {
	t.Helper()
	var got string
	waittest.Until(t, func() bool {
		b, err := os.ReadFile(opened)
		got = string(b)
		return err == nil && got != ""
	}, "an app to open "+want)
	if got != want {
		t.Errorf("opened %q, want %q", got, want)
	}
	if err := os.Remove(opened); err != nil {
		t.Fatal(err)
	}
}

// What an app on the session opens through the portal opens as
// xdg-desktop-portal decides, in front of lys-shell's app chooser: an
// https link in its default without asking, a file whose type one app
// opens in that app, and with ask the chooser offering the type's apps,
// the ones the test installed and no app of the host's profiles, and
// launching the one picked. A type with a default and another app
// asks anyway, the default preselected: the frontend skips the chooser
// on a default only for web, mail and calendar schemes and folders.
func TestFrontendOpensInTheDefaultAppOrAsks(t *testing.T) {
	r := newRig(t, nil)
	d := serveDialogs(t, r, true)
	data, opened := openDesktop(t)
	f := startFrontend(t, r, data)
	doc := filepath.Join(t.TempDir(), "notes.lystest")
	if err := os.WriteFile(doc, []byte("lys"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := filepath.EvalSymlinks(doc)
	if err != nil {
		t.Fatal(err)
	}
	openFile := func(ask bool) uint32 {
		file, err := os.Open(doc)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		code, _ := f.request(t, "org.freedesktop.portal.OpenURI.OpenFile", "", dbus.UnixFD(file.Fd()), Vardict{"ask": dbus.MakeVariant(ask)})
		return code
	}
	asked := func() []any { return d.asked.Load() }

	if code, _ := f.request(t, portalrequest.OpenURI, "", "https://example.com/", Vardict{}); code != portalrequest.ResponseSuccess {
		t.Fatalf("OpenURI https = %d", code)
	}
	openedBy(t, opened, "org.chosen.App https://example.com/")
	if len(asked()) != 0 {
		t.Errorf("an https link with a default asked %v", asked())
	}

	if code, _ := f.request(t, portalrequest.OpenURI, "", "https://example.com/", Vardict{"ask": dbus.MakeVariant(true)}); code != portalrequest.ResponseSuccess {
		t.Fatalf("OpenURI https with ask = %d", code)
	}
	req, _ := asked()[0].(portaldialogs.ChooserRequest)
	if got, want := slices.Sorted(slices.Values(req.Choices)), []string{"org.a.App", "org.chosen.App"}; !slices.Equal(got, want) {
		t.Errorf("an https link with ask offered %q, want only the apps the test installed, %q", got, want)
	}
	openedBy(t, opened, "org.chosen.App https://example.com/")
	d.asked.Store(nil)

	if code := openFile(false); code != portalrequest.ResponseSuccess {
		t.Fatalf("OpenFile = %d", code)
	}
	openedBy(t, opened, "org.only.App "+doc)
	if len(asked()) != 0 {
		t.Errorf("a file one app opens asked %v", asked())
	}

	if code := openFile(true); code != portalrequest.ResponseSuccess {
		t.Fatalf("OpenFile with ask = %d", code)
	}
	req, _ = asked()[0].(portaldialogs.ChooserRequest)
	if req.ContentType != lystestType || req.Target != filepath.Base(doc) || !slices.Equal(req.Choices, []string{"org.only.App"}) {
		t.Errorf("OpenFile with ask showed the chooser %+v", req)
	}
	openedBy(t, opened, "org.chosen.App "+doc)

	d.asked.Store(nil)
	if code, _ := f.request(t, portalrequest.OpenURI, "", "lystest:x", Vardict{"ask": dbus.MakeVariant(false)}); code != portalrequest.ResponseSuccess {
		t.Fatalf("OpenURI lystest = %d", code)
	}
	req, _ = asked()[0].(portaldialogs.ChooserRequest)
	if req.LastChoice != "org.a.App" || req.ContentType != "x-scheme-handler/lystest" {
		t.Errorf("a scheme with a default and another app showed the chooser %+v, want the default preselected", req)
	}
	openedBy(t, opened, "org.chosen.App lystest:x")
}

// xdg-open hands its request to gdbus, which leaves the bus as soon as
// the frontend answers with the request's handle, and the frontend then
// closes the request. The chooser stays up all the same, and the
// frontend opens the app picked in it.
func TestFrontendOpensWhatIsPickedAfterTheCallerLeft(t *testing.T) {
	r := newRig(t, nil)
	d := serveDialogs(t, r, true)
	d.hold.Store(true)
	data, opened := openDesktop(t)
	startFrontend(t, r, data)
	caller := r.bus.Conn(t)
	name := caller.Names()[0]
	var h dbus.ObjectPath
	if err := caller.Object(portalrequest.Name, portalrequest.Path).Call(portalrequest.OpenURI, 0, "", "lystest:gone", Vardict{}).Store(&h); err != nil {
		t.Fatal(err)
	}
	d.waitOpen(t, h)
	if err := caller.Close(); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool {
		on, err := dbusx.HasOwner(t.Context(), r.client, name)
		if err != nil {
			t.Fatal(err)
		}
		return !on
	}, "the caller to leave the bus")
	waittest.Until(t, func() bool {
		var xml string
		if err := r.client.Object(portalrequest.Name, h).Call(dbusx.MethodIntrospect, 0).Store(&xml); err != nil {
			t.Fatal(err)
		}
		return !strings.Contains(xml, portalrequest.Interface)
	}, "the frontend to close the request")
	d.release(string(h))
	openedBy(t, opened, "org.chosen.App lystest:gone")
	if got := d.dismissed.Load(); len(got) != 0 {
		t.Errorf("the chooser of a caller that left was dismissed: %v", got)
	}
}

// openFile asks the frontend to open path, handed over as a
// descriptor, and returns the response code.
func (f *frontend) openFile(t *testing.T, path string, ask bool) uint32 {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	code, _ := f.request(t, "org.freedesktop.portal.OpenURI.OpenFile", "", dbus.UnixFD(file.Fd()), Vardict{"ask": dbus.MakeVariant(ask)})
	return code
}

// A type two apps open and no default names asks, the pick counted
// once. Picked a second time with "always use", short of the frontend's
// three picks, the chooser makes the app the default, and from then on
// the frontend opens files of the type in it without asking; a default set elsewhere (Default
// Apps) replaces it as the remembered choice, ask still asks, and a
// reset makes the frontend ask again.
func TestFrontendOpensADefaultSetInLysWithoutAsking(t *testing.T) {
	r := newRig(t, nil)
	permstoretest.Start(t, r.bus, t.TempDir())
	d := serveDialogs(t, r, true)
	store := permissions.Store{Conn: r.bus.Conn(t)}
	resolver := opener.NewResolver(xdg.OS, mime.Load(nil), nil)
	ctx := context.Background()
	data, opened := openDesktop(t)
	f := startFrontend(t, r, data)
	doc := filepath.Join(t.TempDir(), "notes.lyspick")
	if err := os.WriteFile(doc, []byte("lys"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := filepath.EvalSymlinks(doc)
	if err != nil {
		t.Fatal(err)
	}
	open := func(ask bool, wantApp string, wantAsked bool, what string) {
		t.Helper()
		d.asked.Store(nil)
		if code := f.openFile(t, doc, ask); code != portalrequest.ResponseSuccess {
			t.Fatalf("%s: OpenFile = %d", what, code)
		}
		openedBy(t, opened, wantApp+" "+doc)
		if asked := d.asked.Load(); (len(asked) != 0) != wantAsked {
			t.Errorf("%s: the chooser was asked %v, want asked %v", what, asked, wantAsked)
		}
	}

	open(false, "org.chosen.App", true, "a type without a default")

	d.alwaysUse.Store(func(requester, contentType, appID string) {
		if err := resolver.SetDefaults(ctx, store, desktopentry.FileID(appID), []string{contentType}, requester); err != nil {
			t.Errorf("always use %s for %s: %v", appID, contentType, err)
		}
	})
	open(false, "org.chosen.App", true, "the pick made with always use")
	d.alwaysUse.Store(nil)
	open(false, "org.chosen.App", false, "after always use")
	open(false, "org.chosen.App", false, "after always use, again")

	if err := resolver.SetDefaults(ctx, store, "org.a.App.desktop", []string{lyspickType}, permissions.HostApp); err != nil {
		t.Fatal(err)
	}
	open(false, "org.a.App", false, "after the default changed")
	open(true, "org.chosen.App", true, "with ask")

	if err := resolver.ResetDefaults(ctx, store, []string{lyspickType}); err != nil {
		t.Fatal(err)
	}
	open(false, "org.chosen.App", true, "after the default was reset")
}

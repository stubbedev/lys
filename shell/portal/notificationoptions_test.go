package portal

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/notifications"
)

// capsNotifyd is the fake daemon answering GetCapabilities with caps.
type capsNotifyd struct {
	*fakeNotifyd
	caps []string
}

func (c capsNotifyd) GetCapabilities() ([]string, *dbus.Error) { return c.caps, nil }

func serveCapsNotifyd(t *testing.T, r *rig, caps []string) *fakeNotifyd {
	t.Helper()
	f := &fakeNotifyd{conn: r.bus.Conn(t)}
	f.next.Store(40)
	if err := f.conn.Export(capsNotifyd{f, caps}, fdnotify.Path, fdnotify.Interface); err != nil {
		t.Fatal(err)
	}
	if _, err := f.conn.RequestName(fdnotify.Interface, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	return f
}

// activatedNotifydEnv has the test binary, started by the bus to own
// fdnotify.Interface, serve the daemon's capabilities instead of the
// tests.
const activatedNotifydEnv = "LYS_PORTAL_TEST_ACTIVATED_NOTIFYD"

// serveActivatedNotifyd owns fdnotify.Interface on the bus that started
// the process until the bus closes the connection.
func serveActivatedNotifyd() int {
	conn, err := dbustest.StarterConn()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = conn.Close() }()
	if err := conn.Export(capsNotifyd{caps: notifications.Capabilities}, fdnotify.Path, fdnotify.Interface); err != nil {
		fmt.Fprintln(os.Stderr, "notifyd: export:", err)
		return 1
	}
	if reply, err := conn.RequestName(fdnotify.Interface, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		fmt.Fprintf(os.Stderr, "notifyd: own %s: %v %v\n", fdnotify.Interface, reply, err)
		return 1
	}
	<-conn.Context().Done()
	return 0
}

func supported(t *testing.T, r *rig) (categories, purposes []string) {
	t.Helper()
	v, err := r.obj.GetProperty(NotificationIface + ".SupportedOptions")
	if err != nil {
		t.Fatal(err)
	}
	return options(t, v)
}

func options(t *testing.T, v dbus.Variant) (categories, purposes []string) {
	t.Helper()
	opts, ok := v.Value().(map[string]dbus.Variant)
	if !ok {
		t.Fatalf("SupportedOptions = %v, want a{sv}", v)
	}
	categories, _ = opts["category"].Value().([]string)
	purposes, _ = opts["button-purpose"].Value().([]string)
	return categories, purposes
}

// optionsChange reports a PropertiesChanged of the Notification
// interface.
func optionsChange(s *dbus.Signal) bool {
	return s.Name == dbusx.PropertiesChanged.Name() && len(s.Body) > 0 && s.Body[0] == NotificationIface
}

// announcedOptions waits for the backend to announce SupportedOptions
// and returns what it announced.
func announcedOptions(t *testing.T, r *rig) (categories, purposes []string) {
	t.Helper()
	for {
		s := waittest.For(t, r.signals, "the backend to announce SupportedOptions")
		if !optionsChange(s) {
			continue
		}
		changed, _ := s.Body[1].(map[string]dbus.Variant)
		v, ok := changed["SupportedOptions"]
		if !ok {
			t.Fatalf("PropertiesChanged %v does not carry SupportedOptions", s.Body)
		}
		return options(t, v)
	}
}

var (
	allPurposes   = []string{"im.reply-with-text", "call.accept", "call.decline", "call.hang-up"}
	allCategories = []string{"im.received", "call.incoming", "call.ongoing", "call.missed", "alarm.ringing", "alarm.pending"}
)

func TestSupportedOptionsFollowTheDaemonsCapabilities(t *testing.T) {
	r := newRig(t, nil)
	serveCapsNotifyd(t, r, notifications.Capabilities)
	categories, purposes := announcedOptions(t, r)
	if !slices.Equal(purposes, allPurposes) || !slices.Equal(categories, allCategories) {
		t.Errorf("announced button-purpose %v, category %v; want %v, %v", purposes, categories, allPurposes, allCategories)
	}
	categories, purposes = supported(t, r)
	if !slices.Equal(purposes, allPurposes) || !slices.Equal(categories, allCategories) {
		t.Errorf("read button-purpose %v, category %v; want %v, %v", purposes, categories, allPurposes, allCategories)
	}
	noSignal(t, r.signals, optionsChange, "SupportedOptions announced again for the same daemon")
}

func TestADaemonWithoutInlineReplyOffersNoReplyPurpose(t *testing.T) {
	r := newRig(t, nil)
	serveCapsNotifyd(t, r, []string{"body", "actions"})
	categories, purposes := announcedOptions(t, r)
	if slices.Contains(purposes, "im.reply-with-text") {
		t.Errorf("button-purpose = %v offers a reply the daemon cannot take", purposes)
	}
	if !slices.Contains(purposes, "call.accept") || slices.Contains(categories, "call.incoming") || !slices.Contains(categories, "im.received") {
		t.Errorf("categories %v, purposes %v", categories, purposes)
	}
}

func TestADaemonRunningBeforeTheBackendIsKnownAtTheFirstRead(t *testing.T) {
	bus := dbustest.Start(t)
	f := &fakeNotifyd{conn: bus.Conn(t)}
	if err := f.conn.Export(capsNotifyd{f, notifications.Capabilities}, fdnotify.Path, fdnotify.Interface); err != nil {
		t.Fatal(err)
	}
	if _, err := f.conn.RequestName(fdnotify.Interface, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	r := newRigOn(t, bus, nil)
	if categories, purposes := supported(t, r); !slices.Equal(purposes, allPurposes) || !slices.Equal(categories, allCategories) {
		t.Errorf("first read: button-purpose %v, category %v; want %v, %v", purposes, categories, allPurposes, allCategories)
	}
}

// Reading SupportedOptions never starts the daemon: the portal frontend
// reads it while starting, and lys-shell, which the daemon's activation
// starts, waited on the frontend. Once a daemon runs, one announcement
// carries what it meets.
func TestReadingSupportedOptionsStartsNoDaemon(t *testing.T) {
	t.Setenv(activatedNotifydEnv, "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r := newRigOn(t, dbustest.Start(t, dbustest.Service{Name: fdnotify.Interface, Exec: []string{exe}}), nil)
	categories, purposes := supported(t, r)
	if len(categories) != 0 || len(purposes) != 0 {
		t.Errorf("without a running daemon: category %v, button-purpose %v; want none", categories, purposes)
	}
	owned, err := dbusx.HasOwner(t.Context(), r.client, fdnotify.Interface)
	if err != nil {
		t.Fatal(err)
	}
	if owned {
		t.Fatalf("reading SupportedOptions started %s", fdnotify.Interface)
	}
	noSignal(t, r.signals, optionsChange, "SupportedOptions announced without a daemon")

	serveCapsNotifyd(t, r, notifications.Capabilities)
	categories, purposes = announcedOptions(t, r)
	if !slices.Equal(purposes, allPurposes) || !slices.Equal(categories, allCategories) {
		t.Errorf("announced button-purpose %v, category %v; want %v, %v", purposes, categories, allPurposes, allCategories)
	}
	noSignal(t, r.signals, optionsChange, "SupportedOptions announced twice for one daemon")
}

func TestWithoutADaemonNoOptionIsSupportedOrAnnounced(t *testing.T) {
	r := newRig(t, nil)
	categories, purposes := supported(t, r)
	if len(categories) != 0 || len(purposes) != 0 {
		t.Errorf("without a daemon: category %v, button-purpose %v; want none", categories, purposes)
	}
	noSignal(t, r.signals, optionsChange, "SupportedOptions announced without a daemon")
}

func TestAReplyReachesTheAppAsItsActionsParameter(t *testing.T) {
	r := newRig(t, nil)
	d := serveCapsNotifyd(t, r, notifications.Capabilities)
	n := Vardict{
		"title":    dbus.MakeVariant("Ada"),
		"category": dbus.MakeVariant("im.received"),
		"buttons": dbus.MakeVariant([]map[string]dbus.Variant{
			{"label": dbus.MakeVariant("Reply to Ada"), "action": dbus.MakeVariant("app.reply"), "purpose": dbus.MakeVariant("im.reply-with-text")},
			{"label": dbus.MakeVariant("Mark read"), "action": dbus.MakeVariant("app.read")},
		}),
	}
	if err := r.obj.Call(notificationAdd, 0, "org.chat", "m1", n).Err; err != nil {
		t.Fatal(err)
	}
	got := d.last(t)
	if want := []string{notifymodel.InlineReplyActionID, "Reply to Ada", "button-1", "Mark read"}; !slices.Equal(got.actions, want) {
		t.Errorf("actions = %q, want %q", got.actions, want)
	}
	if got.hints["x-kde-reply-placeholder-text"].Value() != "Reply to Ada" {
		t.Errorf("hints = %v, want the label as the placeholder", got.hints)
	}
	if got.expire != -1 || got.hints["resident"].Value() != nil || got.hints["urgency"].Value() != nil {
		t.Errorf("im.received: expire %d, hints %v; want the normal mapping", got.expire, got.hints)
	}
	_ = d.conn.Emit(fdnotify.Path, fdnotify.Interface+".NotificationReplied", uint32(99), "not ours")
	_ = d.conn.Emit(fdnotify.Path, fdnotify.Interface+".NotificationReplied", uint32(41), "hi")
	body := nextActionInvoked(t, r)
	params, _ := body[3].([]dbus.Variant)
	if body[0] != "org.chat" || body[1] != "m1" || body[2] != "app.reply" || len(params) != 1 || params[0].Value() != "hi" {
		t.Fatalf("ActionInvoked = %v, want (org.chat, m1, app.reply, [<\"hi\">])", body)
	}
}

func TestRingingCategoriesStayUpAtCriticalUrgency(t *testing.T) {
	r := newRig(t, nil)
	d := serveCapsNotifyd(t, r, notifications.Capabilities)
	call := Vardict{
		"title":    dbus.MakeVariant("Ada calling"),
		"category": dbus.MakeVariant("call.incoming"),
		"priority": dbus.MakeVariant("normal"),
		"buttons": dbus.MakeVariant([]map[string]dbus.Variant{
			{"label": dbus.MakeVariant("Accept"), "action": dbus.MakeVariant("app.accept"), "purpose": dbus.MakeVariant("call.accept")},
			{"label": dbus.MakeVariant("Decline"), "action": dbus.MakeVariant("app.decline"), "purpose": dbus.MakeVariant("call.decline")},
		}),
	}
	if err := r.obj.Call(notificationAdd, 0, "org.chat", "c1", call).Err; err != nil {
		t.Fatal(err)
	}
	got := d.last(t)
	if got.expire != 0 || got.hints["resident"].Value() != true || got.hints["urgency"].Value() != byte(2) {
		t.Errorf("call.incoming: expire %d, hints %v; want resident, critical, no expiry", got.expire, got.hints)
	}
	purposes, _ := got.hints[notifications.ActionPurposesHint].Value().(map[string]string)
	if purposes["button-0"] != "call.accept" || purposes["button-1"] != "call.decline" {
		t.Errorf("purposes = %v", purposes)
	}
}

func TestTheSoundOptionMapsOntoTheDaemonsSoundHints(t *testing.T) {
	t.Setenv(xdg.RuntimeDirEnv, t.TempDir())
	r := newRig(t, nil)
	d := serveCapsNotifyd(t, r, notifications.Capabilities)
	add := func(id string, sound dbus.Variant) notifyCall {
		t.Helper()
		if err := r.obj.Call(notificationAdd, 0, "org.app", id, Vardict{"sound": sound}).Err; err != nil {
			t.Fatal(err)
		}
		return d.last(t)
	}
	if got := add("d", dbus.MakeVariant("default")); got.hints["sound-name"].Value() != defaultSoundName {
		t.Errorf("default sound hints = %v", got.hints)
	}
	if got := add("s", dbus.MakeVariant("silent")); got.hints["suppress-sound"].Value() != true {
		t.Errorf("silent sound hints = %v", got.hints)
	}
	chirp := []byte("RIFF....WAVE sound bytes")
	fileSound := func() dbus.Variant {
		rd, wr, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := wr.Write(chirp); err != nil {
			t.Fatal(err)
		}
		_ = wr.Close()
		t.Cleanup(func() { _ = rd.Close() })
		return dbus.MakeVariant(gicon{"file", dbus.MakeVariant(dbus.UnixFD(rd.Fd()))})
	}
	first := add("f1", fileSound()).hints["sound-file"].Value()
	second := add("f2", fileSound()).hints["sound-file"].Value()
	path, _ := first.(string)
	if path == "" || second != first || filepath.Dir(path) != filepath.Join(os.Getenv(xdg.RuntimeDirEnv), identity.Name, "sounds") {
		t.Fatalf("sound-file = %v then %v", first, second)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(chirp) {
		t.Errorf("kept %q, %v", data, err)
	}
	r.backend.notifier.sounds.mu.Lock()
	writes := r.backend.notifier.sounds.writes
	r.backend.notifier.sounds.mu.Unlock()
	if writes != 1 {
		t.Errorf("two notifications with one sound wrote it %d times, want once", writes)
	}
}

package notifications

import (
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/logtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/vardict"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestParseActions(t *testing.T) {
	if got := ParseActions(nil); len(got) != 0 {
		t.Errorf("nil = %v", got)
	}
	got := ParseActions([]string{"reply", "Reply", "delete", "Delete", "odd"})
	want := []Action{{ID: "reply", Label: "Reply"}, {ID: "delete", Label: "Delete"}, {ID: "odd", Label: "odd"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("= %v, want %v", got, want)
	}
}

// wireImage is the (iiibiiay) struct a client sends.
type wireImage struct {
	W, H, Stride int32
	Alpha        bool
	Bits, Chans  int32
	Data         []byte
}

// rgbImage is image data as godbus decodes a received struct.
func rgbImage(w, h, stride int32) dbus.Variant {
	data := make([]byte, stride*h)
	for i := range data {
		data[i] = byte(i)
	}
	return dbus.MakeVariant([]any{w, h, stride, false, int32(8), int32(3), data})
}

func hintsOf(t *testing.T, raw map[string]dbus.Variant) *vardict.Dict {
	t.Helper()
	return vardict.New(raw, func(err error) { t.Logf("refused: %v", err) })
}

func TestDecodeHints(t *testing.T) {
	none := func(ImageData) (string, bool) { t.Error("cached without image data"); return "", false }
	h := decodeHints(hintsOf(t, nil), none)
	if !reflect.DeepEqual(h, hints{urgency: fdnotify.UrgencyNormal}) {
		t.Errorf("no hints = %+v, want normal urgency only", h)
	}
	h = decodeHints(hintsOf(t, map[string]dbus.Variant{
		"urgency":       dbus.MakeVariant(byte(2)),
		"image-path":    dbus.MakeVariant("/img.png"),
		"desktop-entry": dbus.MakeVariant("firefox"),
		"transient":     dbus.MakeVariant(true),
		"resident":      dbus.MakeVariant(true),
	}), none)
	want := hints{urgency: fdnotify.UrgencyCritical, imagePath: "/img.png", desktopEntry: "firefox", transient: true, resident: true}
	if !reflect.DeepEqual(h, want) {
		t.Errorf("hints = %+v, want %+v", h, want)
	}
	// Mistyped hints keep their defaults.
	h = decodeHints(hintsOf(t, map[string]dbus.Variant{"urgency": dbus.MakeVariant(int32(2)), "transient": dbus.MakeVariant("yes")}), none)
	if h.urgency != fdnotify.UrgencyNormal || h.transient {
		t.Errorf("mistyped = %+v", h)
	}
}

func TestAMistypedHintIsReportedAndTheNotificationShown(t *testing.T) {
	logged := logtest.Capture(t)
	s := newTestService(t)
	hints := map[string]dbus.Variant{
		"transient":           dbus.MakeVariant(int32(1)),
		fdnotify.ProgressHint: dbus.MakeVariant("40"),
		"image-data":          dbus.MakeVariant("pixels"),
		"desktop-entry":       dbus.MakeVariant("firefox"),
	}
	s.Receive(Request{AppName: "browser", Summary: "Download finished", Hints: hints})
	popups := s.Popups()
	if len(popups) != 1 || popups[0].Summary != "Download finished" || popups[0].DesktopEntry != "firefox" {
		t.Fatalf("popups = %+v, want the notification with its well-typed hint", popups)
	}
	for _, key := range []string{"transient", fdnotify.ProgressHint, "image-data"} {
		if got := logged.String(); !strings.Contains(got, `"browser": `+key+":") {
			t.Errorf("the log %q does not name the mistyped %s", got, key)
		}
	}
	if got := logged.String(); strings.Contains(got, "desktop-entry") {
		t.Errorf("a well-typed hint was reported: %q", got)
	}
}

func TestTheLooksOfButtonsAreTheirs(t *testing.T) {
	logged := logtest.Capture(t)
	s := newTestService(t)
	choices := []fdnotify.Action{{Key: "snooze-5", Label: "In 5 minutes"}}
	s.Receive(Request{AppName: "calendar", Summary: "Lunch", Actions: []string{"snooze", "Snooze", "done", "Done", "plain", "Plain"}, Hints: map[string]dbus.Variant{
		fdnotify.ActionLooksHint: dbus.MakeVariant(map[string]fdnotify.ActionLook{"snooze": {Icon: "clock-symbolic", Choices: choices}, "done": {Icon: "/tmp/check.png"}}),
	}})
	n := s.Popups()[0]
	want := []Action{
		{ID: "snooze", Label: "Snooze", Icon: "clock-symbolic", Choices: choices},
		{ID: "done", Label: "Done"},
		{ID: "plain", Label: "Plain"},
	}
	if !reflect.DeepEqual(n.Actions, want) {
		t.Errorf("the buttons are %+v, want %+v", n.Actions, want)
	}
	if !strings.Contains(logged.String(), "/tmp/check.png") {
		t.Errorf("the log %q does not name the icon that is a file", logged.String())
	}
	for id, offered := range map[string]bool{"snooze": true, "snooze-5": true, "snooze-10": false} {
		if n.offers(id) != offered {
			t.Errorf("offers %q: %t, want %t", id, !offered, offered)
		}
	}
}

func TestDecodeHintsCachesImageData(t *testing.T) {
	var cached []ImageData
	cache := func(img ImageData) (string, bool) {
		cached = append(cached, img)
		return "/cache/x.png", true
	}
	// image-data wins over image-path and the deprecated keys.
	h := decodeHints(hintsOf(t, map[string]dbus.Variant{
		"image-path": dbus.MakeVariant("/hint.png"),
		"image-data": rgbImage(2, 1, 6),
		"icon_data":  rgbImage(9, 9, 27),
	}), cache)
	if h.imagePath != "/cache/x.png" || len(cached) != 1 || cached[0].Width != 2 {
		t.Errorf("image-data: path %q, cached %+v", h.imagePath, cached)
	}
	cached = nil
	h = decodeHints(hintsOf(t, map[string]dbus.Variant{"image_data": rgbImage(3, 1, 9)}), cache)
	if len(cached) != 1 || cached[0].Width != 3 {
		t.Errorf("legacy key not read: %+v", cached)
	}
	// A malformed struct caches nothing and keeps image-path.
	cached = nil
	h = decodeHints(hintsOf(t, map[string]dbus.Variant{
		"image-path": dbus.MakeVariant("/hint.png"),
		"image-data": dbus.MakeVariant([]any{int32(1)}),
	}), cache)
	if len(cached) != 0 || h.imagePath != "/hint.png" {
		t.Errorf("malformed: cached %v path %q", cached, h.imagePath)
	}
}

func TestCacheImageWritesPNGOnce(t *testing.T) {
	dir := t.TempDir()
	// Two RGB pixels per row with two bytes of padding.
	img := ImageData{
		Width: 2, Height: 2, Rowstride: 8, BitsPerSample: 8, Channels: 3,
		Data: []byte{1, 2, 3, 4, 5, 6, 0, 0, 7, 8, 9, 10, 11, 12, 0, 0},
	}
	path, ok := cacheImageIn(dir, img)
	if !ok || filepath.Dir(path) != dir {
		t.Fatalf("cache = %q %v", path, ok)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(f)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, a := decoded.At(1, 1).RGBA(); r>>8 != 10 || g>>8 != 11 || b>>8 != 12 || a>>8 != 0xff {
		t.Errorf("pixel (1,1) = %d %d %d %d", r>>8, g>>8, b>>8, a>>8)
	}
	// The same pixels reuse the file.
	info, _ := os.Stat(path)
	again, ok := cacheImageIn(dir, img)
	info2, _ := os.Stat(again)
	if !ok || again != path || !info2.ModTime().Equal(info.ModTime()) {
		t.Error("identical pixels were written again")
	}
}

func TestCacheImageRejectsUnsupported(t *testing.T) {
	dir := t.TempDir()
	for name, img := range map[string]ImageData{
		"16-bit":     {Width: 1, Height: 1, Rowstride: 6, BitsPerSample: 16, Channels: 3, Data: make([]byte, 6)},
		"2 channels": {Width: 1, Height: 1, Rowstride: 2, BitsPerSample: 8, Channels: 2, Data: make([]byte, 2)},
		"short":      {Width: 4, Height: 4, Rowstride: 16, BitsPerSample: 8, Channels: 4, Data: make([]byte, 10)},
		"empty":      {Width: 0, Height: 0, Rowstride: 0, BitsPerSample: 8, Channels: 4},
	} {
		if path, ok := cacheImageIn(dir, img); ok {
			t.Errorf("%s cached to %q", name, path)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("rejected images left files: %v", entries)
	}
}

func TestReplacesIDOnlyForTheOwner(t *testing.T) {
	s := newTestService(t)
	id := s.Receive(Request{AppName: "mail", Summary: "First"})
	if again := s.Receive(Request{AppName: "mail", ReplacesID: id, Summary: "Second"}); again != id {
		t.Fatalf("owner replace = %d, want %d", again, id)
	}
	other := s.Receive(Request{AppName: "chat", ReplacesID: id, Summary: "Hijack"})
	if other == id {
		t.Fatal("another app replaced an id it does not own")
	}
	if got := s.Count(); got != 2 {
		t.Errorf("count = %d, want the replaced mail plus the chat", got)
	}
	// An unknown replaces_id is a fresh id too.
	if fresh := s.Receive(Request{AppName: "mail", ReplacesID: 999, Summary: "x"}); fresh == 999 {
		t.Error("an unowned replaces_id was honored")
	}
}

func TestHistoryNewestFirstAndTransientSkipsIt(t *testing.T) {
	s := newTestService(t)
	a := s.Receive(Request{AppName: "a", Summary: "A"})
	b := s.Receive(Request{AppName: "b", Summary: "B"})
	if got := history(t, s); len(got) != 2 || got[0].ID != b || got[1].ID != a {
		t.Fatalf("history = %v, want newest first", got)
	}
	tr := s.Receive(Request{AppName: "c", Summary: "T", Hints: map[string]dbus.Variant{"transient": dbus.MakeVariant(true)}})
	if s.Count() != 2 {
		t.Error("a transient notification reached the history")
	}
	if p := s.Popups(); len(p) == 0 || p[0].ID != tr || !p[0].Transient {
		t.Errorf("transient popup missing: %v", p)
	}
}

func TestInvokeActionResidentStays(t *testing.T) {
	s := newTestService(t)
	feed, _ := s.Subscribe()
	var reasons []ClosedReason
	s.SetEmitter(func(signal string, args ...any) {
		if signal == fdnotify.Interface+".NotificationClosed" {
			reasons = append(reasons, ClosedReason(args[1].(uint32)))
		}
	})
	plain := s.Receive(Request{AppName: "app", Summary: "plain", Actions: []string{"default", "Open"}})
	resident := s.Receive(Request{AppName: "app", Summary: "res", Actions: []string{"default", "Open"}, Hints: map[string]dbus.Variant{"resident": dbus.MakeVariant(true)}})
	collect(t, feed, 2)
	s.InvokeAction(resident, "default", "")
	if s.Count() != 2 || len(reasons) != 0 {
		t.Fatalf("resident invoke closed it: count %d reasons %v", s.Count(), reasons)
	}
	s.InvokeAction(plain, "default", "")
	if s.Count() != 1 || !slices.Equal(reasons, []ClosedReason{ClosedCall}) {
		t.Errorf("plain invoke: count %d reasons %v, want closed", s.Count(), reasons)
	}
}

func TestDefaultAction(t *testing.T) {
	n := &Notification{Actions: ParseActions([]string{"reply", "Reply", "default", "Open"})}
	if !n.OffersDefault() || !slices.ContainsFunc(n.Actions, func(a Action) bool { return a.ID == notifymodel.DefaultActionID && a.Label == "Open" }) {
		t.Errorf("actions = %+v, want the default one offered", n.Actions)
	}
	n = &Notification{Actions: ParseActions([]string{"reply", "Reply"})}
	if n.OffersDefault() {
		t.Error("no default action reported one")
	}
}

// The D-Bus Notify call carries its hints into the stored notification.
func TestServerNotifyDecodesHints(t *testing.T) {
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	bus := dbustest.Start(t)
	svc := newService(t)
	server, err := Serve(bus.Conn(t), svc)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Release()
	obj := bus.Conn(t).Object(fdnotify.Interface, fdnotify.Path)
	var id uint32
	err = obj.Call(fdnotify.Interface+".Notify", 0, "app", uint32(0), "", "sum", "body", []string{"default", "Open"},
		map[string]dbus.Variant{
			"urgency":    dbus.MakeVariant(byte(2)),
			"image-data": dbus.MakeVariant(wireImage{1, 1, 3, false, 8, 3, []byte{1, 2, 3}}),
		}, int32(0)).Store(&id)
	if err != nil {
		t.Fatal(err)
	}
	n := history(t, svc)[0]
	if n.ID != id || n.Urgency != fdnotify.UrgencyCritical || n.ImagePath == "" {
		t.Errorf("stored = %+v", n)
	}
	if _, err := os.Stat(n.ImagePath); err != nil {
		t.Errorf("cached image: %v", err)
	}
	if !n.OffersDefault() {
		t.Error("default action lost")
	}
}

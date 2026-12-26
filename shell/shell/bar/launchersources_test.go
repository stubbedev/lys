package bar

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/rfkill"
	"github.com/stubbedev/lys/lib/statusnotifier"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/internal/notifytest"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/sni"
)

func TestAirplaneModeIsAQuickToggleWhileThereIsATransmitter(t *testing.T) {
	radios := &fakeRadios{snap: rfkill.Snapshot{Radios: []rfkill.Radio{{Index: 0, Type: rfkill.TypeWLAN}, {Index: 1, Type: rfkill.TypeGPS}}}}
	s := controlSources{airplane: radios}
	rows := s.toggles(context.Background())
	if got := titlesOf(rows); !slices.Equal(got, []string{shelllocale.T("launcher-control-airplane-on")}) {
		t.Fatalf("rows %q", got)
	}
	if err := runNow(t, rows[0]); err != nil {
		t.Fatal(err)
	}
	rows = s.toggles(context.Background())
	if got := titlesOf(rows); !slices.Equal(got, []string{shelllocale.T("launcher-control-airplane-off")}) {
		t.Fatalf("rows once on %q", got)
	}
	if err := runNow(t, rows[0]); err != nil {
		t.Fatal(err)
	}
	if got := radios.writes(); !slices.Equal(got, []bool{true, false}) {
		t.Errorf("writes %v, want on then off", got)
	}
	radios.setErr = errors.New("open rfkill /dev/rfkill: permission denied")
	if err := runNow(t, s.toggles(context.Background())[0]); !errors.Is(err, radios.setErr) {
		t.Errorf("a refused switch: %v", err)
	}
}

func TestWithoutATransmitterOrItsSwitchesThereIsNoAirplaneMode(t *testing.T) {
	for name, radios := range map[string]*fakeRadios{
		"receivers only": {snap: rfkill.Snapshot{Radios: []rfkill.Radio{{Type: rfkill.TypeGPS}}}},
		"unreadable":     {readErr: errors.New("open /dev/rfkill: no such file")},
	} {
		if rows := (controlSources{airplane: radios}).toggles(context.Background()); len(rows) != 0 {
			t.Errorf("%s: rows %q", name, titlesOf(rows))
		}
	}
}

// fakeWifiDevice is the wireless device.
type fakeWifiDevice struct {
	aps        []network.AccessPoint
	active     string
	activeErr  error
	known      map[string]bool
	connectErr error
	joined     []dbus.ObjectPath
	password   string
	left       int
	forgot     []string
}

func (f *fakeWifiDevice) AccessPoints(context.Context) ([]network.AccessPoint, error) {
	return f.aps, nil
}

func (f *fakeWifiDevice) ActiveSSID(context.Context) (string, error) { return f.active, f.activeErr }
func (f *fakeWifiDevice) KnownSSIDs() map[string]bool                { return f.known }
func (f *fakeWifiDevice) ConnectAndWait(_ context.Context, ap dbus.ObjectPath, password string, _ func(network.DeviceState)) error {
	f.joined, f.password = append(f.joined, ap), password
	return f.connectErr
}

func (f *fakeWifiDevice) Disconnect(context.Context) error {
	f.left++
	return nil
}

func (f *fakeWifiDevice) Forget(_ context.Context, ssid string) error {
	f.forgot = append(f.forgot, ssid)
	return nil
}

func pathAP(path, ssid string, strength uint8, security network.SecurityType) network.AccessPoint {
	return network.AccessPoint{Path: dbus.ObjectPath(path), SSID: []byte(ssid), Strength: strength, Security: security}
}

func wifiDevice() *fakeWifiDevice {
	return &fakeWifiDevice{
		aps: []network.AccessPoint{
			pathAP("/ap/1", "Home", 40, network.SecurityWPA), pathAP("/ap/2", "Home", 90, network.SecurityWPA),
			pathAP("/ap/3", "Cafe", 60, network.SecurityWPA), pathAP("/ap/4", "Office", 50, network.SecurityEnterprise),
			pathAP("/ap/5", "Open", 30, network.SecurityNone), pathAP("/ap/6", "", 99, network.SecurityWPA),
		},
		active: "Home",
		known:  map[string]bool{"Home": true, "Cabin": true},
	}
}

func TestTheWifiNetworksAreEachVisibleNetworkOnceAndEverySavedOne(t *testing.T) {
	nets, err := launcherWifi{dev: wifiDevice()}.Networks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(nets))
	for i, n := range nets {
		names[i] = n.SSID
	}
	if want := []string{"Home", "Cafe", "Office", "Open", "Cabin"}; !slices.Equal(names, want) {
		t.Fatalf("networks %q, want %q: strongest first, each once, hidden ones left out, saved ones out of range last", names, want)
	}
	home, cafe, office, open, cabin := nets[0], nets[1], nets[2], nets[3], nets[4]
	if !home.Connected || !home.Saved || home.Strength != 90 || home.Join != search.WifiJoinDirect || home.Security != securityLabel(network.SecurityWPA) {
		t.Errorf("Home %+v", home)
	}
	if cafe.Join != search.WifiJoinPassword || office.Join != search.WifiJoinSignIn || open.Join != search.WifiJoinDirect {
		t.Errorf("joins: cafe %d, office %d, open %d", cafe.Join, office.Join, open.Join)
	}
	if cabin.InRange || !cabin.Saved || cabin.Connected {
		t.Errorf("Cabin %+v", cabin)
	}
}

func TestJoiningANetworkConnectsItsStrongestAccessPoint(t *testing.T) {
	dev := wifiDevice()
	w := launcherWifi{dev: dev}
	if err := w.Connect(context.Background(), "Home", ""); err != nil {
		t.Fatal(err)
	}
	if err := w.Connect(context.Background(), "Cafe", "secret"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(dev.joined, []dbus.ObjectPath{"/ap/2", "/ap/3"}) || dev.password != "secret" {
		t.Errorf("joined %v with %q", dev.joined, dev.password)
	}
}

func TestAJoinThatCannotHappenSaysWhy(t *testing.T) {
	dev := wifiDevice()
	w := launcherWifi{dev: dev}
	if err := w.Connect(context.Background(), "Cabin", ""); !errors.Is(err, search.ErrWifiGone) {
		t.Errorf("a network out of range: %v", err)
	}
	dev.connectErr = &network.ConnectError{Failure: network.FailureAuth}
	if err := w.Connect(context.Background(), "Cafe", "wrong"); !errors.Is(err, search.ErrWifiRefused) {
		t.Errorf("a refused password: %v", err)
	}
	dev.connectErr = &network.ConnectError{Failure: network.FailureNotFound}
	if err := w.Connect(context.Background(), "Cafe", "secret"); !errors.Is(err, search.ErrWifiGone) {
		t.Errorf("a network gone while joining: %v", err)
	}
	dev.connectErr = &network.ConnectError{Failure: network.FailureTimeout}
	if err := w.Connect(context.Background(), "Cafe", "secret"); err == nil || errors.Is(err, search.ErrWifiRefused) || errors.Is(err, search.ErrWifiGone) {
		t.Errorf("a timeout: %v", err)
	}
	if len(dev.joined) != 3 {
		t.Errorf("joined %v, want no attempt for the network out of range", dev.joined)
	}
}

func TestDisconnectingAndForgettingOnlyTouchTheNetworkNamed(t *testing.T) {
	dev := wifiDevice()
	w := launcherWifi{dev: dev}
	if err := w.Disconnect(context.Background(), "Cafe"); !errors.Is(err, search.ErrWifiGone) {
		t.Errorf("disconnecting a network not connected: %v", err)
	}
	if err := w.Forget(context.Background(), "Cafe"); !errors.Is(err, search.ErrWifiGone) {
		t.Errorf("forgetting a network not saved: %v", err)
	}
	if dev.left != 0 || len(dev.forgot) != 0 {
		t.Fatalf("left %d, forgot %v", dev.left, dev.forgot)
	}
	if err := w.Disconnect(context.Background(), "Home"); err != nil || dev.left != 1 {
		t.Errorf("disconnect: %v, left %d", err, dev.left)
	}
	if err := w.Forget(context.Background(), "Cabin"); err != nil || !slices.Equal(dev.forgot, []string{"Cabin"}) {
		t.Errorf("forget: %v, forgot %v", err, dev.forgot)
	}
}

func TestANetworkInUseThatCannotBeReadFailsWhatNeedsIt(t *testing.T) {
	dev := wifiDevice()
	dev.activeErr = errors.New("no answer")
	w := launcherWifi{dev: dev}
	if nets, err := w.Networks(context.Background()); !errors.Is(err, dev.activeErr) {
		t.Errorf("listed %+v, %v", nets, err)
	}
	if err := w.Disconnect(context.Background(), "Home"); !errors.Is(err, dev.activeErr) || errors.Is(err, search.ErrWifiGone) || dev.left != 0 {
		t.Errorf("disconnecting: %v, left %d", err, dev.left)
	}
}

// fakeVPNDevice is NetworkManager's VPNs.
type fakeVPNDevice struct {
	vpns     []network.VPN
	up, down []string
}

func (f *fakeVPNDevice) Entries() []network.VPN { return f.vpns }
func (f *fakeVPNDevice) Get(uuid string) (network.VPN, bool) {
	i := slices.IndexFunc(f.vpns, func(v network.VPN) bool { return v.UUID == uuid })
	if i < 0 {
		return network.VPN{}, false
	}
	return f.vpns[i], true
}

func (f *fakeVPNDevice) Connect(_ context.Context, uuid string) error {
	f.up = append(f.up, uuid)
	return nil
}

func (f *fakeVPNDevice) Disconnect(_ context.Context, uuid string) error {
	f.down = append(f.down, uuid)
	return nil
}

func TestTheVPNProfilesReadAsTheNetworkMenuShowsThem(t *testing.T) {
	dev := &fakeVPNDevice{vpns: []network.VPN{
		{UUID: "1", Name: "Work", State: network.VPNConnected},
		{UUID: "2", Name: "Lab", State: network.VPNConnecting},
		{UUID: "3", Name: "Home", Detail: "the server refused the key"},
	}}
	v := launcherVPNs{vpns: dev}
	got := v.Profiles()
	if len(got) != 3 || !got[0].Up || !got[1].Up || got[2].Up {
		t.Fatalf("profiles %+v", got)
	}
	if got[2].Caption != vpnRowCaption(dev.vpns[2]) || got[0].Icon != vpnLookOf(network.VPNConnected).icon {
		t.Errorf("profiles %+v", got)
	}
	if err := v.Connect(context.Background(), "3"); err != nil {
		t.Fatal(err)
	}
	if err := v.Disconnect(context.Background(), "gone"); !errors.Is(err, search.ErrVPNGone) {
		t.Errorf("a deleted profile: %v", err)
	}
	if !slices.Equal(dev.up, []string{"3"}) || len(dev.down) != 0 {
		t.Errorf("up %v, down %v", dev.up, dev.down)
	}
}

// unreadableLinks is a link state that cannot be read.
type unreadableLinks struct{ err error }

func (u unreadableLinks) Read(context.Context) (network.Snapshot, error) {
	return network.Snapshot{}, u.err
}

func TestTheLocalAddressesAreTheConnectedLinksWiredFirst(t *testing.T) {
	got, err := launcherAddresses{src: &fakeNetworkSource{snap: network.Snapshot{WiredIP4: "10.0.0.2", WifiIP4: "192.168.1.20"}}}.Local(context.Background())
	if err != nil || !slices.Equal(got, []string{"10.0.0.2", "192.168.1.20"}) {
		t.Errorf("addresses %q, %v", got, err)
	}
	if got, err := (launcherAddresses{src: &fakeNetworkSource{}}).Local(context.Background()); err != nil || len(got) != 0 {
		t.Errorf("offline: %q, %v", got, err)
	}
	read := errors.New("NetworkManager is not running")
	if _, err := (launcherAddresses{src: unreadableLinks{err: read}}).Local(context.Background()); !errors.Is(err, read) {
		t.Errorf("an unreadable state: %v", err)
	}
}

func TestTheBluetoothSourceOffersThePairedDevicesOnly(t *testing.T) {
	battery := uint8(70)
	src := newFakeBluetooth(bluetooth.State{Available: true, Enabled: true, Devices: []bluetooth.Device{
		{Path: "/dev/buds", Alias: "Buds", Connected: true, Paired: true, Trusted: true, BatteryPercentage: &battery},
		{Path: "/dev/kbd", Alias: "Keyboard", Paired: true},
		{Path: "/dev/tv", Alias: "TV", Name: new("TV")},
	}})
	b := launcherBluetooth{src: src}
	got := b.Devices()
	if len(got) != 2 || got[0].Name != "Buds" || got[1].Name != "Keyboard" {
		t.Fatalf("devices %+v", got)
	}
	if !got[0].Connected || !got[0].Trusted || got[0].Battery != batteryText(&battery) || got[1].Battery != "" {
		t.Errorf("devices %+v", got)
	}
	if err := b.Connect(context.Background(), "/dev/kbd"); err != nil {
		t.Fatal(err)
	}
	if err := b.SetTrusted(context.Background(), "/dev/buds", false); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"/dev/tv", "/dev/gone"} {
		if err := b.Forget(context.Background(), key); !errors.Is(err, search.ErrBluetoothGone) {
			t.Errorf("forgetting %s: %v", key, err)
		}
	}
	if want := []string{"connect /dev/kbd", "trust-paired /dev/kbd", "trust /dev/buds false"}; !slices.Equal(src.Calls(), want) {
		t.Errorf("calls %q, want %q", src.Calls(), want)
	}
}

func TestEachNewSourceFollowsItsServiceIntoTheNextSession(t *testing.T) {
	var ctx ModuleContext
	cfg := config.Defaults()
	deps := panelDeps(func() *config.Config { return cfg }, func() ModuleContext { return ctx }, panelExtras{public: newPublicAddressLookup()})
	none := deps()
	if none.Network.Wifi != nil || none.Network.VPNs != nil || none.Network.Addresses != nil || none.Network.Public != nil ||
		none.Bluetooth != nil || none.Notifications != nil || none.Tray != nil {
		t.Fatalf("a shell without services offers %+v", none)
	}
	ctx.Network = &fakeNetworkSource{}
	ctx.Bluetooth = newFakeBluetooth(bluetooth.State{})
	ctx.Notifications = notifytest.NewService(t)
	ctx.SNI = sni.NewStore()
	ctx.Tray = &fakeTray{}
	d := deps()
	if d.Network.Addresses == nil || d.Network.Public == nil || d.Bluetooth == nil || d.Notifications == nil || d.Tray == nil {
		t.Errorf("the services started, the session offers %+v", d)
	}
	ctx.SNI = nil
	if deps().Tray != nil {
		t.Error("a tray source without the tray's items")
	}
}

func TestTheNotificationHistoryReadsAsTheDropdownShowsIt(t *testing.T) {
	svc := notifytest.NewService(t)
	svc.Receive(notifications.Request{AppName: "build", Summary: "Build finished", Body: "<b>make</b>: done"})
	chat := svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Actions: []string{"default", "Open", "reply", "Reply"}})
	h := &launcherNotifications{svc: svc, icons: config.Defaults().Notification.IconSource}
	got, err := h.History(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != chat || got[1].Summary != "Build finished" {
		t.Fatalf("history %+v, want newest first", got)
	}
	if got[1].Body != "make: done" || got[1].Default || len(got[1].Actions) != 0 {
		t.Errorf("the build notification %+v, want its body as text and nothing to invoke", got[1])
	}
	if !got[0].Default || !slices.Equal(got[0].Actions, []search.NotificationAction{{Key: "reply", Label: "Reply"}}) {
		t.Errorf("the chat notification's actions %+v", got[0])
	}
}

func TestANotificationInvokedFromTheLauncherRunsAndLeavesTheHistory(t *testing.T) {
	svc := notifytest.NewService(t)
	id := svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Actions: []string{"default", "Open"}})
	kept := svc.Receive(notifications.Request{AppName: "build", Summary: "Build finished"})
	var mu sync.Mutex
	var invoked []string
	svc.SetEmitter(func(member string, args ...any) {
		if strings.HasSuffix(member, ".ActionInvoked") {
			mu.Lock()
			invoked = append(invoked, fmt.Sprint(args...))
			mu.Unlock()
		}
	})
	h := &launcherNotifications{svc: svc}
	h.Invoke(id, "default")
	waittest.Until(t, func() bool { return len(notifytest.History(t, svc)) == 1 }, "the invoked notification dismissed")
	mu.Lock()
	if want := []string{fmt.Sprint(id, "default")}; !slices.Equal(invoked, want) {
		t.Errorf("invoked %q, want %q", invoked, want)
	}
	mu.Unlock()
	if left := notifytest.History(t, svc); left[0].ID != kept {
		t.Errorf("history %v", left)
	}
	h.Dismiss(kept)
	if left := notifytest.History(t, svc); len(left) != 0 {
		t.Errorf("history after dismissing %v", left)
	}
}

func TestTheTraySourceActivatesTheItemsTheTrayHolds(t *testing.T) {
	store := sni.NewStore()
	tray := &fakeTray{}
	l := launcherTray{store: store, tray: tray}
	item := sni.Item{Bus: ":1.4", Path: statusnotifier.ItemPath, ID: "player"}
	if err := l.Activate(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	if err := l.SecondaryActivate(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	if got := tray.Calls(); !slices.Equal(got, []string{"activate player", "secondary player"}) {
		t.Errorf("calls %q", got)
	}
	if _, ok := l.Item(item.Key()); ok {
		t.Error("an item the tray does not hold was found")
	}
}

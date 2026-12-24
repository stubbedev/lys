package search

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

// fakeWifi is the Wi-Fi device, counting its reads and recording joins.
type fakeWifi struct {
	mu       sync.Mutex
	nets     []WifiNetwork
	err      error
	reads    int
	password string
	joined   []string
	left     []string
	forgot   []string
	// refuse is the password refused, "" refusing none.
	refuse string
}

func (f *fakeWifi) Networks(context.Context) ([]WifiNetwork, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return slices.Clone(f.nets), f.err
}

func (f *fakeWifi) find(ssid string, ok func(WifiNetwork) bool) bool {
	return slices.ContainsFunc(f.nets, func(n WifiNetwork) bool { return n.SSID == ssid && ok(n) })
}

func (f *fakeWifi) Connect(_ context.Context, ssid, password string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.find(ssid, func(n WifiNetwork) bool { return n.InRange }) {
		return ErrWifiGone
	}
	if f.refuse != "" && password == f.refuse {
		return ErrWifiRefused
	}
	f.joined, f.password = append(f.joined, ssid), password
	return nil
}

func (f *fakeWifi) Disconnect(_ context.Context, ssid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.find(ssid, func(n WifiNetwork) bool { return n.Connected }) {
		return ErrWifiGone
	}
	f.left = append(f.left, ssid)
	return nil
}

func (f *fakeWifi) Forget(_ context.Context, ssid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.find(ssid, func(n WifiNetwork) bool { return n.Saved }) {
		return ErrWifiGone
	}
	f.forgot = append(f.forgot, ssid)
	return nil
}

func (f *fakeWifi) leave() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nets = nil
}

var (
	homeWifi   = WifiNetwork{SSID: "Home", Security: "WPA2", Icon: symbolic.Wifi, Strength: 80, InRange: true, Saved: true, Connected: true}
	cafeWifi   = WifiNetwork{SSID: "Cafe", Security: "WPA2", Icon: symbolic.WifiLow, Strength: 30, InRange: true, Join: WifiJoinPassword}
	officeWifi = WifiNetwork{SSID: "Office", Security: "Enterprise", Strength: 60, InRange: true, Join: WifiJoinSignIn}
	cabinWifi  = WifiNetwork{SSID: "Cabin", Saved: true}
)

func wifiRows(t *testing.T, f *fakeWifi, query string, want ...string) (*Wifi, *sink) {
	t.Helper()
	w := NewWifi(f)
	s := &sink{}
	e := start(t, s, nil, w)
	e.SetQuery(query, 1)
	untilHas(t, s, want...)
	return w, s
}

func TestTheWifiNetworksAreRowsWithTheirStateAndActions(t *testing.T) {
	f := &fakeWifi{nets: []WifiNetwork{homeWifi, cafeWifi, cabinWifi}}
	w, s := wifiRows(t, f, "wifi", "Home", "Cafe", "Cabin")
	connected := *rowTitled(t, s.last(), "Home").Entry
	if connected.Hint != shelllocale.T("launcher-wifi-connected") || !strings.Contains(connected.Subtitle, "80") {
		t.Errorf("the connected row reads %q, %q", connected.Subtitle, connected.Hint)
	}
	if got := rowTitled(t, s.last(), "Cabin").Entry.Subtitle; got != shelllocale.T("launcher-wifi-out-of-range") {
		t.Errorf("the saved network out of range reads %q", got)
	}
	if got, want := actionTitles(w.Actions(connected)), []string{shelllocale.T("launcher-action-disconnect"), shelllocale.T("launcher-action-forget")}; !slices.Equal(got, want) {
		t.Errorf("the connected network's actions %q, want %q", got, want)
	}
	if got, want := actionTitles(w.Actions(*rowTitled(t, s.last(), "Cafe").Entry)), []string{shelllocale.T("launcher-action-connect")}; !slices.Equal(got, want) {
		t.Errorf("an unsaved network's actions %q, want only %q", got, want)
	}
	if o := w.Actions(connected)[0].Run(context.Background()); o != (Close{}) || !slices.Equal(f.left, []string{"Home"}) {
		t.Fatalf("disconnect: %#v, left %v", o, f.left)
	}
	forget, ok := w.Actions(connected)[1].Run(context.Background()).(Push)
	if !ok {
		t.Fatal("Forget does not ask first")
	}
	confirm := forget.Level.Providers[0].Actions(forget.Level.Providers[0].(*fixedProvider).entries[0])[0]
	if o := confirm.Run(context.Background()); o != (Close{}) || !slices.Equal(f.forgot, []string{"Home"}) {
		t.Errorf("forget: %#v, forgot %v", o, f.forgot)
	}
}

func TestANewSecuredNetworkAsksItsPasswordMaskedAndHandsItToTheDevice(t *testing.T) {
	f := &fakeWifi{nets: []WifiNetwork{cafeWifi}, refuse: "wrong"}
	w, s := wifiRows(t, f, "cafe", "Cafe")
	push, ok := w.Actions(*rowTitled(t, s.last(), "Cafe").Entry)[0].Run(context.Background()).(Push)
	if !ok || !push.Level.Mask || push.Level.Submit == nil {
		t.Fatalf("joining a new secured network pushed %#v, want a masked password level", push)
	}
	if len(f.joined) != 0 {
		t.Fatal("joined before the password was typed")
	}
	if o, ok := push.Level.Submit(context.Background(), "").(Stay); !ok || o.Message != shelllocale.T("launcher-wifi-password-empty") {
		t.Errorf("an empty password: %#v", o)
	}
	again, ok := push.Level.Submit(context.Background(), "wrong").(Replace)
	if !ok || !again.Level.Mask || again.Level.Message != pango.Escape(shelllocale.T("launcher-wifi-refused")) {
		t.Fatalf("a refused password: %#v, want the password asked again saying why", again)
	}
	if o := again.Level.Submit(context.Background(), "secret"); o != (Close{}) {
		t.Fatalf("the right password: %#v", o)
	}
	if !slices.Equal(f.joined, []string{"Cafe"}) || f.password != "secret" {
		t.Errorf("joined %v with %q", f.joined, f.password)
	}
}

func TestASavedNetworkJoinsAtOnceAndAnEnterpriseOneIsLeftToTheNetworkMenu(t *testing.T) {
	saved := WifiNetwork{SSID: "Library", Security: "WPA2", InRange: true, Saved: true}
	f := &fakeWifi{nets: []WifiNetwork{saved, officeWifi}}
	w, s := wifiRows(t, f, "wifi", "Library", "Office")
	if o := w.Actions(*rowTitled(t, s.last(), "Library").Entry)[0].Run(context.Background()); o != (Close{}) || f.password != "" {
		t.Fatalf("joining a saved network: %#v with %q", o, f.password)
	}
	o, ok := w.Actions(*rowTitled(t, s.last(), "Office").Entry)[0].Run(context.Background()).(Stay)
	if !ok || o.Message != shelllocale.T("launcher-wifi-sign-in", i18n.Str("name", "Office")) {
		t.Fatalf("an enterprise network: %#v, want the network menu named", o)
	}
	if !slices.Equal(f.joined, []string{"Library"}) {
		t.Errorf("joined %v", f.joined)
	}
}

func TestANetworkGoneSinceItWasListedSaysSo(t *testing.T) {
	f := &fakeWifi{nets: []WifiNetwork{homeWifi, cabinWifi}}
	w, s := wifiRows(t, f, "wifi", "Home", "Cabin")
	connected, saved := *rowTitled(t, s.last(), "Home").Entry, *rowTitled(t, s.last(), "Cabin").Entry
	f.leave()
	for _, c := range []struct {
		o    Outcome
		want string
	}{
		{w.Actions(connected)[0].Run(context.Background()), shelllocale.T("launcher-wifi-not-connected", i18n.Str("name", "Home"))},
		{w.Actions(saved)[0].Run(context.Background()), shelllocale.T("launcher-wifi-gone", i18n.Str("name", "Cabin"))},
	} {
		o, ok := c.o.(Failed)
		if !ok || !errors.Is(o.Err, ErrWifiGone) || o.Summary != c.want {
			t.Errorf("%#v, want %q", c.o, c.want)
		}
	}
}

func TestWithoutAWifiDeviceTheSourceOffersNothingAndSaysNothing(t *testing.T) {
	f := &fakeWifi{err: errors.New("NetworkManager is not running")}
	s := &sink{}
	e := start(t, s, nil, NewWifi(f))
	e.SetQuery("wifi", 1)
	until(t, s)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.notices) != 0 {
		t.Errorf("notices %q", s.notices)
	}
}

func TestTypingReadsTheWifiDeviceOnceAPanel(t *testing.T) {
	f := &fakeWifi{nets: []WifiNetwork{homeWifi}}
	s := &sink{}
	e := start(t, s, nil, NewWifi(f))
	for i, q := range []string{"x", "xy", "xyz"} {
		e.SetQuery(q, uint64(i+1))
		until(t, s)
	}
	e.SetQuery("home", 4)
	until(t, s, "#"+SectionNetwork.Title(), "Home")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reads != 1 {
		t.Errorf("the device read %d times over four keystrokes, want once as the panel opened", f.reads)
	}
}

// fakeVPNs is NetworkManager's VPN profiles.
type fakeVPNs struct {
	mu       sync.Mutex
	profiles []VPNProfile
	up, down []string
}

func (f *fakeVPNs) Profiles() []VPNProfile {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.profiles)
}

func (f *fakeVPNs) has(uuid string) bool {
	return slices.ContainsFunc(f.profiles, func(p VPNProfile) bool { return p.UUID == uuid })
}

func (f *fakeVPNs) Connect(_ context.Context, uuid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.has(uuid) {
		return ErrVPNGone
	}
	f.up = append(f.up, uuid)
	return nil
}

func (f *fakeVPNs) Disconnect(_ context.Context, uuid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.has(uuid) {
		return ErrVPNGone
	}
	f.down = append(f.down, uuid)
	return nil
}

func TestEachVPNConnectsOrDisconnectsByName(t *testing.T) {
	f := &fakeVPNs{profiles: []VPNProfile{{UUID: "1", Name: "Work", Caption: "Connected", Up: true}, {UUID: "2", Name: "Home Lab", Caption: "Disconnected"}}}
	v := NewVPN(f)
	s := &sink{}
	e := start(t, s, nil, v)
	e.SetQuery("vpn", 1)
	untilHas(t, s, "Work", "Home Lab")
	work, lab := *rowTitled(t, s.last(), "Work").Entry, *rowTitled(t, s.last(), "Home Lab").Entry
	if got := actionTitles(v.Actions(work)); !slices.Equal(got, []string{shelllocale.T("launcher-action-disconnect")}) {
		t.Errorf("an up profile's actions %q", got)
	}
	if o := v.Actions(work)[0].Run(context.Background()); o != (Close{}) {
		t.Fatal(o)
	}
	if o := v.Actions(lab)[0].Run(context.Background()); o != (Close{}) {
		t.Fatal(o)
	}
	if !slices.Equal(f.down, []string{"1"}) || !slices.Equal(f.up, []string{"2"}) {
		t.Errorf("down %v, up %v", f.down, f.up)
	}
	f.profiles = nil
	o, ok := v.Actions(lab)[0].Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, ErrVPNGone) || o.Summary != shelllocale.T("launcher-vpn-gone", i18n.Str("name", "Home Lab")) {
		t.Errorf("a deleted profile: %#v", o)
	}
}

// fakeAddresses are the local addresses.
type fakeAddresses struct {
	mu    sync.Mutex
	addrs []string
	reads int
}

func (f *fakeAddresses) Local(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return slices.Clone(f.addrs), nil
}

// fakePublic is the public address lookup, counting its requests.
type fakePublic struct {
	mu   sync.Mutex
	addr string
	err  error
	asks int
}

func (f *fakePublic) Public(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asks++
	return f.addr, f.err
}

func (f *fakePublic) asked() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asks
}

func TestCopyIPAddressCopiesTheLocalAddressAndLooksUpThePublicOneOnlyWhenAsked(t *testing.T) {
	local := &fakeAddresses{addrs: []string{"192.168.1.20"}}
	public := &fakePublic{addr: "203.0.113.7"}
	a := NewIPAddress(local, public)
	s := &sink{}
	e := start(t, s, nil, a)
	for i, q := range []string{"ip", "ip a", "ip ad", "ip address"} {
		e.SetQuery(q, uint64(i+1))
		untilHas(t, s, shelllocale.T("launcher-ip-address"))
	}
	if public.asked() != 0 {
		t.Fatalf("the public address was asked %d times while typing", public.asked())
	}
	row := *rowTitled(t, s.last(), shelllocale.T("launcher-ip-address")).Entry
	if row.Subtitle != "192.168.1.20" {
		t.Errorf("the row reads %q", row.Subtitle)
	}
	actions := a.Actions(row)
	if o := actions[0].Run(context.Background()); o != (Copy{Text: "192.168.1.20"}) {
		t.Errorf("copy local: %#v", o)
	}
	if o := actions[1].Run(context.Background()); o != (Copy{Text: "203.0.113.7"}) || public.asked() != 1 {
		t.Errorf("copy public: %#v after %d requests", o, public.asked())
	}
	public.err = errors.New("offline")
	if o, ok := actions[1].Run(context.Background()).(Failed); !ok || o.Summary != shelllocale.T("launcher-ip-address-public-failed") {
		t.Errorf("a failed lookup: %#v", o)
	}
	local.addrs = nil
	if o, ok := actions[0].Run(context.Background()).(Failed); !ok || !errors.Is(o.Err, errOffline) {
		t.Errorf("copying once offline: %#v", o)
	}
}

func TestOfflineThereIsNoIPAddressRow(t *testing.T) {
	s := &sink{}
	e := start(t, s, nil, NewIPAddress(&fakeAddresses{}, &fakePublic{}))
	e.SetQuery("ip address", 1)
	until(t, s)
}

func TestWithoutALookupThereIsNoPublicAddressAction(t *testing.T) {
	a := NewIPAddress(&fakeAddresses{addrs: []string{"10.0.0.2"}}, nil)
	if got := actionTitles(a.Actions(Entry{Data: ipAddressRow{}})); !slices.Equal(got, []string{shelllocale.T("launcher-action-copy-local-address")}) {
		t.Errorf("actions %q", got)
	}
}

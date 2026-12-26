package network

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

// leftOn is what the service holds on conn as the bus and NM see it:
// its match rules, whether its agent object answers, and whether NM
// still has it registered.
func leftOn(t *testing.T, f *fakeNM, conn *dbus.Conn) (rules []string, exported, registered bool) {
	t.Helper()
	err := f.conn.Object(conn.Names()[0], AgentPath).Call(agentIface+".CancelGetSecrets", 0, settingPath(1), "vpn").Err
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.registrations {
		registered = registered || r.sender == conn.Names()[0]
	}
	return dbustest.MatchRules(t, conn), !strings.HasPrefix(errName(err), dbusx.StandardErrors+"Unknown"), registered
}

// A Start that fails after the agent is exported and registered takes
// all of it back before it returns: the system connection is the bar's
// shared one and outlives the service.
func TestAFailedStartLeavesTheSharedConnectionAsItWas(t *testing.T) {
	f := startFakeNM(t)
	conn := f.client()
	ctx, cancel := context.WithCancel(t.Context())
	var registered atomic.Bool
	f.mu.Lock()
	f.onRegister = func() { registered.Store(true); cancel() }
	f.mu.Unlock()
	svc, err := start(ctx, conn, startDeps{owner: testOwner, signIn: &fakeSignIn{}, timing: fastResume})
	if err == nil || svc != nil {
		t.Fatalf("start with its context ending at the registration = %v, %v; want an error", svc, err)
	}
	if !registered.Load() {
		t.Fatal("start failed before the agent registered, so nothing tested the unwinding")
	}
	if rules, exported, reg := leftOn(t, f, conn); len(rules) != 0 || exported || reg {
		t.Fatalf("the failed start left the rules %q, an export %v, a registration %v", rules, exported, reg)
	}
}

// A started service holds its watches and its agent until its context
// ends, and then takes them back.
func TestAStoppedServiceLeavesTheSharedConnectionAsItWas(t *testing.T) {
	f := startFakeNM(t)
	conn := f.client()
	ctx, cancel := context.WithCancel(t.Context())
	if _, err := start(ctx, conn, startDeps{owner: testOwner, signIn: &fakeSignIn{}, timing: fastResume}); err != nil {
		t.Fatal(err)
	}
	f.registered(t)
	if rules, exported, reg := leftOn(t, f, conn); len(rules) == 0 || !exported || !reg {
		t.Fatalf("the running service holds the rules %q, an export %v, a registration %v; want all three", rules, exported, reg)
	}
	cancel()
	var rules []string
	var exported, reg bool
	waittest.Until(t, func() bool {
		rules, exported, reg = leftOn(t, f, conn)
		return len(rules) == 0 && !exported && !reg
	}, "the stopped service to leave the connection")
}

// Every reader of the service's connection is handed its own copy of
// the descriptors a signal carries and keeps none of them: each copy is
// closed once the signal is handled, whether NM sent it or another
// connection did in its name.
func TestTheServiceClosesTheDescriptorsOfTheSignalsItReads(t *testing.T) {
	fx := startService(t, nil)
	pipe := dbustest.NewPipe(t)
	for _, sender := range []*dbus.Conn{fx.nm.conn, fx.nm.client()} {
		must(t, sender.Emit(settingPath(1), nmbus.Connection+".Updated", pipe.Write))
		must(t, sender.Emit(fakePrimaryPath, nmbus.Active+".StateChanged", uint32(ActiveActivated), uint32(0), pipe.Write))
		must(t, sender.Emit(fakePrimaryPath, nmbus.Active+".StateChanged", pipe.Write, uint32(0)))
		must(t, sender.Emit(networkmanager.Path, dbusx.PropertiesChanged.Name(), networkmanager.Interface, map[string]dbus.Variant{"Handed": dbus.MakeVariant(pipe.Write)}, []string{}))
	}
	pipe.RequireEveryCopyClosed(t)
}

// StartConnections serves no agent beside lys-shell's, which holds
// NetworkManager's one registration under AgentID, reads the profiles,
// and takes its match rules back when stopped.
func TestConnectionsWithoutAnAgentReadTheProfilesAndLeaveTheConnection(t *testing.T) {
	f := startFakeNM(t)
	f.addProfile(wifiConnection("u1", "Home", []byte("home")))
	conn := f.client()
	ctx, cancel := context.WithCancel(t.Context())
	svc, err := startConnections(ctx, conn, testOwner)
	if err != nil {
		t.Fatal(err)
	}
	if svc.Agent != nil || svc.VPN != nil {
		t.Fatalf("connections came up with agent %v and VPN %v", svc.Agent, svc.VPN)
	}
	if got := svc.Settings.ForSSID([]byte("home")); len(got) != 1 {
		t.Fatalf("the saved profile reads as %v", got)
	}
	if rules, exported, reg := leftOn(t, f, conn); len(rules) == 0 || exported || reg {
		t.Fatalf("connections hold the rules %q, an export %v, a registration %v; want rules alone", rules, exported, reg)
	}
	cancel()
	waittest.Until(t, func() bool {
		rules, _, _ := leftOn(t, f, conn)
		return len(rules) == 0
	}, "the stopped connections to leave the connection")
}

// The saved profiles are asked for all at once: a NetworkManager that
// answers none of them until every one is asked still hands over the
// whole list.
func TestTheProfilesAreAskedForAllAtOnce(t *testing.T) {
	f := startFakeNM(t)
	for _, name := range []string{"Home", "Office", "Cafe"} {
		f.addProfile(wifiConnection(name, name, []byte(name)))
	}
	f.gatherSettings(3)
	svc, err := startConnections(t.Context(), f.client(), testOwner)
	if err != nil {
		t.Fatal(err)
	}
	if got := svc.Settings.Profiles(); len(got) != 3 || got[0].ID != "Home" || got[2].ID != "Cafe" {
		t.Fatalf("the profiles read as %v, want Home, Office and Cafe in NetworkManager's order", got)
	}
}

// A profile that cannot be read is left out of the list and logged, unless
// NetworkManager took it away since it listed it.
func TestAProfileThatCannotBeReadIsLoggedUnlessItIsGone(t *testing.T) {
	f := startFakeNM(t)
	f.addProfile(wifiConnection("Home", "Home", []byte("Home")))
	refused := f.addProfile(wifiConnection("Office", "Office", []byte("Office")))
	away := f.addProfile(wifiConnection("Cafe", "Cafe", []byte("Cafe")))
	f.refuseSettings(map[dbus.ObjectPath]*dbus.Error{
		refused: dbus.NewError(dbusx.StandardErrors+"NoReply", []any{"too slow"}),
		away:    dbus.NewError(dbusx.NameUnknownObject, []any{"gone"}),
	})
	logged := logtest.Capture(t)
	svc, err := startConnections(t.Context(), f.client(), testOwner)
	if err != nil {
		t.Fatal(err)
	}
	if got := svc.Settings.Profiles(); len(got) != 1 || got[0].ID != "Home" {
		t.Errorf("the profiles read as %v, want Home alone", got)
	}
	if got := logged.String(); !strings.Contains(got, string(refused)) || !strings.Contains(got, "too slow") || strings.Contains(got, string(away)) {
		t.Errorf("logged %q, want why %s was left out and nothing of %s", got, refused, away)
	}
}

// A profile is brought up and down by path and UUID alone, with its
// state read back; taking down one that is not up is no error, and an
// unknown profile is refused with NetworkManager's word.
func TestAProfileActivatesAndDeactivatesWithoutTheVPNService(t *testing.T) {
	f := startFakeNM(t)
	path := f.addProfile(vpnConnection("u-vpn", "Work", "org.freedesktop.NetworkManager.openvpn", nil))
	svc, err := startConnections(t.Context(), f.client(), testOwner)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Settings.Activate(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	states, err := svc.Settings.ActiveStates(t.Context())
	if err != nil || states["u-vpn"] != ActiveActivating {
		t.Fatalf("states %v, %v", states, err)
	}
	if err := svc.Settings.Deactivate(t.Context(), "u-vpn"); err != nil {
		t.Fatal(err)
	}
	if states, _ := svc.Settings.ActiveStates(t.Context()); len(states) != 0 {
		t.Errorf("a deactivated profile is still active: %v", states)
	}
	if err := svc.Settings.Deactivate(t.Context(), "u-vpn"); err != nil {
		t.Errorf("deactivating a profile that is down: %v", err)
	}
	if err := svc.Settings.Activate(t.Context(), settingPath(99)); errName(err) != "org.freedesktop.NetworkManager.UnknownConnection" {
		t.Errorf("activating an unknown profile: %v", err)
	}
}

func TestAVPNProfileIsWrittenWithoutTheVPNServiceAsItsUsersOwn(t *testing.T) {
	f := startFakeNM(t)
	svc, err := startConnections(t.Context(), f.client(), testOwner)
	must(t, err)
	values := map[string]string{
		"interface":         "wgtest0",
		WireGuardPrivateKey: "6HeTLQTdIcJHFmwCNBjMFR/nGiEBDSQMCsBcgWJZ7Fk=",
		"address":           "10.123.45.2/24",
		"peer-public-key":   "Kx3AZBHm3vDJXPGRAJfvTvUEHY1c2Jw4qYE9nR6qEXY=",
		"peer-endpoint":     "vpn.invalid:51820",
		"peer-allowed-ips":  "10.123.45.0/24",
	}
	must(t, svc.Settings.AddVPN(t.Context(), VPNInput{Kind: WireGuard, Name: "Office", Values: values}))
	var saved Profile
	waittest.Until(t, func() bool {
		for _, p := range svc.Settings.Profiles() {
			if p.ID == "Office" {
				saved = p
				return true
			}
		}
		return false
	}, "the new profile in the list")
	stored, err := svc.Settings.Get(t.Context(), saved.Path)
	must(t, err)
	if got := permissions(stored); !slices.Equal(got, []string{"user:" + testOwner + ":"}) {
		t.Errorf("permissions = %v", got)
	}
	if KindOf(stored) != WireGuard || ReadProfileValues(stored)["interface"] != "wgtest0" {
		t.Errorf("stored reads back as %q %v", KindOf(stored), ReadProfileValues(stored))
	}
	values["interface"] = "wgtest1"
	must(t, svc.Settings.UpdateVPN(t.Context(), saved.UUID, VPNInput{Kind: WireGuard, Name: "Office renamed", Values: values}))
	stored, _ = f.profile(saved.Path)
	if r := dictReader(stored); r.str("connection", "uuid") != saved.UUID || r.str("connection", "id") != "Office renamed" || r.str("connection", "interface-name") != "wgtest1" {
		t.Errorf("the update rewrote %v", stored)
	}
	if err := svc.Settings.UpdateVPN(t.Context(), "gone", VPNInput{Kind: WireGuard, Name: "x", Values: values}); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("updating a missing profile: %v", err)
	}
	f.stop()
	if err := svc.Settings.AddVPN(t.Context(), VPNInput{Kind: WireGuard, Name: "Refused", Values: values}); err == nil || !strings.Contains(err.Error(), `"Refused"`) {
		t.Errorf("a refused add: %v", err)
	}
}

func TestAProfileSaysAndSetsWhetherItJoinsByItself(t *testing.T) {
	f := startFakeNM(t)
	home := wifiConnection("u-home", "Home", []byte("home"))
	cafe := wifiConnection("u-cafe", "Cafe", []byte("cafe"))
	cafe["connection"]["autoconnect"] = dbus.MakeVariant(false)
	homePath := f.addProfile(home)
	f.addProfile(cafe)
	svc, err := startConnections(t.Context(), f.client(), testOwner)
	must(t, err)
	auto := func(uuid string) (bool, bool) {
		for _, p := range svc.Settings.Profiles() {
			if p.UUID == uuid {
				return p.Autoconnect, true
			}
		}
		return false, false
	}
	if on, ok := auto("u-home"); !ok || !on {
		t.Errorf("a profile leaving autoconnect out joins by itself %v (listed %v)", on, ok)
	}
	if on, ok := auto("u-cafe"); !ok || on {
		t.Errorf("a profile with autoconnect off joins by itself %v (listed %v)", on, ok)
	}
	must(t, svc.Settings.SetAutoconnect(t.Context(), homePath, false))
	waittest.Until(t, func() bool { on, _ := auto("u-home"); return !on }, "the profile to stop joining by itself")
	saved, _ := f.profile(homePath)
	if string(saved[TypeWifi]["ssid"].Value().([]byte)) != "home" || dictReader(saved).str("connection", "id") != "Home" {
		t.Errorf("setting autoconnect lost the rest of the profile: %v", saved)
	}
	if err := svc.Settings.SetAutoconnect(t.Context(), settingPath(99), true); err == nil || !strings.Contains(err.Error(), string(settingPath(99))) {
		t.Errorf("setting autoconnect on an unknown profile: %v", err)
	}
}

func TestAProfileWithAMistypedSettingIsRefused(t *testing.T) {
	for _, c := range []struct {
		section, key string
		value        any
	}{
		{"connection", autoconnectKey, "yes"},
		{"connection", "uuid", uint32(7)},
		{"connection", "type", true},
		{TypeWifi, "ssid", "odd"},
	} {
		dict := wifiConnection("u-odd", "Odd", []byte("odd"))
		if p, err := profileOf("/p", dict); err != nil || p.UUID != "u-odd" || string(p.SSID) != "odd" || !p.Autoconnect {
			t.Fatalf("the profile reads as %+v, %v", p, err)
		}
		dict[c.section][c.key] = dbus.MakeVariant(c.value)
		if p, err := profileOf("/p", dict); err == nil || !strings.Contains(err.Error(), c.key) {
			t.Errorf("a %s of %v read as %+v, %v", c.key, c.value, p, err)
		}
	}
}

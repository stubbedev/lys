package network

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	"github.com/stubbedev/lys/desktop/service/network/openconnect"
	"github.com/stubbedev/lys/desktop/service/network/secrets"
	"github.com/stubbedev/lys/lib/dbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

// fakeUnderlay is a network that counts its reads and its followers.
type fakeUnderlay struct {
	unusable  atomic.Bool
	looks     atomic.Int32
	followers atomic.Int32
	changes   chan struct{}
}

func (u *fakeUnderlay) networkUsable(context.Context) bool {
	u.looks.Add(1)
	return !u.unusable.Load()
}

func (u *fakeUnderlay) followUnderlay(context.Context) (<-chan struct{}, func() error, error) {
	u.followers.Add(1)
	return u.changes, func() error { u.followers.Add(-1); return nil }, nil
}

func (u *fakeUnderlay) set(usable bool) {
	u.unusable.Store(!usable)
	u.changes <- struct{}{}
}

// fakeTunnels counts what the watch tells them.
type fakeTunnels struct {
	up               atomic.Bool
	stalls, recovers atomic.Int32
}

func (f *fakeTunnels) anyUpOrStalled() bool    { return f.up.Load() }
func (f *fakeTunnels) stall()                  { f.stalls.Add(1) }
func (f *fakeTunnels) recover(context.Context) { f.recovers.Add(1) }

type watchFixture struct {
	*testing.T
	network *fakeUnderlay
	tunnels *fakeTunnels
	rows    chan struct{}
}

const testGrace = 3 * time.Second

// onUnderlayWatch runs body beside a watch on a fake clock.
func onUnderlayWatch(t *testing.T, body func(fx *watchFixture)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		fx := &watchFixture{T: t, network: &fakeUnderlay{changes: make(chan struct{}, 1)}, tunnels: &fakeTunnels{}, rows: make(chan struct{}, 1)}
		watch := underlayWatch{network: fx.network, tunnels: fx.tunnels, grace: testGrace}
		go watch.run(t.Context(), fx.rows)
		defer func() {
			close(fx.rows)
			synctest.Wait()
			if n := fx.network.followers.Load(); n != 0 {
				t.Errorf("the ended watch left %d followers", n)
			}
		}()
		synctest.Wait()
		body(fx)
	})
}

func (fx *watchFixture) setUp(up bool) {
	fx.tunnels.up.Store(up)
	fx.rows <- struct{}{}
	synctest.Wait()
}

func (fx *watchFixture) setUsable(usable bool) {
	fx.network.set(usable)
	synctest.Wait()
}

func (fx *watchFixture) pass(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func (fx *watchFixture) want(what string, looks, stalls, recovers int32) {
	fx.Helper()
	if l, s, r := fx.network.looks.Load(), fx.tunnels.stalls.Load(), fx.tunnels.recovers.Load(); l != looks || s != stalls || r != recovers {
		fx.Errorf("%s: %d looks, %d stalls, %d recovers; want %d, %d, %d", what, l, s, r, looks, stalls, recovers)
	}
}

func TestWithNoTunnelTheNetworkIsNeitherReadNorFollowed(t *testing.T) {
	onUnderlayWatch(t, func(fx *watchFixture) {
		fx.setUp(false)
		fx.pass(time.Hour)
		fx.want("an hour with no tunnel", 0, 0, 0)
		if n := fx.network.followers.Load(); n != 0 {
			t.Errorf("%d followers with no tunnel up", n)
		}
	})
}

func TestASteadyTunnelReadsTheNetworkOnceAndLetsGoOfItWhenDown(t *testing.T) {
	onUnderlayWatch(t, func(fx *watchFixture) {
		fx.setUp(true)
		fx.pass(time.Hour)
		fx.want("an hour of a steady tunnel", 1, 0, 0)
		if n := fx.network.followers.Load(); n != 1 {
			t.Errorf("%d followers with a tunnel up, want 1", n)
		}
		fx.setUp(false)
		if n := fx.network.followers.Load(); n != 0 {
			t.Errorf("%d followers once the tunnel is down", n)
		}
	})
}

func TestAnAddressGoneForLessThanTheGraceChangesNothing(t *testing.T) {
	onUnderlayWatch(t, func(fx *watchFixture) {
		fx.setUp(true)
		for range 3 {
			fx.setUsable(false)
			fx.pass(testGrace - time.Millisecond)
			fx.setUsable(true)
		}
		fx.pass(time.Hour)
		fx.want("three lease swaps", 7, 0, 0)
	})
}

func TestAnAddressGoneForTheGraceStallsTheTunnelsOnceUntilItIsBack(t *testing.T) {
	onUnderlayWatch(t, func(fx *watchFixture) {
		fx.setUp(true)
		fx.setUsable(false)
		fx.pass(testGrace / 2)
		fx.setUsable(false)
		fx.want("half the grace, with another change that brings no address", 3, 0, 0)
		fx.pass(testGrace / 2)
		fx.want("the grace over", 4, 1, 0)
		fx.pass(time.Hour)
		fx.want("an hour without a network", 4, 1, 0)
		fx.setUsable(true)
		fx.want("the address back", 5, 1, 1)
		fx.pass(time.Hour)
		fx.want("an hour later", 5, 1, 1)
	})
}

func TestARowThatChangesWhileTheNetworkIsLostIsStalledAgain(t *testing.T) {
	onUnderlayWatch(t, func(fx *watchFixture) {
		fx.setUp(true)
		fx.setUp(true)
		fx.want("a row changing over a usable network", 1, 0, 0)
		fx.setUsable(false)
		fx.pass(testGrace)
		fx.setUp(true)
		fx.want("a row changing over a lost one", 3, 2, 0)
	})
}

func TestATunnelComingUpOverALostNetworkIsStalledAfterTheGrace(t *testing.T) {
	onUnderlayWatch(t, func(fx *watchFixture) {
		fx.network.unusable.Store(true)
		fx.setUp(true)
		fx.pass(testGrace - time.Millisecond)
		fx.want("within the grace", 1, 0, 0)
		fx.pass(time.Millisecond)
		fx.want("the grace over", 2, 1, 0)
	})
}

// underlayMoves are the ways the network under a tunnel goes as NM
// announces them, each undone by back.
var underlayMoves = map[string]struct{ lose, back func(f *fakeNM) }{
	"the address goes": {
		lose: func(f *fakeNM) { f.setUnderlay() },
		back: func(f *fakeNM) { f.setUnderlay("192.168.1.170") },
	},
	"the primary connection goes": {
		lose: func(f *fakeNM) { f.setPrimaryConnection(rootPath) },
		back: func(f *fakeNM) { f.setPrimaryConnection(fakePrimaryPath) },
	},
	"the primary connection's config goes": {
		lose: func(f *fakeNM) { f.primary.SetMust(nmbus.Active, "Ip4Config", rootPath) },
		back: func(f *fakeNM) { f.primary.SetMust(nmbus.Active, "Ip4Config", fakeIP4Path) },
	},
	"the primary connection's config goes and an IPv6 one comes": {
		lose: func(f *fakeNM) { f.primary.SetMust(nmbus.Active, "Ip4Config", rootPath) },
		back: func(f *fakeNM) {
			f.exportIP6("2a02:aa7:4000:1::5")
			f.primary.SetMust(nmbus.Active, "Ip6Config", fakeIP6Path)
		},
	},
	"the IPv6 address goes": {
		lose: func(f *fakeNM) {
			f.exportIP6("2a02:aa7:4000:1::5")
			f.primary.SetMust(nmbus.Active, "Ip6Config", fakeIP6Path)
			f.setUnderlay()
			f.setUnderlay6("fe80::1")
		},
		back: func(f *fakeNM) { f.setUnderlay6("2a02:aa7:4000:1::6") },
	},
	"the address goes under a VPN that is primary": {
		lose: func(f *fakeNM) { f.carryOnVPN(); f.setUnderlay() },
		back: func(f *fakeNM) { f.setUnderlay("192.168.1.170") },
	},
}

func TestTheNetworkUnderATunnelIsFollowedByWhatNMSignals(t *testing.T) {
	for name, move := range underlayMoves {
		t.Run(name, func(t *testing.T) {
			f := startFakeNM(t)
			n := nm{conn: f.client()}
			changes, stop, err := n.followUnderlay(t.Context())
			must(t, err)
			defer func() { must(t, stop()) }()
			if !n.networkUsable(t.Context()) {
				t.Fatal("the fake's network is not usable to begin with")
			}
			move.lose(f)
			waitUnderlay(t, n, changes, false)
			move.back(f)
			waitUnderlay(t, n, changes, true)
		})
	}
}

// waitUnderlay reads the network after each tick, as the watch does,
// until it reads usable.
func waitUnderlay(t *testing.T, n nm, changes <-chan struct{}, usable bool) {
	t.Helper()
	for {
		waittest.For(t, changes, "a tick for the network changing")
		if n.networkUsable(t.Context()) == usable {
			return
		}
	}
}

func TestNMLeavingTheBusTicksTheUnderlay(t *testing.T) {
	f := startFakeNM(t)
	changes, stop, err := nm{conn: f.client()}.followUnderlay(t.Context())
	must(t, err)
	defer func() { must(t, stop()) }()
	f.stop()
	waittest.For(t, changes, "a tick for NM leaving")
	f.startAgain()
	waittest.For(t, changes, "a tick for NM coming back")
}

func TestWhatNeverMovesTheUnderlayDoesNotTick(t *testing.T) {
	f := startFakeNM(t)
	changes, stop, err := nm{conn: f.client()}.followUnderlay(t.Context())
	must(t, err)
	defer func() { must(t, stop()) }()
	f.setConnectivity(ConnectivityPortal)
	f.startActive("home", ActiveActivated)
	f.wifi.deviceState(DeviceActivated, DeviceReasonNone)
	select {
	case <-changes:
		t.Error("a tick for a change that is not the network's")
	case <-time.After(quietWindow):
	}
}

// On the bus: nothing is asked of NM and nothing of the underlay is
// matched while no tunnel is up, and a steady tunnel asks nothing.
func TestAServiceAsksNMNothingWhileItsTunnelIsSteady(t *testing.T) {
	var calls atomic.Int32
	fx := startService(t, withProfiles(gpConnection("work")), dbus.WithOutgoingInterceptor(func(msg *dbus.Message) {
		if msg.Type == dbus.TypeMethodCall {
			calls.Add(1)
		}
	}))
	quiet := func(when string) {
		t.Helper()
		before := calls.Load()
		time.Sleep(quietWindow)
		if n := calls.Load() - before; n != 0 {
			t.Errorf("%s: %d calls", when, n)
		}
	}
	followed := func() bool {
		return slices.ContainsFunc(dbustest.MatchRules(t, fx.conn), func(rule string) bool { return strings.Contains(rule, string(ipFamilies[0].configs)) })
	}
	quiet("no tunnel")
	if followed() {
		t.Error("the underlay is followed with no tunnel up")
	}
	up := fx.nm.startActive("work", ActiveActivated)
	waittest.Until(t, followed, "the underlay to be followed")
	time.Sleep(quietWindow)
	quiet("a steady tunnel")
	fx.nm.setActiveState(up, ActiveDeactivated, ReasonUserDisconnected)
	fx.nm.dropActive(up)
	waittest.Until(t, func() bool { return !followed() }, "the underlay to be let go of")
}

func TestAStalledTunnelSettlesByNMsStateAndTheTurnOff(t *testing.T) {
	for _, tc := range []struct {
		state     ActiveState
		running   bool
		turnedOff bool
		want      afterStall
	}{
		{ActiveActivated, true, false, stallUp},
		{ActiveActivating, true, false, stallUp},
		{ActiveUnknown, false, false, stallRestore},
		{ActiveDeactivated, true, false, stallRestore},
		{ActiveUnknown, false, true, stallStayDown},
		{ActiveActivated, true, true, stallStayDown},
	} {
		if got := settleStall(tc.state, tc.running, tc.turnedOff); got != tc.want {
			t.Errorf("settleStall(%v, running %v, off %v) = %v, want %v", tc.state, tc.running, tc.turnedOff, got, tc.want)
		}
	}
}

func TestAnyIPv4AddressCarriesATunnelButALinkLocalIPv6OneDoesNot(t *testing.T) {
	ip4, ip6 := ipFamilies[0], ipFamilies[1]
	for _, tc := range []struct {
		address string
		family  ipFamily
		want    bool
	}{
		{"192.168.1.166", ip4, true},
		{"2a02:aa7:4000:1::5", ip6, true},
		{"fe80::1c2b:3cff:fe4d:5e6f", ip6, false},
		{"FE80::1", ip6, false},
		{"", ip4, false},
		{"", ip6, false},
	} {
		if got := tc.family.routable(tc.address); got != tc.want {
			t.Errorf("%s routable(%q) = %v, want %v", tc.family.property, tc.address, got, tc.want)
		}
	}
}

// stallWork connects the "work" tunnel, then takes the address from the
// network under it and waits for the row to show it.
func stallWork(t *testing.T, fx *serviceFixture) dbus.ObjectPath {
	t.Helper()
	up := fx.nm.startActive("work", ActiveActivated)
	fx.waitRow(t, "work", "connected", func(r VPN) bool { return r.State == VPNConnected })
	time.Sleep(quietWindow)
	if row := fx.row(t, "work"); row.State != VPNConnected {
		t.Fatalf("with an address the row is %+v, want connected", row)
	}
	fx.nm.setUnderlay()
	fx.waitRow(t, "work", "reconnecting while the network is gone", func(r VPN) bool {
		return r.State == VPNConnecting && r.Detail == waitingDetail
	})
	return up
}

func TestATunnelOverALostNetworkIsReconnectingUntilTheAddressIsBack(t *testing.T) {
	fx := startService(t, withProfiles(gpConnection("work")))
	stallWork(t, fx)
	if got := fx.svc.VPN.Aggregate(); got != VPNConnecting {
		t.Errorf("aggregate = %v, want connecting", got)
	}
	fx.nm.setUnderlay("192.168.1.170")
	fx.waitRow(t, "work", "connected again", func(r VPN) bool { return r.State == VPNConnected && r.Detail == "" })
	if got := fx.activations(); len(got) != 0 {
		t.Errorf("activations = %v: NM still ran the tunnel, nothing to restore", got)
	}
}

func TestATunnelThatDroppedWhileTheNetworkWasGoneIsRestored(t *testing.T) {
	fx := startService(t, withProfiles(gpConnection("work")))
	fx.signIn.onAuthenticate(func(context.Context, openconnect.Request, secrets.Prompter) (map[string]string, error) {
		return map[string]string{"cookie": "c"}, nil
	})
	up := stallWork(t, fx)
	fx.nm.dropActive(up)
	time.Sleep(quietWindow)
	if row := fx.row(t, "work"); row.State != VPNConnecting {
		t.Errorf("dropped while stalled: row %+v, want still reconnecting", row)
	}
	fx.nm.setUnderlay("192.168.1.170")
	waittest.Until(t, func() bool { return len(fx.activations()) == 1 }, "the restore")
	if got := fx.activations(); !slices.Equal(got, []dbus.ObjectPath{settingPath(1)}) {
		t.Errorf("activations = %v, want the dropped tunnel", got)
	}
}

func TestATunnelTurnedOffWhileTheNetworkIsGoneIsDisconnectedAtOnce(t *testing.T) {
	for _, tc := range []struct {
		name    string
		turnOff func(t *testing.T, fx *serviceFixture, up dbus.ObjectPath)
	}{
		{"from its row", func(t *testing.T, fx *serviceFixture, _ dbus.ObjectPath) {
			must(t, fx.svc.VPN.Disconnect(t.Context(), "work"))
		}},
		{"from another NetworkManager client", func(_ *testing.T, fx *serviceFixture, up dbus.ObjectPath) {
			fx.nm.setActiveState(up, ActiveDeactivated, ReasonUserDisconnected)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := startService(t, withProfiles(gpConnection("work")))
			up := stallWork(t, fx)
			tc.turnOff(t, fx, up)
			off := func(r VPN) bool { return r.State == VPNDisconnected && r.Detail == "" }
			fx.waitRow(t, "work", "disconnected while the network is gone", off)
			time.Sleep(quietWindow)
			if row := fx.row(t, "work"); !off(row) {
				t.Errorf("row %+v, want it to stay disconnected while the network is gone", row)
			}
			if fx.svc.VPN.anyUpOrStalled() {
				t.Error("a tunnel turned off still counts as riding the network")
			}
		})
	}
}

func TestATunnelTurnedOffWhileTheNetworkWasGoneStaysOff(t *testing.T) {
	fx := startService(t, withProfiles(gpConnection("work")))
	stallWork(t, fx)
	must(t, fx.svc.VPN.Disconnect(t.Context(), "work"))
	fx.nm.setUnderlay("192.168.1.170")
	fx.waitRow(t, "work", "off", func(r VPN) bool { return r.State == VPNDisconnected && r.Detail == "" })
	time.Sleep(quietWindow)
	if got := fx.activations(); len(got) != 0 {
		t.Errorf("activations = %v: a tunnel turned off stays off", got)
	}
}

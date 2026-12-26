package network

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// This file watches the network a tunnel rides on.
//
// NetworkManager keeps a VPN activated for as long as its plugin process
// runs, and openconnect keeps running while it retries a gateway it
// cannot reach. So when the network under the tunnel loses its address
// - wifi roaming to another access point restarts DHCP, and a slow
// router can leave the machine without a lease for minutes - NM, and
// with it the row, still says connected while nothing gets through.
// NM's own state does not move either: the wifi device stays activated
// through a DHCP restart, and the connectivity check runs minutes apart.
//
// So while a tunnel is up, the network under it is followed: does the
// connection carrying the traffic still hold an address? Every property
// that says so (followUnderlay) is one NM announces, so the network is
// read when a tunnel comes up and when NM says one of them changed, and
// not in between. Once it has been without an address for the grace,
// the tunnels that were up show as reconnecting, with the reason. When
// the address is back, a tunnel NM still runs shows connected again
// (openconnect reconnects on its own within its window), and one that
// dropped meanwhile is restored the way a suspend restores it. One
// turned off meanwhile shows disconnected at once and stays off.

// waitingDetail is a stalled tunnel's caption.
const waitingDetail = "Waiting for the network"

// afterStall is what becomes of a stalled tunnel once the network is
// back.
type afterStall int

const (
	// stallUp: NM still runs it; it is connected again (or getting
	// there).
	stallUp afterStall = iota
	// stallRestore: it dropped while the network was gone; bring it
	// back.
	stallRestore
	// stallStayDown: someone turned it off meanwhile; it stays off.
	stallStayDown
)

// settleStall decides a stalled tunnel's fate from NM's state for it
// now (running false when NM no longer runs it) and whether someone
// turned it off.
func settleStall(state ActiveState, running, turnedOff bool) afterStall {
	if turnedOff {
		return stallStayDown
	}
	if running && (state == ActiveActivated || state == ActiveActivating) {
		return stallUp
	}
	return stallRestore
}

// ipFamily is one address family of an active connection: the property
// naming its IP config, the interface and namespace of the configs, and
// whether an address off its AddressData can carry a tunnel.
type ipFamily struct {
	property, iface string
	configs         dbus.ObjectPath
	routable        func(address string) bool
}

// ipFamilies are IPv4, where any address carries a tunnel, and IPv6,
// where one beyond the link does.
var ipFamilies = [...]ipFamily{
	{property: "Ip4Config", iface: nmbus.IP4Config, configs: networkmanager.Path + "/IP4Config", routable: func(address string) bool { return address != "" }},
	{property: "Ip6Config", iface: nmbus.IP6Config, configs: networkmanager.Path + "/IP6Config", routable: func(address string) bool {
		return address != "" && !strings.HasPrefix(strings.ToLower(address), "fe80")
	}},
}

// underlay is the network tunnels ride on.
type underlay interface {
	// networkUsable reads whether it can carry a tunnel now.
	networkUsable(ctx context.Context) bool
	// followUnderlay ticks when what networkUsable reads has changed,
	// until ctx ends or stop is called.
	followUnderlay(ctx context.Context) (changes <-chan struct{}, stop func() error, err error)
}

// tunnels are what rides the underlay.
type tunnels interface {
	anyUpOrStalled() bool
	stall()
	recover(ctx context.Context)
}

// underlayWatch tells the tunnels when the network under them is lost
// and when it is back.
type underlayWatch struct {
	network underlay
	tunnels tunnels
	// grace is how long the network may be without an address before it
	// is lost: a DHCP renewal swapping its lease loses nothing.
	grace time.Duration
}

// run follows the network whenever a tunnel rides it, until ctx ends or
// rows, which ticks when a tunnel's state changes, closes.
func (w *underlayWatch) run(ctx context.Context, rows <-chan struct{}) {
	for {
		if w.tunnels.anyUpOrStalled() {
			if err := w.ride(ctx, rows); err != nil {
				log.Printf("network: the network under the VPN: %v", err)
			}
		}
		if _, open := <-rows; !open {
			return
		}
	}
}

// footing is what the tunnels have under them.
type footing int

const (
	// footingHeld: a usable network.
	footingHeld footing = iota
	// footingMissing: none, for less than the grace.
	footingMissing
	// footingOverdue: none when last read, and the grace is over.
	footingOverdue
	// footingLost: none, and the tunnels were told.
	footingLost
)

// ride follows the network until no tunnel rides it.
func (w *underlayWatch) ride(ctx context.Context, rows <-chan struct{}) (err error) {
	changes, stop, err := w.network.followUnderlay(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stop()) }()
	grace := time.NewTimer(w.grace)
	grace.Stop()
	defer grace.Stop()
	at := w.settle(ctx, footingHeld, grace)
	for w.tunnels.anyUpOrStalled() {
		select {
		case _, open := <-rows:
			if !open {
				return nil
			}
			if at == footingLost {
				w.tunnels.stall()
			}
		case _, open := <-changes:
			if !open {
				return nil
			}
			at = w.settle(ctx, at, grace)
		case <-grace.C:
			at = w.settle(ctx, footingOverdue, grace)
		}
	}
	return nil
}

// settle reads the network, arms the grace when it has just gone, and
// tells the tunnels once it is lost and once it is back.
func (w *underlayWatch) settle(ctx context.Context, at footing, grace *time.Timer) footing {
	if w.network.networkUsable(ctx) {
		grace.Stop()
		if at == footingLost {
			log.Printf("network: the network under the VPN is back")
			w.tunnels.recover(ctx)
		}
		return footingHeld
	}
	//exhaustive:enforce
	switch at {
	case footingHeld:
		grace.Reset(w.grace)
		return footingMissing
	case footingOverdue:
		log.Printf("network: the network under the VPN lost its address; showing the VPN as reconnecting")
		w.tunnels.stall()
		return footingLost
	case footingMissing, footingLost:
	}
	return at
}

// anyUpOrStalled reports whether a tunnel rides the network now.
func (s *VPNService) anyUpOrStalled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.entries {
		if e.state.IsConnected() || e.stalled {
			return true
		}
	}
	return false
}

// stall shows every tunnel that is up as reconnecting. Said again
// whenever a row changes while the network stays gone: NM's own
// transitions may have set a tunnel connected since, from a state that
// is no longer true. A tunnel turned off waits for nothing: it shows
// disconnected.
func (s *VPNService) stall() {
	changed := false
	s.mu.Lock()
	for _, e := range s.entries {
		if e.turnedOff {
			if e.stalled {
				e.settle(VPNDisconnected)
				changed = true
			}
			continue
		}
		shown := e.stalled && e.state == VPNConnecting && e.detail == waitingDetail
		if shown || !e.state.IsConnected() && !e.stalled {
			continue
		}
		e.stalled, e.state, e.detail = true, VPNConnecting, waitingDetail
		changed = true
	}
	s.mu.Unlock()
	if changed {
		feed.Notify(&s.changes)
	}
}

// settle ends e's stall at state.
func (e *vpnEntry) settle(state VPNState) { e.stalled, e.state, e.detail = false, state, "" }

// recover settles every stalled tunnel once the network is back:
// connected again when NM still runs it, restored when it dropped, left
// off when turned off.
func (s *VPNService) recover(ctx context.Context) {
	running := map[string]ActiveState{}
	if active, err := s.nm.activeStates(ctx); err == nil {
		for uuid, conn := range active {
			running[uuid] = conn.state
		}
	}
	var owed []string
	s.mu.Lock()
	for _, e := range s.entries {
		if !e.stalled {
			continue
		}
		state, ok := running[e.uuid]
		switch settleStall(state, ok, e.turnedOff) {
		case stallUp:
			e.settle(vpnStateOf(state))
		case stallRestore:
			e.settle(VPNDisconnected)
			owed = append(owed, e.uuid)
		case stallStayDown:
			e.settle(VPNDisconnected)
		}
	}
	s.mu.Unlock()
	feed.Notify(&s.changes)
	if len(owed) > 0 {
		s.startRestore(ctx, owed, 0)
	}
}

// followUnderlay ticks when a property networkUsable reads changes, and
// when NM leaves the bus or comes back to it.
func (n nm) followUnderlay(ctx context.Context) (<-chan struct{}, func() error, error) {
	return dbusx.Ticks(ctx, n.conn, dbusx.FromOwner(networkmanager.BusName), "network: the network under the VPN", underlayRoutes)
}

func underlayRoutes(tick func()) []dbusx.Route {
	onChange := func(names ...string) func(dbus.ObjectPath, dbusx.ChangedProperties, dbus.Sequence) error {
		return func(_ dbus.ObjectPath, props dbusx.ChangedProperties, _ dbus.Sequence) error {
			if slices.ContainsFunc(names, func(name string) bool { _, changed := props.Changed[name]; return changed }) {
				tick()
			}
			return nil
		}
	}
	active := []string{propVPN, propSpecificObject}
	routes := make([]dbusx.Route, 0, len(ipFamilies)+3)
	for _, f := range ipFamilies {
		active = append(active, f.property)
		routes = append(routes, dbusx.OnUnder(dbusx.PropertiesChanged, f.configs, onChange(propAddressData)).WithArg0(f.iface))
	}
	primary := onChange(propPrimaryConnection)
	return append(routes,
		dbusx.OnUnder(dbusx.PropertiesChanged, activeConnectionsPath, onChange(active...)).WithArg0(nmbus.Active),
		dbusx.On(dbusx.PropertiesChanged, networkmanager.Path, func(props dbusx.ChangedProperties, sent dbus.Sequence) error {
			return primary(networkmanager.Path, props, sent)
		}).WithArg0(networkmanager.Interface),
		dbusx.OnOwnerChange(networkmanager.BusName, func(string, string, dbus.Sequence) error {
			tick()
			return nil
		}),
	)
}

// networkUsable reports whether the connection carrying the traffic
// holds an address a tunnel can ride: the primary connection, or - when
// a VPN carries the default route itself - the connection under it.
// When NM cannot be asked the network counts as usable: a tunnel is
// never shown stalled on a guess.
func (n nm) networkUsable(ctx context.Context) bool {
	var active dbus.ObjectPath
	if err := n.prop(ctx, networkmanager.Path, networkmanager.Interface, propPrimaryConnection, &active); err != nil {
		return true
	}
	if active == rootPath {
		return false
	}
	var vpn bool
	if err := n.prop(ctx, active, nmbus.Active, propVPN, &vpn); err != nil {
		return true
	}
	if vpn {
		var base dbus.ObjectPath
		if err := n.prop(ctx, active, nmbus.Active, propSpecificObject, &base); err != nil || base == rootPath {
			return true
		}
		active = base
	}
	for _, f := range ipFamilies {
		if routable, err := n.configRoutable(ctx, active, f); err != nil || routable {
			return true
		}
	}
	return false
}

// configRoutable reports whether the active connection's IP config of
// one family holds a routable address.
func (n nm) configRoutable(ctx context.Context, active dbus.ObjectPath, f ipFamily) (bool, error) {
	var path dbus.ObjectPath
	if err := n.read(ctx, active, nmbus.Active, into(f.property, &path)); err != nil {
		return false, unlessGone(err)
	}
	config, err := n.ipConfig(ctx, path, f.iface)
	return slices.ContainsFunc(config.addresses, f.routable), err
}

package network

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	"github.com/stubbedev/lys/desktop/service/network/openconnect"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/prop"
	"github.com/stubbedev/lys/lib/waittest"
)

// fakeNM is a NetworkManager on a private bus: the settings tree,
// active connections with their StateChanged signal, the manager's
// properties, the agent manager, and one wifi device. It is the only
// NM the tests talk to; the real system bus is never touched.
type fakeNM struct {
	t    *testing.T
	bus  *dbustest.Bus
	conn *dbus.Conn

	mu             sync.Mutex
	unmanagedRadio bool
	registrations  []registration
	// onRegister, when set, runs as an agent registers, before NM answers.
	onRegister func()
	// onUnregister, when set, runs as an agent withdraws, and is what NM
	// answers instead of withdrawing.
	onUnregister  func() *dbus.Error
	order         []dbus.ObjectPath
	profiles      map[dbus.ObjectPath]ConnectionDict
	active        map[dbus.ObjectPath]*fakeActive
	nextProfile   int
	nextActive    int
	activateErr   *dbus.Error
	deleteErr     map[dbus.ObjectPath]*dbus.Error
	settingsErr   map[dbus.ObjectPath]*dbus.Error
	specifics     []dbus.ObjectPath
	activations   []dbus.ObjectPath
	deactivations []dbus.ObjectPath
	added         []ConnectionDict
	addAndActive  []ConnectionDict
	started       int
	// stopping refuses new calls while stop waits out the ones in flight.
	stopping bool
	// devicesHeld, when set, holds every GetDevices until it closes;
	// devicesEntered hears each one arrive.
	devicesHeld    chan struct{}
	devicesEntered chan struct{}
	// held, when set, holds ActivateConnection after it is recorded and
	// before it answers, until the channel closes.
	held chan struct{}
	// gathered, when set, holds every GetSettings until gatherSettings'
	// count of them is in flight at once.
	gathered *gathering

	// calls is the method calls in flight, which emit on conn and so must
	// finish before it closes.
	calls sync.WaitGroup

	manager *prop.Properties
	primary *prop.Properties
	// underlay is the primary connection's IPv4 config, whose addresses
	// say whether the network under a tunnel is usable.
	underlay *prop.Properties
	// underlay6 is its IPv6 config, nil until exportIP6.
	underlay6 *prop.Properties
	wifi      *fakeWifi
	wired     bool
}

// The primary (non-VPN) connection the fake carries traffic on, and its
// IPv4 config.
const (
	fakePrimaryPath = dbus.ObjectPath("/org/freedesktop/NetworkManager/ActiveConnection/primary")
	fakeIP4Path     = dbus.ObjectPath("/org/freedesktop/NetworkManager/IP4Config/primary")
	fakeIP6Path     = dbus.ObjectPath("/org/freedesktop/NetworkManager/IP6Config/primary")
)

type registration struct {
	sender string
	id     string
	caps   uint32
}

type fakeActive struct {
	uuid  string
	props *prop.Properties
}

// startFakeNM brings up a bus with a fake NM owning its name.
func startFakeNM(t *testing.T) *fakeNM {
	t.Helper()
	bus := dbustest.Start(t)
	f := &fakeNM{
		t:        t,
		bus:      bus,
		profiles: make(map[dbus.ObjectPath]ConnectionDict),
		active:   make(map[dbus.ObjectPath]*fakeActive),
	}
	f.own()
	return f
}

// errStopping is what a call that reaches NM as it exits gets.
var errStopping = dbus.NewError(dbusx.NameNoReply, []any{"NetworkManager is stopping"})

// serve admits a method call that emits on the connection, counting it
// in flight until done; a stopping NM refuses it.
func (f *fakeNM) serve() (done func(), refused *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopping {
		return nil, errStopping
	}
	f.calls.Add(1)
	return f.calls.Done, nil
}

// own connects a fresh peer that exports NM and takes its name: the
// start of the fake, and of a restarted one.
func (f *fakeNM) own() {
	f.t.Helper()
	f.mu.Lock()
	f.stopping = false
	f.mu.Unlock()
	f.conn = f.bus.Conn(f.t)
	f.t.Cleanup(f.stop)
	must(f.t, f.conn.Export(fakeManager{f}, networkmanager.Path, networkmanager.Interface))
	must(f.t, f.conn.Export(fakeSettings{f}, nmbus.SettingsPath, nmbus.Settings))
	must(f.t, f.conn.Export(fakeAgentManager{f}, nmbus.AgentManagerPath, nmbus.AgentManager))
	f.mu.Lock()
	paths := slices.Clone(f.order)
	f.mu.Unlock()
	for _, path := range paths {
		must(f.t, f.conn.Export(fakeConnection{f: f, path: path}, path, nmbus.Connection))
	}
	props, err := prop.Export(f.conn, networkmanager.Path, prop.Map{networkmanager.Interface: {
		"ActiveConnections":     {Value: []dbus.ObjectPath{}, Emit: prop.EmitTrue},
		"State":                 {Value: uint32(networkmanager.StateConnectedGlobal), Emit: prop.EmitTrue},
		"WirelessEnabled":       {Value: true, Writable: true, Emit: prop.EmitTrue},
		"Connectivity":          {Value: uint32(ConnectivityFull), Emit: prop.EmitTrue},
		"PrimaryConnectionType": {Value: "", Emit: prop.EmitTrue},
		propPrimaryConnection:   {Value: fakePrimaryPath, Emit: prop.EmitTrue},
	}})
	must(f.t, err)
	f.manager = props
	f.primary, err = prop.Export(f.conn, fakePrimaryPath, prop.Map{nmbus.Active: {
		"Connection":       {Value: rootPath, Emit: prop.EmitTrue},
		propVPN:            {Value: false, Emit: prop.EmitTrue},
		"Ip4Config":        {Value: fakeIP4Path, Emit: prop.EmitTrue},
		"Ip6Config":        {Value: rootPath, Emit: prop.EmitTrue},
		"Uuid":             {Value: "primary", Emit: prop.EmitTrue},
		"State":            {Value: uint32(ActiveActivated), Emit: prop.EmitTrue},
		propSpecificObject: {Value: rootPath, Emit: prop.EmitTrue},
	}})
	must(f.t, err)
	f.underlay, err = prop.Export(f.conn, fakeIP4Path, prop.Map{nmbus.IP4Config: {
		propAddressData: {Value: addressData("192.168.1.166"), Emit: prop.EmitTrue},
	}})
	must(f.t, err)
	f.exportWifi()
	reply, err := f.conn.RequestName(networkmanager.BusName, dbus.NameFlagDoNotQueue)
	must(f.t, err)
	if reply != dbus.RequestNameReplyPrimaryOwner {
		f.t.Fatalf("fake NM: name reply %v", reply)
	}
}

// stop takes NM off the bus, as a restart's first half does: it refuses
// new calls, waits out the ones in flight, and only then closes the
// connection they emit on. A stopped NM stops again as a no-op, so the
// test's cleanup stops whichever one is up.
func (f *fakeNM) stop() {
	f.t.Helper()
	f.mu.Lock()
	f.stopping = true
	f.mu.Unlock()
	f.calls.Wait()
	f.mu.Lock()
	f.active = make(map[dbus.ObjectPath]*fakeActive)
	f.registrations = nil
	f.mu.Unlock()
	must(f.t, f.conn.Close())
}

// restart is NM stopping and starting again.
func (f *fakeNM) restart() {
	f.t.Helper()
	f.stop()
	f.startAgain()
}

// startAgain is a stopped NM's next process: it loads the same profiles
// but numbers their objects afresh, in the order it reads them, and
// announces none of them, since nobody could have watched it before it
// took its name.
func (f *fakeNM) startAgain() {
	f.t.Helper()
	f.mu.Lock()
	order := make([]dbus.ObjectPath, 0, len(f.order))
	profiles := make(map[dbus.ObjectPath]ConnectionDict, len(f.profiles))
	for _, old := range slices.Backward(f.order) {
		path := settingPath(len(order) + 1)
		order = append(order, path)
		profiles[path] = f.profiles[old]
	}
	f.order, f.profiles, f.nextProfile = order, profiles, len(order)
	f.mu.Unlock()
	f.own()
}

// pathOf is the object NM holds the profile with uuid at now.
func (f *fakeNM) pathOf(uuid string) dbus.ObjectPath {
	f.t.Helper()
	f.mu.Lock()
	order := slices.Clone(f.order)
	f.mu.Unlock()
	for _, path := range order {
		if f.uuidOf(path) == uuid {
			return path
		}
	}
	f.t.Fatalf("fake NM holds no profile %s", uuid)
	return ""
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// client is a peer the service under test runs on.
func (f *fakeNM) client(opts ...dbus.ConnOption) *dbus.Conn { return f.bus.Conn(f.t, opts...) }

// addProfile saves a connection directly, as another NM client would.
func (f *fakeNM) addProfile(dict ConnectionDict) dbus.ObjectPath {
	f.mu.Lock()
	f.nextProfile++
	path := dbus.ObjectPath(fmt.Sprintf("%s/%d", nmbus.SettingsPath, f.nextProfile))
	f.profiles[path] = dict
	f.order = append(f.order, path)
	f.mu.Unlock()
	must(f.t, f.conn.Export(fakeConnection{f: f, path: path}, path, nmbus.Connection))
	must(f.t, f.conn.Emit(nmbus.SettingsPath, nmbus.Settings+".NewConnection", path))
	return path
}

// removeProfile deletes a connection and announces it.
func (f *fakeNM) removeProfile(path dbus.ObjectPath) {
	f.forget(path)
	_ = f.conn.Export(nil, path, nmbus.Connection)
	must(f.t, f.conn.Emit(nmbus.SettingsPath, nmbus.Settings+".ConnectionRemoved", path))
}

// forget deletes a profile without a word, as its file going while NM
// is not running does.
func (f *fakeNM) forget(path dbus.ObjectPath) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.profiles, path)
	f.order = slices.DeleteFunc(f.order, func(p dbus.ObjectPath) bool { return p == path })
}

func (f *fakeNM) profile(path dbus.ObjectPath) (ConnectionDict, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.profiles[path]
	return d, ok
}

func (f *fakeNM) uuidOf(path dbus.ObjectPath) string {
	d, _ := f.profile(path)
	return dictReader(d).str("connection", "uuid")
}

// startActive creates an active connection for a profile uuid in the
// given state and lists it.
func (f *fakeNM) startActive(uuid string, state ActiveState) dbus.ObjectPath {
	f.mu.Lock()
	f.nextActive++
	path := dbus.ObjectPath(fmt.Sprintf("/org/freedesktop/NetworkManager/ActiveConnection/%d", f.nextActive))
	f.mu.Unlock()
	props, err := prop.Export(f.conn, path, prop.Map{nmbus.Active: {
		"Uuid":  {Value: uuid, Emit: prop.EmitTrue},
		"State": {Value: uint32(state), Emit: prop.EmitTrue},
	}})
	must(f.t, err)
	f.mu.Lock()
	f.active[path] = &fakeActive{uuid: uuid, props: props}
	f.mu.Unlock()
	f.publishActive()
	return path
}

// setActiveState moves an active connection and signals it the way NM
// does, StateChanged(state, reason).
func (f *fakeNM) setActiveState(path dbus.ObjectPath, state ActiveState, reason ActiveReason) {
	f.mu.Lock()
	a := f.active[path]
	f.mu.Unlock()
	if a == nil {
		f.t.Fatalf("no active connection %s", path)
	}
	a.props.SetMust(nmbus.Active, "State", uint32(state))
	must(f.t, f.conn.Emit(path, nmbus.Active+".StateChanged", uint32(state), uint32(reason)))
}

// moveActiveUnannounced sets an active connection's State without the
// StateChanged NM sends with it, then republishes the list: a sweep
// that reads the new state before the signal lands.
func (f *fakeNM) moveActiveUnannounced(path dbus.ObjectPath, state ActiveState) {
	f.mu.Lock()
	a := f.active[path]
	f.mu.Unlock()
	if a == nil {
		f.t.Fatalf("no active connection %s", path)
	}
	a.props.SetMust(nmbus.Active, "State", uint32(state))
	f.publishActive()
}

// hideActiveState re-exports an active connection with its Uuid but no
// State, then republishes the list: a sweep that lists the object and
// reads its profile, and then cannot read its state, the way an object
// NM takes away mid-sweep reads.
func (f *fakeNM) hideActiveState(path dbus.ObjectPath) {
	f.mu.Lock()
	a := f.active[path]
	f.mu.Unlock()
	if a == nil {
		f.t.Fatalf("no active connection %s", path)
	}
	props, err := prop.Export(f.conn, path, prop.Map{nmbus.Active: {
		"Uuid": {Value: a.uuid, Emit: prop.EmitTrue},
	}})
	must(f.t, err)
	f.mu.Lock()
	a.props = props
	f.mu.Unlock()
	f.publishActive()
}

// dropActive tears an active connection down and unlists it.
func (f *fakeNM) dropActive(path dbus.ObjectPath) {
	f.mu.Lock()
	delete(f.active, path)
	f.mu.Unlock()
	f.publishActive()
}

func (f *fakeNM) publishActive() {
	f.mu.Lock()
	paths := make([]dbus.ObjectPath, 0, len(f.active))
	for path := range f.active {
		paths = append(paths, path)
	}
	f.mu.Unlock()
	slices.Sort(paths)
	f.manager.SetMust(networkmanager.Interface, "ActiveConnections", paths)
}

func (f *fakeNM) setState(state networkmanager.State) {
	f.manager.SetMust(networkmanager.Interface, "State", uint32(state))
}

// setConnectivity moves NM's Connectivity and signals it.
func (f *fakeNM) setConnectivity(c Connectivity) {
	f.manager.SetMust(networkmanager.Interface, "Connectivity", uint32(c))
}

// setUnderlay sets the primary connection's IPv4 addresses: none is a
// network that lost its lease.
func (f *fakeNM) setUnderlay(addresses ...string) {
	f.underlay.SetMust(nmbus.IP4Config, propAddressData, addressData(addresses...))
}

// addressData is NM's AddressData for addresses.
func addressData(addresses ...string) []map[string]dbus.Variant {
	data := make([]map[string]dbus.Variant, 0, len(addresses))
	for _, a := range addresses {
		data = append(data, map[string]dbus.Variant{"address": dbus.MakeVariant(a), "prefix": dbus.MakeVariant(uint32(24))})
	}
	return data
}

// setPrimary sets the primary connection's NM type ("" for none).
func (f *fakeNM) setPrimary(nmType string) {
	f.manager.SetMust(networkmanager.Interface, "PrimaryConnectionType", nmType)
}

// setPrimaryProfile makes the saved profile at path the primary
// connection's, rootPath leaving it without one.
func (f *fakeNM) setPrimaryProfile(path dbus.ObjectPath) {
	f.primary.SetMust(nmbus.Active, "Connection", path)
}

// setPrimaryConnection moves the traffic to the active connection at
// path, rootPath for none.
func (f *fakeNM) setPrimaryConnection(path dbus.ObjectPath) {
	f.manager.SetMust(networkmanager.Interface, propPrimaryConnection, path)
}

// exportIP6 puts the primary connection's IPv6 config on the bus.
func (f *fakeNM) exportIP6(addresses ...string) {
	var err error
	f.underlay6, err = prop.Export(f.conn, fakeIP6Path, prop.Map{nmbus.IP6Config: {
		propAddressData: {Value: addressData(addresses...), Emit: prop.EmitTrue},
	}})
	must(f.t, err)
}

func (f *fakeNM) setUnderlay6(addresses ...string) {
	f.underlay6.SetMust(nmbus.IP6Config, propAddressData, addressData(addresses...))
}

// carryOnVPN makes a VPN over the primary connection carry the traffic.
func (f *fakeNM) carryOnVPN() {
	const path = activeConnectionsPath + "/vpn"
	_, err := prop.Export(f.conn, path, prop.Map{nmbus.Active: {
		propVPN:            {Value: true, Emit: prop.EmitTrue},
		propSpecificObject: {Value: fakePrimaryPath, Emit: prop.EmitTrue},
	}})
	must(f.t, err)
	f.setPrimaryConnection(path)
}

// registered waits for an agent registration.
func (f *fakeNM) registered(t *testing.T) registration {
	t.Helper()
	var got registration
	waittest.Until(t, func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		if len(f.registrations) == 0 {
			return false
		}
		got = f.registrations[len(f.registrations)-1]
		return true
	}, "an agent registration")
	return got
}

// getSecrets calls the registered agent the way NM does.
func (f *fakeNM) getSecrets(ctx context.Context, agent string, conn ConnectionDict, path dbus.ObjectPath, setting string, hints []string, flags uint32) (ConnectionDict, error) {
	var reply ConnectionDict
	err := f.conn.Object(agent, AgentPath).CallWithContext(ctx, agentIface+".GetSecrets", 0, conn, path, setting, hints, flags).Store(&reply)
	return reply, err
}

// addedAndActivated waits for the one AddAndActivateConnection.
func (f *fakeNM) addedAndActivated(t *testing.T) {
	t.Helper()
	waittest.Until(t, func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return len(f.addAndActive) == 1 && f.started == 1
	}, "the activation")
}

func (f *fakeNM) cancelSecrets(agent string, path dbus.ObjectPath, setting string) {
	must(f.t, f.conn.Object(agent, AgentPath).Call(agentIface+".CancelGetSecrets", 0, path, setting).Err)
}

// quietWindow is how long a test watches for something that must not
// happen.
const quietWindow = 150 * time.Millisecond

type fakeManager struct{ f *fakeNM }

func (m fakeManager) ActivateConnection(profile, _, specific dbus.ObjectPath) (dbus.ObjectPath, *dbus.Error) {
	done, refused := m.f.serve()
	if refused != nil {
		return "", refused
	}
	defer done()
	m.f.mu.Lock()
	m.f.specifics = append(m.f.specifics, specific)
	m.f.mu.Unlock()
	return m.f.activate(profile)
}

func (f *fakeNM) activate(profile dbus.ObjectPath) (dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	f.activations = append(f.activations, profile)
	refused := f.activateErr
	held := f.held
	f.mu.Unlock()
	if held != nil {
		<-held
	}
	if refused != nil {
		return "", refused
	}
	uuid := f.uuidOf(profile)
	if uuid == "" {
		return "", dbus.NewError("org.freedesktop.NetworkManager.UnknownConnection", []any{"no such connection"})
	}
	active := f.startActive(uuid, ActiveActivating)
	if f.wifi != nil {
		f.wifi.deviceState(DevicePrepare, DeviceReasonNone)
	}
	f.mu.Lock()
	f.started++
	f.mu.Unlock()
	return active, nil
}

func (m fakeManager) DeactivateConnection(active dbus.ObjectPath) *dbus.Error {
	f := m.f
	done, refused := f.serve()
	if refused != nil {
		return refused
	}
	defer done()
	f.mu.Lock()
	f.deactivations = append(f.deactivations, active)
	_, ok := f.active[active]
	f.mu.Unlock()
	if !ok {
		return dbus.NewError("org.freedesktop.NetworkManager.ConnectionNotActive", []any{"not active"})
	}
	f.setActiveState(active, ActiveDeactivated, ReasonUserDisconnected)
	f.dropActive(active)
	return nil
}

func (m fakeManager) GetDevices() ([]dbus.ObjectPath, *dbus.Error) {
	m.f.mu.Lock()
	held, entered := m.f.devicesHeld, m.f.devicesEntered
	m.f.mu.Unlock()
	if held != nil {
		entered <- struct{}{}
		<-held
	}
	var devices []dbus.ObjectPath
	m.f.mu.Lock()
	defer m.f.mu.Unlock()
	if m.f.unmanagedRadio {
		devices = append(devices, fakeAccessPointRadio)
	}
	if m.f.wifi != nil {
		devices = append(devices, fakeWifiPath)
	}
	if m.f.wired {
		devices = append(devices, fakeWiredPath)
	}
	return devices, nil
}

func (m fakeManager) AddAndActivateConnection(dict ConnectionDict, _, specific dbus.ObjectPath) (dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	f := m.f
	done, refused := f.serve()
	if refused != nil {
		return "", "", refused
	}
	defer done()
	f.mu.Lock()
	f.addAndActive = append(f.addAndActive, dict)
	f.specifics = append(f.specifics, specific)
	f.mu.Unlock()
	if _, ok := dict["connection"]["uuid"]; !ok {
		dict["connection"]["uuid"] = dbus.MakeVariant(fmt.Sprintf("generated-%d", time.Now().UnixNano()))
	}
	path := f.addProfile(dict)
	active, err := f.activate(path)
	return path, active, err
}

type fakeSettings struct{ f *fakeNM }

func (s fakeSettings) ListConnections() ([]dbus.ObjectPath, *dbus.Error) {
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	return slices.Clone(s.f.order), nil
}

func (s fakeSettings) AddConnection(dict ConnectionDict) (dbus.ObjectPath, *dbus.Error) {
	done, refused := s.f.serve()
	if refused != nil {
		return "", refused
	}
	defer done()
	s.f.mu.Lock()
	s.f.added = append(s.f.added, dict)
	s.f.mu.Unlock()
	return s.f.addProfile(dict), nil
}

type fakeConnection struct {
	f    *fakeNM
	path dbus.ObjectPath
}

func (c fakeConnection) GetSettings() (ConnectionDict, *dbus.Error) {
	c.f.mu.Lock()
	g, refusal := c.f.gathered, c.f.settingsErr[c.path]
	c.f.mu.Unlock()
	if g != nil {
		g.arrive()
	}
	if refusal != nil {
		return nil, refusal
	}
	d, ok := c.f.profile(c.path)
	if !ok {
		return nil, dbus.NewError("org.freedesktop.NetworkManager.Settings.InvalidConnection", []any{"gone"})
	}
	return d, nil
}

func (c fakeConnection) Update(dict ConnectionDict) *dbus.Error {
	done, refused := c.f.serve()
	if refused != nil {
		return refused
	}
	defer done()
	c.f.mu.Lock()
	c.f.profiles[c.path] = dict
	c.f.mu.Unlock()
	if err := c.f.conn.Emit(c.path, nmbus.Connection+".Updated"); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

func (c fakeConnection) Delete() *dbus.Error {
	done, refused := c.f.serve()
	if refused != nil {
		return refused
	}
	defer done()
	c.f.mu.Lock()
	refused = c.f.deleteErr[c.path]
	c.f.mu.Unlock()
	if refused != nil {
		return refused
	}
	c.f.removeProfile(c.path)
	return nil
}

type fakeAgentManager struct{ f *fakeNM }

func (a fakeAgentManager) RegisterWithCapabilities(sender dbus.Sender, id string, caps uint32) *dbus.Error {
	a.f.mu.Lock()
	a.f.registrations = append(a.f.registrations, registration{sender: string(sender), id: id, caps: caps})
	onRegister := a.f.onRegister
	a.f.mu.Unlock()
	if onRegister != nil {
		onRegister()
	}
	return nil
}

func (a fakeAgentManager) Unregister(sender dbus.Sender) *dbus.Error {
	a.f.mu.Lock()
	onUnregister := a.f.onUnregister
	a.f.mu.Unlock()
	if onUnregister != nil {
		return onUnregister()
	}
	a.f.mu.Lock()
	defer a.f.mu.Unlock()
	kept := slices.DeleteFunc(slices.Clone(a.f.registrations), func(r registration) bool { return r.sender == string(sender) })
	if len(kept) == len(a.f.registrations) {
		return dbus.NewError(errAgentNotRegistered, []any{"not registered"})
	}
	a.f.registrations = kept
	return nil
}

// Connection dictionaries as NM sends them.

// stringDict reads an a{ss} variant (vpn.data, vpn.secrets).
func stringDict(v dbus.Variant) map[string]string {
	m, _ := v.Value().(map[string]string)
	return m
}

func connectionSection(uuid, name, kind string) map[string]dbus.Variant {
	return map[string]dbus.Variant{
		"id":   dbus.MakeVariant(name),
		"uuid": dbus.MakeVariant(uuid),
		"type": dbus.MakeVariant(kind),
	}
}

func vpnConnection(uuid, name, service string, data map[string]string) ConnectionDict {
	vpn := map[string]dbus.Variant{"service-type": dbus.MakeVariant(service)}
	if data != nil {
		vpn["data"] = dbus.MakeVariant(data)
	}
	return ConnectionDict{"connection": connectionSection(uuid, name, "vpn"), "vpn": vpn}
}

func wifiConnection(uuid, name string, ssid []byte) ConnectionDict {
	return ConnectionDict{
		"connection": connectionSection(uuid, name, TypeWifi),
		TypeWifi:     {"ssid": dbus.MakeVariant(ssid)},
	}
}

func settingPath(i int) dbus.ObjectPath {
	return dbus.ObjectPath(fmt.Sprintf("%s/%d", nmbus.SettingsPath, i))
}

func TestStoppingNMLetsTheCallsInFlightFinishAndRefusesNewOnes(t *testing.T) {
	f := startFakeNM(t)
	profile := f.addProfile(vpnConnection("work", "Work", openconnect.ServiceType, nil))
	held := make(chan struct{})
	f.mu.Lock()
	f.held = held
	f.mu.Unlock()
	client := f.client()
	changes, _ := dbusxtest.Signals(t, client, 16, dbus.WithMatchObjectPath(networkmanager.Path), dbus.WithMatchMember("PropertiesChanged"))
	manager := client.Object(networkmanager.BusName, networkmanager.Path)
	activate := func() <-chan *dbus.Call {
		out := make(chan *dbus.Call, 1)
		go func() {
			out <- manager.Call(networkmanager.Interface+".ActivateConnection", 0, profile, rootPath, rootPath)
		}()
		return out
	}
	inFlight := activate()
	waittest.Until(t, func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return len(f.activations) == 1
	}, "the activation in flight")

	stopped := make(chan struct{})
	go func() {
		f.stop()
		close(stopped)
	}()
	waittest.Until(t, func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.stopping
	}, "NM to start stopping")
	late := <-activate()
	if dbusErr, ok := errors.AsType[dbus.Error](late.Err); !ok || dbusErr.Name != errStopping.Name {
		t.Errorf("a call to a stopping NM = %v, want %s", late.Err, errStopping.Name)
	}
	select {
	case <-stopped:
		t.Fatal("NM closed its connection under a call in flight")
	default:
	}

	close(held)
	<-inFlight
	<-stopped
	sig := waittest.For(t, changes, "the call in flight to announce its active connection before NM went")
	changed, _ := sig.Body[1].(map[string]dbus.Variant)
	if listed, _ := changed["ActiveConnections"].Value().([]dbus.ObjectPath); len(listed) != 1 {
		t.Errorf("the call in flight announced %v, want its one active connection", sig.Body)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.activations) != 1 {
		t.Errorf("activations = %v; the refused call must not activate", f.activations)
	}
}

// gathering holds calls until want of them are in flight together, or
// the test ends.
type gathering struct {
	mu      sync.Mutex
	want    int
	arrived int
	all     chan struct{}
	ended   <-chan struct{}
}

func newGathering(t *testing.T, want int) *gathering {
	ended := make(chan struct{})
	t.Cleanup(func() { close(ended) })
	return &gathering{want: want, all: make(chan struct{}), ended: ended}
}

func (g *gathering) arrive() {
	g.mu.Lock()
	g.arrived++
	if g.arrived == g.want {
		close(g.all)
	}
	g.mu.Unlock()
	select {
	case <-g.all:
	case <-g.ended:
	}
}

// refuseSettings has GetSettings refuse the profiles at the paths of refusals.
func (f *fakeNM) refuseSettings(refusals map[dbus.ObjectPath]*dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.settingsErr = refusals
}

// gatherSettings holds every GetSettings until n are in flight at once.
func (f *fakeNM) gatherSettings(n int) {
	g := newGathering(f.t, n)
	f.mu.Lock()
	f.gathered = g
	f.mu.Unlock()
}

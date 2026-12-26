package network

import (
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/prop"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestStrongestIsEachNamedNetworkOnce(t *testing.T) {
	got := Strongest([]AccessPoint{
		{SSID: []byte("home"), Strength: 40, Path: "/1"},
		{SSID: []byte("cafe"), Strength: 60, Path: "/2"},
		{Strength: 99, Path: "/3"},
		{SSID: []byte("home"), Strength: 80, Path: "/4"},
		{SSID: []byte("bar"), Strength: 60, Path: "/5"},
	})
	paths := make([]dbus.ObjectPath, len(got))
	for i, ap := range got {
		paths[i] = ap.Path
	}
	if want := []dbus.ObjectPath{"/4", "/5", "/2"}; !slices.Equal(paths, want) {
		t.Errorf("networks at %v, want %v", paths, want)
	}
}

func TestNetworksAreThoseInRangeAndThoseSaved(t *testing.T) {
	fx, w := wifiFixture(t, withProfiles(
		wifiConnection("home-uuid", "Home", []byte("home")),
		wifiConnection("away-uuid", "Away", []byte("away")),
	))
	home := fx.nm.wifi.addAP(fakeAP{ssid: "home", strength: 30, flags: nmbus.APPrivacy, rsn: nmbus.KeyMgmtPSK})
	fx.nm.wifi.addAP(fakeAP{ssid: "cafe", strength: 70})
	fx.nm.wifi.associate(home, "192.0.2.10")
	got, err := w.Networks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []WifiNetwork{
		{Name: "home", InRange: true, Security: SecurityWPA2, Strength: 30, Frequency: 2412, Connected: true, Saved: true},
		{Name: "cafe", InRange: true, Strength: 70, Frequency: 2412},
		{Name: "away", Saved: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("networks = %+v\nwant %+v", got, want)
	}
}

// gatheredAP is an access point whose properties are answered once those of
// every other one are asked for too.
type gatheredAP struct {
	g    *gathering
	ssid string
}

func (a gatheredAP) GetAll(string) (map[string]dbus.Variant, *dbus.Error) {
	a.g.arrive()
	return map[string]dbus.Variant{"Ssid": dbus.MakeVariant([]byte(a.ssid))}, nil
}

func TestTheAccessPointsAreAskedForAllAtOnce(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	names := []string{"home", "cafe", "bar"}
	g := newGathering(t, len(names))
	for _, name := range names {
		if err := fx.nm.conn.Export(gatheredAP{g, name}, fx.nm.wifi.addAP(fakeAP{ssid: name}), dbusx.PropertiesInterface); err != nil {
			t.Fatal(err)
		}
	}
	aps, err := w.AccessPoints(t.Context())
	if err != nil || len(aps) != len(names) {
		t.Fatalf("read %+v, %v", aps, err)
	}
	for i, ap := range aps {
		if ap.Name() != names[i] {
			t.Errorf("access point %d is %q, want %q as NetworkManager listed them", i, ap.Name(), names[i])
		}
	}
}

func TestTheNetworkInUseIsToldApartFromOneThatCannotBeRead(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	home := fx.nm.wifi.addAP(fakeAP{ssid: "home", strength: 30})
	const mistyped = dbus.ObjectPath("/mistyped")
	if _, err := prop.Export(fx.nm.conn, mistyped, prop.Map{nmbus.AccessPoint: {"Ssid": {Value: "home"}}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		active dbus.ObjectPath
		want   string
		fails  bool
	}{
		{"none", rootPath, "", false},
		{"one in range", home, "home", false},
		{"one taken away since", home + "0", "", false},
		{"one that cannot be understood", mistyped, "", true},
	} {
		fx.nm.wifi.props.SetMust(nmbus.Wireless, "ActiveAccessPoint", tc.active)
		got, err := w.ActiveSSID(t.Context())
		if got != tc.want || (err != nil) != tc.fails {
			t.Errorf("%s: %q, %v; want %q", tc.name, got, err, tc.want)
		}
		if _, err := w.Networks(t.Context()); (err != nil) != tc.fails {
			t.Errorf("%s: listing the networks: %v", tc.name, err)
		}
	}
}

func TestJoinTakesTheStrongestAccessPointOfTheName(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	fx.nm.wifi.addAP(fakeAP{ssid: "cafe", strength: 20})
	strongest := fx.nm.wifi.addAP(fakeAP{ssid: "cafe", strength: 90})
	done := make(chan error, 1)
	go func() { done <- w.Join(t.Context(), "cafe", "") }()
	fx.nm.addedAndActivated(t)
	fx.nm.wifi.deviceState(DeviceActivated, DeviceReasonNone)
	if err := waittest.For(t, done, "the join to finish"); err != nil {
		t.Fatal(err)
	}
	fx.nm.mu.Lock()
	defer fx.nm.mu.Unlock()
	if !slices.Equal(fx.nm.specifics, []dbus.ObjectPath{strongest}) {
		t.Errorf("joined by %v, want %v", fx.nm.specifics, strongest)
	}
}

func TestJoinRefusesWhatCannotComeUp(t *testing.T) {
	fx, w := wifiFixture(t, withProfiles(wifiConnection("away-uuid", "Away", []byte("away"))))
	fx.nm.wifi.addAP(fakeAP{ssid: "cafe", strength: 50})
	fx.nm.wifi.addAP(fakeAP{ssid: "locked", strength: 50, flags: nmbus.APPrivacy, rsn: nmbus.KeyMgmtPSK})
	fx.nm.wifi.addAP(fakeAP{ssid: "corp", strength: 50, flags: nmbus.APPrivacy, rsn: nmbus.KeyMgmt8021X})
	for _, tc := range []struct {
		name, password string
		want           error
	}{
		{"nowhere", "", ErrNotInRange},
		{"away", "changed", ErrNotInRange},
		{"cafe", "secret", ErrOpen},
		{"locked", "", ErrPasswordNeeded},
		{"corp", "", ErrEnterpriseSignIn},
	} {
		if err := w.Join(t.Context(), tc.name, tc.password); !errors.Is(err, tc.want) {
			t.Errorf("joining %q with %q = %v, want %v", tc.name, tc.password, err, tc.want)
		}
	}
	fx.nm.mu.Lock()
	defer fx.nm.mu.Unlock()
	if len(fx.nm.addAndActive)+len(fx.nm.activations) != 0 {
		t.Errorf("added %v and activated %v", fx.nm.addAndActive, fx.nm.activations)
	}
}

func TestActivateAndWaitFollowsTheProfile(t *testing.T) {
	for name, tc := range map[string]struct {
		state  ActiveState
		reason ActiveReason
		want   *ActivationError
	}{
		"up":     {state: ActiveActivated},
		"failed": {state: ActiveDeactivated, reason: ReasonIPConfigInvalid, want: &ActivationError{Reason: ReasonIPConfigInvalid}},
	} {
		t.Run(name, func(t *testing.T) {
			fx := startService(t, withProfiles(wifiConnection("home-uuid", "Home", []byte("home"))))
			other := fx.nm.startActive("other-uuid", ActiveActivated)
			done := make(chan error, 1)
			go func() { done <- fx.svc.Settings.ActivateAndWait(t.Context(), settingPath(1)) }()
			waittest.Until(t, func() bool {
				fx.nm.mu.Lock()
				defer fx.nm.mu.Unlock()
				return fx.nm.started == 1
			}, "the activation")
			fx.nm.setActiveState(other, ActiveDeactivated, ReasonUserDisconnected)
			fx.nm.setActiveState(fx.activeFor(t, "home-uuid"), tc.state, tc.reason)
			err := waittest.For(t, done, "the activation to finish")
			failed, ok := errors.AsType[*ActivationError](err)
			switch {
			case tc.want == nil && err != nil:
				t.Errorf("err = %v", err)
			case tc.want != nil && (!ok || *failed != *tc.want):
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

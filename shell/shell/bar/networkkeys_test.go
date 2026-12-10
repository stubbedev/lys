package bar

import (
	"maps"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/network/secrets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/keytest"
)

const netKeysOutput = "NET-1"

// netKeys is the network dropdown on a private sway under a bar layer,
// a focused window holding the keyboard, and the remapped keyboard
// whose pointer rests over that window, away from the dropdown.
type netKeys struct {
	a      *app.Application
	ctx    ModuleContext
	reg    *dropdownRegistry
	anchor *widget.Box
	window *app.Window
	kb     *keytest.Keyboard
	agent  *fakeAgent
	wifi   *fakeWifiCtl
	view   *networkView
	// keys counts the keys the window got.
	keys int
}

func openNetKeys(t *testing.T) *netKeys {
	t.Helper()
	cfg := config.Defaults()
	ctx := styledContext(t, cfg)
	withoutCompose(t)
	a := apptest.Run(t)
	apptest.On(a, func() bool { a.SetSurfaceMotion(false); return true })
	t.Cleanup(widget.SetAnimationsInstant(true))
	ctx.App = a
	ctx.Network = &fakeNetworkSource{snap: network.Snapshot{WifiEnabled: true, HasWifi: true}, ticks: make(chan struct{}, 2)}
	n := &netKeys{
		a:     a,
		ctx:   ctx,
		agent: &fakeAgent{},
		wifi:  &fakeWifiCtl{aps: []network.AccessPoint{netAP("home", 80, network.SecurityWPA2, "/ap/1")}},
	}
	full := computeStyle(cfg, styling.Default())
	apptest.On(a, func() error {
		root := widget.NewBox(widget.Row, 0, 0)
		ctx.Theme.Attach(root)
		n.anchor = widget.NewBox(widget.Row, 0, 0)
		n.anchor.SetSizeRequest(40, 30)
		root.Append(n.anchor, false)
		layer, err := a.NewLayer(app.LayerConfig{
			Root: root, Anchor: app.AnchorTop | app.AnchorLeft | app.AnchorRight,
			Height: 30, Namespace: "network-keys-rig", Layer: app.LayerTop,
		})
		if err != nil {
			return err
		}
		n.reg = newDropdownRegistry(a, cfg, ctx.Font, &full, ctx)
		n.reg.builders["network"] = func(c ModuleContext) widget.Widget {
			n.view = newNetworkView(c, netDeps{wifiCtl: n.wifi, agent: n.agent})
			return n.view
		}
		n.reg.attachHost(netKeysOutput, layer, widget.Size{W: 1600, H: 900})
		n.window, err = a.NewWindow(app.WindowConfig{
			Title: "Focused", AppID: "focused", Root: widget.NewBox(widget.Column, 0, 0),
			OnKey: func(*widget.Router, uint32, app.Mods) { n.keys++ },
		})
		return err
	})
	t.Cleanup(func() { apptest.On(a, func() bool { n.reg.release(); return true }) })
	apptest.Until(t, a, "the bar is laid out", func() bool { return n.anchor.Bounds() != render.Rect{} })
	n.kb = keytest.Dial(t, a)
	w, h := n.kb.OutputSize()
	if err := n.kb.MotionAbsolute(uint32(w-4), uint32(h-4), uint32(w), uint32(h)); err != nil {
		t.Fatal(err)
	}
	if err := n.kb.Roundtrip(); err != nil {
		t.Fatal(err)
	}
	n.awaitWindowKeys(t, "the window holds the keyboard")
	return n
}

// open opens the dropdown as a click on its button does.
func (n *netKeys) open(t *testing.T) {
	t.Helper()
	if err := apptest.On(n.a, func() error { return n.reg.open(netKeysOutput, "network", n.anchor, openedByAnchor) }); err != nil {
		t.Fatalf("open the network dropdown: %v", err)
	}
	apptest.Until(t, n.a, "the dropdown is laid out", func() bool { return n.view != nil && n.view.Bounds().W > 0 })
	settleNetReads(t, n.view)
}

func (n *netKeys) popover() *app.Popover {
	n.reg.mu.Lock()
	defer n.reg.mu.Unlock()
	return n.reg.openPop[netKeysOutput]
}

func (n *netKeys) awaitWindowKeys(t *testing.T, what string) {
	t.Helper()
	apptest.Until(t, n.a, what, func() bool { return n.a.Session().KeyboardFocus() == n.window.HostSurface() })
}

func (n *netKeys) awaitDropdownKeys(t *testing.T, what string) {
	t.Helper()
	apptest.Until(t, n.a, what, func() bool {
		held := n.a.Session().KeyboardFocus()
		return held != nil && held != n.window.HostSurface()
	})
}

// typeHL types "hl" and checks it reached entry, not the window.
func (n *netKeys) typeHL(t *testing.T, entry *widget.Entry) {
	t.Helper()
	before := apptest.On(n.a, func() int { return n.keys })
	n.kb.Tap(keytest.H)
	n.kb.Tap(keytest.L)
	if got := apptest.On(n.a, entry.Text); got != "hl" {
		t.Errorf("the entry holds %q, want the typed %q", got, "hl")
	}
	if got := apptest.On(n.a, func() int { return n.keys }); got != before {
		t.Errorf("the window got %d keys typed into the form", got-before)
	}
}

// windowTakesAKey checks a key reaches the window.
func (n *netKeys) windowTakesAKey(t *testing.T) {
	t.Helper()
	before := apptest.On(n.a, func() int { return n.keys })
	n.kb.Tap(keytest.H)
	if got := apptest.On(n.a, func() int { return n.keys }); got != before+1 {
		t.Errorf("the window got %d keys, want the one tapped", got-before)
	}
}

func (n *netKeys) ask(t *testing.T, uuid string) *widget.Entry {
	t.Helper()
	n.agent.setRequest(&secrets.Request{UUID: uuid, Name: "Work VPN", Setting: "vpn", Fields: []secrets.Field{
		{Key: "password", Label: "Password", Secret: true},
		{Key: "otp", Label: "Code"},
	}})
	settleNetReads(t, n.view)
	return apptest.On(n.a, func() *widget.Entry {
		if len(n.view.secret.entries) == 0 {
			return nil
		}
		return n.view.secret.entries[0].entry
	})
}

// A form shown in the dropdown takes the keyboard with its first box,
// wherever the pointer is, and gives it back once answered, cancelled
// or dismissed; the dropdown a click opens with no form leaves it with
// the focused window.
func TestNetworkFormsTakeTheKeyboardAwayFromThePointer(t *testing.T) {
	n := openNetKeys(t)
	n.open(t)
	apptest.Dispatched(t, n.a)
	if apptest.On(n.a, func() bool { return n.a.Session().KeyboardFocus() != n.window.HostSurface() }) {
		t.Error("a pointer-opened dropdown with no form took the keyboard")
	}
	n.windowTakesAKey(t)

	t.Run("the secret prompt, answered with Enter", func(t *testing.T) {
		entry := n.ask(t, "vpn-1")
		if entry == nil {
			t.Fatal("the prompt shows no box")
		}
		n.awaitDropdownKeys(t, "the prompt takes the keyboard")
		n.typeHL(t, entry)
		n.kb.Tap(keytest.Return)
		n.agent.mu.Lock()
		submitted := slices.Clone(n.agent.submitted)
		n.agent.mu.Unlock()
		if len(submitted) != 1 || !maps.Equal(submitted[0], map[string]string{"password": "hl", "otp": ""}) {
			t.Errorf("Enter submitted %v, want the typed password", submitted)
		}
		n.awaitWindowKeys(t, "the answered prompt gives the keyboard back")
		n.windowTakesAKey(t)
	})

	t.Run("the secret prompt, cancelled", func(t *testing.T) {
		n.ask(t, "vpn-2")
		n.awaitDropdownKeys(t, "the prompt takes the keyboard")
		apptest.On(n.a, func() bool { n.view.secret.cancel(); return true })
		n.awaitWindowKeys(t, "the cancelled prompt gives the keyboard back")
		n.windowTakesAKey(t)
		n.agent.mu.Lock()
		cancels := n.agent.cancels
		n.agent.mu.Unlock()
		if cancels != 1 {
			t.Errorf("Cancel reached the agent %d times, want once", cancels)
		}
	})

	t.Run("the secret prompt, withdrawn by NetworkManager", func(t *testing.T) {
		n.ask(t, "vpn-3")
		n.awaitDropdownKeys(t, "the prompt takes the keyboard")
		n.agent.setRequest(nil)
		settleNetReads(t, n.view)
		n.awaitWindowKeys(t, "the withdrawn prompt gives the keyboard back")
	})

	t.Run("the secret prompt, dismissed with Escape and reopened", func(t *testing.T) {
		entry := n.ask(t, "vpn-4")
		n.awaitDropdownKeys(t, "the prompt takes the keyboard")
		n.kb.Tap(keytest.Escape)
		apptest.Until(t, n.a, "Escape closes the dropdown", func() bool { return n.popover().Closed() })
		n.awaitWindowKeys(t, "the dismissed prompt gives the keyboard back")
		n.windowTakesAKey(t)
		n.open(t)
		n.awaitDropdownKeys(t, "the prompt still pending takes the keyboard as the dropdown reopens")
		n.typeHL(t, entry)
		apptest.On(n.a, func() bool { n.view.secret.cancel(); return true })
		n.awaitWindowKeys(t, "the cancelled prompt gives the keyboard back")
	})

	t.Run("the Wi-Fi password", func(t *testing.T) {
		apptest.On(n.a, func() bool { n.view.selectNetwork("home"); return true })
		n.awaitDropdownKeys(t, "the password form takes the keyboard")
		n.typeHL(t, n.view.password.secret.entry)
		n.kb.Tap(keytest.Return)
		apptest.Until(t, n.a, "Enter connects with the typed password", func() bool {
			connects, _, _, _, _ := n.wifi.calls()
			return len(connects) == 1 && connects[0].password == "hl"
		})
		n.awaitWindowKeys(t, "the submitted password gives the keyboard back")

		apptest.On(n.a, func() bool { n.view.state = netNormal; n.view.selectNetwork("home"); return true })
		n.awaitDropdownKeys(t, "the password form takes the keyboard again")
		apptest.On(n.a, func() bool { n.view.password.cancel(); return true })
		n.awaitWindowKeys(t, "the cancelled password gives the keyboard back")
		n.windowTakesAKey(t)
	})

	t.Run("the VPN editor", func(t *testing.T) {
		apptest.On(n.a, func() bool { n.view.vpnAdd(); return true })
		n.awaitDropdownKeys(t, "the editor takes the keyboard")
		n.typeHL(t, n.view.vpnForm.name)
		apptest.On(n.a, func() bool { n.view.vpnForm.cancel(); return true })
		n.awaitWindowKeys(t, "the cancelled editor gives the keyboard back")
		n.windowTakesAKey(t)
	})
}

package wmstate

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/settings/internal/wmstate/wmstatetest"
	"github.com/stubbedev/lys/settings/internal/wmtest"
)

const broken = "lys-wm: devices: broken"

var (
	notRunning = wmstatetest.Results{}
	failing    = wmstatetest.Failing{Err: errors.New(broken)}
	older      = wmstatetest.Failing{Err: &wmclient.VersionError{Server: wmipc.Version - 1}}
	newer      = wmstatetest.Failing{Err: &wmclient.VersionError{Server: wmipc.Version + 1}}
)

func TestPointersAreTheDevicesAnInputSectionConfigures(t *testing.T) {
	run := wmstatetest.Results{"devices": `[
		{"name":"AT keyboard","capabilities":["keyboard"],"class":"none","layout":{"index":0,"name":"English (US)"}},
		{"name":"Synaptics","capabilities":["pointer"],"class":"touchpad"},
		{"name":"virtual pointer","capabilities":["pointer"],"class":"none"},
		{"name":"G305","capabilities":["pointer"],"class":"pointer"}]`}
	got, err := Pointers(run)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(got))
	for i, d := range got {
		names[i] = d.Name + ":" + string(d.Class)
	}
	if want := []string{"Synaptics:touchpad", "G305:pointer"}; !slices.Equal(names, want) {
		t.Fatalf("pointers %v, want %v", names, want)
	}
}

func TestDevicesAreEveryConnectedDeviceWithItsClass(t *testing.T) {
	run := wmstatetest.Results{"devices": `[
		{"name":"AT keyboard","capabilities":["keyboard"],"class":"none"},
		{"name":"Synaptics","capabilities":["pointer"],"class":"touchpad"}]`}
	got, err := Devices(run)
	if err != nil {
		t.Fatal(err)
	}
	want := []wmipc.Device{
		{Name: "AT keyboard", Capabilities: []wmipc.Capability{wmipc.CapKeyboard}, Class: wmipc.ClassNone},
		{Name: "Synaptics", Capabilities: []wmipc.Capability{wmipc.CapPointer}, Class: wmipc.ClassTouchpad},
	}
	if !slices.EqualFunc(got, want, func(a, b wmipc.Device) bool {
		return a.Name == b.Name && a.Class == b.Class && slices.Equal(a.Capabilities, b.Capabilities)
	}) {
		t.Fatalf("devices %+v, want %+v", got, want)
	}
}

func TestDevicesAndPointersFailAsDefined(t *testing.T) {
	for name, ask := range map[string]func(LysWM) ([]wmipc.Device, error){"Devices": Devices, "Pointers": Pointers} {
		for _, c := range []struct {
			name string
			wm   LysWM
			want error
		}{
			{"no lys-wm", notRunning, wmclient.ErrNotRunning},
			{"a lys-wm of an older protocol", older, ErrOutdated},
		} {
			if _, err := ask(c.wm); !errors.Is(err, c.want) {
				t.Errorf("%s, %s: %v, want %v", name, c.name, err, c.want)
			}
		}
		if _, err := ask(failing); err == nil || errors.Is(err, wmclient.ErrNotRunning) || !strings.Contains(err.Error(), "broken") {
			t.Errorf("%s, a failing lys-wm: %v, want its own error", name, err)
		}
		if _, err := ask(wmstatetest.Results{"devices": `{"oops":1}`}); err == nil || errors.Is(err, ErrOutdated) {
			t.Errorf("%s, an answer that is no list: %v, want a decoding error", name, err)
		}
	}
}

func TestTheRunningLysWMReportsDeviceClassesAndOutputCapabilities(t *testing.T) {
	wmtest.Start(t, "")
	wm := running(t)
	got, err := Pointers(wm)
	if err != nil {
		t.Fatalf("the headless lys-wm's devices: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("the headless lys-wm's virtual keyboard and pointer, which no input section configures, are pointers: %+v", got)
	}
	caps, err := Capabilities(wm)
	if err != nil {
		t.Fatalf("the headless lys-wm's outputs: %v", err)
	}
	if len(caps) == 0 {
		t.Fatal("the headless lys-wm shows no output")
	}
	for name, c := range caps {
		if c.VRR || c.MaxBitDepth != wmipc.Depth10 {
			t.Errorf("headless output %s, which has no adaptive sync and draws 10-bit frames, reports %+v", name, c)
		}
	}
}

func running(t *testing.T) *wmclient.Client {
	t.Helper()
	path, err := wmclient.Find(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	return wmclient.New(path)
}

func TestNoRunningLysWMIsNotRunning(t *testing.T) {
	wmtest.Need(t)
	wmtest.Private(t)
	wm := wmclient.Session(os.Getenv)
	if _, err := Pointers(wm); !errors.Is(err, wmclient.ErrNotRunning) {
		t.Fatalf("devices with no lys-wm: %v, want %v", err, wmclient.ErrNotRunning)
	}
	if _, err := Capabilities(wm); !errors.Is(err, wmclient.ErrNotRunning) {
		t.Fatalf("outputs with no lys-wm: %v, want %v", err, wmclient.ErrNotRunning)
	}
}

func TestCapabilitiesAreEachShownOutputs(t *testing.T) {
	run := wmstatetest.Results{"outputs": `[
		{"name":"DP-1","capabilities":{"hdr":true,"vrr":true,"max_bitdepth":10}},
		{"name":"eDP-1","capabilities":{"hdr":false,"vrr":false,"max_bitdepth":8}}]`}
	got, err := Capabilities(run)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]wmipc.OutputCapabilities{"DP-1": {HDR: true, VRR: true, MaxBitDepth: wmipc.Depth10}, "eDP-1": {MaxBitDepth: wmipc.Depth8}}
	if !maps.Equal(got, want) {
		t.Fatalf("capabilities %v, want %v", got, want)
	}
}

func TestCapabilitiesFailAsDefined(t *testing.T) {
	for _, c := range []struct {
		name string
		wm   LysWM
		want error
	}{
		{"no lys-wm", notRunning, wmclient.ErrNotRunning},
		{"a lys-wm of an older protocol", older, ErrOutdated},
	} {
		if _, err := Capabilities(c.wm); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if _, err := Capabilities(failing); err == nil || errors.Is(err, wmclient.ErrNotRunning) || !strings.Contains(err.Error(), "broken") {
		t.Errorf("a failing lys-wm: %v, want its own error", err)
	}
}

func TestALysWMOfANewerProtocolIsNotAnOutdatedOne(t *testing.T) {
	_, err := Capabilities(newer)
	if _, ok := errors.AsType[*wmclient.VersionError](err); !ok || errors.Is(err, ErrOutdated) {
		t.Fatalf("a newer lys-wm: %v, want both versions named", err)
	}
}

func TestPickWindowAnswersThePickedWindow(t *testing.T) {
	run := wmstatetest.Results{"pick_window": "7", "windows": `[{"id":3,"app_id":"foot"},{"id":7,"app_id":"org.mozilla.firefox","title":"Mozilla Firefox"}]`}
	got, err := PickWindow(run)
	if err != nil || got.ID != 7 || got.AppID != "org.mozilla.firefox" || got.Title != "Mozilla Firefox" {
		t.Fatalf("picked %+v, %v", got, err)
	}
}

func TestPickWindowFailsAsDefined(t *testing.T) {
	for _, c := range []struct {
		name string
		wm   LysWM
		want error
	}{
		{"no lys-wm", notRunning, wmclient.ErrNotRunning},
		{"a click on no window", wmstatetest.Results{"windows": `[{"id":3}]`}, ErrNoWindow},
		{"a window that closed before the list", wmstatetest.Results{"pick_window": "7", "windows": `[{"id":3}]`}, ErrWindowGone},
	} {
		if _, err := PickWindow(c.wm); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if _, err := PickWindow(failing); err == nil || errors.Is(err, wmclient.ErrNotRunning) || !strings.Contains(err.Error(), "broken") {
		t.Errorf("a pick lys-wm refused: %v, want its reason", err)
	}
}

func TestRunningAppsAreEachWindowsAppOnce(t *testing.T) {
	got, err := RunningApps(wmstatetest.Results{"windows": `[{"id":3,"app_id":"foot"},{"id":4},{"id":7,"app_id":"org.mozilla.firefox"},{"id":9,"app_id":"foot"}]`})
	if err != nil || !slices.Equal(got, []string{"foot", "org.mozilla.firefox"}) {
		t.Fatalf("running apps %v, %v", got, err)
	}
	if _, err := RunningApps(notRunning); !errors.Is(err, wmclient.ErrNotRunning) {
		t.Errorf("no lys-wm: %v, want %v", err, wmclient.ErrNotRunning)
	}
	if _, err := RunningApps(wmstatetest.Results{"windows": "nope"}); err == nil {
		t.Error("an answer that is no window list reads as apps")
	}
}

func TestWorkspacesAreEachWorkspaceOnceInOrder(t *testing.T) {
	got, err := Workspaces(wmstatetest.Results{"workspaces": `[{"id":3,"output":"DP-1"},{"id":1,"output":"DP-1"},{"id":3,"output":"HDMI-A-1"}]`})
	if err != nil || !slices.Equal(got, []int{1, 3}) {
		t.Fatalf("workspaces %v, %v", got, err)
	}
	if _, err := Workspaces(notRunning); !errors.Is(err, wmclient.ErrNotRunning) {
		t.Errorf("no lys-wm: %v, want %v", err, wmclient.ErrNotRunning)
	}
	if _, err := Workspaces(wmstatetest.Results{"workspaces": "nope"}); err == nil {
		t.Error("an answer that is no workspace list reads as workspaces")
	}
}

package modes

import (
	"os"
	"testing"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

func TestDetectWindowsFollowsTheBarsCompositorOrder(t *testing.T) {
	wm := wmclient.New("")
	all := []string{compositor.LysWMSocketEnv, compositor.HyprlandSocketEnv, compositor.NiriSocketEnv, compositor.MangoSocketEnv, compositor.SwaySocketEnv}
	for _, tc := range []struct {
		set  []string
		want WindowBackend
	}{
		{nil, nil},
		{[]string{compositor.SwaySocketEnv}, swayBackend{}},
		{[]string{compositor.MangoSocketEnv, compositor.HyprlandSocketEnv}, hyprlandBackend{}},
		{[]string{compositor.MangoSocketEnv, compositor.SwaySocketEnv}, mangoBackend{}},
		{[]string{compositor.NiriSocketEnv, compositor.MangoSocketEnv}, niriBackend{}},
		{[]string{compositor.LysWMSocketEnv, compositor.HyprlandSocketEnv}, lysWMBackend{wm: wm}},
	} {
		for _, k := range all {
			t.Setenv(k, "")
		}
		for _, k := range tc.set {
			t.Setenv(k, "/run/test-"+k)
		}
		if got := WindowsOn(compositor.Detect(os.Getenv), wm); got != tc.want {
			t.Errorf("%v: %T, want %T", tc.set, got, tc.want)
		}
	}
}

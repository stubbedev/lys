package remote_test

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/pipewire/remote"
	"github.com/stubbedev/lys/lib/xdg"
)

// The socket is $PIPEWIRE_REMOTE, or pipewire-0, under
// $PIPEWIRE_RUNTIME_DIR, else $XDG_RUNTIME_DIR, then the system
// daemon's directory; an absolute or abstract remote is taken as is.
func TestPathsFollowLibpipewire(t *testing.T) {
	for name, tc := range map[string]struct {
		remote, pwDir, xdgDir string
		want                  []string
	}{
		"defaults":       {"", "", "/run/user/1", []string{"/run/user/1/pipewire-0", "/run/pipewire/pipewire-0"}},
		"pipewire dir":   {"", "/tmp/pw", "/run/user/1", []string{"/tmp/pw/pipewire-0", "/run/pipewire/pipewire-0"}},
		"named remote":   {"pipewire-1", "/tmp/pw", "", []string{"/tmp/pw/pipewire-1", "/run/pipewire/pipewire-1"}},
		"no runtime dir": {"", "", "", []string{"/run/pipewire/pipewire-0"}},
		"absolute":       {"/srv/pw.sock", "/tmp/pw", "", []string{"/srv/pw.sock"}},
		"abstract":       {"@pw", "/tmp/pw", "", []string{"@pw"}},
	} {
		env := map[string]string{"PIPEWIRE_REMOTE": tc.remote, "PIPEWIRE_RUNTIME_DIR": tc.pwDir, xdg.RuntimeDirEnv: tc.xdgDir}
		if got := remote.Paths(func(name string) string { return env[name] }); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

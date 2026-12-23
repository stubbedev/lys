package launcheripc

import (
	"strings"
	"testing"
)

func TestTheSocketIsInTheRuntimeDir(t *testing.T) {
	got, err := socketPath(func(string) string { return "/run/user/1000" })
	if err != nil || got != "/run/user/1000/lys-shell/launcher.sock" {
		t.Fatalf("socketPath = %q, %v", got, err)
	}
}

func TestTheSocketRefusesAMissingOrRelativeRuntimeDir(t *testing.T) {
	for _, dir := range []string{"", "run/user/1000"} {
		got, err := socketPath(func(name string) string {
			if name == "XDG_RUNTIME_DIR" {
				return dir
			}
			return "/home/u"
		})
		if err == nil || !strings.Contains(err.Error(), "XDG_RUNTIME_DIR") || !strings.Contains(err.Error(), "launcher socket") {
			t.Errorf("XDG_RUNTIME_DIR=%q: socketPath = %q, %v; want an error naming the variable and the socket", dir, got, err)
		}
	}
}

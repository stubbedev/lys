package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/vpnipc"
)

func TestVPNSSOCallbackReportsTheSignInCompleted(t *testing.T) {
	bus := dbustest.Start(t)
	var delivered dbustest.Var[string]
	shellbustest.Serve(t, bus.Conn(t), vpnipc.NewDaemon(func(uri string) bool {
		delivered.Store(uri)
		return true
	}).Export)
	bus.UseAsSessionBus(t)
	var out bytes.Buffer
	if err := runVPN(t, &out, "sso-callback", "globalprotectcallback:prelogin-cookie=x"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "Sign-in completed; you can close the browser tab.\n" {
		t.Errorf("output = %q", out.String())
	}
	if got := delivered.Load(); got != "globalprotectcallback:prelogin-cookie=x" {
		t.Errorf("delivered %q", got)
	}
}

func TestVPNSSOCallbackWithNothingWaitingFailsWithTheShellsReason(t *testing.T) {
	bus := dbustest.Start(t)
	shellbustest.Serve(t, bus.Conn(t), vpnipc.NewDaemon(func(string) bool { return false }).Export)
	bus.UseAsSessionBus(t)
	var out bytes.Buffer
	err := runVPN(t, &out, "sso-callback", "globalprotectcallback:stale")
	want := "VPN sign-in callback failed: no VPN sign-in waits for the browser"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
	if out.Len() != 0 {
		t.Errorf("a failed callback printed %q", out.String())
	}
}

func TestVPNSSOCallbackWithNoShellRunningFails(t *testing.T) {
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	err := runVPN(t, &bytes.Buffer{}, "sso-callback", "globalprotectcallback:x")
	if err == nil || !strings.HasPrefix(err.Error(), "VPN sign-in callback failed: ") {
		t.Errorf("err = %v", err)
	}
}

func TestVPNArgumentsAreChecked(t *testing.T) {
	for _, args := range [][]string{nil, {"sso-callback"}, {"sso-callback", "a", "b"}, {"connect"}} {
		if _, _, code := runCaptured(t, false, append([]string{"vpn"}, args...)...); code != 2 {
			t.Errorf("lys-shell vpn %v exited %d, want the usage error 2", args, code)
		}
	}
}

// runVPN runs `lys-shell vpn args...` through the command tree, returning
// the handler's error text (without the "Error: " prefix) as an error.
func runVPN(t *testing.T, out *bytes.Buffer, args ...string) error {
	t.Helper()
	stdout, stderr, code := runCaptured(t, false, append([]string{"vpn"}, args...)...)
	out.WriteString(stdout)
	if code != 0 {
		return errors.New(strings.TrimSuffix(strings.TrimPrefix(stderr, "Error: "), "\n"))
	}
	return nil
}

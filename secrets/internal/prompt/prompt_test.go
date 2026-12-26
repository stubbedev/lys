package prompt

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/secrets/internal/attempt"
	"github.com/stubbedev/lys/secrets/internal/dialogtest"
	"github.com/stubbedev/lys/secrets/internal/keyring"
	"github.com/stubbedev/lys/secrets/internal/locale"
	"github.com/stubbedev/lys/secrets/internal/pinentry"
	"github.com/stubbedev/lys/secrets/internal/service"
	"github.com/stubbedev/lys/secrets/internal/sshagent"
)

func TestConfirmReadNamesTheProgramAndReadsTheAnswer(t *testing.T) {
	bus := dbustest.Session(t)
	answers := []struct {
		granted bool
		picked  []portaldialogs.Selection
	}{
		{false, nil},
		{true, []portaldialogs.Selection{{ID: "always", Value: "false"}}},
		{true, []portaldialogs.Selection{{ID: "always", Value: "true"}}},
		{true, nil},
	}
	host := &dialogtest.Host{}
	host.Access = func(portaldialogs.AccessRequest) (bool, []portaldialogs.Selection) {
		_, asked := host.Asked()
		a := answers[len(asked)-1]
		return a.granted, a.picked
	}
	dialogtest.Serve(t, bus.Conn(t), host)
	d := New(bus.Conn(t), t.Logf)
	r := service.ReadRequest{Program: "/usr/bin/secret-tool", PID: 42, Item: "Token", Collection: "Login", Owners: []keyring.Owner{"/usr/bin/git"}}
	for _, want := range []service.Access{service.Denied, service.AllowedOnce, service.AllowedAlways} {
		if got, err := d.ConfirmRead(t.Context(), r); err != nil || got != want {
			t.Errorf("ConfirmRead = %v, %v, want %v", got, err, want)
		}
	}
	_, asked := host.Asked()
	shown := asked[0]
	if shown.Subtitle != locale.T().Get("secrets-read-asks", i18n.Str("program", "secret-tool"), i18n.Str("item", "Token"), i18n.Str("keyring", "Login")) || !strings.Contains(shown.Body, "/usr/bin/secret-tool") || !strings.Contains(shown.Body, "/usr/bin/git") || len(shown.Choices) != 1 {
		t.Errorf("the dialog showed %+v", shown)
	}
	if got, err := d.ConfirmRead(t.Context(), service.ReadRequest{PID: 42, Item: "Token", Collection: "Login"}); err != nil || got != service.AllowedOnce {
		t.Errorf("an unidentified program's ConfirmRead = %v, %v", got, err)
	}
	_, asked = host.Asked()
	if last := asked[len(asked)-1]; len(last.Choices) != 0 || !strings.Contains(last.Body, locale.T().Get("secrets-read-process", i18n.Str("pid", "42"))) {
		t.Errorf("an unidentified program's dialog showed %+v", last)
	}
}

func TestOnlyARetrySaysThePreviousPasswordWasWrong(t *testing.T) {
	bus := dbustest.Session(t)
	host := &dialogtest.Host{Password: func(portaldialogs.PasswordRequest) (bool, string, []portaldialogs.Selection) {
		return true, "pw", nil
	}}
	dialogtest.Serve(t, bus.Conn(t), host)
	d := New(bus.Conn(t), t.Logf)
	for _, try := range []attempt.Attempt{attempt.First, attempt.Retry} {
		if _, ok, err := d.MasterPassword(t.Context(), try); err != nil || !ok {
			t.Fatalf("MasterPassword(%v) = %v, %v", try, ok, err)
		}
	}
	asked, _ := host.Asked()
	if len(asked) != 2 || asked[0].Retry || !asked[1].Retry {
		t.Errorf("the dialogs showed %+v, want only the second as a retry", asked)
	}
}

func TestKeyPassphraseOffersToRememberIt(t *testing.T) {
	bus := dbustest.Session(t)
	host := &dialogtest.Host{Password: func(r portaldialogs.PasswordRequest) (bool, string, []portaldialogs.Selection) {
		return true, "phrase", []portaldialogs.Selection{{ID: r.Choices[0].ID, Value: r.Choices[0].Initial}}
	}}
	dialogtest.Serve(t, bus.Conn(t), host)
	d := New(bus.Conn(t), t.Logf)
	k := sshagent.Key{Path: "/home/u/.ssh/id_ed25519", Fingerprint: "SHA256:abc", Comment: "u@host"}
	passphrase, remember, ok, err := d.KeyPassphrase(t.Context(), k, attempt.Retry)
	if err != nil || !ok || !remember || string(passphrase) != "phrase" {
		t.Fatalf("KeyPassphrase = %q, %v, %v, %v", passphrase, remember, ok, err)
	}
	asked, _ := host.Asked()
	r := asked[0]
	if !r.Retry || !strings.Contains(r.Body, "u@host") || !strings.Contains(r.Body, "SHA256:abc") || len(r.Choices) != 1 || r.Choices[0].Label != locale.T().Get("secrets-remember") || r.Choices[0].Initial != "true" {
		t.Errorf("the dialog showed %+v", r)
	}
}

func TestGetPinShowsGpgAgentsDialog(t *testing.T) {
	bus := dbustest.Session(t)
	d := New(bus.Conn(t), t.Logf)
	if _, _, _, err := d.GetPin(t.Context(), pinentry.Request{}); !errors.Is(err, pinentry.ErrNoDialogHost) {
		t.Fatalf("GetPin with no dialog host = %v, want ErrNoDialogHost", err)
	}
	host := &dialogtest.Host{Password: func(r portaldialogs.PasswordRequest) (bool, string, []portaldialogs.Selection) {
		return true, "pin", []portaldialogs.Selection{{ID: "remember", Value: "false"}}
	}}
	dialogtest.Serve(t, bus.Conn(t), host)
	pin, remember, ok, err := d.GetPin(t.Context(), pinentry.Request{
		Description: "Unlock the key", Error: "Bad Passphrase (try 2 of 3)", OK: "_OK", Cancel: "_Cancel", Repeat: true, Remember: true,
	})
	if err != nil || !ok || remember || string(pin) != "pin" {
		t.Fatalf("GetPin = %q, %v, %v, %v", pin, remember, ok, err)
	}
	asked, _ := host.Asked()
	r := asked[0]
	if r.Body != "Bad Passphrase (try 2 of 3)\n\nUnlock the key" || !r.Retry || !r.Confirm || r.AcceptLabel != "OK" || r.CancelLabel != "Cancel" || len(r.Choices) != 1 {
		t.Errorf("the dialog showed %+v", r)
	}
	if got := mnemonicFree("Save in __password manager_"); got != "Save in _password manager" {
		t.Errorf("mnemonicFree = %q", got)
	}
}

func TestAShellWithoutDialogsIsNoDialogHost(t *testing.T) {
	bus := dbustest.Session(t)
	shellbustest.Own(t, bus.Conn(t))
	d := New(bus.Conn(t), t.Logf)
	if _, _, _, err := d.GetPin(t.Context(), pinentry.Request{}); !errors.Is(err, pinentry.ErrNoDialogHost) {
		t.Errorf("GetPin = %v, want ErrNoDialogHost", err)
	}
	if _, err := d.Confirm(t.Context(), pinentry.Request{}); !errors.Is(err, pinentry.ErrNoDialogHost) {
		t.Errorf("Confirm = %v, want ErrNoDialogHost", err)
	}
}

func TestAMessageOffersCloseAndAConfirmGpgAgentsCancel(t *testing.T) {
	bus := dbustest.Session(t)
	d := New(bus.Conn(t), t.Logf)
	host := &dialogtest.Host{Access: func(portaldialogs.AccessRequest) (bool, []portaldialogs.Selection) { return false, nil }}
	dialogtest.Serve(t, bus.Conn(t), host)
	if err := d.Message(t.Context(), pinentry.Request{Description: "Key expired", Cancel: "_Enter new"}); err != nil {
		t.Fatalf("a message closed with its one button = %v", err)
	}
	if yes, err := d.Confirm(t.Context(), pinentry.Request{Description: "Take it?", Cancel: "_Enter new"}); err != nil || yes {
		t.Fatalf("a refused Confirm = %v, %v", yes, err)
	}
	_, asked := host.Asked()
	if len(asked) != 2 || asked[0].DenyLabel != locale.T().Get("secrets-close") || asked[1].DenyLabel != "Enter new" || asked[0].Body != "Key expired" {
		t.Errorf("the dialogs showed %+v, want Close on the message and gpg-agent's cancel on the question", asked)
	}
}

func TestADialogThatStaysUpIsLogged(t *testing.T) {
	for name, tc := range map[string]struct {
		shell  func(testing.TB, *dbus.Conn)
		logged bool
	}{
		"dismissed":           {func(t testing.TB, c *dbus.Conn) { dialogtest.Serve(t, c, &dialogtest.Host{}) }, false},
		"gone with its shell": {func(testing.TB, *dbus.Conn) {}, false},
		"not dismissed":       {shellbustest.Own, true},
	} {
		t.Run(name, func(t *testing.T) {
			bus := dbustest.Session(t)
			tc.shell(t, bus.Conn(t))
			var logged []string
			d := New(bus.Conn(t), func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) })
			d.dismiss(t.Context(), d.handles.Next())
			if got := len(logged) > 0; got != tc.logged {
				t.Errorf("logged %q, want a line: %v", logged, tc.logged)
			}
		})
	}
}

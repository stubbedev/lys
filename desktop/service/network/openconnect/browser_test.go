package openconnect

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/desktop/service/network/secrets"
	"github.com/stubbedev/lys/desktop/spawn"
)

func testSpawner(t *testing.T) *spawn.Spawner {
	t.Helper()
	sp := spawn.New()
	t.Cleanup(sp.Settle)
	return sp
}

func TestOpenInBrowserOpensTheSignInWithTheHTTPSHandler(t *testing.T) {
	browser := openertest.New(t).Handler(t, "browser", "x-scheme-handler/https")
	if err := openInBrowser(opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())), testSpawner(t), "https://idp.example.com/sso?x=1"); err != nil {
		t.Fatal(err)
	}
	if got := browser.Ran(t); got != "https://idp.example.com/sso?x=1|" {
		t.Errorf("the browser ran with %q", got)
	}
}

func TestOpenInBrowserWithoutAHandlerIsAnAuthError(t *testing.T) {
	openertest.New(t)
	err := openInBrowser(opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())), testSpawner(t), "https://idp.example.com/sso")
	if _, ok := errors.AsType[*secrets.AuthenticationFailedError](err); !ok {
		t.Errorf("no https handler = %v, want an authentication failure", err)
	}
}

package notifyui

import (
	"os"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/shell/service/launcher"
)

func TestOpenLinkHandsTheLinkAndTokenToItsSchemesHandler(t *testing.T) {
	desktop := openertest.New(t)
	browser := desktop.Handler(t, "browser", "x-scheme-handler/https")
	mail := desktop.Handler(t, "mail", "x-scheme-handler/mailto")
	if err := OpenLink(opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())), "https://example.com/x", launcher.AppContext(testSpawner(t), launcher.FindTerminal("", os.Getenv), "tok")); err != nil {
		t.Fatal(err)
	}
	if got := browser.Ran(t); got != "https://example.com/x|tok" {
		t.Errorf("the https handler ran with %q, want the link and the token", got)
	}
	if err := OpenLink(opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())), "mailto:a@b.example", launcher.AppContext(testSpawner(t), launcher.FindTerminal("", os.Getenv), "")); err != nil {
		t.Fatal(err)
	}
	if got := mail.Ran(t); got != "mailto:a@b.example|" {
		t.Errorf("the mailto handler ran with %q, want the link and no token", got)
	}
}

func TestOpenLinkWithoutAHandlerNamesTheLinkAndType(t *testing.T) {
	openertest.New(t)
	err := OpenLink(opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())), "https://example.com/x", launcher.AppContext(testSpawner(t), launcher.FindTerminal("", os.Getenv), ""))
	if err == nil {
		t.Fatal("a link nothing handles opened")
	}
	for _, want := range []string{"https://example.com/x", "x-scheme-handler/https"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
}

func testSpawner(t *testing.T) *spawn.Spawner {
	t.Helper()
	sp := spawn.New()
	t.Cleanup(sp.Settle)
	return sp
}

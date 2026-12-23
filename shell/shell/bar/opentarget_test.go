package bar

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/xdg"
)

func testLaunches(t *testing.T) launches {
	t.Helper()
	sp := spawn.New()
	t.Cleanup(sp.Settle)
	types := mime.Load(xdg.OS.DataSearchPath())
	return launches{spawner: sp, apps: closedOnCleanup(t, opener.NewIndex(xdg.OS, types)), mime: types}
}

func TestOpenTargetHandsTheLinkAndTokenToItsSchemesHandler(t *testing.T) {
	desktop := openertest.New(t)
	browser := desktop.Handler(t, "browser", "x-scheme-handler/https")
	mail := desktop.Handler(t, "mail", mediatype.MailtoLink)
	l := testLaunches(t)
	if err := l.openTarget("https://example.com/x", "tok"); err != nil {
		t.Fatal(err)
	}
	if got := browser.Ran(t); got != "https://example.com/x|tok" {
		t.Errorf("the https handler ran with %q, want the link and the token", got)
	}
	if err := l.openTarget("mailto:a@b.example", ""); err != nil {
		t.Fatal(err)
	}
	if got := mail.Ran(t); got != "mailto:a@b.example|" {
		t.Errorf("the mailto handler ran with %q, want the link and no token", got)
	}
}

func TestOpenTargetWithoutAHandlerNamesTheLinkAndType(t *testing.T) {
	openertest.New(t)
	err := testLaunches(t).openTarget("https://example.com/x", "")
	if err == nil {
		t.Fatal("a link nothing handles opened")
	}
	for _, want := range []string{"https://example.com/x", "x-scheme-handler/https"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
}

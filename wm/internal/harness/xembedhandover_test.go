package harness

import (
	"testing"

	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/wm/internal/xwayland"
)

func TestADockedTrayIconRefusesAHandoverThatWouldKeepXwaylandUntilItLeaves(t *testing.T) {
	r := startTray(t)
	icon := r.c.argbIcon(r.owner, 0xff00ff00, "Figma", "figma.exe")
	r.docked(icon)
	waittest.For(t, r.registered, "the icon's item to register")
	got := r.h.xHandover("the X clients that refuse the handover named")
	want := xwayland.Client{Window: true, Class: xwayland.Class{Instance: "figma.exe", Class: "Wine"}, Title: "Figma"}
	if got.kept || len(got.blocking) != 1 || got.blocking[0].Class != want.Class || got.blocking[0].Title != want.Title || !got.blocking[0].Window {
		t.Fatalf("a handover with a docked tray icon: %+v, want Xwayland not kept and the icon's client %+v refusing it", got, want)
	}
	r.c.destroy(icon)
	waittest.Until(t, func() bool {
		got = r.h.xPrepare()
		return got.err == nil && len(got.blocking) == 0
	}, "the handover to go ahead once the icon left the tray")
	if !got.kept {
		t.Fatalf("a handover after the icon left: %+v, want Xwayland kept for its windowless client", got)
	}
	r.noReports()
}

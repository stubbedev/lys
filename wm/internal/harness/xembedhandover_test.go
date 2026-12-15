package harness

import (
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
)

func TestADockedTrayIconStaysAcrossAHandover(t *testing.T) {
	r := startTray(t)
	icon := r.c.argbIcon(r.owner, 0xff00ff00, "Figma", "figma.exe")
	r.docked(icon)
	waittest.For(t, r.registered, "the icon's item to register")
	if got := r.h.xHandover("the handover kept with a docked tray icon"); !got.kept || len(got.blocking) != 0 {
		t.Fatalf("a handover with a docked tray icon: %+v, want Xwayland kept and no refusal", got)
	}
	r.noReports()
}

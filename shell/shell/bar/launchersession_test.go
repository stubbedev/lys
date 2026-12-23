package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
)

func TestTheSearchPanelDrawsOnTheSoundServerAndTheInhibitor(t *testing.T) {
	cfg := config.Defaults()
	audio := &fakeOutputs{}
	inhibit := idleinhibit.NewState(fakeclock.New(), inhibitduration.Duration{})
	ctx := ModuleContext{Pulse: audio, IdleInhibit: inhibit}
	d := panelDeps(func() *config.Config { return cfg }, func() ModuleContext { return ctx }, panelExtras{})()
	if d.Audio != audio || d.Inhibitor != inhibit {
		t.Errorf("audio %v, inhibitor %v: want the shell's", d.Audio, d.Inhibitor)
	}
}

func TestAShellWithoutTheServicesHandsThePanelNone(t *testing.T) {
	cfg := config.Defaults()
	d := panelDeps(func() *config.Config { return cfg }, func() ModuleContext { return ModuleContext{} }, panelExtras{})()
	if d.Audio != nil || d.Inhibitor != nil || d.DND != nil {
		t.Errorf("audio %v, inhibitor %v, dnd %v: want none, not a nil service", d.Audio, d.Inhibitor, d.DND)
	}
}

package outputs_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/desktop/service/outputs"
)

var (
	wide   = outputs.Mode{Width: 1920, Height: 1080, RefreshMHz: 60000, Preferred: true}
	narrow = outputs.Mode{Width: 1280, Height: 720, RefreshMHz: 60000}
)

func twoHeads() []outputs.Head {
	return []outputs.Head{
		{Name: "DP-1", Enabled: true, Modes: []outputs.Mode{narrow, wide}, Current: 1, Scale: 1},
		{Name: "HDMI-A-1", Modes: []outputs.Mode{narrow, wide}, Current: -1},
	}
}

func TestEditsChangeOnlyTheirHead(t *testing.T) {
	heads := twoHeads()
	for _, tc := range []struct {
		what string
		name string
		edit outputs.Edit
		want func(s outputs.Setting) outputs.Setting
	}{
		{"scale", "DP-1", outputs.Scale(1.5), func(s outputs.Setting) outputs.Setting { s.Scale = 1.5; return s }},
		{"rotate", "DP-1", outputs.Rotate(outputs.Rotate90), func(s outputs.Setting) outputs.Setting { s.Transform = outputs.Rotate90; return s }},
		{"turn on with the preferred mode", "HDMI-A-1", outputs.TurnOn(), func(s outputs.Setting) outputs.Setting {
			s.Enabled, s.Mode, s.Scale = true, wide, 1
			return s
		}},
	} {
		got, err := (outputs.View{Heads: heads}).Edited(tc.name, tc.edit)
		if err != nil {
			t.Fatalf("%s: %v", tc.what, err)
		}
		want := outputs.Settings(heads)
		i := slices.IndexFunc(want, func(s outputs.Setting) bool { return s.Name == tc.name })
		want[i] = tc.want(want[i])
		if !slices.Equal(got, want) {
			t.Errorf("%s: %+v, want %+v", tc.what, got, want)
		}
	}
}

func TestTurningOnAnOutputWithAModeKeepsIt(t *testing.T) {
	heads := twoHeads()
	heads[1].Current, heads[1].Scale = 0, 2
	got, err := (outputs.View{Heads: heads}).Edited("HDMI-A-1", outputs.TurnOn())
	if err != nil || !got[1].Enabled || got[1].Mode != narrow || got[1].Scale != 2 {
		t.Fatalf("turning on an output with a mode: %+v, %v", got, err)
	}
}

func TestAnEditThatLeavesNoOutputOnIsRefused(t *testing.T) {
	if _, err := (outputs.View{Heads: twoHeads()}).Edited("DP-1", outputs.TurnOff()); !errors.Is(err, wmipc.ErrNoOutputLit) {
		t.Fatalf("turning off the only output that is on: %v, want wmipc.ErrNoOutputLit", err)
	}
	heads := twoHeads()
	heads[1].Enabled = true
	if got, err := (outputs.View{Heads: heads}).Edited("DP-1", outputs.TurnOff()); err != nil || got[0].Enabled {
		t.Fatalf("turning off one of two outputs that are on: %+v, %v", got, err)
	}
}

func TestAnEditOfAnOutputThatIsNotThereFails(t *testing.T) {
	if _, err := (outputs.View{Heads: twoHeads()}).Edited("DP-9", outputs.Scale(2)); err == nil {
		t.Fatal("an edit of DP-9, which no head is, succeeded")
	}
}

func TestAnEditRefusesWhileTheHeadsStillListAnOutputLysWMMadeAMirror(t *testing.T) {
	heads := twoHeads()
	heads[1].Enabled, heads[1].Current = true, 0
	stale := outputs.View{Heads: heads, Outputs: []wmipc.Output{{Name: "DP-1"}, {Name: "HDMI-A-1", MirrorOf: "DP-1"}}}
	if _, err := stale.Edited("DP-1", outputs.TurnOff()); !errors.Is(err, wmipc.ErrNoOutputLit) {
		t.Fatalf("turning off the only output a mirror shows: %v, want wmipc.ErrNoOutputLit", err)
	}
	layout := &fakeLayout{}
	if _, err := outputs.NewControl(layout, &fakeRoles{}).Edit(stale, "DP-1", outputs.TurnOff()); !errors.Is(err, wmipc.ErrNoOutputLit) || len(layout.tested)+len(layout.applied) != 0 {
		t.Fatalf("Control.Edit: %v, tested %d and applied %d layouts, want it refused before anything is sent", err, len(layout.tested), len(layout.applied))
	}
	stale.Outputs[1].MirrorOf = ""
	if _, err := stale.Edited("DP-1", outputs.TurnOff()); err != nil {
		t.Fatalf("turning off one of two outputs that show the desktop: %v", err)
	}
}

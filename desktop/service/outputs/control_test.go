package outputs_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/lib/wmipc"
)

type fakeLayout struct {
	tested, applied [][]outputs.Setting
	refuse          error
}

func (f *fakeLayout) Test(s []outputs.Setting) error {
	f.tested = append(f.tested, s)
	return f.refuse
}

func (f *fakeLayout) Apply(s []outputs.Setting) error {
	f.applied = append(f.applied, s)
	return nil
}

type fakeRoles struct {
	calls  []string
	refuse error
}

func (f *fakeRoles) call(text string) error {
	f.calls = append(f.calls, text)
	return f.refuse
}

func (f *fakeRoles) Mirror(output, source string) error {
	return f.call("mirror " + output + " " + source)
}
func (f *fakeRoles) Unmirror(output string) error { return f.call("unmirror " + output) }
func (f *fakeRoles) SetPrimaryOutput(output string) error {
	return f.call("primary " + output)
}
func (f *fakeRoles) ClearPrimaryOutput() error { return f.call("clearprimary") }

func view() outputs.View {
	heads := twoHeads()
	heads[1].Enabled, heads[1].Current = true, 0
	return outputs.View{
		Heads:   heads,
		Outputs: []wmipc.Output{{Name: "DP-1", Primary: true}, {Name: "HDMI-A-1"}, {Name: "DP-2", MirrorOf: "DP-1"}},
	}
}

func TestAnEditIsTestedAppliedAndUndoneToTheLayoutBefore(t *testing.T) {
	layout, roles := &fakeLayout{}, &fakeRoles{}
	c := outputs.NewControl(layout, roles)
	v := view()
	undo, err := c.Edit(v, "HDMI-A-1", outputs.Rotate(outputs.Rotate270))
	if err != nil {
		t.Fatal(err)
	}
	if len(layout.tested) != 1 || len(layout.applied) != 1 || layout.applied[0][1].Transform != outputs.Rotate270 {
		t.Fatalf("tested %+v, applied %+v, want the rotated layout once each", layout.tested, layout.applied)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(layout.applied[1], outputs.Settings(v.Heads)) {
		t.Fatalf("the undo applied %+v, want the layout before %+v", layout.applied[1], outputs.Settings(v.Heads))
	}
}

func TestAnEditTheCompositorRefusesIsNotApplied(t *testing.T) {
	layout := &fakeLayout{refuse: outputs.ErrRefused}
	c := outputs.NewControl(layout, &fakeRoles{})
	if _, err := c.Edit(view(), "DP-1", outputs.Scale(0.1)); !errors.Is(err, outputs.ErrRefused) || len(layout.applied) != 0 {
		t.Fatalf("a refused test: %v, applied %+v", err, layout.applied)
	}
	if _, err := c.Edit(outputs.View{Heads: twoHeads()}, "DP-1", outputs.TurnOff()); !errors.Is(err, wmipc.ErrNoOutputLit) || len(layout.tested) != 1 {
		t.Fatalf("turning off the last output: %v, tested %d layouts, want it refused untested", err, len(layout.tested))
	}
}

func TestMirrorsAndThePrimaryAreUndoneToWhatTheyWere(t *testing.T) {
	for _, tc := range []struct {
		what   string
		change func(outputs.Control, outputs.View) (outputs.Undo, error)
		want   []string
	}{
		{
			"mirror an output", func(c outputs.Control, v outputs.View) (outputs.Undo, error) { return c.Mirror(v, "HDMI-A-1", "DP-1") },
			[]string{"mirror HDMI-A-1 DP-1", "unmirror HDMI-A-1"},
		},
		{
			"mirror a mirror elsewhere", func(c outputs.Control, v outputs.View) (outputs.Undo, error) { return c.Mirror(v, "DP-2", "HDMI-A-1") },
			[]string{"mirror DP-2 HDMI-A-1", "mirror DP-2 DP-1"},
		},
		{
			"unmirror", func(c outputs.Control, v outputs.View) (outputs.Undo, error) { return c.Unmirror(v, "DP-2") },
			[]string{"unmirror DP-2", "mirror DP-2 DP-1"},
		},
		{
			"make another primary", func(c outputs.Control, v outputs.View) (outputs.Undo, error) { return c.MakePrimary(v, "HDMI-A-1") },
			[]string{"primary HDMI-A-1", "primary DP-1"},
		},
		{"make one primary where none was", func(c outputs.Control, v outputs.View) (outputs.Undo, error) {
			v.Outputs[0].Primary = false
			return c.MakePrimary(v, "HDMI-A-1")
		}, []string{"primary HDMI-A-1", "clearprimary"}},
	} {
		roles := &fakeRoles{}
		undo, err := tc.change(outputs.NewControl(&fakeLayout{}, roles), view())
		if err != nil {
			t.Fatalf("%s: %v", tc.what, err)
		}
		if err := undo(); err != nil {
			t.Fatalf("%s: undo: %v", tc.what, err)
		}
		if !slices.Equal(roles.calls, tc.want) {
			t.Errorf("%s: called %q, want %q", tc.what, roles.calls, tc.want)
		}
	}
}

func TestRoleChangesThatCannotBeMadeAreRefused(t *testing.T) {
	v := view()
	v.Heads = append(v.Heads, outputs.Head{Name: "DP-3"})
	roles := &fakeRoles{}
	c := outputs.NewControl(&fakeLayout{}, roles)
	if _, err := c.Mirror(v, "DP-3", "DP-1"); !errors.Is(err, outputs.ErrOff) {
		t.Errorf("mirroring an output that is off: %v, want ErrOff", err)
	}
	if _, err := c.MakePrimary(v, "DP-9"); err == nil || !strings.Contains(err.Error(), "no output DP-9") {
		t.Errorf("making DP-9, which is not there, primary: %v", err)
	}
	if len(roles.calls) != 0 {
		t.Fatalf("refused changes called %q", roles.calls)
	}
	roles.refuse = wmipc.ErrNoOutputLit
	if undo, err := c.Mirror(v, "DP-1", "HDMI-A-1"); !errors.Is(err, wmipc.ErrNoOutputLit) || undo != nil {
		t.Fatalf("a mirror the compositor refuses: %v, undo %v", err, undo)
	}
}

func TestLysWMChangesRolesOverItsIPC(t *testing.T) {
	f := lyswmtest.Start(t)
	roles := outputs.LysWM{WM: f.Client()}
	for _, tc := range []struct {
		call func() error
		want string
	}{
		{func() error { return roles.Mirror("HDMI-A-1", "eDP-1") }, "mirror HDMI-A-1 eDP-1"},
		{func() error { return roles.Unmirror("HDMI-A-1") }, "unmirror HDMI-A-1"},
		{func() error { return roles.SetPrimaryOutput("eDP-1") }, "primaryoutput eDP-1"},
		{roles.ClearPrimaryOutput, "clearprimaryoutput"},
	} {
		if err := tc.call(); err != nil {
			t.Fatalf("%s: %v", tc.want, err)
		}
		f.ExpectDispatch(t, tc.want)
	}
	f.Reject(wmipc.KindDispatch, wmipc.ErrNoOutputLit)
	if err := roles.Mirror("eDP-1", "HDMI-A-1"); !errors.Is(err, wmipc.ErrNoOutputLit) {
		t.Fatalf("a refused mirror: %v, want wmipc.ErrNoOutputLit", err)
	}
}

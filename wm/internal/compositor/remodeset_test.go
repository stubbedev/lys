package compositor

import (
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/gpu"
	"github.com/stubbedev/lys/wm/internal/loop"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	cxdg "github.com/stubbedev/lys/wm/internal/protocol/client/xdgshell"
	"github.com/stubbedev/lys/wm/internal/render"
)

type probeEvent struct {
	kind   string
	power  backend.Power
	mode   backend.Mode
	fading bool
}

type prober struct {
	backend.Backend
	events []probeEvent
	probes map[backend.Output]*probedOutput
	fading func(backend.Output) bool
}

type probedOutput struct {
	backend.Output
	p *prober
}

type probedHandler struct {
	backend.Handler
	p *prober
}

func (p *prober) Start(h backend.Handler) error {
	return p.Backend.Start(probedHandler{h, p})
}

func (p *prober) probe(o backend.Output) backend.Output {
	if probed, ok := p.probes[o]; ok {
		return probed
	}
	probed := &probedOutput{Output: o, p: p}
	p.probes[o] = probed
	return probed
}

func (p *prober) note(o backend.Output, e probeEvent) {
	if p.fading != nil {
		e.fading = p.fading(o)
	}
	p.events = append(p.events, e)
}

func (h probedHandler) OutputAdded(o backend.Output) error {
	return h.Handler.OutputAdded(h.p.probe(o))
}

func (h probedHandler) OutputRemoved(o backend.Output) error {
	return h.Handler.OutputRemoved(h.p.probe(o))
}

func (h probedHandler) OutputChanged(o backend.Output) error {
	return h.Handler.OutputChanged(h.p.probe(o))
}

func (h probedHandler) OutputDamaged(o backend.Output) error {
	return h.Handler.OutputDamaged(h.p.probe(o))
}

func (h probedHandler) Frame(o backend.Output) error {
	return h.Handler.Frame(h.p.probe(o))
}

func (h probedHandler) Presented(o backend.Output, pres backend.Presentation) error {
	return h.Handler.Presented(h.p.probe(o), pres)
}

func (o *probedOutput) Commit(s backend.OutputState) error {
	o.p.note(o, probeEvent{kind: "commit", power: s.Power, mode: s.Mode})
	return o.Output.Commit(s)
}

func (o *probedOutput) Present(damage render.Region) error {
	o.p.note(o, probeEvent{kind: "present"})
	return o.Output.Present(damage)
}

func (o *probedOutput) Inherited() bool {
	in, ok := o.Output.(backend.Inheriting)
	return ok && in.Inherited()
}

func (o *probedOutput) InheritedFrame() (*gpu.Buffer, error) {
	in, ok := o.Output.(backend.Inheriting)
	if !ok {
		return nil, fmt.Errorf("the probed output %s inherits no frame", o.Name())
	}
	return in.InheritedFrame()
}

func (o *probedOutput) PanelTransform() render.Transform {
	p, ok := o.Output.(backend.Panel)
	if !ok {
		return render.Normal
	}
	return p.PanelTransform()
}

func (o *probedOutput) Internal() bool {
	p, ok := o.Output.(backend.Panel)
	return ok && p.Internal()
}

func (p *prober) commits(power backend.Power) []int {
	var at []int
	for i, e := range p.events {
		if e.kind == "commit" && e.power == power {
			at = append(at, i)
		}
	}
	return at
}

func (p *prober) firstPresent() int {
	return slices.IndexFunc(p.events, func(e probeEvent) bool { return e.kind == "present" })
}

func (p *prober) presents() int {
	return len(p.events) - len(p.of("commit"))
}

func (p *prober) of(kind string) []probeEvent {
	var out []probeEvent
	for _, e := range p.events {
		if e.kind == kind {
			out = append(out, e)
		}
	}
	return out
}

var modesForInherit = backend.Mode{Size: image.Pt(1920, 1080), RefreshMHz: 60000, Preferred: true}

func remodesetRig(t *testing.T, inherited bool) (*rig, *prober) {
	t.Helper()
	p := &prober{probes: map[backend.Output]*probedOutput{}}
	r := setupWith(t, func(l *loop.Loop, _ *spyRenderer) backend.Backend {
		b := headless.New(l)
		if inherited {
			b.InheritFrames()
		}
		o, err := b.AddNamedOutput("eDP-1", modesForInherit)
		if err != nil {
			t.Fatal(err)
		}
		if !inherited {
			if err := o.Commit(backend.OutputState{}); err != nil {
				t.Fatal(err)
			}
		}
		p.Backend = b
		return p
	}, func(cfg *Config) {
		cfg.Decor.BorderWidth = 0
		cfg.Animations = anim.MustResolve(anim.DefaultMotion())
	})
	r.on(func() {
		p.fading = func(o backend.Output) bool { return r.comp.entersUnderInherited(r.comp.output(o)) }
	})
	return r, p
}

func (r *rig) coverScreen(base *cxdg.XdgWmBase, size image.Point) {
	r.t.Helper()
	seen := &configures{}
	surface, err := r.wlComp.CreateSurface(&scales{})
	must(r.t, err)
	xdg, err := base.GetXdgSurface(acks{seen}, surface)
	must(r.t, err)
	top, err := xdg.GetToplevel(seen)
	must(r.t, err)
	must(r.t, top.SetAppID("cover"), surface.Commit())
	r.roundtrip()
	if len(seen.sizes) == 0 {
		r.t.Fatal("the window covering the screen got no configure")
	}
	_, pool := r.pool(size.X * size.Y * 4)
	buf, err := pool.CreateBuffer(&releases{}, 0, int32(size.X), int32(size.Y), int32(size.X*4), cw.WlShmFormatXrgb8888)
	must(r.t, err)
	must(r.t, xdg.AckConfigure(seen.serial), surface.Attach(buf, 0, 0), surface.DamageBuffer(0, 0, int32(size.X), int32(size.Y)), surface.Commit())
	r.roundtrip()
}

func (r *rig) waitForPresent(p *prober) {
	r.t.Helper()
	r.until("the first frame the compositor draws", func() bool { return p.firstPresent() >= 0 })
}

type probeTrail struct {
	events []probeEvent
	offs   []int
	ons    []int
	first  int
}

func (p *prober) trail() probeTrail {
	events := slices.Clone(p.events)
	ons := p.commits(backend.PoweredOn)
	return probeTrail{events: events, offs: p.commits(backend.PoweredOff), ons: ons, first: slices.IndexFunc(events, func(e probeEvent) bool { return e.kind == "present" })}
}

func (r *rig) trail(p *prober) probeTrail {
	r.t.Helper()
	var trail probeTrail
	r.on(func() { trail = p.trail() })
	return trail
}

func (tr probeTrail) String() string { return fmt.Sprint(tr.events) }

func (r *rig) wmBase() *cxdg.XdgWmBase {
	r.t.Helper()
	base, err := cxdg.NewXdgWmBase(r.client, 6, pongs{})
	must(r.t, err, r.registry.Bind(r.globals["xdg_wm_base"], base))
	return base
}

func TestAnInheritedModeIsCommittedOnceBeforeTheFirstFrame(t *testing.T) {
	r, p := remodesetRig(t, true)
	r.coverScreen(r.wmBase(), modesForInherit.Size)
	r.waitForPresent(p)
	tr := r.trail(p)
	if len(tr.offs) != 1 {
		t.Fatalf("taking over the mode eDP-1 inherited committed it %d times, want once: %v", len(tr.offs), tr)
	}
	on := tr.offs[0] + 1
	if on >= len(tr.events) || tr.events[on].kind != "commit" || tr.events[on].power != backend.PoweredOn {
		t.Fatalf("the power off at %d is followed by %v, want the power on that commits the same mode again", tr.offs[0], tr)
	}
	if tr.first < 0 || on >= tr.first {
		t.Fatalf("the mode eDP-1 inherited was committed at %d, not before the first frame it presents at %d", on, tr.first)
	}
	if !tr.events[tr.offs[0]].fading || !tr.events[on].fading {
		t.Fatalf("the power cycle that commits the mode eDP-1 inherited ran outside the fade over the frame it inherited: %v", tr)
	}
}

func TestAnOutputWhoseModeTheCompositorSetIsNotCommittedAgain(t *testing.T) {
	r, p := remodesetRig(t, false)
	r.coverScreen(r.wmBase(), modesForInherit.Size)
	r.waitForPresent(p)
	tr := r.trail(p)
	if len(tr.offs) != 0 {
		t.Fatalf("an output the compositor lit in its mode was powered off %d times: %v", len(tr.offs), tr)
	}
	if len(tr.ons) != 1 || tr.ons[0] > tr.first {
		t.Fatalf("an output the compositor lit in its mode was committed lit at %v, want the one that lit it before its first frame at %d: %v", tr.ons, tr.first, tr)
	}
}

func TestASecondEnableOfTheSameOutputIsNoCommitAgain(t *testing.T) {
	r, p := remodesetRig(t, true)
	r.coverScreen(r.wmBase(), modesForInherit.Size)
	r.waitForPresent(p)
	r.on(func() {
		if err := r.comp.SetPower(r.comp.outputs[0], false); err != nil {
			t.Fatal(err)
		}
	})
	r.on(func() {
		if err := r.comp.SetPower(r.comp.outputs[0], true); err != nil {
			t.Fatal(err)
		}
	})
	r.until("the frame after the output lights again", func() bool { return p.presents() > 1 })
	tr := r.trail(p)
	if len(tr.offs) != 2 || len(tr.ons) != 2 {
		t.Fatalf("the handover and the one power cycle the user asked for left %d off and %d on commits, want 2 and 2: %v", len(tr.offs), len(tr.ons), tr)
	}
	if tr.offs[0] > tr.first {
		t.Fatalf("the first power off came at %d, after the first frame at %d: %v", tr.offs[0], tr.first, tr)
	}
}

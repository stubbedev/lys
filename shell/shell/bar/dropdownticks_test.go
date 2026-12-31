package bar

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/network/secrets"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/sni"
)

// nestedRead is a read whose changes hide behind a pointer, a slice and
// a map.
type nestedRead struct {
	list    []string
	pointed *int
	byName  map[string]int
}

func readOf(item string, pointed, named int) nestedRead {
	return nestedRead{list: []string{item}, pointed: &pointed, byName: map[string]int{"a": named}}
}

// tickedReads are the two readers over read, each with what asks for a
// read that applies whatever it holds.
var tickedReads = []struct {
	name   string
	follow func(ctx ModuleContext, ticks chan struct{}, read func() nestedRead, apply func(nestedRead)) (ask func())
}{
	{"a dropdown's", func(ctx ModuleContext, ticks chan struct{}, read func() nestedRead, apply func(nestedRead)) func() {
		r := newRefresher(ctx, ctx.Life(), func(context.Context) nestedRead { return read() }, apply)
		followInto(ctx.Life(), "probe", tickSource(ticks), r)
		return r.request
	}},
	{"a module's", func(ctx ModuleContext, ticks chan struct{}, read func() nestedRead, apply func(nestedRead)) func() {
		r := newOffLoopRead(ctx, "probe", func(context.Context) (nestedRead, error) { return read(), nil }, apply)
		r.first()
		r.on(ticks, func() {})
		return r.request
	}},
}

// A tick whose read equals the last applies nothing, however deep the
// two are equal; one that differs anywhere applies, and so does a read
// someone asked for.
func TestATickAppliesOnlyAReadThatChanged(t *testing.T) {
	for _, reader := range tickedReads {
		t.Run(reader.name, func(t *testing.T) {
			ctx := newTestContext(t, config.Defaults())
			ticks := make(chan struct{})
			source := make(chan nestedRead, 1)
			var applied []string
			var ask func()
			read := func() nestedRead { return <-source }
			source <- readOf("a", 1, 1)
			doOnLoopOf(ctx, func() {
				ask = reader.follow(ctx, ticks, read, func(v nestedRead) {
					applied = append(applied, fmt.Sprintf("%s %d %d", v.list[0], *v.pointed, v.byName["a"]))
				})
			})
			tick := func() { ticks <- struct{}{} }
			for _, step := range []struct {
				value nestedRead
				start func()
			}{
				{readOf("a", 1, 1), tick},
				{readOf("b", 1, 1), tick},
				{readOf("b", 2, 1), tick},
				{readOf("b", 2, 2), tick},
				{readOf("b", 2, 2), tick},
				{readOf("b", 2, 2), func() { ask() }},
				{readOf("end", 2, 2), tick},
			} {
				step.start()
				source <- step.value
				waittest.Until(t, func() bool { return len(source) == 0 }, "the read to take its value")
				onHeadlessLoop(ctx.loop, func() bool { return true })
			}
			waitHeadless(t, ctx.loop, "the last read applied", func() bool { return strings.HasPrefix(applied[len(applied)-1], "end") })
			want := []string{"a 1 1", "b 1 1", "b 2 1", "b 2 2", "b 2 2", "end 2 2"}
			if got := onHeadlessLoop(ctx.loop, func() []string { return slices.Clone(applied) }); !slices.Equal(got, want) {
				t.Errorf("applied %q, want %q", got, want)
			}
		})
	}
}

// A prompt the user answered shows again when the agent asks the same
// once more, though no read in between saw it gone.
func TestTheNetworkDropdownShowsAPromptAskedAgain(t *testing.T) {
	agent := &fakeAgent{req: &secrets.Request{UUID: "u", Name: "vpn", Setting: "vpn", Fields: []secrets.Field{{Key: "password", Secret: true}}}}
	v, _, _ := newNetTestView(t, network.Snapshot{}, netDeps{agent: agent})
	settleNetReads(t, v)
	doOnLoopOf(v.ctx, func() {
		if !v.secret.Visible() {
			t.Error("the prompt does not show")
		}
		v.secret.apply(nil)
	})
	v.reads.tick()
	waitHeadless(t, v.ctx.loop, "the prompt again", v.secret.Visible)
}

// A slider left where the service refused to follow goes back on the
// next tick, which reads what it read before.
func TestAVolumeTheServiceRefusedGoesBackOnATick(t *testing.T) {
	v, src := openStreams(t, appStreamAt(1, "Zed", 40))
	app := func() *appVolumeItem { return v.apps.items.at(pulse.StreamKey{Index: 1, Type: pulse.StreamPlayback}) }
	waitHeadless(t, v.ctx.loop, "the app", func() bool { return app() != nil })
	for _, tc := range []struct {
		name   string
		slider func() *widgets.DebouncedSlider
		level  float64
	}{
		{"output", func() *widgets.DebouncedSlider { return v.output.slider }, 50},
		{"app", func() *widgets.DebouncedSlider { return app().slider }, 40},
	} {
		doOnLoopOf(v.ctx, func() { tc.slider().Reset(90) })
		src.ticks <- struct{}{}
		waitHeadless(t, v.ctx.loop, tc.name+" back at its level", func() bool { return tc.slider().Value() == tc.level })
	}
}

// The theme's palette changes under the modules it keeps: the next tick
// tints an override's icon in it, though the items are the same.
func TestTheTrayTintsItsIconsInANewPalette(t *testing.T) {
	cfg := config.Defaults()
	cfg.Systray.Overrides = []config.TrayItemOverride{{Name: "app", Color: new(config.TokenStatusError.Color())}}
	it := sni.Item{Bus: ":1.1", Path: "/a", ID: "app", IconName: "steam"}
	m, _, _ := newTrayForTest(t, cfg, &it)
	want := render.Color(0xff123456)
	doOnLoopOf(m.ctx, func() { m.ctx.Style.palette.Red = want })
	m.reads.tick()
	waitHeadless(t, m.ctx.loop, "the new red", func() bool { return m.entries[it.Key()].tint == want })
}

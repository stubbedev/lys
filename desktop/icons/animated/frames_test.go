package animated

import (
	"image"
	"image/draw"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/icons/iconname"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

// keyTransitions are, per icon lys draws from its own art or marks with
// a VPN, the state changes its goldens hold mid-flight.
var keyTransitions = map[string][][2]config.IconState{
	config.IdleInhibitAnimatedIcon: {
		{config.IdleInhibitActive, config.IdleInhibitInactive},
		{config.IdleInhibitInactive, config.IdleInhibitActive},
	},
	config.ControlCenterAnimatedIcon: {
		{config.ControlCenterClosed, config.ControlCenterOpen},
		{config.ControlCenterOpen, config.ControlCenterClosed},
	},
	config.TreemanAnimatedIcon: {
		{config.TreemanReady, config.TreemanPreparing},
		{config.TreemanPreparing, config.TreemanTearingDown},
		{config.TreemanReady, config.TreemanFailed},
		{config.TreemanFailed, config.TreemanReady},
		{config.TreemanReady, config.TreemanTearingDownPreparing},
		{config.TreemanPreparing, config.TreemanFailedPreparing},
		{config.TreemanFailedPreparing, config.TreemanFailed},
		{config.TreemanTearingDown, config.TreemanReady},
		{config.TreemanReady, config.TreemanFailedTearingDownPreparing},
	},
	config.WifiAnimatedIcon: {
		{config.WifiHigh, config.WifiHigh.MarkedBy(config.VpnMarkConnecting)},
		{config.WifiHigh.MarkedBy(config.VpnMarkConnecting), config.WifiHigh.MarkedBy(config.VpnMarkConnected)},
		{config.WifiLow.MarkedBy(config.VpnMarkConnected), config.WifiLow},
		{config.WifiZero.MarkedBy(config.VpnMarkConnected), config.WifiFull.MarkedBy(config.VpnMarkConnected)},
	},
	config.WiredAnimatedIcon: {
		{config.WiredConnected, config.WiredConnected.MarkedBy(config.VpnMarkConnecting)},
		{config.WiredConnected.MarkedBy(config.VpnMarkConnecting), config.WiredConnected.MarkedBy(config.VpnMarkConnected)},
		{config.WiredConnected.MarkedBy(config.VpnMarkConnected), config.WiredConnected},
	},
}

// keyFrameTimes are the moments after a state change a golden holds.
var keyFrameTimes = []time.Duration{80 * time.Millisecond, 160 * time.Millisecond, 240 * time.Millisecond, 400 * time.Millisecond}

// iconScales are the bar's icon at 1x and 2x.
var iconScales = []int{16, 32}

const settleBound = 3 * time.Second

func family(t *testing.T, name string) (Family, []byte) {
	t.Helper()
	i := slices.IndexFunc(Families(), func(f Family) bool { return f.Name == name })
	if i < 0 {
		t.Fatalf("no family %s", name)
	}
	f := Families()[i]
	data, err := f.Render(BundledSources())
	if err != nil {
		t.Fatal(err)
	}
	return f, data
}

func load(t *testing.T, data []byte, px int, w render.StrokeWeight) *render.StatefulIcon {
	t.Helper()
	ic, err := render.LoadStatefulSVG(data, px, px, w)
	if err != nil {
		t.Fatal(err)
	}
	return ic.Stateful()
}

func stateIndex(t *testing.T, st *render.StatefulIcon, s config.IconState) int {
	t.Helper()
	n, err := st.StateNamed(string(s))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

var ink = render.RGBA(0, 0, 0, 255)

// frameAt draws the icon at, after it changed from one state to another
// at 0.
func frameAt(t *testing.T, st *render.StatefulIcon, from, to config.IconState, at time.Duration, dst *image.RGBA) bool {
	t.Helper()
	p := render.NewIconPlayer(st, 0)
	p.Rest(stateIndex(t, st, from), 0)
	p.SetState(st, stateIndex(t, st, to), 0)
	return p.Draw(st, dst, at, ink)
}

// keyFrames is one row of the golden: every state at rest, then each
// key transition at each key time.
func keyFrames(t *testing.T, f Family, st *render.StatefulIcon, px int) []*image.RGBA {
	t.Helper()
	var out []*image.RGBA
	for _, s := range f.States {
		dst := image.NewRGBA(image.Rect(0, 0, px, px))
		frameAt(t, st, s, s, 0, dst)
		out = append(out, dst)
	}
	for _, pair := range keyTransitions[f.Name] {
		for _, at := range keyFrameTimes {
			dst := image.NewRGBA(image.Rect(0, 0, px, px))
			frameAt(t, st, pair[0], pair[1], at, dst)
			out = append(out, dst)
		}
	}
	return out
}

func goldenName(name string, w render.StrokeWeight) string {
	plain, _ := iconname.CutSymbolic(name)
	return plain + "-" + w.String()
}

// The icons lys draws from its own art, and the link icons a VPN marks,
// hold their key frames - every state, and the key transitions in
// flight - at 1x and 2x, at each weight.
func TestKeyFramesMatchTheGoldens(t *testing.T) {
	for name := range keyTransitions {
		t.Run(name, func(t *testing.T) {
			f, data := family(t, name)
			for _, w := range render.StrokeWeights() {
				const cell = 34
				cols := len(f.States) + len(keyTransitions[name])*len(keyFrameTimes)
				sheet := image.NewNRGBA(image.Rect(0, 0, cols*cell, len(iconScales)*cell))
				for row, px := range iconScales {
					for col, frame := range keyFrames(t, f, load(t, data, px, w), px) {
						at := image.Pt(col*cell+1, row*cell+1)
						draw.Draw(sheet, frame.Rect.Add(at), frame, image.Point{}, draw.Src)
					}
				}
				golden.Check(t, "testdata/golden", goldenName(name, w), sheet, golden.Tolerance{})
			}
		})
	}
}

// Every change between two states animates to the new state's picture
// and then parks: the player stops asking for frames, unless the new
// state loops, where it never does.
func TestEveryTransitionSettlesAndParks(t *testing.T) {
	for name := range keyTransitions {
		t.Run(name, func(t *testing.T) {
			f, data := family(t, name)
			looping := loopingStates(f)
			for _, w := range render.StrokeWeights() {
				st := load(t, data, 16, w)
				rest := image.NewRGBA(image.Rect(0, 0, 16, 16))
				dst := image.NewRGBA(rest.Rect)
				for _, from := range f.States {
					for _, to := range f.States {
						if from == to {
							continue
						}
						frameAt(t, st, to, to, 0, rest)
						p := render.NewIconPlayer(st, 0)
						p.Rest(stateIndex(t, st, from), 0)
						p.SetState(st, stateIndex(t, st, to), 0)
						if !p.Draw(st, dst, 0, ink) {
							t.Errorf("%s: %s to %s does not animate", w, from, to)
						}
						parked := time.Duration(-1)
						for at := time.Duration(0); at <= settleBound; at += 10 * time.Millisecond {
							if !p.Draw(st, dst, at, ink) {
								parked = at
								break
							}
						}
						switch {
						case slices.Contains(looping, to) && parked >= 0:
							t.Errorf("%s: %s to %s parks at %v in a looping state", w, from, to, parked)
						case !slices.Contains(looping, to) && parked < 0:
							t.Errorf("%s: %s to %s still moves after %v", w, from, to, settleBound)
						case !slices.Contains(looping, to) && !slices.Equal(dst.Pix, rest.Pix):
							t.Errorf("%s: %s to %s parks on another picture than %s at rest", w, from, to, to)
						}
					}
				}
			}
		})
	}
}

func loopingStates(f Family) []config.IconState {
	var out []config.IconState
	for _, l := range f.Layers {
		if l.Loop != nil {
			out = append(out, l.States...)
		}
	}
	return out
}

// Drawing a frame in flight allocates nothing, at either weight.
func TestAFrameInFlightAllocatesNothing(t *testing.T) {
	for name, pairs := range keyTransitions {
		_, data := family(t, name)
		for _, w := range render.StrokeWeights() {
			st := load(t, data, 32, w)
			p := render.NewIconPlayer(st, 0)
			p.Rest(stateIndex(t, st, pairs[0][0]), 0)
			p.SetState(st, stateIndex(t, st, pairs[0][1]), 0)
			dst := image.NewRGBA(image.Rect(0, 0, 32, 32))
			at := time.Duration(0)
			if allocs := testbuild.AllocsPerRun(50, func() {
				at += 4 * time.Millisecond
				p.Draw(st, dst, at, ink)
			}); allocs != 0 {
				t.Errorf("%s at %s: %v allocations per frame, want none", name, w, allocs)
			}
		}
	}
}

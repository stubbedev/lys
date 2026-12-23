package outputs_test

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

type live struct {
	t       *testing.T
	mu      sync.Mutex
	heads   []outputs.Head
	control outputs.Control
	wm      *wmclient.Client
	first   string
	second  string
}

func startLive(t *testing.T) *live {
	t.Helper()
	wm := lyswmtest.Headless(t)
	second, err := wm.CreateOutput(t.Context(), wmipc.CreateOutputParams{Mode: wmipc.Mode{Width: 640, Height: 480, RefreshMHz: 60000}, Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	l := &live{t: t, wm: wm, second: second}
	m, err := outputs.Connect(func(heads []outputs.Head) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.heads = heads
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	l.control = outputs.NewControl(m, outputs.LysWM{WM: wm})
	l.until("both outputs as heads", func(v outputs.View) bool { return len(v.Heads) == 2 })
	l.first = slices.DeleteFunc(slices.Clone(l.view().Heads), func(h outputs.Head) bool { return h.Name == second })[0].Name
	return l
}

func (l *live) view() outputs.View {
	l.t.Helper()
	o, err := l.wm.Outputs(l.t.Context())
	if err != nil {
		l.t.Fatal(err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return outputs.View{Heads: slices.Clone(l.heads), Outputs: o}
}

func (l *live) until(what string, done func(outputs.View) bool) {
	l.t.Helper()
	waittest.UntilSlow(l.t, func() bool { return done(l.view()) }, what)
}

func (l *live) output(v outputs.View, name string) wmipc.Output {
	i := slices.IndexFunc(v.Outputs, func(o wmipc.Output) bool { return o.Name == name })
	if i < 0 {
		return wmipc.Output{}
	}
	return v.Outputs[i]
}

func (l *live) head(v outputs.View, name string) outputs.Head {
	i := slices.IndexFunc(v.Heads, func(h outputs.Head) bool { return h.Name == name })
	if i < 0 {
		return outputs.Head{}
	}
	return v.Heads[i]
}

func (l *live) must(undo outputs.Undo, err error) outputs.Undo {
	l.t.Helper()
	if err != nil {
		l.t.Fatal(err)
	}
	return undo
}

func TestOnLysWMAnOutputRotatesMirrorsAndTurnsPrimaryAndEachUndoes(t *testing.T) {
	l := startLive(t)
	undo := l.must(l.control.Edit(l.view(), l.second, outputs.Rotate(outputs.Rotate90)))
	l.until("the rotated head", func(v outputs.View) bool { return l.head(v, l.second).Transform == outputs.Rotate90 })
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	l.until("the upright head", func(v outputs.View) bool { return l.head(v, l.second).Transform == outputs.Normal })

	undo = l.must(l.control.Edit(l.view(), l.second, outputs.Scale(2)))
	l.until("the scaled head", func(v outputs.View) bool { return l.head(v, l.second).Scale == 2 })
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	l.until("the head at its scale", func(v outputs.View) bool { return l.head(v, l.second).Scale == 1 })

	undo = l.must(l.control.Mirror(l.view(), l.second, l.first))
	l.until("the mirror", func(v outputs.View) bool { return l.output(v, l.second).MirrorOf == l.first })
	if _, err := l.control.Mirror(l.view(), l.first, l.second); !errors.Is(err, wmipc.ErrNoOutputLit) {
		t.Fatalf("mirroring the only output that shows the desktop: %v, want wmipc.ErrNoOutputLit", err)
	}
	if _, err := l.control.Edit(l.view(), l.first, outputs.TurnOff()); !errors.Is(err, wmipc.ErrNoOutputLit) {
		t.Fatalf("turning off the only output that shows the desktop: %v, want wmipc.ErrNoOutputLit", err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	l.until("the mirror undone", func(v outputs.View) bool {
		return l.output(v, l.second).MirrorOf == "" && l.head(v, l.second).Enabled
	})

	undo = l.must(l.control.MakePrimary(l.view(), l.second))
	l.until("the second output primary", func(v outputs.View) bool { return l.output(v, l.second).Primary })
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	l.until("no output primary", func(v outputs.View) bool {
		return !slices.ContainsFunc(v.Outputs, func(o wmipc.Output) bool { return o.Primary })
	})

	undo = l.must(l.control.Edit(l.view(), l.second, outputs.TurnOff()))
	l.until("the second output off", func(v outputs.View) bool { return !l.head(v, l.second).Enabled })
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	l.until("the second output on again", func(v outputs.View) bool { return l.head(v, l.second).Enabled })
}

package xkb_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/wm/internal/testenv"
)

func BenchmarkKeyEvent(b *testing.B) {
	km, err := testenv.XKBCompiler(b).Compile(layouts)
	if err != nil {
		b.Fatal(err)
	}
	st := km.NewState()
	b.ReportAllocs()
	for b.Loop() {
		st.Key(evdev.KeyA, true)
		_ = st.Keysym(evdev.KeyA)
		_ = st.Modifiers()
		_ = st.Locks()
		st.Key(evdev.KeyA, false)
	}
}

func TestKeyEventAllocatesNothing(t *testing.T) {
	st := state(t)
	if n := testbuild.AllocsPerRun(100, func() {
		st.Key(evdev.KeyA, true)
		_ = st.Keysym(evdev.KeyA)
		_ = st.Modifiers()
		_ = st.Locks()
		st.Key(evdev.KeyA, false)
	}); n != 0 {
		t.Errorf("a key event allocated %v times", n)
	}
}

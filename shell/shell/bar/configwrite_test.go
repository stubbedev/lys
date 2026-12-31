package bar

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/shell/internal/apptest"
)

func TestAConfigChangeWithoutAServiceSaysSo(t *testing.T) {
	var got error
	called := false
	ModuleContext{}.changeConfig(config.Set("modules.recorder.microphone", true), func(err error) { got, called = err, true })
	if !called || got == nil || !strings.Contains(got.Error(), "modules.recorder.microphone") {
		t.Errorf("done called %v with %v, want an error naming the path", called, got)
	}
}

func TestAConfigChangeHandsTheOutcomeToTheLoop(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	failure := errors.New("config: save: disk full")
	for _, want := range []error{nil, failure} {
		ctx.WriteConfig = func(_ []config.Change, done func(error)) { go done(want) }
		heard := make(chan error, 1)
		onHeadlessLoop(ctx.loop, func() bool {
			ctx.changeConfig(config.Set("modules.nightlight.temperature", int64(3200)), func(err error) { heard <- err })
			return true
		})
		if got := apptest.Answer(t, "the outcome on the loop", heard); !errors.Is(got, want) {
			t.Errorf("done heard %v, want %v", got, want)
		}
	}
}

func TestASaveIsHeardAfterItsOwnWriteRetiredTheGeneration(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	failure := errors.New("config: save: disk full")
	ctx.WriteConfig = func(_ []config.Change, done func(error)) {
		ctx.gen.retire()
		go done(failure)
	}
	heard := make(chan error, 1)
	onHeadlessLoop(ctx.loop, func() bool {
		ctx.changeConfig(dockPin("firefox"), func(err error) { heard <- err })
		return true
	})
	if got := apptest.Answer(t, "the outcome of a write that remounted the bars", heard); !errors.Is(got, failure) {
		t.Errorf("done heard %v, want %v", got, failure)
	}
	ran := false
	ctx.Invoke(func() { ran = true })
	if ran {
		t.Error("work other than a save's outcome ran for the retired generation")
	}
}

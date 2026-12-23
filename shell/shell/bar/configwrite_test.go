package bar

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/shell/internal/apptest"
)

func TestBarsAffected(t *testing.T) {
	base := config.Defaults()
	same := config.Defaults()
	if barsAffected(base, same) {
		t.Error("identical configs rebuild the bars")
	}
	capture := config.Defaults()
	capture.Recorder.Microphone = !base.Recorder.Microphone
	capture.Recorder.MicrophoneDevice = "mic0"
	capture.Recorder.WebcamX, capture.Recorder.WebcamY = 33, 66
	capture.Recorder.WebcamEnabled = !base.Recorder.WebcamEnabled
	if barsAffected(base, capture) {
		t.Error("recorder capture settings rebuild the bars")
	}
	tone := config.Defaults()
	tone.Launcher.Emoji.SkinTone = config.SkinToneDark
	if barsAffected(base, tone) {
		t.Error("the emoji skin tone picked in the launcher rebuilds the bars")
	}
	strength := config.Defaults()
	strength.Nightlight.Temperature = 3200
	if barsAffected(base, strength) {
		t.Error("the night light strength the brightness dropdown writes rebuilds the bars")
	}
	sized := config.Defaults()
	width := config.Px(480)
	sized.Dropdowns.Audio.Width = &width
	if barsAffected(base, sized) {
		t.Error("a dropdown size, which a drag of the dropdown writes, rebuilds the bars")
	}
	gamma := config.Defaults()
	gamma.Nightlight.Gamma = 80
	if !barsAffected(base, gamma) {
		t.Error("a night light gamma change does not rebuild the bars")
	}
	icon := config.Defaults()
	icon.Recorder.IconIdle = "other"
	if !barsAffected(base, icon) {
		t.Error("a recorder icon change does not rebuild the bars")
	}
	loc := config.Defaults()
	loc.Bar.Location = config.LocationBottom
	if !barsAffected(base, loc) {
		t.Error("a bar change does not rebuild the bars")
	}
	if !barsAffected(nil, base) {
		t.Error("no previous config must rebuild")
	}
	// The scrubbed fields are scrubbed on copies, not the live configs.
	if capture.Recorder.MicrophoneDevice != "mic0" {
		t.Error("barsAffected mutated its argument")
	}
}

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

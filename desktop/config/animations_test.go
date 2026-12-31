package config

import (
	"errors"
	"strings"
	"testing"
)

func TestReducedMotionTurnsEveryTransitionIntoAFade(t *testing.T) {
	a := DefaultsAnimations()
	slide, none := AnimationSlideUp, AnimationNone
	a.Transition = AnimationBounce
	a.Launcher.Enter = &slide
	a.Dialog.Enter = &none
	if got := a.TransitionFor(AnimLauncher, Entering); got != AnimationSlideUp {
		t.Fatalf("launcher without reduced motion: %v", got)
	}
	a.ReducedMotion = true
	for _, s := range []AnimSurface{AnimNotifications, AnimOsd, AnimLauncher, AnimPower} {
		for _, d := range []AnimDirection{Entering, Exiting} {
			if got := a.TransitionFor(s, d); got != AnimationFade {
				t.Errorf("surface %d %v: %v", s, d, got)
			}
			if a.DurationFor(s, d) == 0 {
				t.Errorf("surface %d %v has no fade", s, d)
			}
		}
	}
	if got := a.TransitionFor(AnimDialog, Entering); got != AnimationNone {
		t.Errorf("a surface set to none: %v", got)
	}
	if a.PagesSlide() {
		t.Error("pages still slide")
	}
	if css := a.CSSOverrides(); !strings.Contains(css, "--cfg-anim-media-spin: 0s") || strings.Contains(css, "--duration-normal: 0ms") {
		t.Errorf("indicators should stop and colour fades stay: %s", css)
	}
	a.ReducedMotion, a.Enabled = true, false
	if got := a.TransitionFor(AnimLauncher, Entering); got != AnimationNone {
		t.Errorf("animations off: %v", got)
	}
}

func TestTheOwningCompositorDecidesAndTheKeySaysItHasNoEffect(t *testing.T) {
	var warnings []Diagnostic
	s := Load(t.TempDir(), func(d Diagnostic) { warnings = append(warnings, d) })
	var heard int
	s.Subscribe(s.Config(), func(next *Config) {
		if next.Animations.Reduced() {
			heard++
		}
	})
	s.SetSessionReducedMotion(true)
	s.SetSessionReducedMotion(true)
	if heard != 1 || !s.Config().Animations.Reduced() {
		t.Fatalf("heard %d, reduced %v", heard, s.Config().Animations.Reduced())
	}
	if len(warnings) != 0 {
		t.Fatalf("warned with the key unset: %v", warnings)
	}
	if err := s.SetByPath("animations.duration-ms", ParseCLIValue("99")); err != nil {
		t.Fatal(err)
	}
	if !s.Config().Animations.Reduced() {
		t.Error("a config change forgot the compositor's say")
	}

	s.SetSessionReducedMotion(false)
	if err := s.SetByPath(reducedMotionKey, true); err != nil {
		t.Fatal(err)
	}
	if s.Config().Animations.Reduced() {
		t.Error("the key overruled the owning compositor")
	}
	if len(warnings) != 1 || warnings[0].Kind != DiagnosticWarning || warnings[0].Field("key") != reducedMotionKey || !strings.Contains(warnings[0].Hint, "animations.reduced_motion") {
		t.Fatalf("warnings %+v", warnings)
	}
	if err := s.SetByPath("animations.duration-ms", ParseCLIValue("98")); err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 {
		t.Errorf("warned again with the key unchanged: %v", warnings)
	}
	if err := s.SetByPath(reducedMotionKey, false); err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 2 {
		t.Errorf("no warning for the key's new value: %v", warnings)
	}

	if err := s.SetByPath(reducedMotionKey, true); err != nil {
		t.Fatal(err)
	}
	warned := len(warnings)
	s.ClearSessionReducedMotion()
	if !s.Config().Animations.Reduced() {
		t.Error("the key does not count once the compositor has gone")
	}
	if len(warnings) != warned {
		t.Errorf("warned with no compositor: %v", warnings[warned:])
	}
	s.SetSessionReducedMotion(false)
	if len(warnings) != warned+1 {
		t.Errorf("no warning when a compositor takes the setting over a set key: %v", warnings)
	}
}

// Whatever the user asks of every surface, menus and dropdowns stay
// still while the notifications and the OSD move both ways; a duration of
// their own moves them.
func TestMenusAndDropdownsAreInstantUnlessTheirOwnKeysSayOtherwise(t *testing.T) {
	for yaml, transition := range map[string]AnimationType{
		"{}":                 AnimationFade,
		"{transition: fade}": AnimationFade,
		"{transition: zoom, enter: zoom, exit: zoom}":                                                                        AnimationZoom,
		"{duration-ms: 900, enter-duration-ms: 700, exit-duration-ms: 800}":                                                  AnimationFade,
		"{enabled: true, reduced-motion: true, duration-ms: 900, transition: slide-down, exit: slide-up, ui-duration-ms: 9}": AnimationFade,
	} {
		cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "animations: "+yaml+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		a := cfg.Animations
		for _, d := range []AnimDirection{Entering, Exiting} {
			for name, s := range map[string]AnimSurface{"menu": AnimMenu, "dropdown": AnimDropdown} {
				if ms, tr := a.DurationFor(s, d), a.TransitionFor(s, d); ms != 0 || tr != AnimationNone {
					t.Errorf("animations %s: a %s %v by %v over %dms, want none", yaml, name, d, tr, ms)
				}
			}
			for name, s := range map[string]AnimSurface{"notification": AnimNotifications, "OSD": AnimOsd} {
				if ms, tr := a.DurationFor(s, d), a.TransitionFor(s, d); ms == 0 || tr == AnimationNone {
					t.Errorf("animations %s: the %s %v by %v over %dms, want it to move", yaml, name, d, tr, ms)
				}
			}
		}
		if got := a.TransitionFor(AnimOsd, Entering); got != transition {
			t.Errorf("animations %s: the OSD enters by %v, want %v", yaml, got, transition)
		}
	}

	for yaml, want := range map[string]uint32{
		"{menu: {enter: slide-down}, dropdown: {enter: slide-down}}":                                               uint32(DefaultsAnimations().Duration),
		"{menu: {enter: slide-down, enter-duration-ms: 90}, dropdown: {enter: slide-down, enter-duration-ms: 90}}": 90,
	} {
		cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "animations: "+yaml+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		for name, s := range map[string]AnimSurface{"menu": AnimMenu, "dropdown": AnimDropdown} {
			if ms, tr := cfg.Animations.DurationFor(s, Entering), cfg.Animations.TransitionFor(s, Entering); ms != want || tr != AnimationSlideDown {
				t.Errorf("animations %s: a %s enters by %v over %dms, want slide-down over %d", yaml, name, tr, ms, want)
			}
		}
	}

	long, slide := AnimationMS(700), AnimationSlideDown
	for name, s := range map[string]AnimSurface{"menu": AnimMenu, "dropdown": AnimDropdown} {
		a := DefaultsAnimations()
		own := SurfaceAnimation{EnterDuration: &long, Enter: &slide}
		a.Menu, a.Dropdown = own, own
		if ms, tr := a.DurationFor(s, Entering), a.TransitionFor(s, Entering); ms != 700 || tr != AnimationSlideDown {
			t.Errorf("a configured %s enters by %v over %dms, want slide-down over 700", name, tr, ms)
		}
		a.Enabled = false
		if ms, tr := a.DurationFor(s, Entering), a.TransitionFor(s, Entering); ms != 0 || tr != AnimationNone {
			t.Errorf("animations off: a configured %s enters by %v over %dms, want none", name, tr, ms)
		}
	}
}

func TestAnInvalidMenuAnimationFailsAndKeepsMenusInstant(t *testing.T) {
	for raw, wantErr := range map[string]string{
		"{enter-duration-ms: -5}":   "invalid value: integer `-5`, expected u32",
		"{enter: wobble}":           "unknown variant `wobble`",
		"{enter-duration-ms: soon}": `invalid type: string "soon", expected u32`,
	} {
		path := writeFile(t, t.TempDir(), "config.yaml", "animations:\n  menu: "+raw+"\n")
		cfg, err := LoadFile(path)
		var d Diagnostic
		if !errors.As(err, &d) || !strings.HasPrefix(d.Field("Field"), "animations.menu") || !strings.Contains(d.Field("Error"), wantErr) {
			t.Errorf("menu %s: error %v, want %q at animations.menu", raw, err, wantErr)
		}
		if got := cfg.Animations.DurationFor(AnimMenu, Entering); got != 0 {
			t.Errorf("menu %s: a rejected value left a %dms enter, want the instant default", raw, got)
		}
	}
}

func TestAnimationDurationsClampToTheirMaximum(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, t.TempDir(), "config.yaml", "animations:\n"+
		"  duration-ms: 4294967295\n  ui-duration-ms: 20000\n  interaction-duration-ms: 5000\n  enter-duration-ms: 10001\n"+
		"  notifications:\n    exit-duration-ms: 999999\n"))
	if err != nil {
		t.Fatal(err)
	}
	a := cfg.Animations
	if a.Duration != AnimationMSMax || a.UIDuration != AnimationMSMax || *a.EnterDuration != AnimationMSMax || *a.Notifications.ExitDuration != AnimationMSMax {
		t.Errorf("duration %d, ui %d, enter %d, notifications exit %d: want each clamped to %d",
			a.Duration, a.UIDuration, *a.EnterDuration, *a.Notifications.ExitDuration, AnimationMSMax)
	}
	if a.InteractionDuration != 5000 {
		t.Errorf("interaction-duration-ms 5000 became %d", a.InteractionDuration)
	}
}

func TestAnimationDurationFieldsCarryTheirRange(t *testing.T) {
	for _, path := range []string{"animations.duration-ms", "animations.ui-duration-ms", "animations.interaction-duration-ms", "animations.enter-duration-ms", "animations.osd.exit-duration-ms"} {
		m, ok := Field(path)
		if !ok || m.Kind != FieldInt || m.Min != 0 || m.Max != float64(AnimationMSMax) {
			t.Errorf("Field(%s) = %+v %v, want an int from 0 to %d", path, m, ok, AnimationMSMax)
		}
	}
}

func TestTransientSurfacesLiftAwayByDefaultAndEnterAsBefore(t *testing.T) {
	a := DefaultsAnimations()
	for _, s := range []AnimSurface{AnimOsd, AnimSharePicker, AnimPower, AnimDialog, AnimFileChooser, AnimPrint, AnimLock, AnimLauncher} {
		if got := a.TransitionFor(s, Exiting); got != AnimationLift {
			t.Errorf("surface %d leaves by %v, want lift", s, got)
		}
		if got := a.TransitionFor(s, Entering); got != AnimationFade {
			t.Errorf("surface %d enters by %v, want fade", s, got)
		}
	}
	// The popups hang off the right of the screen: a card moves in from
	// the right edge at its full width, and leaves by the same lift as
	// every other transient surface.
	if got := a.TransitionFor(AnimNotifications, Entering); got != AnimationSlideLeft {
		t.Errorf("a notification card enters by %v, want the slide from the right edge", got)
	}
	if got := a.TransitionFor(AnimNotifications, Exiting); got != AnimationLift {
		t.Errorf("a notification card leaves by %v, want lift", got)
	}
	slide := AnimationSlideDown
	a.Osd.Exit = &slide
	if got := a.TransitionFor(AnimOsd, Exiting); got != AnimationSlideDown {
		t.Errorf("an OSD exit set to slide-down leaves by %v", got)
	}
	a.ReducedMotion = true
	if got := a.TransitionFor(AnimNotifications, Exiting); got != AnimationFade {
		t.Errorf("under reduced motion a lift leaves by %v, want fade", got)
	}
}

func TestALiftExitParsesAndAnUnknownOneFails(t *testing.T) {
	s := Load(t.TempDir(), func(Diagnostic) {})
	if err := s.SetByPath("animations.notifications.exit", ParseCLIValue("lift")); err != nil {
		t.Fatal(err)
	}
	if got := s.Config().Animations.Notifications.Exit; got == nil || *got != AnimationLift {
		t.Errorf("notifications.exit = %v, want lift", got)
	}
	err := s.SetByPath("animations.notifications.exit", ParseCLIValue("lift-off"))
	if err == nil || !strings.Contains(err.Error(), "unknown variant `lift-off`") {
		t.Errorf("an unknown exit: %v", err)
	}
}

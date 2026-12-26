package reveal

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTransitionCoversEveryStyle(t *testing.T) {
	for style, want := range map[config.AnimationType]widget.RevealTransition{
		config.AnimationNone: widget.RevealNone, config.AnimationFade: widget.RevealFade,
		config.AnimationSlideUp: widget.RevealSlideUp, config.AnimationSlideDown: widget.RevealSlideDown,
		config.AnimationSlideLeft: widget.RevealSlideLeft, config.AnimationSlideRight: widget.RevealSlideRight,
		config.AnimationSwingUp: widget.RevealSwingUp, config.AnimationSwingDown: widget.RevealSwingDown,
		config.AnimationSwingLeft: widget.RevealSwingLeft, config.AnimationSwingRight: widget.RevealSwingRight,
		config.AnimationBounce: widget.RevealBounce, config.AnimationGenie: widget.RevealGenie,
		config.AnimationZoom: widget.RevealZoom, config.AnimationRotate: widget.RevealRotate,
		config.AnimationFlip: widget.RevealFlip, config.AnimationLift: widget.RevealLift,
	} {
		if got := Transition(style); got != want {
			t.Errorf("%s: %v, want %v", style, got, want)
		}
	}
}

func TestArmResolvesTheCascade(t *testing.T) {
	anims := config.DefaultsAnimations()
	exit := config.AnimationZoom
	anims.Osd.Exit = &exit
	r := widget.NewRevealer(nil)
	Arm(r, anims, config.AnimOsd, config.Exiting)
	if r.Transition() != widget.RevealZoom {
		t.Errorf("osd exit = %v, want its own zoom", r.Transition())
	}
	Arm(r, anims, config.AnimOsd, config.Entering)
	if r.Transition() != widget.RevealFade {
		t.Errorf("osd enter = %v, want the base fade", r.Transition())
	}
	Arm(r, anims, config.AnimNotifications, config.Exiting)
	if r.Transition() != widget.RevealLift {
		t.Errorf("notifications exit = %v, want the default lift", r.Transition())
	}
	anims.Enabled = false
	Arm(r, anims, config.AnimOsd, config.Exiting)
	if r.Transition() != widget.RevealNone {
		t.Errorf("disabled = %v, want none", r.Transition())
	}
}

func TestHide(t *testing.T) {
	anims := config.DefaultsAnimations()

	// Nothing showing: done at once.
	done := 0
	Hide(widget.NewRevealer(nil), anims, config.AnimOsd, func() { done++ })
	if done != 1 {
		t.Errorf("hiding a hidden revealer: %d dones, want 1", done)
	}

	// Showing: done once the exit lands.
	r := widget.NewRevealer(nil)
	Show(r, anims, config.AnimOsd)
	r.Finish()
	done = 0
	Hide(r, anims, config.AnimOsd, func() { done++ })
	if done != 0 {
		t.Fatal("done before the exit played")
	}
	r.Finish()
	if done != 1 {
		t.Errorf("after the exit: %d dones, want 1", done)
	}

	// A Show interrupting the exit cancels done.
	done = 0
	Show(r, anims, config.AnimOsd)
	r.Finish()
	Hide(r, anims, config.AnimOsd, func() { done++ })
	Show(r, anims, config.AnimOsd)
	r.Finish()
	if done != 0 {
		t.Errorf("an interrupted exit ran done %d times", done)
	}
	Hide(r, anims, config.AnimOsd, nil) // a nil done is allowed
	r.Finish()
}

func TestPopoverMotionFollowsAnimationsMenu(t *testing.T) {
	ms := func(n config.AnimationMS) *config.AnimationMS { return &n }
	kind := func(k config.AnimationType) *config.AnimationType { return &k }
	for _, tc := range []struct {
		name string
		set  func(*config.AnimationsConfig)
		want app.PopoverMotion
	}{
		{"menus are instant by default", func(*config.AnimationsConfig) {}, app.PopoverMotion{}},
		{"the global durations leave menus instant", func(a *config.AnimationsConfig) {
			a.Duration, a.EnterDuration, a.ExitDuration = 900, ms(700), ms(800)
		}, app.PopoverMotion{}},
		{"a long menu duration fades in and lifts out by default", func(a *config.AnimationsConfig) {
			a.Menu.EnterDuration, a.Menu.ExitDuration = ms(400), ms(250)
		}, app.PopoverMotion{Enter: 400 * time.Millisecond, Exit: 250 * time.Millisecond, ExitVisual: anim.VisualLift}},
		{"a fade exit only fades", func(a *config.AnimationsConfig) {
			a.Menu.EnterDuration, a.Menu.ExitDuration, a.Menu.Exit = ms(400), ms(250), kind(config.AnimationFade)
		}, app.PopoverMotion{Enter: 400 * time.Millisecond, Exit: 250 * time.Millisecond}},
		{"a moving transition grows the menu in and its exit still lifts", func(a *config.AnimationsConfig) {
			a.Menu.EnterDuration, a.Menu.ExitDuration, a.Menu.Enter = ms(400), ms(250), kind(config.AnimationSlideDown)
		}, app.PopoverMotion{Enter: 400 * time.Millisecond, Exit: 250 * time.Millisecond, EnterVisual: anim.VisualGrow, ExitVisual: anim.VisualLift}},
		{"a moving exit shrinks the menu back into its anchor", func(a *config.AnimationsConfig) {
			a.Menu.ExitDuration, a.Menu.Exit = ms(250), kind(config.AnimationZoom)
		}, app.PopoverMotion{Exit: 250 * time.Millisecond, ExitVisual: anim.VisualGrow}},
		{"menu.exit lift lifts whatever the global exit", func(a *config.AnimationsConfig) {
			a.Exit = kind(config.AnimationSlideUp)
			a.Menu.ExitDuration, a.Menu.Exit = ms(250), kind(config.AnimationLift)
		}, app.PopoverMotion{Exit: 250 * time.Millisecond, ExitVisual: anim.VisualLift}},
		{"reduced motion fades a moving or lifting transition", func(a *config.AnimationsConfig) {
			a.Menu.EnterDuration, a.Menu.ExitDuration, a.Menu.Enter, a.ReducedMotion = ms(400), ms(250), kind(config.AnimationZoom), true
		}, app.PopoverMotion{Enter: 400 * time.Millisecond, Exit: 250 * time.Millisecond}},
		{"a none transition is instant whatever its duration", func(a *config.AnimationsConfig) {
			a.Menu.EnterDuration, a.Menu.ExitDuration, a.Menu.Enter = ms(400), ms(300), kind(config.AnimationNone)
		}, app.PopoverMotion{Exit: 300 * time.Millisecond, ExitVisual: anim.VisualLift}},
		{"animations off make a long menu instant", func(a *config.AnimationsConfig) {
			a.Menu.EnterDuration, a.Menu.ExitDuration, a.Enabled = ms(400), ms(300), false
		}, app.PopoverMotion{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := config.DefaultsAnimations()
			tc.set(&a)
			if got := PopoverMotion(a); got != tc.want {
				t.Errorf("popover motion %+v, want %+v", got, tc.want)
			}
		})
	}
}

// By the shell's defaults and whatever is set for every surface, a menu
// or a dropdown asks for no frame showing or leaving, and leaves no room
// for a motion it does not play, while a notification and the OSD move
// both ways. A duration of its own moves a dropdown and a menu.
func TestOnlyWhatIsNoMenuOrDropdownMovesByDefault(t *testing.T) {
	const frame = 16 * time.Millisecond
	ms := func(n config.AnimationMS) *config.AnimationMS { return &n }
	own := config.SurfaceAnimation{EnterDuration: ms(200), ExitDuration: ms(200)}
	for _, tc := range []struct {
		name  string
		set   func(*config.AnimationsConfig)
		still bool
	}{
		{"defaults", func(*config.AnimationsConfig) {}, true},
		{"a transition set", func(a *config.AnimationsConfig) { a.Transition = config.AnimationFade }, true},
		{"durations and transitions set", func(a *config.AnimationsConfig) {
			lift := config.AnimationLift
			a.Transition, a.Enter, a.Exit = config.AnimationZoom, &lift, &lift
			a.Duration, a.EnterDuration, a.ExitDuration = 900, ms(700), ms(800)
		}, true},
		{"reduced motion", func(a *config.AnimationsConfig) { a.ReducedMotion = true }, true},
		{"durations of their own", func(a *config.AnimationsConfig) { a.Menu, a.Dropdown = own, own }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			anims := config.DefaultsAnimations()
			tc.set(&anims)
			if m := PopoverMotion(anims); (m.Enter == 0 && m.Exit == 0) != tc.still {
				t.Errorf("menus move as %+v, want them still: %v", m, tc.still)
			}
			for name, surface := range map[string]struct {
				s     config.AnimSurface
				still bool
			}{
				"dropdown":     {config.AnimDropdown, tc.still},
				"notification": {config.AnimNotifications, false},
				"OSD":          {config.AnimOsd, false},
			} {
				now := time.Unix(1750000000, 0)
				clock := anim.NewClock(func() time.Time { return now })
				rev := widget.NewRevealer(widget.NewSpacer(80, 40))
				stop := widget.Host(rev, clock)
				frames := func() (n int) {
					for ; clock.Active() && n < 1000; n++ {
						now = now.Add(frame)
						clock.Tick(now)
					}
					return n
				}
				Show(rev, anims, surface.s)
				if n := frames(); (n == 0) != surface.still || rev.Progress() != 1 {
					t.Errorf("%s: shows over %d frames to %v, want it still: %v", name, n, rev.Progress(), surface.still)
				}
				gone := false
				Hide(rev, anims, surface.s, func() { gone = true })
				if gone != surface.still {
					t.Errorf("%s: gone in the frame it closes: %v, want %v", name, gone, surface.still)
				}
				if n := frames(); (n == 0) != surface.still || !gone {
					t.Errorf("%s: leaves over %d frames, gone %v, want it still: %v", name, n, gone, surface.still)
				}
				stop()
			}
		})
	}
}

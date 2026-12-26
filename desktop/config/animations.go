package config

import (
	"fmt"
	"math"
	"time"
)

// AnimationsConfig is the [animations] section
// (crates/wayle-config/src/schemas/animations/mod.rs).
//
// Enter/exit and change animations for transient surfaces.
type AnimationsConfig struct {
	// Enable enter/exit animations (OSD, toasts, notifications) and
	// icon-change crossfades. When disabled, surfaces appear instantly.
	Enabled bool `cfg:"enabled"`
	// Replace motion with fades in the shell and, through the portal's
	// reduced-motion setting, in apps: surfaces fade instead of sliding,
	// swinging or bouncing, and looping indicators stop. Under lys-wm this
	// key has no effect and says so: lys-wm's `animations.reduced_motion`
	// owns the setting for the whole desktop.
	ReducedMotion bool `cfg:"reduced-motion"`
	// Animation duration in milliseconds.
	Duration AnimationMS `cfg:"duration"`
	// Transition style used for enter/exit of the OSD, toasts, and
	// notification cards. Base fallback for every surface and direction
	// `enter` and `exit` leave unset.
	Transition AnimationType `cfg:"transition"`
	// Global enter transition. Unset → `transition`.
	Enter *AnimationType `cfg:"enter"`
	// Global exit transition: `lift` unless set.
	Exit *AnimationType `cfg:"exit"`
	// Global enter duration in ms. Unset → `duration`.
	EnterDuration *AnimationMS `cfg:"enter-duration"`
	// Global exit duration in ms. Unset → `duration`.
	ExitDuration *AnimationMS `cfg:"exit-duration"`
	// Duration in ms for in-place dropdown transitions: hover highlights and
	// the page/stack crossfades inside dropdowns. `enabled: false` removes
	// them entirely.
	InteractionDuration AnimationMS `cfg:"interaction-duration"`
	// Base duration in ms for general UI micro-transitions (hover, focus, and
	// color fades) driven by the CSS `--duration-*` token family. Fast,
	// normal, and slow speeds are derived from this. `enabled: false` zeroes
	// them for an instant UI.
	UIDuration AnimationMS `cfg:"ui-duration"`
	// Run looping status indicators: spinners, network/bluetooth scan
	// animations, the recording pulse, and the clock blink. Disable (or set
	// `enabled: false`) for a fully static UI.
	Indicators bool `cfg:"indicators"`
	// Per-surface override for notification popup cards. Enter defaults
	// to `slide-left`, which moves a card in from the right edge at its
	// full width instead of growing it into place: the popups hang off
	// the right of the screen. `exit` stays the global lift.
	Notifications SurfaceAnimation `cfg:"notifications"`
	// Per-surface override for the OSD (volume/brightness/toggle/toast).
	Osd SurfaceAnimation `cfg:"osd"`
	// Per-surface override for bar widget dropdown foldouts. Left out, both
	// durations are 0 whatever `duration` says: they open and close at
	// once, and one that grows while open takes its new size at once. Set,
	// a duration it leaves out is the global one.
	Dropdown SurfaceAnimation `cfg:"dropdown"`
	// Per-surface override for the screen-share picker overlay.
	SharePicker SurfaceAnimation `cfg:"share-picker"`
	// Per-surface override for the wallpaper crossfade between images.
	Wallpaper SurfaceAnimation `cfg:"wallpaper"`
	// Per-surface override for the power menu overlay.
	Power SurfaceAnimation `cfg:"power"`
	// Per-surface override for portal dialogs (access/account/app-chooser/
	// launcher-install prompts).
	Dialog SurfaceAnimation `cfg:"dialog"`
	// Per-surface override for the portal file-chooser surface.
	FileChooser SurfaceAnimation `cfg:"file-chooser"`
	// Per-surface override for the portal print surface.
	Print SurfaceAnimation `cfg:"print"`
	// Per-surface override for the lock screen reveal.
	Lock SurfaceAnimation `cfg:"lock"`
	// Per-surface override for the application launcher.
	Launcher SurfaceAnimation `cfg:"launcher"`
	// Per-surface override for menus, context menus, the lists of
	// dropdown inputs and window previews. Left out, both durations are 0
	// whatever `duration` says: they open in the frame of the click and
	// close at once. Set, a duration it leaves out is the global one; a menu
	// that moves starts already showing. `fade` only fades, `lift` grows the menu
	// about its center as it fades, and any other transition grows it
	// out of what it opened from and back into it.
	Menu SurfaceAnimation `cfg:"menu"`

	// session is the compositor's say over reduced motion
	// (Service.SetSessionReducedMotion).
	session sessionMotion
}

// sessionMotion is what a compositor that owns reduced motion says.
type sessionMotion uint8

const (
	sessionSilent sessionMotion = iota
	sessionFull
	sessionReduced
)

// Reduced reports whether motion gives way to fades: what the
// compositor says when one owns the setting, else the key.
func (a AnimationsConfig) Reduced() bool {
	if a.session != sessionSilent {
		return a.session == sessionReduced
	}
	return a.ReducedMotion
}

// CompositorOwnsMotion reports whether the compositor decides reduced
// motion, leaving the key without effect.
func (a AnimationsConfig) CompositorOwnsMotion() bool { return a.session != sessionSilent }

// DefaultsAnimations returns the schema defaults.
func DefaultsAnimations() AnimationsConfig {
	lift, slide := AnimationLift, AnimationSlideLeft
	instant := func() SurfaceAnimation {
		return SurfaceAnimation{EnterDuration: new(AnimationMS), ExitDuration: new(AnimationMS)}
	}
	return AnimationsConfig{
		Enabled:             true,
		Duration:            200,
		Transition:          AnimationFade,
		Exit:                &lift,
		InteractionDuration: 150,
		UIDuration:          250,
		Indicators:          true,
		Dropdown:            instant(),
		Menu:                instant(),
		Notifications:       SurfaceAnimation{Enter: &slide},
	}
}

// AnimSurface is a transient surface an animation applies to.
type AnimSurface int

// Surfaces.
const (
	// AnimNotifications is the notification popup cards.
	AnimNotifications AnimSurface = iota
	// AnimOsd is the OSD overlay (volume/brightness/toggle/toast).
	AnimOsd
	// AnimDropdown is the bar widget dropdown foldouts.
	AnimDropdown
	// AnimSharePicker is the screen-share picker overlay.
	AnimSharePicker
	// AnimWallpaper is the wallpaper crossfade between images.
	AnimWallpaper
	// AnimPower is the power menu overlay.
	AnimPower
	// AnimDialog is the portal dialogs (access / account / app-chooser /
	// launcher install).
	AnimDialog
	// AnimFileChooser is the portal file-chooser surface.
	AnimFileChooser
	// AnimPrint is the portal print surface.
	AnimPrint
	// AnimLock is the lock screen reveal.
	AnimLock
	// AnimLauncher is the application launcher overlay.
	AnimLauncher
	// AnimMenu is menus, context menus, dropdown input lists and window
	// previews.
	AnimMenu
)

func (a AnimationsConfig) surface(s AnimSurface) SurfaceAnimation {
	switch s {
	case AnimOsd:
		return a.Osd
	case AnimDropdown:
		return a.Dropdown
	case AnimSharePicker:
		return a.SharePicker
	case AnimWallpaper:
		return a.Wallpaper
	case AnimPower:
		return a.Power
	case AnimDialog:
		return a.Dialog
	case AnimFileChooser:
		return a.FileChooser
	case AnimPrint:
		return a.Print
	case AnimLock:
		return a.Lock
	case AnimLauncher:
		return a.Launcher
	case AnimMenu:
		return a.Menu
	}
	return a.Notifications
}

// AnimDirection is which way a surface animates: Entering as it shows,
// Exiting as it hides.
type AnimDirection uint8

// The two directions.
const (
	Entering AnimDirection = iota
	Exiting
)

func (d AnimDirection) String() string {
	if d == Exiting {
		return "exiting"
	}
	return "entering"
}

// TransitionFor is the resolved transition for a surface and
// direction: none when it takes no time (DurationFor), else the surface
// override, the global enter/exit, then `transition`.
func (a AnimationsConfig) TransitionFor(s AnimSurface, d AnimDirection) AnimationType {
	if a.DurationFor(s, d) == 0 {
		return AnimationNone
	}
	sa := a.surface(s)
	perSurface, global := sa.Enter, a.Enter
	if d == Exiting {
		perSurface, global = sa.Exit, a.Exit
	}
	chosen := a.Transition
	switch {
	case perSurface != nil:
		chosen = *perSurface
	case global != nil:
		chosen = *global
	}
	if a.Reduced() && chosen != AnimationNone {
		return AnimationFade
	}
	return chosen
}

// DurationFor is the resolved duration in ms for a surface and
// direction; 0 when disabled.
func (a AnimationsConfig) DurationFor(s AnimSurface, d AnimDirection) uint32 {
	if !a.Enabled {
		return 0
	}
	sa := a.surface(s)
	perSurface, global := sa.EnterDuration, a.EnterDuration
	if d == Exiting {
		perSurface, global = sa.ExitDuration, a.ExitDuration
	}
	switch {
	case perSurface != nil:
		return uint32(*perSurface)
	case global != nil:
		return uint32(*global)
	}
	return uint32(a.Duration)
}

// InteractionTime is how long an in-place transition runs, inside a
// dropdown and on the bar and the dock; 0, at once, when disabled.
func (a AnimationsConfig) InteractionTime() time.Duration {
	if a.Enabled {
		return time.Duration(a.InteractionDuration) * time.Millisecond
	}
	return 0
}

// PagesSlide reports whether a dropdown's pages slide rather than
// cross-fade.
func (a AnimationsConfig) PagesSlide() bool { return !a.Reduced() }

// CSSOverrides is the :root block bridging the config into the
// stylesheet: the --duration-* family from ui-duration (0.3/0.6/1/1.4
// scaled) and, with indicators off, every looping keyframe frozen.
func (a AnimationsConfig) CSSOverrides() string {
	ui := uint32(0)
	if a.Enabled {
		ui = uint32(a.UIDuration)
	}
	scaled := func(factor float32) uint32 {
		return uint32(math.Round(float64(float32(ui) * factor)))
	}
	frozen := ""
	if !a.Enabled || !a.Indicators || a.Reduced() {
		frozen = "    --cfg-anim-media-spin: 0s;\n    " +
			"--cfg-anim-scan: 0s;\n    --cfg-anim-blink: 0s;\n    --cfg-anim-pulse: 0s;\n"
	}
	return fmt.Sprintf(":root {\n    --duration-super-fast: %dms;\n    --duration-fast: %dms;\n    "+
		"--duration-normal: %dms;\n    --duration-slow: %dms;\n%s}",
		scaled(0.3), scaled(0.6), ui, scaled(1.4), frozen)
}

// AnimationType is a transition style
// (crates/wayle-config/src/schemas/animations/types.rs).
//
// Enter/exit transition style for transient surfaces (OSD, toasts,
// notifications). Driven per frame by the custom revealer
// (`GskTransform` + opacity).
type AnimationType string

// Transition styles.
const (
	// No transition; surfaces appear and disappear instantly.
	AnimationNone AnimationType = "none"
	// Cross-fade opacity in and out.
	AnimationFade AnimationType = "fade"
	// Slide up, in from / out to the bottom edge.
	AnimationSlideUp AnimationType = "slide-up"
	// Slide down, in from / out to the top edge.
	AnimationSlideDown AnimationType = "slide-down"
	// Slide left, in from / out to the right edge.
	AnimationSlideLeft AnimationType = "slide-left"
	// Slide right, in from / out to the left edge.
	AnimationSlideRight AnimationType = "slide-right"
	// Slide up with a rotating swing, in from / out to the bottom edge.
	AnimationSwingUp AnimationType = "swing-up"
	// Slide down with a rotating swing, in from / out to the top edge.
	AnimationSwingDown AnimationType = "swing-down"
	// Slide left with a rotating swing, in from / out to the right edge.
	AnimationSwingLeft AnimationType = "swing-left"
	// Slide right with a rotating swing, in from / out to the left edge.
	AnimationSwingRight AnimationType = "swing-right"
	// Scale in from a shrunken state with an elastic overshoot, then settle.
	AnimationBounce AnimationType = "bounce"
	// Suck in toward / out to the surface's anchored edge (macOS "genie"
	// minimize, approximated with an affine scale-and-slide). Auto-orients to
	// the edge the surface sits on.
	AnimationGenie AnimationType = "genie"
	// Scale in smoothly from the center with no overshoot.
	AnimationZoom AnimationType = "zoom"
	// Spin in: rotate into place while scaling up and fading in.
	AnimationRotate AnimationType = "rotate"
	// Card flip: open out from a vertical edge (horizontal scale through zero).
	AnimationFlip AnimationType = "flip"
	// Lift away: grow slightly about the center while fading out.
	AnimationLift AnimationType = "lift"
)

func (AnimationType) variants() []string {
	return names(
		AnimationNone, AnimationFade,
		AnimationSlideUp, AnimationSlideDown, AnimationSlideLeft, AnimationSlideRight,
		AnimationSwingUp, AnimationSwingDown, AnimationSwingLeft, AnimationSwingRight,
		AnimationBounce, AnimationGenie, AnimationZoom, AnimationRotate, AnimationFlip,
		AnimationLift,
	)
}

// SurfaceAnimation is one surface's override.
//
// Per-surface enter/exit animation override. Any field left unset falls back
// to the global `[animations]` enter/exit, then to `transition`/`duration`.
type SurfaceAnimation struct {
	// Enter transition for this surface. Unset → global `enter`, then `transition`.
	Enter *AnimationType `cfg:"enter"`
	// Exit transition for this surface. Unset → global `exit`, then `transition`.
	Exit *AnimationType `cfg:"exit"`
	// Enter duration in ms. Unset → global `enter-duration`, then `duration`.
	EnterDuration *AnimationMS `cfg:"enter-duration"`
	// Exit duration in ms. Unset → global `exit-duration`, then `duration`.
	ExitDuration *AnimationMS `cfg:"exit-duration"`
}

func (SurfaceAnimation) configValue() {}

// AnimationMS is an animation duration in milliseconds.
//
// Animation duration in milliseconds, clamped to 0-10000.
type AnimationMS uint32

// AnimationMSMax is the longest animation the shell runs.
const AnimationMSMax AnimationMS = 10_000

// UnmarshalConfig implements Unmarshaler.
func (d *AnimationMS) UnmarshalConfig(v any) error {
	raw, err := decodeClamped(v, AnimationMS(0), AnimationMSMax, "animation duration")
	*d = raw
	return err
}

// MarshalConfig implements Marshaler.
func (d AnimationMS) MarshalConfig() any { return int64(d) }

func (AnimationMS) configSchema(*schemaGen) Schema {
	return rangedSchema(typeOf[AnimationMS](), int64(0), int64(AnimationMSMax))
}

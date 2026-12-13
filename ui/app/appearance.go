package app

import (
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/appearance"
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/gtksettings"
	"github.com/stubbedev/lys/ui/widget"
)

// ColorScheme returns the desktop's current dark/light preference,
// appearance.Unknown without a portal. It is valid from NewApplication
// on, so the first frame can be themed from it.
func (a *Application) ColorScheme() appearance.ColorScheme { return a.portal.ColorScheme() }

// OnColorSchemeChange registers fn for every color-scheme change. fn
// runs on the loop goroutine, so it may call widget.SetTheme directly.
// The returned function unregisters it; a change already queued when it
// runs is dropped.
func (a *Application) OnColorSchemeChange(fn func(appearance.ColorScheme)) (off func()) {
	return onLoop(a, a.portal.OnColorSchemeChange, fn)
}

// Accent returns the desktop's accent-color preference.
func (a *Application) Accent() appearance.Accent { return a.portal.Accent() }

// OnAccentChange registers fn for every accent-color change, on the
// loop goroutine like OnColorSchemeChange.
func (a *Application) OnAccentChange(fn func(appearance.Accent)) (off func()) {
	return onLoop(a, a.portal.OnAccentChange, fn)
}

// Contrast returns the desktop's contrast preference.
func (a *Application) Contrast() appearance.Contrast { return a.portal.Contrast() }

// OnContrastChange registers fn for every contrast change, on the loop
// goroutine like OnColorSchemeChange.
func (a *Application) OnContrastChange(fn func(appearance.Contrast)) (off func()) {
	return onLoop(a, a.portal.OnContrastChange, fn)
}

// ReducedMotion reports whether the desktop asks for reduced motion:
// the portal's reduced-motion setting, else settings.ini's
// gtk-enable-animations. An application needs nothing more than being
// one to honour it: motion stops and surfaces fade from NewApplication
// on, following changes live.
func (a *Application) ReducedMotion() bool {
	return resolveReducedMotion(a.portal.Motion(), a.gtkSettings().Animations)
}

// OnReducedMotionChange registers fn for every change of ReducedMotion,
// on the loop goroutine like OnColorSchemeChange, after the toolkit has
// applied it.
func (a *Application) OnReducedMotionChange(fn func(bool)) (off func()) {
	return onLoop(a, a.portal.OnMotionChange, func(appearance.Motion) { fn(a.ReducedMotion()) })
}

func resolveReducedMotion(portal appearance.Motion, ini gtksettings.Toggle) bool {
	return portal == appearance.MotionReduced || ini == gtksettings.ToggleOff
}

// Motion is the motion the application runs under: anim.MotionNone
// when it started with LYS_UI_NO_ANIM=1 or WithoutMotion, else
// anim.MotionReduced while the desktop (ReducedMotion) or the
// application itself (SetReducedMotion) asks for reduced motion, else
// anim.MotionFull. Its clock runs every animation under it; the
// prefers-reduced-motion media feature follows the reduced-motion
// request.
func (a *Application) Motion() anim.Motion { return resolveMotion(a.noAnim, a.reducedMotion()) }

// SetReducedMotion asks for reduced motion on the application's own
// account, on top of the desktop's preference, while on: an app's
// setting that turns motion down whatever the desktop says. Motion and
// the prefers-reduced-motion media feature follow at once. Call it on
// the loop goroutine.
func (a *Application) SetReducedMotion(on bool) {
	a.ownReduced = on
	a.applyMotion()
}

func (a *Application) reducedMotion() bool { return a.ownReduced || a.ReducedMotion() }

func resolveMotion(noAnim, reduced bool) anim.Motion {
	switch {
	case noAnim:
		return anim.MotionNone
	case reduced:
		return anim.MotionReduced
	}
	return anim.MotionFull
}

func (a *Application) applyMotion() {
	reduced := a.reducedMotion()
	a.anim.SetMotion(resolveMotion(a.noAnim, reduced))
	widget.SetMediaReducedMotion(reduced)
}

func (a *Application) followReducedMotion() {
	a.applyMotion()
	a.stopMotionFollow = onLoop(a, a.portal.OnMotionChange, func(appearance.Motion) { a.applyMotion() })
}

// followIconWeight draws cache's symbolic icons at the stroke weight
// the desktop publishes, now and on every change; the cache resets and
// repaints itself, so the change needs no loop.
func (a *Application) followIconWeight(cache *icons.Cache) {
	cache.SetStrokeWeight(a.portal.IconWeight())
	a.stopWeightFollow = a.portal.OnIconWeightChange(cache.SetStrokeWeight)
}

// DesktopFontSize is the default font size, in logical pixels, a GTK
// app on this desktop uses - what 1rem is there: the desktop font's
// size (the portal's font-name, else settings.ini's gtk-font-name, else
// GTK's "Sans 10") at its text DPI (the portal's text-scaling-factor,
// else gtk-xft-dpi, else 96). lys-ui keeps its own 16px rem unless the
// app applies this with widget.SetRootFontSize.
func (a *Application) DesktopFontSize() float64 {
	ini := a.gtkSettings()
	return appearance.ResolveFontSettings(a.portal.FontName(), a.portal.TextScale(), ini.FontName, ini.XftDPI.DotsPerInch()).DefaultFontPx()
}

// OnDesktopFontSizeChange registers fn for every change of
// DesktopFontSize (a portal font-name or text-scaling-factor change
// that moves it), on the loop goroutine like OnColorSchemeChange.
func (a *Application) OnDesktopFontSizeChange(fn func(px float64)) (off func()) {
	last := a.DesktopFontSize()
	report := func() {
		if px := a.DesktopFontSize(); px != last {
			last = px
			fn(px)
		}
	}
	offFont := onLoop(a, a.portal.OnFontNameChange, func(string) { report() })
	offScale := onLoop(a, a.portal.OnTextScaleChange, func(float64) { report() })
	return sync.OnceFunc(func() {
		offFont()
		offScale()
	})
}

// gtkSettings reads settings.ini once per application. A file that
// cannot be read is reported and the readable ones still apply, as GTK
// warns and carries on.
func (a *Application) gtkSettings() gtksettings.Settings {
	a.gtkIniOnce.Do(func() {
		ini, err := gtksettings.Load(xdg.OS)
		if err != nil {
			logutil.L().Warn("app: settings.ini", "err", err)
		}
		a.gtkIni = ini
	})
	return a.gtkIni
}

func onLoop[T any](a *Application, register func(func(T)) func(), fn func(T)) (off func()) {
	var stopped atomic.Bool
	unregister := register(func(v T) {
		a.Invoke(func() {
			if !stopped.Load() {
				fn(v)
			}
		})
	})
	return sync.OnceFunc(func() {
		stopped.Store(true)
		unregister()
	})
}

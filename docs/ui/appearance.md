# System appearance

`app.Application` reads the desktop's colour scheme, accent and contrast from
xdg-desktop-portal. The toolkit does not change the palette by itself; follow
the preference where you want to:

```go
follow := func(s appearance.ColorScheme) {
	switch s {
	case appearance.Dark:
		widget.SetTheme(widget.DarkTheme())
	case appearance.Light:
		widget.SetTheme(widget.LightTheme())
	}
}
follow(application.ColorScheme())
application.OnColorSchemeChange(follow)

application.OnAccentChange(func(a appearance.Accent) {
	if c, ok := a.Color(); ok {
		widget.SetTheme(widget.Current().WithAccent(c))
	}
})

application.OnContrastChange(func(c appearance.Contrast) {
	if c == appearance.ContrastHigh {
		widget.SetTheme(widget.HighContrastTheme())
	}
})
```

- The hooks run on the loop when a value changes, not for the first value.
  Each returns a function that removes it.
- `appearance.Unknown`, `ContrastUnknown` and an accent without a colour mean
  no preference or no portal. A portal that appears later is read then.

Programs without an `app.Application` use lys-lib's `portalsettings`.

## Reduced motion

The desktop's reduced motion setting applies by itself: animations stop,
surfaces fade in and out, and `prefers-reduced-motion` matches in
[stylesheets](css.md). GTK's `gtk-enable-animations = false` counts where the
portal has no value.

```go
application.SetReducedMotion(true) // the app's own setting, whatever the desktop says

if anim.MotionOf(card).Travels() {
	startConfetti()
}
```

| Setting | Effect |
| --- | --- |
| `Application.ReducedMotion`, `OnReducedMotionChange` | the desktop's preference |
| `Application.SetReducedMotion(true)` | reduced motion for this app |
| `Application.Motion` | what is in effect |
| `LYS_UI_NO_ANIM=1`, `app.WithoutMotion()` | no motion and no fades, for tests and screenshots |

# Architecture

An application is one Wayland connection, one event loop and a retained tree
of widgets per window.

```go
sess, err := app.Connect()
if err != nil {
	return err
}
defer sess.Close()
application := app.NewApplication(sess)
defer application.Close()
if _, err := application.NewWindow(app.WindowConfig{Title: "Hello", Root: root}); err != nil {
	return err
}
return application.Run()
```

| Layer | Does |
| --- | --- |
| `app` | the session, the loop, windows, popovers, dialogs, desktop services |
| `widget` | the tree: `Measure`, `Arrange`, `Paint`, `HitTest`; styling and input |
| lys-lib's `render` | the canvas, shaped text and icons |
| lys-lib's `gpu` | plays a painted frame with Vulkan |

Coordinates are logical pixels everywhere above the canvas. The loop parks
while nothing changes, and a frame repaints only what changed.

## Writing a widget

Embed `widget.Base` and paint on the canvas. A widget measures one axis at a
time given the other, and never sees the room its parent offers: the parent
decides in `Arrange`. Mark every change with the call that covers it:

| Call | When |
| --- | --- |
| `Invalidate`, `InvalidateRect` | pixels changed |
| `widget.Rearrange` | state only `Arrange` reads changed |
| `InvalidateLayout` | the measured size may change |

A build with the `lysdebug` tag panics, naming the widget, when a setter
marked too little.

## Renderer

`LYS_UI_RENDERER` picks the renderer:

| Value | Behaviour |
| --- | --- |
| unset, `auto` | the GPU where a Vulkan device opens and the compositor imports its buffers, else the CPU |
| `cpu` | always the CPU |
| `gpu` | the GPU, or an error from `Run` |

Both draw the same picture, but for the rounding of
[blends](/lib/rendering#parity-with-the-cpu). Video decoded on the GPU needs
the GPU renderer and fails with `app.ErrNoGPURenderer` without it.

## Window size

| Surface | Size |
| --- | --- |
| Layer surface, zero width or height in `LayerConfig` | stretches when anchored on both edges of that axis, else follows the content |
| Window | its minimum follows the content, within `MinWidth`, `MinHeight`, `MaxWidth` and `MaxHeight` of `WindowConfig` |

Put long content in a `Scroll`, so the window stays shrinkable.

## Background and opacity

| Alpha of `Background` | Behaviour |
| --- | --- |
| below 255 | translucent: the compositor blends the surface and can blur behind it. 200 to 235 keeps text readable over a blur |
| 255 | opaque: the compositor skips what is behind |

`WindowConfig.Opaque` forces the opaque region. Use it only when the tree
paints every pixel opaque.

## Theming

`widget.Theme` holds the palette, the metrics and the motion. Start from
`DarkTheme`, `LightTheme` or `HighContrastTheme`; the `With*` methods return a
copy:

```go
theme, err := widget.DarkTheme().WithAccentHex("#a6e3a1")
if err != nil {
	return err
}
widget.SetTheme(theme.WithPadding(8))
```

`SetTheme` repaints every widget; nil restores `DarkTheme`. It warns through
`app.SetLogger` when opaque text falls below WCAG AA (4.5:1). Colours set on a
widget win over [stylesheets](css.md), and stylesheets over the theme.

| Method | Value |
| --- | --- |
| `HoverSurface` | `SurfaceHover`, else `Surface` mixed 8% toward `Text` |
| `PressedSurface` | `SurfacePressed`, else `Surface` mixed 20% toward black |
| `HoverAccent` | `Accent` at alpha 70 |
| `DisabledText` | `TextMuted`, else `Text` at 45% alpha |
| `DisabledSurface` | `SurfaceDisabled`, else `Surface` mixed halfway toward `Bg` |
| `DisabledAccent` | `Accent` at 45% alpha |

## Non-goals

- Goroutines per window: background work reaches the loop through
  [`Invoke`](threading.md).
- Window management: no cascading, tiling or focus stealing.
- Automatic theme switching: the app [follows the desktop](appearance.md)
  itself.
- Colour management and HDR: surfaces are sRGB.
- Security context, toplevel drag and commit timing protocols.

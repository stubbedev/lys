# Icons

`widget.Icon` draws icons of the desktop's icon theme, files and embedded
SVGs.

```go
save := widget.NewThemeIcon("document-save-symbolic", 16)
photo := widget.NewFileIcon("/usr/share/pixmaps/example.png", 48)
save.SetTint(render.RGB(0xa6, 0xe3, 0xa1))
```

| Function | Does |
| --- | --- |
| `NewThemeIcon(name, size)` | a theme icon |
| `NewThemeIconFallback(name, size)` | a theme icon that falls back from `a-b-c` to `a-b` to `a` |
| `NewFileIcon(path, size)` | a PNG, SVG or SVGZ file |
| `NewSVGIcon(svg, size)` | embedded SVG bytes |
| `NewIcon(ic)` | a `*render.Icon` you made |
| `ThemeIconExists(name)` | whether a theme name resolves |
| `SetIconSearchPaths(paths)` | replaces the base directories; nil restores the XDG default |
| `SetIconNamespace(dir, prefixes)` | serves names with these prefixes from `dir` |
| `RefreshIcons()` | picks up installed and removed icons |
| `PreloadThemeIcon` | decodes ahead of the first paint |

Names resolve as the freedesktop icon theme specification says, then to
bundled [Lucide](https://lucide.dev) icons (ISC) for common names, so stock
controls draw without an installed theme. Programs without widgets use
lys-lib's `icontheme`.

## Colour

`-symbolic` icons and SVGs that paint with `currentColor` take one flat
colour: `SetTint`, else the stylesheet `color`, else the theme's accent. Other
icons keep their own colours unless tinted.

```css
button.primary image { color: #a6e3a1; -gtk-icon-size: 20px; }
```

## Animated icons

A GTK symbolic icon with `gpa:` states animates between them:

```go
wifi := widget.NewThemeIcon("example-wifi-symbolic", 16)
wifi.SetIconState("connected")
names := wifi.IconStates() // once decoded
```

Under reduced motion the new state lands at once. An unknown state is
reported by `Err`; an icon without states ignores it.

## Theme changes

An `Application` starts with `gtk-icon-theme-name` from GTK's `settings.ini`
and follows the desktop's icon theme while it runs.

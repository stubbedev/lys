---
title: styling
outline: [2, 3]
---

# styling

<div v-pre>

Theme, palette, and rounding tokens applied shell-wide. Changes recompile the stylesheet.

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `scale` | [`ScaleFactor`](/shell/config/types#scale-factor) | `1` | Scale multiplier for dropdowns, popovers, and dialogs. |
| `rounding` | [`RoundingLevel`](/shell/config/types#rounding-level) | `"default"` | Corner rounding for dropdowns, popovers, and dialogs. |
| `icon-weight` | [`IconWeight`](/shell/config/types#icon-weight) | `"regular"` | How heavy the strokes of symbolic icons are drawn, in the shell and every lys app. |
| `appearance` | [`Appearance`](/shell/config/types#appearance) | `"auto"` | Light/dark appearance mode. `Auto` follows each provider / the configured palette; `Light`/`Dark` force the mode (static palettes swap to their built-in light/dark variant when one exists). |
| `high-contrast` | bool | `false` | High contrast: the shell's own surfaces switch to a high-contrast palette with solid borders and visible focus rings, turn opaque, a module's custom label color yields to its palette default, and apps are asked for it through the desktop portal's `contrast` preference. |
| `reduce-transparency` | bool | `false` | Reduce transparency: every shell surface is opaque and asks for no background blur, whatever its own opacity setting says. High contrast implies it. |
| `theming-monitor` | [`Monitor`](/shell/config/types#monitor) | `""` | Monitor whose wallpaper drives color extraction. Empty uses the first available. |
| `palette_base_theme` | string | `""` | Currently active theme preset name, and/or the base for the palette when the palette has been modified. Persisted backing state for the theme selector; not a labeled setting of its own. |

## Theme provider

| Field | Type | Default | Description |
|---|---|---|---|
| `theme-provider` | [`ThemeProvider`](/shell/config/types#theme-provider) | `"lys-shell"` | Theme provider (lys-shell, wallpaper, matugen, pywal, wallust). |

## Matugen

| Field | Type | Default | Description |
|---|---|---|---|
| `matugen-scheme` | [`MatugenScheme`](/shell/config/types#matugen-scheme) | `"tonal-spot"` | Color scheme type for matugen and the wallpaper provider. |
| `matugen-contrast` | [`SignedNormalizedF64`](/shell/config/types#signed-normalized-f64) | `0` | Contrast level for matugen and the wallpaper provider (-1.0 to 1.0). |
| `matugen-source-color` | u8 | `0` | Source color index for matugen and the wallpaper provider (0-3). |
| `matugen-light` | bool | `false` | Light mode for matugen and the wallpaper provider. |

## Wallust

| Field | Type | Default | Description |
|---|---|---|---|
| `wallust-palette` | [`WallustPalette`](/shell/config/types#wallust-palette) | `"dark16"` | Wallust palette mode. |
| `wallust-saturation` | [`Percentage`](/shell/config/types#percentage) | `0` | Wallust saturation boost (0-100, 0 disables). |
| `wallust-check-contrast` | bool | `true` | Wallust contrast checking against background. |
| `wallust-backend` | [`WallustBackend`](/shell/config/types#wallust-backend) | `"fastresize"` | Wallust image sampling backend. |
| `wallust-colorspace` | [`WallustColorspace`](/shell/config/types#wallust-colorspace) | `"labmixed"` | Wallust color space for dominant color selection. |
| `wallust-apply-globally` | bool | `true` | Apply wallust colors to terminals and external tools. |

## Pywal

| Field | Type | Default | Description |
|---|---|---|---|
| `pywal-saturation` | [`NormalizedF64`](/shell/config/types#normalized-f64) | `0.05` | Pywal saturation adjustment (0.0-1.0). |
| `pywal-contrast` | [`PywalContrast`](/shell/config/types#pywal-contrast) | `3` | Pywal minimum contrast ratio (1.0-21.0). |
| `pywal-light` | bool | `false` | Pywal light mode. |
| `pywal-apply-globally` | bool | `true` | Apply pywal colors to terminals and external tools. |

## Palette

| Field | Type | Default | Description |
|---|---|---|---|
| `palette` | [`PaletteConfig`](/shell/config/types#palette-config) | `{...}` | Active color palette. |

## Default configuration

```yaml
styling:
  scale: 1.0
  rounding: default
  icon-weight: regular
  appearance: auto
  high-contrast: false
  reduce-transparency: false
  theme-provider: lys-shell
  theming-monitor: ""
  matugen-scheme: tonal-spot
  matugen-contrast: 0.0
  matugen-source-color: 0
  matugen-light: false
  wallust-palette: dark16
  wallust-saturation: 0
  wallust-check-contrast: true
  wallust-backend: fastresize
  wallust-colorspace: labmixed
  wallust-apply-globally: true
  pywal-saturation: 0.05
  pywal-contrast: 3.0
  pywal-light: false
  pywal-apply-globally: true
  palette:
    bg: '#141420'
    surface: '#1c1c2c'
    elevated: '#262638'
    fg: '#d4d6e8'
    fg-muted: '#8a8ca4'
    primary: '#e0947a'
    red: '#e46870'
    yellow: '#e0b870'
    green: '#68c898'
    blue: '#78a0e0'
  palette_base_theme: ""
```


</div>

---
title: wallpaper
outline: [2, 3]
---

# wallpaper

<div v-pre>

Wallpaper rendering, cycling, and per-monitor overrides.

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `wallpaper` | string | `""` | A single image file to use as the wallpaper on all monitors. Leave empty to use cycling and/or per-monitor overrides instead; a monitor none of them gives an image shows the built-in wallpaper. |
| `fit-mode` | [`FitMode`](/shell/config/types#fit-mode) | `"fill"` | How the wallpaper is scaled to the screen. Per-monitor entries in `wallpaper.monitors` override this. |
| `picker-directories` | array of string | `[]` | Directories the wallpaper picker (`lysctl launcher -show wallpaper`) lists images from. Empty lists the cycling directory and the `Wallpapers` folder of `XDG_PICTURES_DIR`. |
| `oled-dim` | bool | `false` | Darken the wallpaper on OLED screens while the machine runs on its battery, where dark pixels draw less power. A screen counts as OLED when lys-wm reads so from its EDID; elsewhere the wallpaper is left as it is. |
| `widgets` | [`WallpaperWidgetsConfig`](/shell/config/types#wallpaper-widgets-config) | `{...}` | What lies on the wallpaper, under the windows. |

## Cycling

| Field | Type | Default | Description |
|---|---|---|---|
| `cycling-directory` | [`Directory`](/shell/config/types#directory) | `""` | Directory of images to cycle through. Set it to enable cycling; leave empty to disable. Takes precedence over the single `wallpaper` image. |
| `cycling-mode` | [`CyclingMode`](/shell/config/types#cycling-mode) | `"sequential"` | Wallpaper cycling order. |
| `cycling-interval-mins` | [`CyclingInterval`](/shell/config/types#cycling-interval) | `15` | Time between wallpaper changes in minutes. |
| `cycling-same-image` | bool | `false` | Show the same cycling wallpaper on all monitors. Only affects shuffle mode since sequential already displays the same image. |

## Per-monitor overrides

| Field | Type | Default | Description |
|---|---|---|---|
| `monitors` | array of [`MonitorWallpaperConfig`](/shell/config/types#monitor-wallpaper-config) | `[]` | Per-monitor wallpaper and fit mode settings. Each entry targets a monitor by connector name. |

::: details More about `monitors`

#### Example

```yaml
wallpaper:
  monitors:
    - name: DP-1
      wallpaper: /home/me/pictures/wall-primary.png
      fit-mode: fill
    - name: HDMI-1
      wallpaper: /home/me/pictures/wall-secondary.png
      fit-mode: fit
```

:::

## Default configuration

```yaml
wallpaper:
  wallpaper: ""
  fit-mode: fill
  cycling-directory: ""
  cycling-mode: sequential
  cycling-interval-mins: 15
  cycling-same-image: false
  picker-directories: []
  oled-dim: false
  monitors: []
  widgets:
    show: []
    note: ""
    position: top-right
    monitors:
      - '*'
```


</div>

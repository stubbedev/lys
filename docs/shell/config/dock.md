---
title: dock
outline: [2, 3]
---

# dock

<div v-pre>

A dock of pinned apps and open windows, on its own surface beside the bar.

Pinned apps launch on a click. Open windows show under their app's icon; a
click focuses the window, and cycles through several. Works on any
compositor with the wlr foreign-toplevel protocol.

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `enabled` | bool | `false` | Show the dock. |
| `monitors` | array of string | `[...]` | Outputs that show the dock, by connector name (e.g. `"DP-1"`), or `"*"` for every output. |
| `edge` | [`DockEdge`](/shell/config/types#dock-edge) | `"bottom"` | Screen edge the dock sits on. |
| `icon-size` | [`Size`](/shell/config/types#size) | `2` | Size of each app's icon. Accepts a scale multiplier or pixels (e.g. `"48px"`). |
| `auto-hide` | bool | `false` | Hide the dock while a window covers it, until the pointer reaches its edge. Outside lys-wm the dock then shows only while the pointer is on it. |
| `auto-hide-delay-ms` | u32 | `300` | How long an auto-hiding dock stays after the pointer leaves it, or after a window comes to cover it, before it hides (milliseconds). |
| `hover-zoom` | bool | `true` | Grow the icon under the pointer, and its neighbors halfway, so the hovered app stands out. |
| `hover-zoom-size` | [`Size`](/shell/config/types#size) | `3` | Size the hovered app's icon grows to. Accepts a scale multiplier or pixels (e.g. `"72px"`); one no larger than `icon-size` leaves it as is. |
| `pinned` | array of string | `[]` | Apps always on the dock, in order, by desktop entry id without `.desktop` (e.g. `"firefox"`, `"org.gnome.Nautilus"`), the app id their windows report. |
| `icon` | string | `"ld-app-window-symbolic"` | Icon for an app without a desktop entry icon. |

## Default configuration

```yaml
dock:
  enabled: false
  monitors:
    - '*'
  edge: bottom
  icon-size: 2.0
  auto-hide: false
  auto-hide-delay-ms: 300
  hover-zoom: true
  hover-zoom-size: 3.0
  pinned: []
  icon: ld-app-window-symbolic
```


</div>

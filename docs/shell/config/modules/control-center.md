---
title: control-center
outline: [2, 3]
---

# control-center

<div v-pre>

Icon-only button that opens the control center: the connectivity and
sound controls gathered in one panel, as macOS's Control Center gathers
them.

Tiles switch Wi-Fi, Bluetooth, airplane mode and Do Not Disturb; the
network tile shows the wired link while it is the one in use. A tile
hides while its device is absent. Clicking a tile's round icon switches
it, and clicking the rest of a tile, or a slider's title, opens that
section's full dropdown in the panel's place, with a back button to
return.

Add it to your layout with `control-center`:

```yaml
bar:
  layout:
    - monitor: "*"
      right: [control-center]
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `icon-name` | string | `"lys-control-center-animated-symbolic"` | Icon name to display, put in the `closed` state and, while the control center is open, the `open` state. |
| `border-show` | bool | `false` | Display border around button. |
| `sections` | array of [`ControlCenterSection`](/shell/config/types#control-center-section) | `[...]` | The sections the panel shows, top to bottom. A section left out is not shown, and one listed twice shows once, at its first place. |

## Colors

| Field | Type | Default | Description |
|---|---|---|---|
| `border-color` | [`ColorValue`](/shell/config/types#color-value) | `"blue"` | Border color token. |
| `icon-color` | [`ColorValue`](/shell/config/types#color-value) | `"auto"` | Icon foreground color. Auto selects based on variant for contrast. |
| `icon-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"blue"` | Icon container background color token. |

## Click actions

| Field | Type | Default | Description |
|---|---|---|---|
| `right-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on right click. |
| `middle-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on middle click. |
| `scroll-up` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll up. |
| `scroll-down` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll down. |
| `left-click` | [`ClickAction`](/shell/config/types#click-action) | `"dropdown:control-center"` | Action on left click. |

## Default configuration

```yaml
modules:
  control-center:
    icon-name: lys-control-center-animated-symbolic
    border-show: false
    border-color: blue
    icon-color: auto
    icon-bg-color: blue
    right-click: ""
    middle-click: ""
    scroll-up: ""
    scroll-down: ""
    left-click: dropdown:control-center
    sections:
      - tiles
      - brightness
      - sound
      - microphone
      - media
```


</div>

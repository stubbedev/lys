---
title: bluetooth
outline: [2, 3]
---

# bluetooth

<div v-pre>

Bluetooth connection status with a dropdown for pairing and managing devices.

Each icon is also put in the state it stands for: `disabled`,
`disconnected`, `connected` or `searching`. The default is one
animated icon that declares them, so a change animates; an icon
without states ignores them.

Add it to your layout with `bluetooth`:

```yaml
bar:
  layout:
    - monitor: "*"
      right: [bluetooth]
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `disabled-icon` | string | `"ld-bluetooth-animated-symbolic"` | Icon when Bluetooth is disabled or unavailable. |
| `disconnected-icon` | string | `"ld-bluetooth-animated-symbolic"` | Icon when Bluetooth is on but no devices connected. |
| `connected-icon` | string | `"ld-bluetooth-animated-symbolic"` | Icon when devices are connected. |
| `searching-icon` | string | `"ld-bluetooth-animated-symbolic"` | Icon when scanning for devices. |
| `border-show` | bool | `false` | Display border around button. |
| `icon-show` | bool | `true` | Display module icon. |
| `tooltip` | bool | `true` | Show the module's state in a tooltip on hover. |
| `label` | [`LabelMode`](/shell/config/types#label-mode) | `"hover"` | When the label beside the icon shows the connected device name or count; `hover` grows it out while the pointer is on the module. |
| `label-max-length` | u32 | `15` | Max label characters before truncation with ellipsis. Set to 0 to disable. |

## Colors

| Field | Type | Default | Description |
|---|---|---|---|
| `border-color` | [`ColorValue`](/shell/config/types#color-value) | `"blue"` | Border color token. |
| `icon-color` | [`ColorValue`](/shell/config/types#color-value) | `"auto"` | Icon foreground color. Auto selects based on variant for contrast. |
| `icon-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"blue"` | Icon container background color token. |
| `label-color` | [`ColorValue`](/shell/config/types#color-value) | `"fg-default"` | Label text color token. |
| `button-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"bg-surface-elevated"` | Button background color token. |

## Click actions

| Field | Type | Default | Description |
|---|---|---|---|
| `left-click` | [`ClickAction`](/shell/config/types#click-action) | `"dropdown:bluetooth"` | Action on left click. |
| `right-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on right click. |
| `middle-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on middle click. |
| `scroll-up` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll up. |
| `scroll-down` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll down. |

## Default configuration

```yaml
modules:
  bluetooth:
    disabled-icon: ld-bluetooth-animated-symbolic
    disconnected-icon: ld-bluetooth-animated-symbolic
    connected-icon: ld-bluetooth-animated-symbolic
    searching-icon: ld-bluetooth-animated-symbolic
    border-show: false
    border-color: blue
    icon-show: true
    tooltip: true
    icon-color: auto
    icon-bg-color: blue
    label: hover
    label-color: fg-default
    label-max-length: 15
    button-bg-color: bg-surface-elevated
    left-click: dropdown:bluetooth
    right-click: ""
    middle-click: ""
    scroll-up: ""
    scroll-down: ""
```


</div>

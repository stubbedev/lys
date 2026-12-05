---
title: microphone
outline: [2, 3]
---

# microphone

<div v-pre>

The microphone's volume and mute, and a capture indicator.

The button shows the default input's mute state, and its volume beside
it. While an app records the microphone its icon takes the capture
color; while an app holds a camera open or shares the screen, an icon
for each shows in the capture color. Its dropdown is the audio
dropdown, which lists every app capturing with a button that stops it.

Add it to your layout with `microphone`:

```yaml
bar:
  layout:
    - monitor: "*"
      right: [microphone]
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `icon-live` | string | `"ld-mic-animated-symbolic"` | Microphone icon shown while the input is live (unmuted); it is put in the state `on`, and an icon without states ignores it. |
| `icon-muted` | string | `"ld-mic-animated-symbolic"` | Microphone icon shown while the input is muted, put in the state `off`. |
| `hide-when-idle` | bool | `false` | Show the module only while something captures: the microphone icon while an app records the microphone, the camera and screen icons while an app uses them. |
| `border-show` | bool | `false` | Display border around button. |
| `icon-show` | bool | `true` | Display the microphone icon. |
| `tooltip` | bool | `true` | Show the module's state in a tooltip on hover. |
| `label` | [`LabelMode`](/shell/config/types#label-mode) | `"hover"` | When the label beside the icon shows the volume; `hover` grows it out while the pointer is on the module. |
| `format` | string | `"{{ percent }}%"` | Format string for the label. |
| `label-max-length` | u32 | `0` | Max label characters before truncation with ellipsis. Set to 0 to disable. |

::: details More about `format`

#### Placeholders

- `{{ percent }}` - Microphone volume (0-100)

#### Examples

- `"{{ percent }}%"` - "80%"
- `"Mic {{ percent }}"` - "Mic 80"

:::

## Capture indicator

| Field | Type | Default | Description |
|---|---|---|---|
| `capture-camera-icon` | string | `"ld-webcam-symbolic"` | Icon shown while an app holds a camera open. |
| `capture-screen-icon` | string | `"ld-monitor-symbolic"` | Icon shown while an app shares the screen. |
| `capture-color` | [`ColorValue`](/shell/config/types#color-value) | `"status-warning"` | Color of the capture indicator: the microphone icon while an app records it, and the camera and screen icons. |

## Colors

| Field | Type | Default | Description |
|---|---|---|---|
| `border-color` | [`ColorValue`](/shell/config/types#color-value) | `"red"` | Border color token. |
| `icon-color` | [`ColorValue`](/shell/config/types#color-value) | `"auto"` | Icon foreground color. Auto selects based on variant for contrast. |
| `icon-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"red"` | Icon container background color token. |
| `label-color` | [`ColorValue`](/shell/config/types#color-value) | `"fg-default"` | Label text color token. |
| `button-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"bg-surface-elevated"` | Button background color token. |

## Click actions

| Field | Type | Default | Description |
|---|---|---|---|
| `left-click` | [`ClickAction`](/shell/config/types#click-action) | `"dropdown:audio"` | Action on left click. Default opens the audio dropdown. |
| `right-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on right click. |
| `middle-click` | [`ClickAction`](/shell/config/types#click-action) | `"lys-shell audio input-mute"` | Action on middle click. Default toggles the microphone's mute. |
| `scroll-up` | [`ClickAction`](/shell/config/types#click-action) | `"lys-shell audio input-volume +5"` | Action on scroll up. Default raises the microphone volume by 5. |
| `scroll-down` | [`ClickAction`](/shell/config/types#click-action) | `"lys-shell audio input-volume -5"` | Action on scroll down. Default lowers the microphone volume by 5. |

::: details More about `left-click`

The `lys-shell audio` commands name their device: `input-mute` and
`input-volume <level>` act on the microphone, `output-mute` and
`output-volume <level>` on the speaker. A level is 0-100, or `+N`
and `-N` to move it.

:::

## Default configuration

```yaml
modules:
  microphone:
    icon-live: ld-mic-animated-symbolic
    icon-muted: ld-mic-animated-symbolic
    hide-when-idle: false
    capture-camera-icon: ld-webcam-symbolic
    capture-screen-icon: ld-monitor-symbolic
    capture-color: status-warning
    border-show: false
    border-color: red
    icon-show: true
    tooltip: true
    icon-color: auto
    icon-bg-color: red
    label: hover
    label-color: fg-default
    format: '{{ percent }}%'
    label-max-length: 0
    button-bg-color: bg-surface-elevated
    left-click: dropdown:audio
    right-click: ""
    middle-click: lys-shell audio input-mute
    scroll-up: lys-shell audio input-volume +5
    scroll-down: lys-shell audio input-volume -5
```


</div>

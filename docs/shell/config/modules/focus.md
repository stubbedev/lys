---
title: focus
outline: [2, 3]
---

# focus

<div v-pre>

The Focus session running: the minutes it has left beside its icon,
hidden while none runs. A click ends the session.

Controllable from the CLI: `lysctl focus start|stop|status`.

Add it to your layout with `focus`:

```yaml
bar:
  layout:
    - monitor: "*"
      right: [focus]
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `format` | string | `"{{ minutes }}m"` | Format string for the label. |
| `during-meetings` | bool | `false` | Begin a Focus session with an event of your calendars that says you are busy, and end it with the event. An event of a whole day, one marked free, and one you have not accepted begin none. |
| `meeting-profile` | string or null | `null` | The Focus profile of those sessions, by its name in `launcher.search.focus-profiles`. Left out, the first one. |
| `icon-name` | string | `"ld-shield-check-symbolic"` | Symbolic icon name. |
| `border-show` | bool | `false` | Display border around button. |
| `icon-show` | bool | `true` | Display module icon. |
| `tooltip` | bool | `true` | Show the module's state in a tooltip on hover. |
| `label-show` | bool | `true` | Display text label. |
| `label-max-length` | u32 | `0` | Max label characters before truncation with ellipsis. Set to 0 to disable. |

::: details More about `format`

#### Placeholders

- `{{ minutes }}` - Minutes the Focus session has left
- `{{ profile }}` - Name of the Focus session's profile

#### Examples

- `"{{ minutes }}m"` - "25m"
- `"{{ profile }} · {{ minutes }}m"` - "Deep Work · 25m"

:::

## Colors

| Field | Type | Default | Description |
|---|---|---|---|
| `border-color` | [`ColorValue`](/shell/config/types#color-value) | `"accent"` | Border color token. |
| `icon-color` | [`ColorValue`](/shell/config/types#color-value) | `"auto"` | Icon foreground color. Auto selects based on variant for contrast. |
| `icon-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"accent"` | Icon container background color token. |
| `label-color` | [`ColorValue`](/shell/config/types#color-value) | `"fg-default"` | Label text color token. |
| `button-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"bg-surface-elevated"` | Button background color token. |

## Click actions

| Field | Type | Default | Description |
|---|---|---|---|
| `left-click` | [`ClickAction`](/shell/config/types#click-action) | `"lysctl focus stop"` | Action on left click. Default ends the Focus session. |
| `right-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on right click. |
| `middle-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on middle click. |
| `scroll-up` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll up. |
| `scroll-down` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll down. |

## Default configuration

```yaml
modules:
  focus:
    format: '{{ minutes }}m'
    during-meetings: false
    icon-name: ld-shield-check-symbolic
    border-show: false
    border-color: accent
    icon-show: true
    tooltip: true
    icon-color: auto
    icon-bg-color: accent
    label-show: true
    label-color: fg-default
    label-max-length: 0
    button-bg-color: bg-surface-elevated
    left-click: lysctl focus stop
    right-click: ""
    middle-click: ""
    scroll-up: ""
    scroll-down: ""
```


</div>

---
title: agents
outline: [2, 3]
---

# agents

<div v-pre>

How many sessions of the agents work or wait for an answer, with the sessions in a
dropdown.

Add it to your layout with `agents`:

```yaml
bar:
  layout:
    - monitor: "*"
      right: [agents]
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `format` | string | `"{{ waiting or working or '' }}"` | Format string for the label. |
| `icon-name` | string | `"ld-bot-symbolic"` | Symbolic icon name. |
| `border-show` | bool | `false` | Display border around button. |
| `icon-show` | bool | `true` | Display module icon. |
| `tooltip` | bool | `true` | Show the module's state in a tooltip on hover. |
| `label-show` | bool | `true` | Display text label. |
| `label-max-length` | u32 | `0` | Max label characters before truncation with ellipsis. Set to 0 to disable. |

::: details More about `format`

#### Placeholders

- `{{ waiting }}` - Sessions that wait for you
- `{{ working }}` - Sessions that work

#### Examples

- `"{{ waiting or working or '' }}"` - "1"
- `"{{ working }} working, {{ waiting }} waiting"` - "2 working, 1 waiting"

:::

## Colors

| Field | Type | Default | Description |
|---|---|---|---|
| `border-color` | [`ColorValue`](/shell/config/types#color-value) | `"green"` | Border color token. |
| `icon-color` | [`ColorValue`](/shell/config/types#color-value) | `"auto"` | Icon foreground color. Auto selects based on variant for contrast. |
| `icon-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"bg-surface-elevated"` | Icon container background color token. |
| `label-color` | [`ColorValue`](/shell/config/types#color-value) | `"auto"` | Label text color token. |
| `button-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"bg-surface-elevated"` | Button background color token. |

## Click actions

| Field | Type | Default | Description |
|---|---|---|---|
| `left-click` | [`ClickAction`](/shell/config/types#click-action) | `"dropdown:agents"` | Action on left click. Opens the agents dropdown by default. |
| `right-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on right click. |
| `middle-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on middle click. |
| `scroll-up` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll up. |
| `scroll-down` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll down. |

## Default configuration

```yaml
modules:
  agents:
    format: '{{ waiting or working or '''' }}'
    icon-name: ld-bot-symbolic
    border-show: false
    border-color: green
    icon-show: true
    tooltip: true
    icon-color: auto
    icon-bg-color: bg-surface-elevated
    label-show: true
    label-color: auto
    label-max-length: 0
    button-bg-color: bg-surface-elevated
    left-click: dropdown:agents
    right-click: ""
    middle-click: ""
    scroll-up: ""
    scroll-down: ""
```


</div>

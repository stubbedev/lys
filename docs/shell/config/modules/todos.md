---
title: todos
outline: [2, 3]
---

# todos

<div v-pre>

How many todos are overdue or for today, with every open one in a dropdown.

Add it to your layout with `todos`:

```yaml
bar:
  layout:
    - monitor: "*"
      right: [todos]
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `format` | string | `"{{ count }}"` | Format string for the label. |
| `hide-when-zero` | bool | `true` | Hide the module while no todo is overdue or for today. |
| `icon-name` | string | `"ld-list-checks-symbolic"` | Symbolic icon name. |
| `border-show` | bool | `false` | Display border around button. |
| `icon-show` | bool | `true` | Display module icon. |
| `tooltip` | bool | `true` | Show the module's state in a tooltip on hover. |
| `label-show` | bool | `true` | Display text label. |
| `label-max-length` | u32 | `0` | Max label characters before truncation with ellipsis. Set to 0 to disable. |

::: details More about `format`

#### Placeholders

- `{{ count }}` - Todos that are overdue or for today
- `{{ late }}` - Todos that are overdue

#### Examples

- `"{{ count }}"` - "3"
- `"{{ count }}{% if late %} ({{ late }} late){% endif %}"` - "3 (1 late)"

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
| `left-click` | [`ClickAction`](/shell/config/types#click-action) | `"dropdown:todos"` | Action on left click. Opens the todos dropdown by default. |
| `right-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on right click. |
| `middle-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on middle click. |
| `scroll-up` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll up. |
| `scroll-down` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll down. |

## Default configuration

```yaml
modules:
  todos:
    format: '{{ count }}'
    hide-when-zero: true
    icon-name: ld-list-checks-symbolic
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
    left-click: dropdown:todos
    right-click: ""
    middle-click: ""
    scroll-up: ""
    scroll-down: ""
```


</div>

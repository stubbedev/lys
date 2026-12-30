---
title: clock
outline: [2, 3]
---

# clock

<div v-pre>

Clock module configuration.

Add it to your layout with `clock`:

```yaml
bar:
  layout:
    - monitor: "*"
      right: [clock]
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `format` | [`StrftimeFormat`](/shell/config/types#strftime-format) | `"%a %b %d %I:%M %p"` | Format string using strftime syntax. |
| `icon-name` | string | `"ld-calendar-clock-symbolic"` | Symbolic icon name. |
| `border-show` | bool | `false` | Display border around button. |
| `icon-show` | bool | `true` | Display module icon. |
| `tooltip` | bool | `true` | Show the module's state in a tooltip on hover. |
| `label-show` | bool | `true` | Display text label. |
| `label-max-length` | u32 | `0` | Max label characters before truncation with ellipsis. Set to 0 to disable. |
| `next-event-minutes` | u32 | `15` | Minutes before an event starts that it shows beside the clock, with its call to join. Set to 0 to never show one. |
| `calendar-weekday-start` | [`WeekStart`](/shell/config/types#week-start) | `"auto"` | First day of the week in the calendar dropdown and in lys-calendar. |

::: details More about `format`

#### Common Specifiers

- `%H` - Hour (00-23)
- `%I` - Hour (01-12)
- `%M` - Minute (00-59)
- `%S` - Second (00-59)
- `%p` - AM/PM
- `%a` - Abbreviated weekday (Mon, Tue)
- `%A` - Full weekday (Monday)
- `%b` - Abbreviated month (Jan, Feb)
- `%B` - Full month (January)
- `%d` - Day of month (01-31)
- `%Y` - Year (2024)

#### Examples

- `"%H:%M"` - "14:30"
- `"%I:%M %p"` - "02:30 PM"
- `"%a %b %d %I:%M %p"` - "Mon Jan 15 02:30 PM"

:::

## Colors

| Field | Type | Default | Description |
|---|---|---|---|
| `border-color` | [`ColorValue`](/shell/config/types#color-value) | `"border-accent"` | Border color token. |
| `icon-color` | [`ColorValue`](/shell/config/types#color-value) | `"auto"` | Icon foreground color. Auto selects based on variant for contrast. |
| `icon-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"accent"` | Icon container background color token. |
| `label-color` | [`ColorValue`](/shell/config/types#color-value) | `"fg-default"` | Label text color token. |
| `button-bg-color` | [`ColorValue`](/shell/config/types#color-value) | `"bg-surface-elevated"` | Button background color token. |

## Click actions

| Field | Type | Default | Description |
|---|---|---|---|
| `left-click` | [`ClickAction`](/shell/config/types#click-action) | `"dropdown:calendar"` | Action on left click. |
| `right-click` | [`ClickAction`](/shell/config/types#click-action) | `"dropdown:weather"` | Action on right click. |
| `middle-click` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on middle click. |
| `scroll-up` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll up. |
| `scroll-down` | [`ClickAction`](/shell/config/types#click-action) | `""` | Action on scroll down. |

## Dropdown

| Field | Type | Default | Description |
|---|---|---|---|
| `dropdown-show-seconds` | bool | `false` | Show seconds in the calendar dropdown clock display. |

## Default configuration

```yaml
modules:
  clock:
    format: '%a %b %d %I:%M %p'
    icon-name: ld-calendar-clock-symbolic
    border-show: false
    border-color: border-accent
    icon-show: true
    tooltip: true
    icon-color: auto
    icon-bg-color: accent
    label-show: true
    label-color: fg-default
    label-max-length: 0
    button-bg-color: bg-surface-elevated
    left-click: dropdown:calendar
    right-click: dropdown:weather
    middle-click: ""
    scroll-up: ""
    scroll-down: ""
    next-event-minutes: 15
    dropdown-show-seconds: false
    calendar-weekday-start: auto
```


</div>

---
title: systray
outline: [2, 3]
---

# systray

<div v-pre>

System tray icons via the StatusNotifierItem protocol.

Add it to your layout with `systray`:

```yaml
bar:
  layout:
    - monitor: "*"
      right: [systray]
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `icon-scale` | [`Size`](/shell/config/types#size) | `1` | Tray item icon size. Accepts a scale multiplier or pixels (e.g. `"20px"`). |
| `item-gap` | [`Size`](/shell/config/types#size) | `0.25` | Gap between the task list's and the dock's entries; the tray's own entries follow the bar's module spacing. Accepts a scale multiplier or pixels (e.g. `"6px"`). |
| `blacklist` | array of string | `[]` | Glob patterns for tray items to hide. |
| `overrides` | array of [`TrayItemOverride`](/shell/config/types#tray-item-override) | `[]` | Custom icon and color overrides. |

::: details More about `blacklist`

Matches against item ID or title.
Example: `["*discord*", "Steam"]`

:::

::: details More about `overrides`

First matching override wins. Supports glob patterns.

```yaml
modules:
  systray:
    overrides:
      - name: "*discord*"
        icon: si-discord-symbolic
        color: blue
```

:::

## Default configuration

```yaml
modules:
  systray:
    icon-scale: 1.0
    item-gap: 0.25
    blacklist: []
    overrides: []
```


</div>

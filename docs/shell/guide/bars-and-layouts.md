---
title: Bars and layouts
---

# Bars and layouts

The bar has a left, a center and a right section, and you choose the modules in each. The **Bar** page of [Settings](/settings/) lets you drag them; everything there is also in the config.

<Shot name="settings-bar" alt="The Bar page of Settings, which edits the layout" />

## Choose what is in the bar

```yaml
bar:
  layout:
    - monitor: "*"
      left: [dashboard, workspaces]
      center: [clock]
      right: [battery, network, audio, systray, power]
```

`"*"` stands for every monitor. The [config reference](/shell/config/#bar-modules) lists the modules, and `custom-<id>` places one of [your own](/shell/guide/custom-modules).

::: details The layout you start with
Workspaces and media left, the clock in the center, and right the system tray, the background apps, the group `status` (`battery`, `bluetooth`, `network`, `audio`, `microphone`, `notifications`) and `power`.
:::

## Move the bar or hide it

```yaml
bar:
  location: bottom          # top, bottom, left or right
  auto-hide: fullscreen     # never, always, windows-overlap or fullscreen
```

A hidden bar comes back when the pointer reaches its edge. To hide or show it with a key, bind `lysctl bar toggle`.

## Make it bigger or tighter

```yaml
bar:
  scale: 1.25               # the whole bar
  button-icon-size: "20px"  # one part, in pixels
  group-spacing: 1          # between the items of a section
  module-spacing: 0.25      # between the modules of a group
```

[`bar`](/shell/config/bar) has the colors, corners, borders and button styles too, and [Sizes](/shell/guide/editing-config#sizes) says what the numbers mean.

## Give a monitor its own bar

Name the monitor by its connector, as `lysctl output list` shows it. `extends` takes over what the entry leaves out:

```yaml
bar:
  layout:
    - monitor: "*"
      left: [dashboard]
      center: [clock]
      right: [battery, network, audio, systray]
    - monitor: HDMI-A-1
      extends: "*"
      right: [audio, systray]
    - monitor: DP-2
      show: false
```

| Field | Meaning |
| --- | --- |
| `monitor` | Connector name (`"DP-1"`, `"HDMI-A-1"`) or `"*"` |
| `left`, `center`, `right` | Module lists |
| `extends` | Inherit from the entry with this `monitor` value |
| `show` | `false` hides the bar on this monitor |
| `auto-hide` | Overrides `bar.auto-hide` on this monitor |

::: details Which entry a monitor gets
A monitor uses the entry with its connector name, else the `"*"` entry; with neither it has no bar. An entry with `extends` takes every section it leaves empty, and `auto-hide` if unset, from its parent. Parents may extend others; a cycle or a missing parent ends the search. The full type is [`BarLayout`](/shell/config/types#bar-layout).
:::

## Group modules

Modules in a group share one box and sit closer together:

```yaml
right:
  - {name: status, modules: [battery, network, audio]}
  - systray
```

Modules listed on their own each keep a box of their own. In Settings, one button gathers a section's status modules into a group, and another dissolves it.

An item of a section is one of:

| Form | Example |
| --- | --- |
| Module | `clock` |
| Module with a CSS class | `{module: clock, class: primary}` |
| Group | `{name: status, modules: [battery, network]}` |

The class and the group's name (`#status`) are what [custom styles](/shell/guide/custom-styles) select by. A class belongs to that one item, so two clocks can look different, and modules in a group can have classes too.

## Change what a click does

```yaml
modules:
  clock:
    right-click: lysctl notification dnd toggle
  audio:
    right-click: lys-settings --page sound
    scroll-up: lysctl audio volume +2
    scroll-down: lysctl audio volume -2
```

Every module takes `left-click`, `right-click`, `middle-click`, `scroll-up` and `scroll-down`.

### Click actions

| Value | Does |
| --- | --- |
| `""` | Nothing |
| `dropdown:<name>` | Opens or closes a dropdown under this module |
| `brightness:<N>` | Changes every backlight by `N` percent (`+5`, `-5`), never below `modules.brightness.min-brightness` |
| `brightness:toggle` | Turns all backlights off, or back to 100% when all are off |
| anything else | Runs as a shell command |

The dropdowns are `audio`, `background-apps`, `battery`, `bitwarden`, `bluetooth`, `brightness`, `calendar`, `control-center`, `dashboard`, `mail`, `media`, `network`, `notification`, `recorder`, `treeman` and `weather`.

::: tip
The shell runs `lysctl audio mute toggle` and `lysctl audio volume` (`50`, `+5` or `-10`), with or without `--input`, by itself without starting a program, so they are quick enough to scroll with.
:::

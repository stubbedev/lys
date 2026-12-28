# Window rules

A rule says how the windows of an app open and look: floating, on a workspace, at
a size, hidden from screen shares.

In Settings, open **Rules & Session**. In
[`~/.config/lys-wm/config.yaml`](./getting-started#configure), rules are a list
under `rules`; when two set the same thing, the later one wins.

## Find the app ID

```sh
lysctl window list
```

The column App is what `app_id` matches. To point at a window instead:

```sh
lysctl window show "$(lysctl window pick)"
```

`app_id` and `title` are patterns: `^steam$` is exactly `steam`, `steam` is
anything that has it in its name. For an X11 program it is the window class.

## Float an app

```yaml
rules:
  - {app_id: ^org\.pulseaudio\.pavucontrol$, float: true, size: 800x600, position: center}
```

Add `remember: true` to open it where the last one closed.

## Open an app on a workspace

```yaml
rules:
  - {app_id: ^(discord|spotify)$, workspace: 9 silent}
  - {app_id: ^firefox$, workspace: 2}
```

With `silent` you stay where you are. `output: DP-1` picks a display instead.

## Keep a video in the corner

```yaml
rules:
  - {initial_title: ^Picture-in-Picture$, float: true, size: 25%x25%, position: 74%x72%, pin: true}
```

`pin` keeps it on screen when you switch workspace.

## Keep the screen awake

```yaml
rules:
  - {app_id: ^mpv$, idle_inhibit: visible}
  - {app_id: ^steam_app_, idle_inhibit: focus}
```

## Hide a window from screen shares

```yaml
rules:
  - {app_id: ^org\.keepassxc\.KeePassXC$, block_out_from: screencast}
```

The window is black in a share and in recordings. With `capture` it is black in
screenshots, too. Bars and notifications take the same key:

```yaml
layer_rules:
  - {namespace: ^lys-shell-notification-popup$, block_out_from: screencast}
```

`lysctl compositor layers` lists the namespaces.

## Stop an app from taking over

```yaml
rules:
  - {app_id: ^steam_app_, fullscreen: false, suppress: [fullscreen]}
  - {app_id: ^slack$, on_activate: urgent}
  - {app_id: ^org\.keepassxc\.KeePassXC$, title: Unlock, focus: false}
```

| Key | Does |
| --- | --- |
| `suppress` | Ignore requests: `fullscreen`, `maximize`, `activate` |
| `on_activate` | When the app wants attention: `focus`, only mark it `urgent`, or `ignore` |
| `focus: false` | Open without taking the focus |

## Change how one app looks

```yaml
rules:
  - {app_id: ^com\.mitchellh\.ghostty$, opacity: 0.9, blur: true}
  - {app_id: ^mpv$, border: {width: 0}, rounding: 0}
```

## Open windows as tabs of the focused one

```yaml
rules:
  - {app_id: ^org\.pwmt\.zathura$, group: tab}
```

## Leave some windows out

`exclude` drops the windows it matches, and a rule can look at the state of a
window as well as its name:

```yaml
rules:
  - {app_id: ^steam$, float: true, exclude: {title: ^Steam$}}
  - {is_floating: true, shadow: true}
```

## Try it on an open window

`window set` gives one window a rule until it closes:

```sh
lysctl window set 7 opacity 0.8
lysctl window set 7 border '{active: red, width: 4}'
```

Keys that place a window, such as `float` and `workspace`, count when it opens,
so close and reopen the app to see those.

::: details Windows that float without a rule
Dialogs, windows of a fixed size, and the popups that browsers and Electron apps
open beside their main window float on their own. Add `tile: true` to a rule to
tile one, or set `floating: {popup_windows: false}` for all popups.
[Rules](/wm/config#rules) explains how a popup is told apart.
:::

[Every matcher and key](/wm/config#rules).

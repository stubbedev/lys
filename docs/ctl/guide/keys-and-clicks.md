# Keys, clicks and the bar

Put a command on a key, on a click in the bar, or show what it prints there.

## Put a command on a key {#keybindings}

In Settings, open **Keyboard Shortcuts** and add one that runs a command. In
`~/.config/lys-wm/config.yaml`, add lines to your `binds`:

```yaml
binds:
  - chord: XF86AudioRaiseVolume
    action: exec lysctl audio volume +5
    flags: [locked, repeating]
  - chord: XF86AudioLowerVolume
    action: exec lysctl audio volume -5
    flags: [locked, repeating]
  - chord: XF86AudioMute
    action: exec lysctl audio mute toggle
    flags: [locked]
  - chord: XF86AudioPlay
    action: exec lysctl media toggle
    flags: [locked]
  - chord: XF86MonBrightnessUp
    action: exec lysctl output brightness +10
    flags: [locked, repeating]
  - chord: XF86MonBrightnessDown
    action: exec lysctl output brightness -10
    flags: [locked, repeating]
  - chord: Print
    action: exec lysctl capture region
```

`locked` lets a key work while the session is locked, and `repeating` while it
is held down. `lysctl compositor reload` puts them in force;
[Keys, mouse and gestures](/wm/guide/keys) has more.

::: tip
What the window manager does itself, such as focusing a window, needs no `lysctl`:
its [actions](/wm/actions) do it without starting a program.
:::

Another compositor runs the same commands. In Hyprland's config:

```ini
bindel = , XF86AudioRaiseVolume, exec, lysctl audio volume +5
bindl = , XF86AudioMute, exec, lysctl audio mute toggle
```

## Run one with a click in the bar {#click-actions}

The [click actions](/shell/guide/bars-and-layouts#click-actions) of the bar
take a command. In `~/.config/lys-shell/config.yaml`:

```yaml
modules:
  clock:
    right-click: lysctl notification dnd toggle
  audio:
    middle-click: lysctl audio mute toggle
    scroll-up: lysctl audio volume +5
    scroll-down: lysctl audio volume -5
```

## Show what a command prints in the bar {#in-the-bar}

A [custom module](/shell/guide/custom-modules) in the mode `watch` shows each
line that a command prints. The fields of a JSON object are the variables of
its templates, so a `watch` of lysctl needs nothing in between:

```yaml
bar:
  layout:
    - monitor: "*"
      right: [custom-unread, clock]
modules:
  custom:
    - id: unread
      mode: watch
      command: lysctl notification watch --json
      format: "{{ count }}"
      icon-name: ld-bell-symbolic
      left-click: dropdown:notification
      right-click: lysctl notification dnd toggle
      restart-policy: on-failure
```

`jq` makes other fields of them, here the text and the tooltip of the module:

```yaml
modules:
  custom:
    - id: playing
      mode: watch
      command: |
        lysctl media watch --json |
          jq -c --unbuffered '{text: (.player.title // ""), tooltip: (.player.artist // "")}'
      left-click: lysctl media toggle
      scroll-up: lysctl media previous
      scroll-down: lysctl media next
```

# Keys, mouse and gestures

Any key, mouse button, swipe or screen corner can run an action of the window
manager or a command of yours. The keys you start with are on
[First steps](./getting-started#default-binds).

<Shot name="settings-keys" alt="The Keyboard Shortcuts page of Settings, with a row for each shortcut" />

In Settings, open **Keyboard Shortcuts**, **Keyboard** or **Mouse & Touchpad**.
The yaml on this page goes in
[`~/.config/lys-wm/config.yaml`](./getting-started#configure). Add the lines for
`binds` to the list that is there; two binds with the same keys are an error.

## Open an app

```yaml
binds:
  - {chord: SUPER + B, action: exec firefox}
  - {chord: SUPER + E, action: exec lys-files}
```

For another terminal, change `ghostty` in the line of `SUPER + Return`.

`exec` runs a shell command. To jump to the window when the app already runs,
use [`summon`](./workspaces#bring-an-app-to-you).

## Set the volume, media and brightness keys

These run [`lysctl`](/ctl/). [Keys and clicks](/ctl/guide/keys-and-clicks) has
the whole list, with screenshots and media keys.

```yaml
binds:
  - {chord: XF86AudioRaiseVolume, action: exec lysctl audio volume +5, flags: [locked, repeating]}
  - {chord: XF86AudioLowerVolume, action: exec lysctl audio volume -5, flags: [locked, repeating]}
  - {chord: XF86AudioMute, action: exec lysctl audio mute toggle, flags: [locked]}
```

## Write a bind

| Part | Takes |
| --- | --- |
| `chord` | `SUPER`, `SHIFT`, `CTRL`, `ALT` and one key, joined by `+`. A lone `SUPER` works too |
| Key | `Return`, `Q`, `comma`, `XF86AudioPlay`, `mouse:272` (left button), `mouse_up` and `mouse_down` (wheel) |
| `action` | One of the [actions](/wm/actions) |
| `flags` | `locked`: also while locked. `repeating`: again while held. `release`: when let go. [More](/wm/config#binds-and-submaps) |
| `long_press` | Run only when held this many milliseconds |
| `description` | What lists of shortcuts show |

Try an action before you bind it, and see what is bound:

```sh
lysctl compositor dispatch "movetoworkspace 3 follow"
lysctl compositor binds
```

## Make a mode with its own keys

A submap swaps the binds for its own until you leave it. `SUPER + X`, then one
letter:

```yaml
binds:
  - {chord: SUPER + X, action: submap session}
submaps:
  session:
    - {chord: L, action: exec lysctl compositor submap reset && lysctl session lock}
    - {chord: S, action: exec lysctl compositor submap reset && lysctl session suspend}
    - {chord: Escape, action: submap reset}
```

Give every submap a way out. If you are stuck in one,
`lysctl compositor submap reset` leaves it.

## Change the keyboard layout

```yaml
input:
  keyboard:
    layout: us,dk
binds:
  - {chord: SUPER + I, action: nextlayout}
```

```sh
lysctl input layouts
lysctl input layout next
```

In Settings this is on **Keyboard**, with the repeat rate and the options of XKB,
such as Caps Lock as Escape:

```yaml
input:
  keyboard:
    layout: us
    options: caps:escape
    repeat_rate: 40
    repeat_delay: 250
```

## Set up the touchpad and the mouse

```yaml
input:
  touchpad:
    tap: true
    natural_scroll: true
    disable_while_typing: true
  pointer:
    accel_profile: flat
    accel_speed: 0.2
```

A setting for one device goes under its name, which `lysctl input list` prints:

```yaml
input:
  devices:
    "Logitech MX Master 3":
      scroll_factor: 0.5
```

[Every input setting](/wm/config#input_devices), with trackpoints, tablets and
touchscreens.

## Change the touchpad gestures

Out of the box three fingers sideways switch workspaces and three fingers up open
the overview. A `swipe` list replaces those, so keep the ones you like:

```yaml
gestures:
  swipe:
    - {fingers: 3, direction: horizontal, drive: workspaces}
    - {fingers: 3, direction: vertical, drive: overview}
    - {fingers: 4, direction: horizontal, drive: view}
    - {fingers: 4, direction: up, action: fullscreen}
  hold:
    - {fingers: 4, action: togglefloating}
```

`action` runs once. `drive` follows your fingers: `workspaces`, `overview`, `view`
(scroll the [columns](./windows#scroll-through-columns)), `move`, `resize`, and
`zoom` for a pinch. For a touchscreen, list swipes under `touch`:

```yaml
gestures:
  touch:
    - {edge: bottom, drive: overview}
```

[Gestures in full](/wm/config#gestures).

## Use the screen corners

Push the pointer into a corner to run an action:

```yaml
hot_corners:
  top_left: {action: overview toggle}
  bottom_right: {action: showdesktop}
```

In Settings they are on **Motion**.

## Zoom in

`SUPER + =` magnifies around the pointer, `SUPER + -` steps back and
`SUPER + Backspace` ends it. `SUPER + CTRL` + scroll does it smoothly.

```sh
lysctl output zoom in
lysctl output zoom 3
lysctl output zoom reset
```

## Make typing and pointing easier

| Setting | Does |
| --- | --- |
| `input.keyboard.sticky_keys` | Press a modifier, let go, then press the key |
| `input.keyboard.slow_keys` | Ignore keys held for less than this many milliseconds |
| `cursor.shake_to_find` | Shake the mouse to make the pointer large |
| `cursor.hide_while_typing` | Hide the pointer while you type |

```sh
lysctl input sticky-keys on
lysctl input slow-keys 300ms
```

The commands last until the next reload; the settings are on **Keyboard**.

::: details Keys that do not run
While a virtual machine or a remote desktop takes the keyboard, only binds with
the flag `locked` or `inhibit_proof` run. An app can also bind keys of its own
through the desktop portal; Settings lists them under **Keyboard Shortcuts**.
:::

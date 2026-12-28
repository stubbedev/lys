# Arrange windows

New windows share the screen with the ones already there. You decide whether
they sit side by side, stacked, in tabs, on a scrolling strip, or float above.

<Shot name="wm-tiles" alt="Two windows tiled side by side under the bar" />

The yaml on this page goes in
[`~/.config/lys-wm/config.yaml`](./getting-started#configure), with lines for
`binds` added to the list that is there. In Settings, open **Tiling & Tabs** and
**Keyboard Shortcuts**.

## Move, swap and resize

| Keys | Command | Does |
| --- | --- | --- |
| `SUPER` + arrow | `lysctl window focus left` | Focus the window on that side |
| `SUPER + SHIFT` + arrow | `lysctl window move left` | Move the window that way, also to the next display |
| `SUPER` + left drag | | Drop the window where you want it |
| `SUPER` + right drag | | Resize from the nearest corner |
| `SUPER + R`, then arrows | `lysctl window resize 40 0` | Resize; `Escape` leaves the mode |
| | `lysctl window swap left` | Trade places, each place keeping its size |
| | `lysctl window equalize` | Give the windows of the group equal shares |

## Split the space

A window opens beside the focused one. Once that would make the columns too
narrow, it opens under it instead. To choose yourself, press one of these before
you open the next window:

| Keys | Command | The next window opens |
| --- | --- | --- |
| `SUPER + D` | `lysctl window group horizontal --ephemeral` | Beside this one, in its space |
| `SUPER + S` | `lysctl window group vertical --ephemeral` | Under this one, in its space |
| `SUPER + T` | `lysctl window group tabs --ephemeral` | As a tab |

`--ephemeral` removes the group again when one window is left in it.

To turn a row into a stack and back:

```sh
lysctl window regroup opposite
```

::: details Change when windows stack
A new column that would be narrower than `min_trigger` pixels, or than the
display's width divided by `divisor`, stacks instead. `enabled: false` turns this
off.

```yaml
autotile:
  min_trigger: 600
  divisor: 2
```
:::

## Put windows in tabs

Press `SUPER + T` and open another window: both share one place, with a tab
each. Click a tab to show it; `SUPER + Left` and `SUPER + Right` step through the
tabs and on to the windows beside them. `SUPER + SHIFT` + arrow moves a window into the tabs beside
it, or out of them.

<Shot name="wm-tabs" alt="A file manager beside a group of two tabs that shows a document" />

```sh
lysctl window regroup toggle-tabs   # tabs from the group you have, and back
lysctl window tab next --wrap
lysctl window tab 2
lysctl window lock-tabs on          # new windows open beside the tabs
```

Keys for them:

```yaml
binds:
  - {chord: SUPER + W, action: changegroup toggletab}
  - {chord: SUPER + period, action: focustab next wrap}
  - {chord: SUPER + comma, action: focustab prev wrap}
```

## Scroll through columns

On a scrolling workspace windows keep their width and stand on a strip that is
wider than the screen. Good for small screens and for many windows.

<Shot name="wm-scrolling" alt="An editor and a document as two columns of a scrolling workspace" />

```sh
lysctl workspace arrange scroll     # this workspace
lysctl workspace arrange tree       # and back
```

For every new workspace, with the keys that go with it:

```yaml
layout: scroll
scroll:
  presets: [0.333, 0.5, 0.667]
  center: on-overflow
binds:
  - {chord: SUPER + Y, action: columnwidth preset next}
  - {chord: SUPER + bracketleft, action: consume left}
  - {chord: SUPER + bracketright, action: expel}
  - {chord: SUPER + C, action: center}
```

| Action | Command | Does |
| --- | --- | --- |
| `columnwidth preset next` | `lysctl window column-width next` | Step through the widths of `presets` |
| `consume left` | `lysctl window consume left` | Put the window in the column on that side |
| `expel` | `lysctl window expel` | Give the window a column of its own again |
| `columndisplay tab` | `lysctl window column-layout tabs` | Show the column as tabs |
| `center` | `lysctl window center` | Scroll the column to the middle |

Only some workspaces can scroll, too: see
[workspace rules](./workspaces#give-a-workspace-its-own-display-name-or-layout).
To scroll with the touchpad, [add a gesture](./keys#change-the-touchpad-gestures).

## Float a window

`SUPER + V` lifts a window out of the tiles and puts it back. Drag it with
`SUPER` and the left button; at an edge of the screen it snaps to that half, in a
corner to that quarter, and at the top to all of it.

<Shot name="wm-floating" alt="A document floating over two tiled windows" />

```sh
lysctl window float toggle
lysctl window place right           # half the screen
lysctl window place left-two-thirds
lysctl window place restore         # where it was before
```

Keys for halves and thirds:

```yaml
binds:
  - {chord: SUPER + CTRL + Left, action: place left}
  - {chord: SUPER + CTRL + Right, action: place right}
  - {chord: SUPER + CTRL + Up, action: place fill}
  - {chord: SUPER + CTRL + Down, action: place restore}
```

[`lysctl window place`](/ctl/reference/window#place) lists the other places. To
have an app always float, [write a rule](./rules#float-an-app).

## Keep a window in view

A pinned window floats and stays on screen when you switch workspace, which
suits a video or a call.

```sh
lysctl window pin toggle
```

## Fill the screen

| Keys | Command | Does |
| --- | --- | --- |
| `SUPER + F` | `lysctl window fullscreen toggle` | Cover the display, the bar included |
| | `lysctl window maximize toggle` | Fill the space beside the bar |
| | `lysctl window fullscreen on --fake` | Let a video player fill its tile |

## Hide a window

```sh
lysctl window minimize
lysctl window restore                    # the one hidden last
lysctl compositor show-desktop toggle    # slide them all aside
```

Minimized windows also wait in a row at the bottom of the
[overview](./workspaces#see-everything-at-once).

## Let apps take the terminal's place

When you start a picture viewer from a terminal, it can open in the terminal's
place and give it back when it closes:

```yaml
swallow:
  terminals: ^(com\.mitchellh\.ghostty|foot|kitty)$
```

In Settings, pick the terminals on **Windows**. `lysctl window swallow toggle`
shows the terminal beside the window again.

## Act on a whole group

`focusparent` selects the group around the window. Moving, swapping, floating and
closing then apply to all of it, until `focuschild` or another window is focused.

```yaml
binds:
  - {chord: SUPER + P, action: focusparent}
  - {chord: SUPER + SHIFT + P, action: focuschild}
```

The same from a terminal is `lysctl window focus parent` and
`lysctl window focus child`.

## Change how focus follows the mouse

By default the window under the pointer takes focus. To click instead:

```yaml
focus:
  follows_mouse: off
```

In Settings this is on **Windows**. [`focus`](/wm/config#focus) has the rest:
moving the pointer along with the focus, and what gets focus when a window
closes.

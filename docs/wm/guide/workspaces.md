# Workspaces and scratchpads

A workspace is a screenful of windows. Keep mail on one and work on another, and
switch with a key.

The yaml on this page goes in
[`~/.config/lys-wm/config.yaml`](./getting-started#configure), with lines for
`binds` added to the list that is there. In Settings, workspaces and scratchpads
are on **Tiling & Tabs**.

## Switch and move

| Keys | Command | Does |
| --- | --- | --- |
| `SUPER + 1` … `0` | `lysctl workspace focus 3` | Show the workspace |
| `SUPER` + scroll | `lysctl workspace focus e+1` | Next open workspace |
| Three-finger swipe | `lysctl workspace focus m+1` | Next open workspace of this display |
| | `lysctl workspace focus previous` | The one you came from |
| | `lysctl workspace focus empty` | A new, empty one |
| `SUPER + SHIFT + 1` … `0` | `lysctl window move-to-workspace 3` | Move the window there |
| | `lysctl window move-to-workspace 3 --follow` | Move it and go along |

Keys for the ones without:

```yaml
binds:
  - {chord: SUPER + O, action: workspace previous}
  - {chord: SUPER + N, action: workspace empty}
  - {chord: SUPER + SHIFT + N, action: movetoworkspace empty follow}
```

## See everything at once

`SUPER + Tab` opens the overview: the windows of the workspace, under a strip of
all workspaces.

<Shot name="wm-overview" alt="The overview: the workspaces along the top, and the windows of the first one below" />

| In the overview | Does |
| --- | --- |
| Type | Filter by title or app |
| Click a window, or arrows and `Return` | Go to it |
| Click a workspace or `+` | Go there, or to a new one |
| Drag a window onto a workspace | Move it there |
| `Delete` | Close the window |
| `Escape` | Clear the filter, then close |

```sh
lysctl compositor overview toggle
lysctl compositor overview on --of app      # all windows of this app
lysctl compositor overview on --of output   # every workspace, grouped
```

[Config](/wm/config#overview) lists every key of it.

## Switch windows with ALT + Tab

Tap `ALT + Tab` to go back to the last window. Hold `ALT` to see them all, from
every workspace, and press `Tab` until the right one is selected; `Escape`
cancels.

<Shot name="wm-switcher" alt="Three windows in a row over the desktop, the second one selected with its title under it" />

```sh
lysctl window focus last
lysctl window focus urgent      # the one asking for attention
```

## Have a terminal drop down

A scratchpad is a set of windows that shows over your work and hides again.

<Shot name="wm-scratchpad" alt="A terminal in the middle of the screen, over two windows that are dimmed" />

This one opens a terminal the first time:

```yaml
scratchpads:
  term: {exec: ghostty --class=org.example.dropdown, size: 60%x50%}
binds:
  - {chord: SUPER + grave, action: scratchpad toggle term}
```

`SUPER` with the key above `Tab` shows and hides it. Put any other window in it,
and take it out by moving it to a workspace:

```sh
lysctl workspace scratchpad term
lysctl window move-to-scratchpad term
lysctl window move-to-workspace 1
```

A scratchpad hides when you switch workspace, unless it has
`hide_on_workspace_switch: false`.

## Bring an app to you

Jump to a program wherever it is, or start it when it is not running. The first
word is a pattern for its app ID, which `lysctl window list` shows:

```yaml
binds:
  - {chord: SUPER + M, action: summon ^spotify$ spotify}
```

```sh
lysctl window summon '^spotify$' spotify
```

## Give a workspace its own display, name or layout

```yaml
workspaces:
  - {id: 1, output: DP-1, default: true, persistent: true}
  - {id: 9, name: chat, output: eDP-1, on_created_empty: vesktop}
  - {id: 5, layout: scroll}
```

| Key | Does |
| --- | --- |
| `output` | Open the workspace on this display |
| `default` | Show it first on that display |
| `persistent` | Keep it even when it is empty |
| `name` | Use the name in place of the number: `lysctl workspace focus chat` |
| `on_created_empty` | Run this when the workspace is shown empty |
| `layout` | `scroll` or `tree` |

`lysctl output list` prints the names of the displays.

## Drop the gaps for a lone window

```yaml
workspaces:
  - {match: single_tiled, gaps: {inner: 0, outer: 0}, borders: {width: 0}, rounding: 0}
```

[`workspaces`](/wm/config#workspaces) has the other looks a rule can set.

## Send a workspace to another display

```sh
lysctl workspace move-to-output next
lysctl workspace swap DP-1 HDMI-A-1
```

## Save a layout and put it back

`layouts` prints how the windows of each workspace are arranged, and
`set-layout` rebuilds one while those windows are open:

```sh
lysctl workspace layouts --json | jq '.[0]' > layout.json
lysctl workspace set-layout - < layout.json
```

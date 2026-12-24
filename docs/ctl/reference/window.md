---
title: window
outline: 2
---

<div v-pre>

# lysctl window

The windows: their focus, their place and how each shows.

## list

List the windows, oldest first, and mark the focused one. It changes nothing.

```sh
lysctl window list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | integer |
| `[].app_id` | string |
| `[].title` | string |
| `[].pid` | integer |
| `[].workspace` | integer |
| `[].output` | string |
| `[].rect` | object |
| `[].rect.x` | integer |
| `[].rect.y` | integer |
| `[].rect.width` | integer |
| `[].rect.height` | integer |
| `[].floating` | boolean |
| `[].fullscreen` | boolean |
| `[].minimized` | boolean |
| `[].asleep` | boolean |
| `[].urgent` | boolean |
| `[].focused` | boolean |
| `[].stack` | integer or null, left out when empty |
| `[].scratchpad` | string, left out when empty |
| `[].maximized` | boolean |
| `[].client_fullscreen` | boolean |
| `[].pinned` | boolean |
| `[].unresponsive` | boolean |
| `[].inhibits_shortcuts` | boolean |
| `[].content_type` | string |
| `[].content_source` | string |
| `[].icon` | object or null |
| `[].icon.serial` | integer |
| `[].icon.name` | string, left out when empty |
| `[].icon.sizes` | array of integers, left out when empty |
| `[].swallowed_by` | integer, left out when empty |
| `[].focus_timestamp` | integer |
| `[].group` | object or null |
| `[].group.id` | integer |
| `[].group.layout` | string |
| `[].group.index` | integer |

## show

Show a window. It changes nothing.

```sh
lysctl window show [WINDOW] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `WINDOW` | The ID of the window, the focused one when left out |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | integer |
| `app_id` | string |
| `title` | string |
| `pid` | integer |
| `workspace` | integer |
| `output` | string |
| `rect` | object |
| `rect.x` | integer |
| `rect.y` | integer |
| `rect.width` | integer |
| `rect.height` | integer |
| `floating` | boolean |
| `fullscreen` | boolean |
| `minimized` | boolean |
| `asleep` | boolean |
| `urgent` | boolean |
| `focused` | boolean |
| `stack` | integer or null, left out when empty |
| `scratchpad` | string, left out when empty |
| `maximized` | boolean |
| `client_fullscreen` | boolean |
| `pinned` | boolean |
| `unresponsive` | boolean |
| `inhibits_shortcuts` | boolean |
| `content_type` | string |
| `content_source` | string |
| `icon` | object or null |
| `icon.serial` | integer |
| `icon.name` | string, left out when empty |
| `icon.sizes` | array of integers, left out when empty |
| `swallowed_by` | integer, left out when empty |
| `focus_timestamp` | integer |
| `group` | object or null |
| `group.id` | integer |
| `group.layout` | string |
| `group.index` | integer |

## pick

Wait for a click on a window and print its ID. It changes nothing.

```sh
lysctl window pick [OPTION]...
```

Escape cancels.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | integer |

## icon

Print the icon a window gave itself, as a PNG. It changes nothing.

```sh
lysctl window icon WINDOW [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `WINDOW` | The ID of the window |

| Option | Meaning |
| --- | --- |
| `-s, --size INTEGER` | The edge in pixels it is wanted at: the image closest to it is printed (64 when left out) |

```sh
# save the icon of window 7
lysctl window icon 7 --size 128 > icon.png
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `size` | integer |
| `scale` | integer |
| `png` | string |

## focus

Focus a window. It changes what can be changed back.

```sh
lysctl window focus WINDOW [OPTION]...
```

A window on another workspace is shown there, and a minimized one comes back. Besides an ID, WINDOW is left, right, up or down, last for the window focused before, urgent for one that asks for attention, floating or tiled for the windows of that kind on the workspace, or parent and child for the group around the focused window and back.

| Argument | Meaning |
| --- | --- |
| `WINDOW` | The ID of the window, or where it is |

```sh
# focus window 7
lysctl window focus 7
# focus the window to the left
lysctl window focus left
# go back to the window focused before
lysctl window focus last
```

With `--json` it prints an empty object.

## close

Ask a window to close. It changes what can be changed back.

```sh
lysctl window close [WINDOW] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `WINDOW` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## minimize

Hide a window with its dialogs. It changes what can be changed back.

```sh
lysctl window minimize [WINDOW] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `WINDOW` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## restore

Bring a minimized window back and focus it. It changes what can be changed back.

```sh
lysctl window restore [WINDOW] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `WINDOW` | The ID of the window, the one minimized last when left out |

With `--json` it prints an empty object.

## summon

Bring an app's window here and focus it, or start the app. What it does cannot be undone.

```sh
lysctl window summon APP COMMAND [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `APP` | A regular expression without spaces that the app ID matches |
| `COMMAND` | The shell command to run when there is no such window |

```sh
# bring a terminal to this workspace, or open one
lysctl window summon '^foot$' foot
```

With `--json` it prints an empty object.

## float

Print or set whether a window floats. It changes what can be changed back.

```sh
lysctl window float [STATE] [OPTION]...
```

Without STATE it is printed.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn it on, off, or to the other of the two (on, off, toggle) |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `on` | boolean |

## fullscreen

Print or set whether a window covers its output. It changes what can be changed back.

```sh
lysctl window fullscreen [STATE] [OPTION]...
```

Without STATE it is printed.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn it on, off, or to the other of the two (on, off, toggle) |

| Option | Meaning |
| --- | --- |
| `--fake` | Leave the window where it is and only tell it that it is fullscreen |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

```sh
# make the window fullscreen, or end that
lysctl window fullscreen toggle
# let a video player fill its tile
lysctl window fullscreen on --fake
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `on` | boolean |

## maximize

Print or set whether a window fills the usable area. It changes what can be changed back.

```sh
lysctl window maximize [STATE] [OPTION]...
```

Without STATE it is printed. A maximized window leaves the bars in sight.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn it on, off, or to the other of the two (on, off, toggle) |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `on` | boolean |

## pin

Print or set whether a window stays on every workspace. It changes what can be changed back.

```sh
lysctl window pin [STATE] [OPTION]...
```

Without STATE it is printed. A tiled window floats first.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn it on, off, or to the other of the two (on, off, toggle) |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `on` | boolean |

## swallow

Print or set whether a window hides its terminal. It changes what can be changed back.

```sh
lysctl window swallow [STATE] [OPTION]...
```

Without STATE it is printed. It is on for a window shown in place of the terminal it was started from.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn it on, off, or to the other of the two (on, off, toggle) |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `on` | boolean |

## move

Move a window. It changes what can be changed back.

```sh
lysctl window move WAY [OPTION]...
```

At the edge of its workspace the window crosses to the neighbouring output. Out lifts it out of its group.

| Argument | Meaning |
| --- | --- |
| `WAY` | Which way, or out of its group (left, right, up, down, out) |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## swap

Exchange a window with its neighbour. It changes what can be changed back.

```sh
lysctl window swap DIRECTION [OPTION]...
```

Each place keeps its size.

| Argument | Meaning |
| --- | --- |
| `DIRECTION` | Which way (left, right, up, down) |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## resize

Grow or shrink a window. It changes what can be changed back.

```sh
lysctl window resize WIDTH HEIGHT [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `WIDTH` | The pixels to add to its width |
| `HEIGHT` | The pixels to add to its height |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

```sh
# make it 40 pixels wider and 20 lower
lysctl window resize 40 -20
```

With `--json` it prints an empty object.

## place

Float a window onto a part of the screen. It changes what can be changed back.

```sh
lysctl window place POSITION [OPTION]...
```

Restore returns the window to where it was before, floating or tiled.

| Argument | Meaning |
| --- | --- |
| `POSITION` | The part of the usable area (left, right, top, bottom, top-left, top-right, bottom-left, bottom-right, left-third, center-third, right-third, left-two-thirds, right-two-thirds, fill, almost-fill, center, restore) |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## move-to-workspace

Move a window to a workspace. It changes what can be changed back.

```sh
lysctl window move-to-workspace WORKSPACE [OPTION]...
```

A workspace is its number, the name a workspace rule gives it, e+1 or e-1 for the next or previous open one of every output, m+1 or m-1 for that of the focused output, empty for the lowest free number, or previous for the one shown before.

| Argument | Meaning |
| --- | --- |
| `WORKSPACE` | The workspace |

| Option | Meaning |
| --- | --- |
| `-f, --follow` | Show that workspace, with the window focused |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

```sh
# send the window to workspace 3
lysctl window move-to-workspace 3
# take it to a new workspace
lysctl window move-to-workspace empty --follow
```

With `--json` it prints an empty object.

## move-to-output

Move a window to an output and focus it there. It changes what can be changed back.

```sh
lysctl window move-to-output OUTPUT [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The output: its name, a direction from the focused one, or next |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## move-to-scratchpad

Move a window into a scratchpad. It changes what can be changed back.

```sh
lysctl window move-to-scratchpad SCRATCHPAD [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `SCRATCHPAD` | The name of the scratchpad |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## group

Wrap a window in a new group. It changes what can be changed back.

```sh
lysctl window group LAYOUT [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `LAYOUT` | How the group lays out its windows (horizontal, vertical, tabs) |

| Option | Meaning |
| --- | --- |
| `--ephemeral` | Dissolve the group when one window is left |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## regroup

Change the layout of a window's group. It changes what can be changed back.

```sh
lysctl window regroup LAYOUT [OPTION]...
```

Toggle-tabs goes between tabs and the split before them, opposite between the two splits.

| Argument | Meaning |
| --- | --- |
| `LAYOUT` | The new layout (horizontal, vertical, tabs, toggle-tabs, opposite) |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## tab

Show a tab of the nearest tab group around the focused window. It changes what can be changed back.

```sh
lysctl window tab TAB [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `TAB` | The number of the tab from 1, next or prev |

| Option | Meaning |
| --- | --- |
| `--wrap` | Go on at the other end after the last tab |

With `--json` it prints an empty object.

## lock-tabs

Keep new windows out of the nearest tab group around a window. It changes what can be changed back.

```sh
lysctl window lock-tabs STATE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `STATE` | Lock the group, unlock it, or switch between the two (on, off, toggle) |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## equalize

Give the windows of a window's group equal shares. It changes what can be changed back.

```sh
lysctl window equalize [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-a, --all` | Do so for every group of the workspace |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## consume

Move a window into the column beside it. It changes what can be changed back.

```sh
lysctl window consume SIDE [OPTION]...
```

It is for a scrolling workspace.

| Argument | Meaning |
| --- | --- |
| `SIDE` | The side the column is on (left, right) |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## expel

Take a window out into a column of its own. It changes what can be changed back.

```sh
lysctl window expel [OPTION]...
```

It is for a scrolling workspace.

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## center

Scroll a window's column to the middle of the output. It changes what can be changed back.

```sh
lysctl window center [OPTION]...
```

It is for a scrolling workspace.

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## column-width

Set the width of a window's column. It changes what can be changed back.

```sh
lysctl window column-width WIDTH [OPTION]...
```

WIDTH is a share of the output such as 50%, pixels such as 800px, either with + or - to change it by that much, or next and prev for the presets of the config. It is for a scrolling workspace.

| Argument | Meaning |
| --- | --- |
| `WIDTH` | The width, or the change |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

```sh
# take half of the output
lysctl window column-width 50%
# take a tenth of it more
lysctl window column-width +10%
# go to the next preset
lysctl window column-width next
```

With `--json` it prints an empty object.

## column-layout

Show the windows of a window's column stacked or as tabs. It changes what can be changed back.

```sh
lysctl window column-layout LAYOUT [OPTION]...
```

It is for a scrolling workspace.

| Argument | Meaning |
| --- | --- |
| `LAYOUT` | How to show them (stack, tabs) |

| Option | Meaning |
| --- | --- |
| `-w, --window INTEGER` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

## set

Give a window a rule of its own until it closes. It changes what can be changed back.

```sh
lysctl window set WINDOW KEY VALUE [OPTION]...
```

KEY and VALUE are those of a window rule in lys-wm's config, and win over every rule there.

| Argument | Meaning |
| --- | --- |
| `WINDOW` | The ID of the window |
| `KEY` | The key of the rule |
| `VALUE` | Its value, as in the config file |

```sh
# let window 7 shine through
lysctl window set 7 opacity 0.8
# give it a red border
lysctl window set 7 border '{active: red}'
```

With `--json` it prints an empty object.

## cast

Show a window in the dynamic screencasts. It changes what can be changed back.

```sh
lysctl window cast [WINDOW] [OPTION]...
```

A dynamic screencast goes on without a stop when it is pointed at something else.

| Argument | Meaning |
| --- | --- |
| `WINDOW` | The ID of the window, the focused one when left out |

With `--json` it prints an empty object.

</div>

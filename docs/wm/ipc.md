# IPC

For programs that talk to the window manager: a Unix socket that takes and answers
JSON. From a script, [`lysctl`](/ctl/) speaks it for you:

```sh
lysctl window list --json
lysctl workspace focus 3
lysctl compositor dispatch "workspace 3" "exec foot"
lysctl compositor watch workspace focus --json
```

The socket is `$LYS_WM_SOCKET`, which everything lys-wm starts has, or
`$XDG_RUNTIME_DIR/lys-wm/<WAYLAND_DISPLAY>.sock`:

```sh
echo '{"request":"active_window"}' | socat - "UNIX-CONNECT:$LYS_WM_SOCKET"
```

## Protocol

One request per connection: send one JSON line, read one, and the server closes the
connection, except for `watch` and `capture`. A request must arrive within 5 seconds
and be under 64 KiB.

```json
{"request":"dispatch","params":{"actions":["movetoworkspace 3"]}}
{"version":2}
```

| `request` | `params` |
| --- | --- |
| `dispatch` | `actions`, a list of at least one [action](./actions), optional `window` (ID); see [Batches](#batches) |
| `icon` | `window` (ID), `size` (pixels, above 0) |
| `upgrade` | `binary` (absolute path), optional `notice` |
| `create_output` | `mode` (`width`, `height`, `refresh_mhz`), optional `name`, `scale` |
| `remove_output` | `name` |
| `set_output` | `name`, and at least one of `enabled`, `mode` (`width`, `height`, optional `refresh_mhz`), `scale`, `transform`; see [Changing an output](#changing-an-output) |
| `set_workspace_layout` | The [workspace layout](#workspace-layouts) |
| `watch` | optional `snapshot`, `kinds`; see [Events](#events) |
| `set_watch_kinds` | `stream` (as `watch` answered it), optional `kinds` |
| `capture` | none; see [Input capture](#input-capture) |
| every query | none |

A field a request does not have is an error. The response always has
`version`, then either `error` or, where there is one, `result`:

```json
{"version":2,"error":{"code":"not_found","message":"no window has the focus"}}
```

| `code` | Meaning |
| --- | --- |
| `invalid` | Not a request lys-wm can read: not JSON, too long, an unknown field, wrong `params` or an unknown action |
| `unknown_request` | This lys-wm has no such `request` |
| `not_found` | The window, output or icon asked for is not there |
| `refused` | It failed for the reason `message` gives |
| `no_output_lit` | The change would leave no output showing the desktop |
| `layout_stale`, `layout_impossible` | A [workspace layout](#workspace-layouts) names something that is gone, or cannot be built |

`message` is for people; match on `code`.

`version` changes when the protocol does incompatibly. Refuse any version but your
own. You meet another one when an [upgrade](./guide/upgrade) moved the session to
another lys-wm; restart the client then.

Go programs of this repository use `lib/wmipc`, which declares every request,
result and event, and its client `lib/wmipc/wmclient`.

### Results

**`outputs`**: a list of

```json
{"name":"DP-1","description":"LG Electronics 27GL850","rect":{"x":0,"y":0,"width":2048,"height":1152},
 "scale":1.25,"mode":{"width":2560,"height":1440,"refresh_mhz":143912},"workspace":1,"focused":true,"powered":true,
 "capabilities":{"hdr":true,"vrr":true,"max_bitdepth":10,"oled":false}}
```

| Field | Meaning |
| --- | --- |
| `rect` | Logical pixels, after the transform |
| `workspace` | The workspace shown; absent on a mirror |
| `powered` | False while `dpms off` or an idle daemon has the output off |
| `shader`, `shader_error` | Path of the [screen shader](./shaders); why it is off, if it is |
| `hdr` | Present and true while the output carries an HDR signal |
| `zoom` | The zoom factor; absent at 1 |
| `transform` | `90`, `flipped-270`, ...; absent when normal |
| `mirror_of` | The output this one [mirrors](./config#outputs), or the `mirror` [action](./actions) made it mirror until the next reload |
| `primary` | Present and true on the output that [`primary_output`](./config#primary_output) or the `primaryoutput` [action](./actions) names. Absent on every output when nothing names one |
| `capabilities` | What the output can do, whatever its rule asks |
| `capabilities.hdr`, `.vrr` | It takes an HDR signal; adaptive sync |
| `capabilities.max_bitdepth` | `8` or `10` |
| `capabilities.oled` | Its EDID says it is an organic LED panel |

**`output_modes`**: what every connected output can show, by name, one that is
off or mirrors another included. `enabled` is false for one that is off.

```json
{"output":"DP-1","description":"LG Electronics 27GL850","enabled":true,
 "modes":[{"width":2560,"height":1440,"refresh_mhz":143912,"preferred":true,"current":true},{"width":1920,"height":1080,"refresh_mhz":60000}]}
```

**`workspaces`**: open workspaces in ID order;
`name` only when a rule names it.

```json
{"id":1,"output":"DP-1","windows":3,"visible":true,"focused":true}
```

**`scratchpads`**: the [scratchpads](./config#scratchpads) that hold a window or
are shown; `output` is where each shows or last showed.

```json
{"name":"term","output":"DP-1","shown":true,"windows":1}
```

**`windows`**: mapped windows, oldest first. **`active_window`**: the focused
one, or the error `not_found`.

```json
{"id":7,"app_id":"foot","title":"~","pid":4242,"workspace":1,"output":"DP-1",
 "rect":{"x":0,"y":0,"width":1024,"height":1152},"floating":false,"fullscreen":false,"maximized":false,
 "client_fullscreen":false,"pinned":false,"minimized":false,"asleep":false,"urgent":false,"unresponsive":false,
 "focused":true,"inhibits_shortcuts":false,"content_type":"none","content_source":"client",
 "icon":{"serial":3,"name":"foot","sizes":[32,64]},"stack":0,"focus_timestamp":12,
 "group":{"id":4294967297,"layout":"h","index":0}}
```

| Field | Meaning |
| --- | --- |
| `id` | Never reused while lys-wm runs |
| `app_id`, `title`, `pid` | For X11: the class half of `WM_CLASS`, `_NET_WM_NAME` or `WM_NAME`, `_NET_WM_PID` (0 if unset) |
| `workspace`, `scratchpad` | A window in a scratchpad has `workspace` 0 and `scratchpad` set to its name |
| `rect` | Layout coordinates; for a minimized window, where it returns when floating |
| `maximized` | Fills the usable area |
| `client_fullscreen` | The client is told it is fullscreen, including fake fullscreen in its tile |
| `pinned` | Stays on screen across its output's workspace switches; `workspace` is the one shown |
| `minimized` | Hidden, still counted in its workspace |
| `asleep` | No output has drawn it and no capture has shared it for two seconds: it is told it is suspended (xdg-shell) and gets no frame callbacks until it is seen again |
| `unresponsive` | The client has not answered a ping for 5 seconds; pings go out when the window gains focus |
| `inhibits_shortcuts` | Holds an active `zwp_keyboard_shortcuts_inhibitor_v1`: only `locked` and `inhibit_proof` binds run |
| `content_type` | `none`, `photo`, `video` or `game` |
| `content_source` | `rule` (a rule's `content` key) or `client` (`wp_content_type_v1`) |
| `icon` | From `xdg_toplevel_icon_v1`, or `null`. `name`: theme icon name; `sizes`: edges of the kept square buffers (up to 256 px, or the smallest if all are larger); `serial` changes with the icon. X11 windows have none |
| `stack` | Front-to-back index on its output, 0 on top (fullscreen, maximized, floating, tiled); absent when not shown |
| `swallowed_by` | ID of the window that [swallowed](./config#swallow) this terminal; absent otherwise |
| `focus_timestamp` | Sequence number, bumped when focus settles on the window; sort descending for MRU order. 0 = never focused |
| `group` | The container of a tiled window, `null` when floating. `id` is opaque and stable for the container's life; `layout` is `h`, `v` or `tab`; `index` is the position among its children (the tab in a tab group) |

**`layers`**: mapped layer-shell surfaces, in creation order. `id` is never
reused; `rect` is in layout coordinates.

```json
{"id":3,"namespace":"waybar","layer":"top","output":"DP-1","rect":{"x":0,"y":0,"width":2048,"height":30},"keyboard_interactivity":"none"}
```

**`devices`**: input devices. `capabilities` from `keyboard`, `pointer`,
`touch`, `tablet`, `tablet_pad`; keyboards also carry the seat's shared
`layout`. `class` is the [input section](./config#input_devices) that configures the
device: `pointer`, `touchpad` or `trackpoint`, or `none` for a device none of
them configures (a keyboard, a tablet, a virtual pointer).

```json
{"name":"AT Translated Set 2 keyboard","capabilities":["keyboard"],"class":"none","layout":{"index":0,"name":"English (US)"}}
{"name":"SynPS/2 Synaptics TouchPad","capabilities":["pointer"],"class":"touchpad"}
```

**`binds`**: every bind of the loaded config, in config order. `chord` is as
written; `flags` lists any of `locked`, `repeating`, `release`, `pass`,
`inhibit_proof` (a lone modifier always has `release`); `long_press_ms` and
`cooldown_ms` only when set.

```json
{"submap":"","chord":"SUPER","action":"global shell:launcher","description":"Open the launcher","flags":["release"],"cooldown_ms":150}
```

**`keyboard_layouts`**: the layouts in keymap order, and the index of the active one.
The [`switchlayout <n>`](./actions) action takes that index. The `layout` event tells
when the active one changes.

```json
{"names":["English (US)","Danish"],"active":1}
```

**State queries**, each matching an [event](#events) of the same name:

| Query | Result |
| --- | --- |
| `submap` | Active submap name, `""` for the default binds |
| `layout` | `{"index":0,"name":"English (US)"}`: layout group index and keymap description |
| `locks` | `{"caps":true,"num":false,"scroll":false}`, from the keymap's LEDs |
| `overview` | Whether the [overview](./config#overview) has input |
| `reduced_motion` | Whether `animations.reduced_motion` is in force |
| `config_problems` | `{"rejected":false,"messages":[]}`: `rejected` when the whole file was refused and the previous config runs; `messages` lists what was not applied |

**`flips`**: how many frames each output has shown since it came up, mirrors left out.
No event reports a flip: query twice and take the difference.

```json
[{"output":"eDP-1","flips":48210}]
```

**`cast_target`**: what the dynamic screencast source shows, as the `casttarget` action
set it:

```json
{"kind":"window","window":7}
{"kind":"output","output":"DP-1"}
{"kind":"none"}
```

A capture client creates the source with
`lys_dynamic_capture_source_manager_v1.create_source` and opens an
ext-image-copy-capture session on it. The session follows every change without
stopping. Frames are black while there is no target.

**`icon`**: the window's icon buffer whose smallest edge is at or above `size`, else the
largest. `not_found` when the window is gone or has no buffer; look a named icon up in
the icon theme yourself.

```json
{"size":64,"scale":1,"png":"<base64>"}
```

**`pick_window`**: waits up to 2 minutes for a click and answers the ID of the window
under it, or `not_found`. No client sees the click. Escape and closing the connection
cancel with `refused`. One pick runs at a time.

**`upgrade`**: moves the session to `binary`; see [Upgrading in place](./guide/upgrade).
`"unchanged":true` says the session already runs that file. With `notice`, a failure
also shows on every output.

```json
{"pid":4242,"binary":"/usr/bin/lys-wm","clients":12,"windows":7}
```

**`binary`**: the absolute path of the file the compositor runs, symlinks resolved.
Compare files, not strings:

```sh
[[ $(lysctl compositor binary) -ef /usr/bin/lys-wm ]]
```

**`workspace_layouts`**: every numbered workspace that holds a tiled or
floating window, in ID order, as `set_workspace_layout` takes it; see
[Workspace layouts](#workspace-layouts).

**`version`**: `2`.

### Batches

`dispatch` runs its `actions` in order and at once, so watchers see one change. It
stops at the first failure with `action <index> (<text>): ...`, counted from 0, and
earlier actions stay applied.

```json
{"request":"dispatch","params":{"actions":["workspace 2","exec foot","togglefloating"]}}
```

With `window`, the batch acts on that window, and the focus stays where it is:

```json
{"request":"dispatch","params":{"window":7,"actions":["togglefloating"]}}
```

| Refused with | When |
| --- | --- |
| `invalid` | An action does not act on a window |
| `not_found` | The window is gone |
| `refused` | The window is minimized or swallowed |

`movetooutput` and `movetoworkspace ... follow` still move the focus. So does a
window that turns fullscreen or maximized over the focused one.

### Workspace layouts

`workspace_layouts` reads where each workspace's windows are, and
`set_workspace_layout` builds one workspace that way, to save a desktop's
layout and restore it:

```json
{"request":"set_workspace_layout","params":{"workspace":2,"output":"DP-1",
 "tiled":{"layout":"h","children":[{"ratio":1,"window":7},
  {"ratio":1,"group":{"layout":"tab","children":[{"ratio":1,"window":8},{"ratio":1,"window":9}]}}]},
 "floating":[{"window":12,"rect":{"x":100,"y":80,"width":640,"height":480}}]}}
{"version":2}
```

| Field | Meaning |
| --- | --- |
| `workspace`, `output` | The workspace and the output it goes on; it opens there, or moves there with its windows |
| `tiled` | The tiled tree, absent for none: a group's `layout` (`h`, `v`, `tab`, or `scroll` for the root of a [scrolling](./config#layout-and-scroll) workspace) and its `children`, each exactly one of a `window` (ID) and a `group` |
| `ratio` | A child's share of its group, relative to its siblings' (lys-wm scales them to sum to the number of children); on a scrolling root, a column's share of the output's width |
| `fixed` | A scrolling root's column width in pixels; absent elsewhere |
| `floating` | Floating windows bottom to top, each at its `rect` in layout coordinates, fitted to its size limits |

- Every window named moves to the workspace, and a minimized one comes back.
- Tiled windows of the workspace that the tree does not name follow its children.
  Other floating windows stay as they are.
- The focus, the workspace shown and the focused output stay.

A refused request changes nothing:

| Error | When |
| --- | --- |
| `layout_stale` | A window ID is not mapped, or the output is not connected |
| `layout_impossible`, windows | None is named, one is named twice, or one is swallowed |
| `layout_impossible`, groups | A group is empty or of an unknown layout, or a ratio is not above 0 |
| `layout_impossible`, scrolling | The root is `scroll` on a tree workspace or the reverse, a column is not `v` or `tab`, or `fixed` is set elsewhere |
| `layout_impossible`, places | The workspace is below 1, or a floating rect is empty or off its output |

### Virtual outputs

`create_output` adds an output that exists only in memory, to stream to another
device. `lysctl output create 1920x1080@60 --scale 1.5 --name tablet` does the same:

```json
{"request":"create_output","params":{"mode":{"width":1920,"height":1080,"refresh_mhz":60000},"scale":1.5,"name":"tablet"}}
{"version":2,"result":{"name":"tablet"}}
```

- `mode` is required and is the only mode: every field above 0, edges up to
  16384, refresh up to 1000 Hz.
- `name` defaults to the lowest free `VIRT-<n>` and must be unused.
- `scale` overrides the [output rules](./config#outputs); without it the rules
  decide, as they do position and `disabled`.
- It gets workspaces like a monitor, and draws only while something captures it.

`remove_output` takes its `name`, and its windows move to the outputs left. Virtual
outputs last until lys-wm exits and block an [upgrade](./guide/upgrade). For permanent
ones, use [`virtual_outputs`](./config#virtual_outputs).

## Changing an output

`set_output` changes one output until the next reload, and leaves what it does not
name:

```json
{"request":"set_output","params":{"name":"DP-1","scale":1.25,"mode":{"width":2560,"height":1440}}}
```

- `mode` is one of the output's own: the nearest refresh rate within 1 Hz, the
  fastest of its size without `refresh_mhz`.
- `scale` is 0.25 to 10, and `transform` one of those of the
  [output rules](./config#outputs).
- An output that is off keeps what it is given for when it is enabled.
- A mode it does not have is `refused`, and turning off the last output that
  shows the desktop is `no_output_lit`.

## Debugging a running session

The `debug` action works on a live session. Paths are absolute.

```sh
lysctl compositor dispatch "debug damage on"            # tint what each frame draws anew
lysctl compositor dispatch "debug opaque on"            # tint what counts as opaque
lysctl compositor dispatch "debug planes on"            # tint what the GPU composites
lysctl compositor dispatch "debug trace start /tmp/frames.jsonl"
lysctl compositor dispatch "debug trace stop"
lysctl compositor dispatch "debug profile start /tmp/cpu.pprof"
lysctl compositor dispatch "debug profile stop"
lysctl compositor dispatch "debug heap /tmp/heap.pprof"
lysctl compositor dispatch "debug protocol on"          # keep each app's recent Wayland messages
lysctl compositor dispatch "debug protocol dump /tmp/wire.log"
lysctl compositor dispatch "debug protocol off"
lysctl compositor dispatch "debug spin 500"             # keep the compositor busy for 500 ms, 10000 at most
```

- The tints take `on`, `off` or `toggle`, the default.
- A trace has a line per frame, as `lys-wm --frame-trace` writes it. One trace and one
  profile run at a time.
- `debug protocol` keeps the last 4096 messages each app sent and was sent, in the
  format of `WAYLAND_DEBUG`. Window titles and the keys you press are among them.
- While it records, a frame that waits over a quarter second for an app writes a dump
  by itself: `$XDG_RUNTIME_DIR/lys-wm/<display>.stall-<n>.log`, the last 8 of them.
- `LYS_WM_DEBUG=wire` prints the messages to standard error from the start.

## Events

`watch` keeps the connection open and writes one JSON object per line:

```json
{"request":"watch","params":{"kinds":["output","workspace"],"snapshot":true}}
{"version":2,"result":{"stream":"<id>"}}
{"event":"workspace","output":"DP-1","workspace":2}
```

- `kinds` lists the events to write. Without it, or empty, every event is written.
- `snapshot` first writes the current state as events. Nothing is lost between it and
  what follows.
- `set_watch_kinds`, on a connection of its own, changes the `kinds` of an open watch.
- An [upgrade](./guide/upgrade) of lys-wm keeps the watch.

Events of one change arrive in this order: `dispatch`; per output
`output` and `workspace`; `focused_output`; per window `close`, `open`, then
its changes; `focus`; `show_desktop`; `mru`; `switcher`; `binds`; `submap`;
`layout`; `locks`; `reduced_motion`; `overview`; `cast_target`;
`config_problems`; `scratchpad`; `layer`.

| `event` | Fields | When |
| --- | --- | --- |
| `dispatch` | `action` | An action ran, from a bind or IPC |
| `output` | `change` (`added`, `removed`, `changed`), `output` | An output appeared, went, or changed geometry, scale, mode, description or power |
| `workspace` | `output`, `workspace` | An output shows another workspace |
| `focused_output` | `output` | Focus moved to another output |
| `open` | `window` (full object) | A window mapped |
| `close` | `window` (ID) | A window unmapped |
| `move` | `window`, `workspace` | A window moved to another workspace |
| `title` | `window`, `title` | Title changed |
| `app_id` | `window`, `app_id` | App ID changed |
| `rect` | `window`, `output`, `rect` | Moved, resized or changed output |
| `icon` | `window`, `icon` | Icon set or cleared |
| `urgent` | `window`, `urgent` | Asked for attention, or got it |
| `mode` | `window`, `floating`, `fullscreen`, `maximized`, `client_fullscreen` | Any of those changed |
| `minimized` | `window`, `minimized` | Minimized or restored |
| `asleep` | `window`, `asleep` | Fell asleep hidden, or woke because it is seen |
| `pin` | `window`, `pinned` | Pinned or unpinned |
| `swallow` | `window`, `swallowed_by` | Swallowed (ID) or shown again (0) |
| `unresponsive` | `window`, `unresponsive` | Stopped or resumed answering pings |
| `stack` | `window`, `stack` (index or `null`) | Front-to-back index changed, or shown/hidden |
| `group` | `window`, `group` (or `null`) | Entered, left or moved within a container |
| `focus` | `window` (ID or `null`) | Keyboard focus moved |
| `show_desktop` | `output`, `on` | `showdesktop` slid an output's windows aside, or back |
| `mru` | `windows` (IDs, most recent first) | MRU order changed |
| `switcher` | `open`, `selected` (ID or `null`), `title` | Switcher opened, changed selection or closed; `title` is for screen readers |
| `binds` | `binds` (as the `binds` query) | A reload changed the binds |
| `submap` | `submap` | Submap changed |
| `layout` | `layout` (`index`, `name`) | Keyboard layout group changed |
| `locks` | `locks` (`caps`, `num`, `scroll`) | A lock key toggled |
| `reduced_motion` | `reduced_motion` | A reload toggled `animations.reduced_motion` |
| `overview` | `open` | Overview opened (true as soon as it takes input) or started closing |
| `cast_target` | `target` | Dynamic screencast target changed |
| `config_problems` | `rejected`, `messages` | A config load left something out, was refused, or a later one fixed it |
| `scratchpad` | `name`, `output`, `shown`, `windows` | A scratchpad appeared, showed, hid, moved or changed count; only `name` when it went away |
| `layer` | `change` (`open`, `close`), `id`, `namespace`, `output`, `layer` | Layer surface mapped or went |
| `bell` | `window` (ID or `null`) | `xdg_system_bell_v1` rang |
| `window_menu` | `window`, `x`, `y` | `xdg_toplevel.show_window_menu`; the point is in layout coordinates |

A watcher that falls 256 events behind is disconnected. Connect again with `snapshot`.

## Input capture

`capture` hands the pointer and keyboard to a program when the pointer crosses a
screen edge, as Deskflow, Input Leap and lan-mouse need through the InputCapture
portal. The connection stays open: you write commands, lys-wm writes events, first
`keymap`. Closing it ends the capture.

```json
{"request":"capture"}
{"version":2}
{"command":"barriers","barriers":[{"id":1,"x1":1920,"y1":0,"x2":1920,"y2":1079}]}
{"command":"enable"}
```

| `command` | Fields | Effect |
| --- | --- | --- |
| `barriers` | `barriers`: list of `{"id","x1","y1","x2","y2"}` | Replace the client's barriers and disable it; an active capture ends with `deactivated` |
| `enable` | | Arm the barriers |
| `disable` | | Disarm them; an active capture ends without an event |
| `release` | optional `at` (`{"x","y"}`) | End the active capture, warping the pointer to `at` (clamped to the outputs); answered by `deactivated` |

- A barrier is a horizontal (`y1 == y2`) or vertical (`x1 == x2`) line in logical
  pixels, both ends included, with an `id` other than 0.
- It lies on the top or left edge of the pixels it names. The example is the right edge
  of a 1920x1080 output at 0,0.
- It does not trigger while the screen is locked, a button is held, a drag runs or a
  game holds the pointer.
- Only one capture is active at a time.

Each applied command is answered by `{"event":"applied"}` after the events it
caused. A malformed or refused command gets `{"event":"error","error":"..."}`
and ends the capture.

| `event` | Fields | When |
| --- | --- | --- |
| `keymap` | `keymap` (xkb text) | Capture opened, or a reload changed the keymap |
| `activated` | `activation`, `at` (`x`, `y`), `barrier` | Pointer pushed through `barrier`; `at` is where it would have gone; `activation` counts up per capture |
| `deactivated` | `activation`, `at` | Ended by `release`, new `barriers` or lys-wm; `at` is the pointer |
| `disabled` | | lys-wm ended the capture and disabled the client (session lock, or Super+Escape); send `enable` to re-arm |
| `motion` | `dx`, `dy` | Relative motion, accelerated |
| `button` | `button` (evdev code), `pressed` | |
| `scroll` | `dx`, `dy` | Smooth scroll, logical pixels |
| `scroll_discrete` | `dx`, `dy` | Wheel, in 120ths of a detent |
| `scroll_stop` | `x`, `y` | Smooth scroll ended on those axes |
| `frame` | | Ends a group of pointer events |
| `key` | `key` (evdev code), `pressed` | |
| `modifiers` | `depressed`, `latched`, `locked`, `group` | At activation and whenever a key changes them |

While a capture is active, no app gets input and no binds run. Super+Escape always ends
it and disables the client; no client sees the press.

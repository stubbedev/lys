# IPC

lys-wm listens on `$XDG_RUNTIME_DIR/lys-wm/<WAYLAND_DISPLAY>.sock` and exports
the path as `LYS_WM_SOCKET` to everything it starts.

## lysctl

[`lysctl`](/ctl/), the desktop's command line, speaks this protocol: its nouns
[`window`](/ctl/reference/window), [`workspace`](/ctl/reference/workspace),
[`output`](/ctl/reference/output), [`input`](/ctl/reference/input) and
[`compositor`](/ctl/reference/compositor) are commands to the compositor. It finds the socket
through `LYS_WM_SOCKET`, then takes the only socket in
`$XDG_RUNTIME_DIR/lys-wm`. `lysctl compositor dispatch <action>...` runs any
[action](./actions), each quoted as one argument, as one [batch](#batches).

## Protocol

One request per connection: the client sends one JSON line, reads one
response line, and the server closes the connection (except `watch` and
`capture`). Requests must arrive within 5 seconds and be under 64 KiB.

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

`version` changes when the protocol does incompatibly. A client refuses any
version but its own, naming both, as `lysctl` does. It meets another one
when an [upgrade](./guide/upgrade) has moved the session to another lys-wm and
the client has not been restarted, or the other way round. `upgrade` is the
one request `lysctl` also makes of a lys-wm of version 1, so that a session
can leave it.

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
| `primary` | Present and true on the one output [`primary_output`](./config#primary_output) names: the first placed output it matches. No output has it while the key is unset or matches no placed output, and a mirror never does. The `primaryoutput` and `clearprimaryoutput` [actions](./actions) set and clear it until the next reload |
| `capabilities` | What the output can do, whatever its rule asks: `hdr`, an HDR signal (the panel's EDID and the connector allow one and the renderer has the float targets HDR composites in); `vrr`, adaptive sync; `max_bitdepth`, `8` or `10`, the deepest frames its primary plane scans out; `oled`, an organic LED panel, as its EDID's DisplayID data says, and false where the EDID does not say. Every output takes every `transform`, as lys-wm rotates in its renderer |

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

**`keyboard_layouts`**: the keyboard's layouts in keymap order, named as
the `layout` query names them, and the index of the active one:
`{"names":["English (US)","Danish"],"active":1}`. The
[`switchlayout <n>`](./actions) action switches to one by that index,
and refuses an index past the last with an error naming `xkb: no layout`,
changing nothing. No event reports a change of the list itself; the
`layout` event reports a change of the active layout.

**State queries**, each matching an [event](#events) of the same name:

| Query | Result |
| --- | --- |
| `submap` | Active submap name, `""` for the default binds |
| `layout` | `{"index":0,"name":"English (US)"}`: layout group index and keymap description |
| `locks` | `{"caps":true,"num":false,"scroll":false}`, from the keymap's LEDs |
| `overview` | Whether the [overview](./config#overview) has input |
| `reduced_motion` | Whether `animations.reduced_motion` is in force |
| `config_problems` | `{"rejected":false,"messages":[]}`: `rejected` when the whole file was refused and the previous config runs; `messages` lists what was not applied |

**`flips`**: how many frames each output has flipped onto the screen since it
came up, `[{"output":"eDP-1","flips":48210}]`; mirrors are left out. Every
flip takes a laptop panel out of self refresh, so on a still desktop the
counts stand still. No event announces a flip: sample the query twice and
take the difference.

**`cast_target`**: what the dynamic screencast source shows:
`{"kind":"window","window":7}`, `{"kind":"output","output":"DP-1"}` or
`{"kind":"none"}`. The `casttarget` action sets it. A capture client creates
the source with `lys_dynamic_capture_source_manager_v1.create_source`
(lys-lib's `lys-dynamic-capture-v1.xml`, a privileged global) and opens an
ext-image-copy-capture session on it. The session waits for the first target
and follows every change without stopping: new buffer constraints only on a
size change, full damage on the first frame after a change. A window target
follows its window anywhere; when the window closes or the output goes, the
target clears and frames are black at the last size.

**`icon`**: the window's icon buffer with the smallest edge at or above
`size`, else the largest: `{"size":64,"scale":1,"png":"<base64>"}`. The error
`not_found` when the window is gone or has no icon buffer; resolve a named icon through the icon
theme yourself.

**`pick_window`**: waits for the next click and answers the window ID under it,
or the error `not_found`. The cursor is a crosshair and no client sees the pointer or click.
Escape cancels with the error `refused`; so does closing the connection. One pick at a
time; the client waits up to 2 minutes.

**`upgrade`**: `{"pid":...,"binary":...,"clients":...,"windows":...}` for the
new compositor process. If the session already runs `binary`, the same file
under any path, nothing happens. The answer is then the running process's,
with `"unchanged":true`. With `notice`, a failure also shows as a notice on
every output until it is dismissed, and an unchanged answer clears it.

**`binary`**: the absolute path of the file the compositor process runs,
symlinks resolved, `"/nix/store/…-lys-wm/bin/lys-wm"`; after an
[upgrade](./guide/upgrade) the new process's. Compare files, not
strings: `[[ $path -ef /run/current-system/sw/bin/lys-wm ]]` follows symlinks
and matches what `upgrade` treats as the same binary.

**`workspace_layouts`**: every numbered workspace that holds a tiled or
floating window, in ID order, as `set_workspace_layout` takes it; see
[Workspace layouts](#workspace-layouts).

**`version`**: `2`.

### Batches

`dispatch` runs its `actions` in order in one pass of the event loop, so they
land as one transaction: watchers see one burst, each window's `rect`
once. It stops at the first failure with `action <index> (<text>): ...`
(index from 0); earlier actions stay applied. An action on a window that is
gone, such as `closewindow 7`, fails with `not_found`.

```json
{"request":"dispatch","params":{"actions":["workspace 2","exec foot","togglefloating"]}}
```

With `window`, the batch acts on that window in place of the focused one,
which keeps the focus: no workspace is switched to show it, and a window in a
hidden scratchpad is acted on where it is. Every action must be one that acts
on a window, or the request is refused with `invalid`. A window that is gone
is refused with `not_found`, a swallowed or minimized one with `refused`, and
nothing changes. `movetooutput` focuses the window there, as it does without
`window`, and `movetoworkspace ... follow` shows it. A window that
turns fullscreen or maximized covers its workspace and takes that workspace's
focus, so that keys do not go to a window hidden behind it.

```json
{"request":"dispatch","params":{"window":7,"actions":["togglefloating"]}}
```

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

Every window named moves to the workspace, tiled where the tree puts it or
floating at its rect; a minimized one comes back. The workspace's tiled
windows the tree does not name stay, after the tree's children in its root;
its other floating windows stay as they are. The focused window keeps the
focus. Nothing else moves: the workspace shown and the focused output stay.

The request is refused, changing nothing, with the error `layout_stale` when a
window ID is not mapped or the output is not connected, and with
`layout_impossible` when the workspace is below 1, nothing is named,
a window is named twice or is swallowed, a group is empty or of an unknown
layout, a ratio is not above 0, `fixed` is set outside a scrolling root, the
root is `scroll` on a tree workspace or not on a scrolling one, a scrolling
column is not windows stacked (`v`) or tabbed, or a floating rect is empty or
off its output.

### Virtual outputs

`create_output` adds an output that exists only in memory, e.g. to stream to
another device:

```json
{"request":"create_output","params":{"mode":{"width":1920,"height":1080,"refresh_mhz":60000},"scale":1.5,"name":"tablet"}}
{"version":2,"result":{"name":"tablet"}}
```

- `mode` is required and is the only mode: every field above 0, edges up to
  16384, refresh up to 1000 Hz.
- `name` defaults to the lowest free `VIRT-<n>` and must be unused.
- `scale` overrides the [output rules](./config#outputs); without it the rules
  decide, as they do position and `disabled`.
- It behaves like a monitor in `outputs`, `wl_output`, `xdg_output`,
  wlr-output-management and ext-workspace, and gets workspaces.
- It renders offscreen on the session's GPU at its refresh rate, only while a
  capture (ext-image-copy-capture, wlr-screencopy, the screencast portal) is
  on it. Otherwise its windows get frame callbacks at
  [`hidden_frame_rate`](./config#hidden_frame_rate).

`remove_output` removes a virtual output by `name`: its workspaces and windows
move as when a monitor is unplugged, and its captures stop. Virtual outputs
last until removed or until lys-wm exits, and block an
[upgrade](./guide/upgrade). For permanent ones, use
[`virtual_outputs`](./config#virtual_outputs).

## Changing an output

`set_output` changes one output until the next reload, as wlr-output-management
tools do, and leaves what it does not name.

- `mode` is one of the output's own: the nearest refresh rate within 1 Hz, the
  fastest of its size without `refresh_mhz`.
- `scale` is 0.25 to 10, and `transform` one of those of the
  [output rules](./config#outputs).
- An output that is off keeps what it is given for when it is enabled.
- A mode it does not have is `refused`, and turning off the last output that
  shows the desktop is `no_output_lit`.

## Debugging a running session

The `debug` action works on a live session:

```sh
lysctl compositor dispatch "debug damage on"            # tint each frame's damage, fading over 8 frames
lysctl compositor dispatch "debug opaque on"            # tint what the culler treats as opaque
lysctl compositor dispatch "debug planes on"            # tint composited frames; untinted = direct scanout or overlay plane
lysctl compositor dispatch "debug trace start /tmp/frames.jsonl"
lysctl compositor dispatch "debug trace stop"           # same format as -frame-trace; see Frame pacing
lysctl compositor dispatch "debug profile start /tmp/cpu.pprof"
lysctl compositor dispatch "debug profile stop"
lysctl compositor dispatch "debug heap /tmp/heap.pprof"
lysctl compositor dispatch "debug protocol on"          # keep each client's recent Wayland messages in memory
lysctl compositor dispatch "debug protocol dump /tmp/wire.log"
lysctl compositor dispatch "debug protocol off"         # drop them
lysctl compositor dispatch "debug spin 500"             # run the compositor thread 500 ms without blocking
```

- Overlays take `on`, `off` or `toggle` (default). They are drawn after the
  scene and are not scene damage, so an idle screen stops redrawing once the
  last tint fades. `debug planes` never takes a window off direct scanout.
- Paths must be absolute. Only one trace and one profile at a time; a trace
  started with `-frame-trace` cannot be stopped here.
- `debug protocol on` records the last 4096 messages each client sent and was
  sent, so a client that stops responding can be looked at after the fact
  without having run it under `WAYLAND_DEBUG`. A message keeps the first 128
  bytes of its arguments; anything longer shows as `<truncated>`. Recording
  costs nothing while off, and a client that disconnects takes its record with
  it, as does an [upgrade](./guide/upgrade).
- `debug spin` keeps the compositor thread busy for that many milliseconds of
  its CPU time, 1 to 10000, without blocking and without a point where Go could
  preempt it, the way a long call into a driver would. Under a finite
  `RLIMIT_RTTIME` its realtime guard moves it to normal priority and logs the
  demotion with the thread's stack; see [Threading](./architecture#threading).
- `debug protocol dump` writes every connected client's record, oldest first,
  in the `WAYLAND_DEBUG` format. Each line is tagged `{pid/connection}`, since
  one process can hold several connections with their own object IDs, and its
  time counts in milliseconds from the start given on the first line.
  `LYS_WM_DEBUG=wire` prints the same lines live to stderr.
- While the protocol is recorded, a stall report also writes that dump by
  itself. lys-wm reports a commit that has waited over a quarter second for
  its syncobj acquire point or its writer's implicit fence, a buffer whose
  release waits for a display plane, and a syncobj release point the kernel
  has not reached over a quarter second after lys-wm let its buffer go, naming
  the surface, its client and the buffer, for a release point also its
  timeline, the point and what it waits for (the GPU fence lys-wm attached,
  or nothing when lys-wm signalled it or failed to). A line follows when the
  wait clears. The report then ends with the path of the dump taken at that moment:
  `$XDG_RUNTIME_DIR/lys-wm/<display>.stall-<n>.log`, beside the IPC socket,
  `<n>` from 0 to 7. One dump is written per stall, stalls found together share
  it, and the ninth overwrites the first. With recording off, nothing is
  written.

The trace format is described in [Frame pacing](./frame-pacing#the-trace).

## Events

`watch` answers `{"version":2,"result":{"stream":"<id>"}}`, then writes one JSON
object per line, each with an `event` field. The param `kinds` lists the events
to write, `{"request":"watch","params":{"kinds":["output","workspace"]}}`; without
it, or with an empty list, every event is written. A name that is not in the
table below is refused with `invalid`.

`set_watch_kinds` changes the `kinds` of an open watch, on a connection of its
own: once it is answered, every later event of the new `kinds` is on the stream.
An upgrade of lys-wm keeps a watch with its ID and its `kinds`.

With the param `"snapshot":true` a watch first writes the current state as the
events that would build it from nothing (outputs, workspaces, windows, focus,
scratchpads, layers, binds, submap, layout, locks, ...), those of its `kinds`.
The snapshot and the live stream are cut in one loop pass, so nothing falls
between them.

Events from one loop pass arrive in this order: `dispatch`; per output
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

A watcher 256 events of its `kinds` behind is disconnected; reconnect and re-query.

## Input capture

`capture` lets a software KVM (Deskflow, Input Leap, lan-mouse, via
lys-shell's InputCapture portal) take the local pointer and keyboard when the
pointer crosses a screen edge. It answers `{"version":2}` and stays open both
ways: the client writes commands, lys-wm writes events, as JSON lines. The
first event is `keymap`. Closing the connection ends the capture.

| `command` | Fields | Effect |
| --- | --- | --- |
| `barriers` | `barriers`: list of `{"id","x1","y1","x2","y2"}` | Replace the client's barriers and disable it; an active capture ends with `deactivated` |
| `enable` | | Arm the barriers |
| `disable` | | Disarm them; an active capture ends without an event |
| `release` | optional `at` (`{"x","y"}`) | End the active capture, warping the pointer to `at` (clamped to the outputs); answered by `deactivated` |

A barrier is a horizontal (`y1 == y2`) or vertical (`x1 == x2`) line in
logical pixels, with a non-zero `id` unique to the client. It lies on the top
or left edge of the pixels it names, both ends inclusive: the right edge of a
1920x1080 output at 0,0 is `{"x1":1920,"y1":0,"x2":1920,"y2":1079}`. It
triggers when relative motion would cross it, even though the pointer stops
at the edge. Barriers do not trigger while the session is locked, a pointer
constraint is active, a button is held on a surface or a drag is running.
Only one capture is active at a time.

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

While a capture is active, no input reaches surfaces and no binds run: the
focused surface gets `wl_keyboard.leave` and `wl_pointer.leave`, and the
pointer stays put. When it ends, keyboard focus returns with held keys and the
pointer re-enters whatever is under it. Super+Escape always ends the capture
and disables the client; no client sees the press.

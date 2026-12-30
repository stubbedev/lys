# Architecture

The decisions every change builds on. Scope and non-goals are in
[Scope](./guide/scope). When a decision changes, change it here in the same
commit.

## Pure Go

lys-wm builds with `CGO_ENABLED=0`, always. A C library is used only when no
reasonable Go alternative exists, and then it is loaded at runtime with
[purego](https://github.com/ebitengine/purego) (`dlopen`), never linked.

| Need | Source |
| --- | --- |
| GBM | `libgbm.so.1` through purego (`internal/gpu`) |
| Vulkan | `libvulkan.so.1` through lys-lib's `third_party/vk` and `gpu` |
| Input devices | `libinput.so.10` through purego (`internal/session`) |
| Keymaps and keyboard state | lys-lib's `xkb`, pure Go |
| Wayland wire protocol | in-repo codec (`wire`) and generator (`scanner`) |
| DRM/KMS ioctls, pixel formats, EDID | lys-lib's `drm`, `fourcc`, `edid` |
| epoll, memfd | `golang.org/x/sys/unix` |
| logind, systemd, D-Bus | lys-lib's `third_party/godbus` |
| udev | netlink, read directly |
| X11 window manager | a patched copy of `github.com/jezek/xgb` in `third_party/xgb` |
| Text | lys-lib's `render` on its `third_party/typesetting` |
| Icon themes | lys-lib's `icontheme` |
| Config file | `go.yaml.in/yaml/v3`, strict |

Adding a purego library or a dependency to this table is a decision.

- The Nix build bakes the purego libraries' store paths in; release builds load
  them by soname. `LYS_WM_LIBGBM`, `LYS_WM_LIBINPUT` and
  `LYS_LIBVULKAN` override them.
- Without cgo, `os.Setenv` does not reach libc's `getenv`: anything a driver
  reads must be in the process environment at start.
- Keymaps compile in the xkb v2 format; clients receive xkb_v1 text, as
  `wl_keyboard` carries. `TestLibxkbcommonClientsReadAllThreeLayouts` holds the
  output to libxkbcommon's `xkbcli`.
- lys-wm discovers no fonts. The tab font is `tabs.font`, else the Inter
  Regular embedded in the binary (lys-lib's `inter`).

## Packages

Everything lives under `internal/` except the commands.

| Package | Owns |
| --- | --- |
| `cmd/lys-wm` | The compositor binary: picks backend, renderer and primary GPU, builds the loop and compositor, the holder process, thread priority |
| `cmd/lys-wm-pace` | Boots lys-wm with its frame trace on and reports how smoothly each animation reached the screen ([Frame pacing](./frame-pacing)) |
| `compositor` | Connects backend events to the server, places windows, draws each output's frames; `cmd/lys-wm` and `harness` both build on it |
| `wm` | The pure core: container tree, workspaces, focus, rules, layout and the action dispatcher |
| `anim` | Easings, springs, tweens and the per-event animation table; pure |
| `binds` | Typed chords (keycode from the first layout, button or scroll direction), submaps and bind flags, matched to `wm` actions |
| `config` | The typed config, its validation and reload |
| `loop` | The event loop: fd sources, timers, signals, idle queue, mailbox; a manual clock for tests |
| `wire` | Message codec, fd passing, the object runtime generated bindings build on |
| `scanner` | Generates `protocol/{server,client}/...` from the XML pinned in `protocol/protocols.json` |
| `protocol/...` | Generated bindings, one package per protocol and side; never edited by hand |
| `server` | Display socket, clients, object maps, globals, sandbox listeners, the handover journal |
| `wlclient`, `wlclient/feedback` | The client side of a connection, for the nested backend and tests; reading dmabuf feedback |
| `backend` | The backend interface: outputs, frames, input devices, error classes |
| `backend/drm` | Atomic KMS on one DRM device |
| `backend/nested` | Outputs as windows on a host Wayland compositor |
| `backend/headless` | Virtual outputs rendered in software and injected input, for tests |
| `backend/virtual` | An in-memory output on any backend, paced by its own clock, never presented |
| `render` | The renderer interface |
| `render/soft`, `render/vulkan` | CPU and Vulkan (lys-lib `gpu`) renderers |
| `render/rendertest` | The scene and checks every renderer is held to the software renderer's pixels with |
| `gpu` | purego bindings for GBM, the dmabuf and YUV types; `PinThread` |
| `shader` | The screen-shader language: GLSL ES 1.00 subset to GLSL, SPIR-V and a Go program |
| `colorspace` | Transfer functions, primaries, ICC profiles, transforms between encodings; pure |
| `region` | Pixel regions as disjoint rectangles |
| `surface` | `wl_surface` state, content-update queues, subsurface trees, roles |
| `shell`, `seat`, `data`, `output`, `dmabuf`, ... | One package per Wayland protocol family, named after it; its package comment says what it implements |
| `xkb` | Keymaps through lys-lib's `xkb`, served as sealed memfds |
| `xwayland`, `xsync` | Xwayland, the X11 window manager, selection and Xdnd bridges; X SYNC counters for `_NET_WM_SYNC_REQUEST` |
| `session` | logind, udev, libinput: device access, hotplug, VT switching, the lid state and inhibitor, AC state; the holder protocol (`remote.go`) |
| `tabletinput` | Tablet tools and pads from libinput to the compositor |
| `handover` | Moves kernel objects and state to the next lys-wm process |
| `ipc` | The IPC socket and event stream |
| `systemd` | Hands the environment to D-Bus activation and the user manager; runs `lys-wm-session.target`; moves each launched command into a scope of its own |
| `powerprofile`, `rtkit` | lys-power's active power profile; RealtimeKit priority requests |
| `frametrace` | JSON-lines record of each composited frame's cost and presentation |
| `harness`, `testclient`, `testenv`, `golden` | Compositor-in-the-loop tests, a scripted client, skip-or-fail policy for missing tools, golden images |

Import rules:

- `wire`, `loop` and `region` import nothing from lys-wm.
- `wm` imports only `anim` and `render`'s value types; `anim` imports nothing
  from lys-wm.
- `protocol/...` imports only `wire` and other protocol packages of the same
  side.
- Backends and renderers never import `server` or `shell`. Backends import
  `wm` only for shared value types (`wm.ContentType`).

## Threading

One goroutine owns all compositor state and runs the event loop. Other
goroutines exist only at the edges, for work that blocks: they post closures
to the loop's mailbox and never read or write state themselves. A goroutine
that only hands back a result uses `Loop.Hand`: a closed loop is the shutdown
race and drops the closure, any other failure to wake the loop panics. One that
must clean up or answer when the loop is gone uses `Loop.Post` and handles its
error, where `loop.ErrClosed` alone means the loop has shut down.
Compositor state takes no locks. Packages under it that keep their own are the
loop's mailbox, the IPC server's connection set, the input queue in `session`,
and process-wide tables in `gpu` and `session`.

Input has a thread of its own. `session.Libinput` runs libinput on a goroutine
locked to one OS thread, with its own `loop.Loop`. libinput is not thread-safe,
so every libinput call happens there: context creation, dispatch, reading
events, adding and removing devices, suspend and resume, device settings,
keyboard LEDs and teardown, and libinput's open, close and log callbacks with
them. The reader dispatches whenever libinput's fd is readable, however long
the compositor loop is busy, so the kernel's per-client evdev buffer (64
events for a keyboard, about 16 keystrokes) never fills behind a slow frame.
It translates events into batches and hands them to the compositor loop with
`Loop.Hand`, in libinput's order and with its timestamps; device arrivals,
removals and reports travel in the same stream. At most 65536 input events wait
undelivered; beyond that the reader drops events and the loop reports how many.
libinput's `SYN_DROPPED` (the kernel overflowed before the reader got there)
and every message at libinput's error priority are reported too, so no loss is
silent.

The compositor loop reaches the reader only through the reader's mailbox.
Hotplug, suspend, resume and LEDs are posted and return at once;
`Reconfigure`, `Park` and `Unpark` wait for the reader's answer, which comes
between two libinput calls. The reader never waits on the compositor loop.
Devices are taken from and given back to logind on a third goroutine
(`loop.Serial`), so neither loop waits on D-Bus. An inactive session suspends
libinput on the reader, which closes the devices, so nothing is read until the
resumed devices are handed back. Parking for an upgrade stops dispatch on the
reader and delivers everything already read before `Park` returns; nothing is
read again until `Unpark`. `Close` stops taking devices, waits for the takes in
flight, stops the reader, tears libinput down on its thread, and delivers the
removals.

The loop never waits on another process, the GPU or client memory. Off the
loop (`Compositor.offLoop` or a package's own goroutine), result applied on
the loop:

- D-Bus calls once the session is up (devices, VT switches, the lid policy,
  portal settings).
- Config reloads (file, font, keymap); a bind's `exec`, forked in order.
- Connector probes (EDID over DDC), cursor theme files, tab label rasters.
- shm reads that could fault: a pool not on tmpfs or hugetlbfs, or more than
  `1 << 20` damaged pixels on a surface already showing a buffer, is copied by
  a goroutine first, gating the commit like an implicit-sync dmabuf.
- Captures into shm: fence wait and row copy. An abandoned capture sets an
  atomic `cancelled` flag the copy checks per row, the one shared-state
  exception.
- The Xwayland window manager's X connection.

On close the compositor waits for these goroutines.

The loop goroutine is locked to its OS thread (`gpu.PinThread`), so the
thread whose priority is raised is the one that renders, and pipeline
compiles on it leave realtime first (`gpu.CompileThrough`).

The pinned thread and the input reader's thread raise their priority the same
way (`lib/threadprio`, which every lys app's event loop shares at nice -10
without `SCHED_RR`), always with `SCHED_FLAG_RESET_ON_FORK`:
`SCHED_RR` 1, else `SCHED_RR` through rtkit, else nice -10, else nice -10
through rtkit. Whatever the level, the raise sets `uclamp_min` 1024, so the
scheduler keeps the thread on a performance core. The reader raises its own thread before it opens libinput and
drops the raise before the thread ends, so a loop burning the only CPU cannot
starve it. Packages grant the limit through PAM
(`packaging/limits.d/90-lys-wm.conf`), never a file capability, which would put
libc in secure mode and hide driver environment variables.

A `SCHED_RR` thread under a finite hard `RLIMIT_RTTIME` (always so through
rtkit, which demands one) gets a guard: a thread at `SCHED_RR` 2 waiting on a
CPU-time timer of the watched thread. Every tenth of the hard limit the thread
runs, the guard reads its voluntary context switches; when it ran half a tenth
or more without one, the guard moves it to `SCHED_NORMAL` at its nice value,
logs how long it ran, what it was doing and its goroutine's stack, and after a
backoff (1 s doubling to 1 min) hands the thread a job to take `SCHED_RR` back
itself and block once before the guard trusts it again, since the kernel only
clears the thread's realtime run when it wakes at a realtime policy. The guard
outranks the threads it watches, so no time-sharing load delays it; it does not
rely on `SIGXCPU`, which the kernel answers by raising the soft limit a second
for the whole process. rtkit's soft limit stays at its hard one. A thread whose
guard cannot be raised does not stay realtime.

## Launched commands

Every command lys-wm runs (`exec`, `autostart`, `summon`, scratchpad and
workspace commands) starts from the spawner as `sh -c` in a session of its
own. With `--systemd` and the user manager reached, the exec goroutine then
asks that manager, over the connection `systemd` already holds, for a scope
named as lys-shell's launcher names its apps (desktop's `spawn.ScopeName`,
launcher `lys-wm`), so no app shares lys-wm's cgroup, limits or OOM fate.
The move follows the start, so a child the shell forks before it is moved
stays in lys-wm's cgroup. A refusal is
reported unless the command has already ended, which leaves nothing to move.
Without `--systemd`, or when the user manager could not be reached at startup
(reported once), no scope is asked for and the commands stay in lys-wm's
cgroup: lys-wm never looks for a user manager it was not told to use.

## Errors that end the session

`Loop.Run` returns the first error a callback returns, and `lys-wm` exits with
it. `backend.Fatal` is the one predicate that decides which errors may reach
it from a scoped path (frames, planes, clients, transactions). It accepts only
errors lys-wm's own code types:

- **Device gone**: `backend.ErrDeviceLost`, wrapped where the condition arises
  on lys-wm's own devices. Every ioctl the DRM backend issues on its card goes
  through `backend/drm`'s `device`, which turns an `ENODEV` into
  `ErrDeviceLost`, naming the card, once the card confirms it by answering
  `ENODEV` to a capability query too. The nested backend's host connection
  hanging up or refusing a write, and a GPU reset too often, are wrapped the
  same way. A raw `ENODEV` says nothing about whose fd it came from: one from
  a client's resource (a dmabuf, a syncobj, an shm pool, a buffer exported by
  another GPU) never ends the session.
- **Broken invariant**: `backend.Broken`, a bug that should crash loudly: a
  frame, damage, change or removal for an output the compositor never placed,
  `BeginFrame` with a frame in progress, `Present` without one, a DRM event read failing other than with `EAGAIN` or `EINTR`
  (`ENODEV` there is the device gone).

Also fatal, returned to the loop directly rather than through a scoped path: a
failed `epoll_wait` or mailbox read in `Loop.Run`, a DRM event read error, a
failed rescan when a device resumes.

Everything else is scoped and reported through `Config.Report`:

| Scope | Failure | Recovery |
| --- | --- | --- |
| Frame | Render, readback, test or commit failure (`EINVAL`, GL error, `EACCES` after losing master, an `ENODEV` the card does not confirm) on a live output, a mirror or a stalled output's probe | `AbortFrame`, invalidate the scene, schedule another frame at the frame clock's pace. The first drop and the first recovery are reported. Commits failing for `SustainedFor` stall the output ([The lid](#the-lid)); a stalled mirror stays a mirror and keeps retrying. |
| Busy device | A nonblocking commit (frame, modeset, power-off, cursor or colour) refused with `EBUSY` while any output on the device has a flip pending: the kernel pulled that output's CRTC into the commit, as xe does whenever global display state changes | The output holds the rendered frame, the power-off or the dirty planes and commits them once from the next flip event, without a report or a dropped frame (#317, #460). A direct scanout refused this way is composited instead. With no flip pending, a frame, modeset or power-off commits blocking as a last resort. |
| Output events | A backend's add, change, damage or removal of an output, whichever of live, mirror, stalled or disabled the compositor placed it as (`placement` in `compositor/outputs.go`, one method per event); output rules reapplied after a change, a stall or the lid, failing to commit a mode or power state | Every placement handles every event: damage schedules a live output, a mirror or a probe and does nothing on a disabled one, as the DRM backend's `Wake` and `Resume` damage every output. A refused rule commit is reported and the output stays as it was, still placed by its state; the next output or lid event applies the rules again. A configuration a client or the config file applies gets the error back instead. |
| Planes between frames | Cursor or gamma commit rejected | Reported once, state stays dirty and is committed again. A cursor refused with `EINVAL`/`ERANGE` moves into the frame. |
| Client | A failing request | A request meeting an error `backend.Fatal` accepts stops the compositor, naming the client. Any other error, a client resource's own failure included, is sent to that client as `wl_display.error` and kills only it (`server.Client`, #428); a failed capture sends `failed`. |
| Client teardown | A destroy hook failing as a client leaves, is killed or the compositor closes | Every remaining hook still runs. A protocol error for a client already gone is dropped; an error `backend.Fatal` accepts reaches the loop; anything else is reported once with the client and the object. |

### GPU reset

A lost Vulkan device (lys-lib `gpu.ErrDeviceLost`) is `backend.GPULost`, not
fatal.

- After a loss every renderer call is a successful no-op (`render.LostPass`,
  `LostRead`); no caller sees an error. `Renderer.Lost` is the one place a
  loss is reported, asked after every output frame and on a failed frame.
- `Renderer.Recover` rebuilds in place: textures, targets and shaders keep
  their identity, dmabuf-backed ones reimported from their open fds. The
  compositor then re-uploads shm surfaces, drops what it drew itself and
  repaints every output (`compositor/gpureset.go`).
- A target the Vulkan renderer exports (`NewExportedTarget`,
  `NewLinearCopyTarget`) hands out its dmabuf as a `gpu.Buffer` the caller
  owns and closes. It outlives the target and the device, so nothing a caller
  holds dies in `Recover`; the renderer duplicates descriptors for itself only
  when a device is lost.
- More than lys-lib's `gpu.LossLimit` (3) losses within `LossWindow` (1 min)
  returns `backend.ErrDeviceLost`. Secondary-GPU blitters in `backend/drm`
  recover the same way, bounded separately.
- `Renderer.LoseDevice` raises a loss for tests.

## Pure core

`internal/wm` knows nothing about Wayland, X11, rendering or I/O. It is a
value-level model of the container tree, workspaces and focus: functions from
state and event to new state and effects. The protocol glue translates client
requests and backend input into `wm` events, and `wm` effects into protocol
events and render state.

### Container tree

Each workspace is a tree in the hy3 model. Behaviour is read from hy3; its
code is never ported.

- Groups: a root group (horizontal when the area is wider than tall), split
  groups whose child ratios always sum to the child count, tab groups showing
  one child under a tab bar; windows are leaves.
- A new window goes right after the focused window in the same group and takes
  focus.
- Removing a child shares its ratio among its siblings; focus moves to the
  previous sibling, or the next if it was first.
- Removal collapses only invalid groups, walking up: an empty group goes; a
  group with one child collapses into it when it is an active ephemeral group,
  a split holding a split, or a tab group holding a one-tab tab group. The root
  keeps a lone window. hy3's `node_collapse_policy` (2) applies only to moves.
- An ephemeral group around one window is staged, becomes active at two
  children, and dissolves when it drops back to one.

Layout (`wm.Arranger`) is a pure function from tree, area and spacing to
placements. Split edges are rounded from cumulative ratios, so children cover
the area exactly. Gaps shrink the area by the outer gap, then take the inner
gap around each split edge (odd pixel after the edge), so neighbours are
exactly the inner gap apart at any depth. Directional focus, moves and drops
work on the gapless arrangement.

### Workspaces

Workspaces follow Hyprland:

- Numbered from 1, created on first use, dropped once empty and not shown. A
  new output shows the first free one.
- Switching to a workspace shown on another output focuses that output.
- `e+N`/`e-N` step through open workspaces of every output in ID order,
  wrapping. `previous` is the focused output's last workspace, recreated if
  dropped.
- Outputs are known by connector name: unplugging moves their workspaces to
  the focused output, the first left if the lost one was focused; replugging
  returns them. What was shown stays shown: the lost output's workspace and
  scratchpad, if they hold windows, take over the receiving output when the
  lost one was focused or the receiver shows no window, and keep focus.
  Floating windows move with their workspace. A replugged output shows the
  focused workspace if it is coming home, and focus follows it; the receiver
  goes back to the workspace it showed before. After the last output goes, the
  next one shows what it showed. An output that stops displaying (its commits
  stalled, [The lid](#the-lid)) goes and comes back the same way.
- Workspace rules are resolved to connector names whenever outputs change:
  bound workspaces live on their output, `default` is shown first,
  `persistent` is never dropped, a name is a second address. Selector rules
  (`single_tiled`, `fullscreen`, `any`) set gaps, border, rounding and shadow
  at arrange time; each placement carries its workspace's look.

### Animations

`internal/anim` is pure: bézier easings, closed-form springs, and tweens that
sample a curve at a monotonic time and retarget from the value they show. The
compositor keeps a tween per window over its tile, sets it when a layout change
lands, and samples it once per frame at the vblank the frame aims at, or at
the frame's start without one (`Config.Clock` lets tests drive time). See
[Frame pacing](./frame-pacing).

- A window's draw ops are recorded at its goal geometry and mapped onto the
  animated tile, so surfaces, border and popups move as one and the op diff
  damages exactly what moved.
- An output schedules frames for as long as an animation overlaps it.
- Key-triggered default springs cover at least 7.5% of their travel on the
  first 60 Hz frame, half by the fourth and 95% by the tenth
  (`anim/defaults_test.go`), with no initial velocity.
- A closing window leaves the window list (input, layout) at once; a snapshot
  of its surface tree and border, taken at unmap, animates above its output's
  windows until its animation ends.

### Layout changes land together

A layout change that gives windows a new size is a transaction
(`compositor/transaction.go`). `reconcile` sends configures at once but
installs placements (tile, rect, layer, stack, tab bars, the animations they
start) only when the change lands. Drawing, hit testing and popup placement all
read those placements, so what is shown and what takes input are one state.
Keyboard focus and `activated` do not wait.

- **Who is waited for**: a visible, non-minimized window on an output whose new
  size differs from both what it was last asked for and what it has drawn. No
  such window: the change installs in the same call, no timer, no hook.
- **Mapping waits only for the new window**: a new window fades in on its
  first frame at its placement; neighbours that have not drawn their new size
  are stretched. A new window not yet drawn at its placement is the change's
  only member (#510): an X window maps at the size it was created with and is
  configured to its tile only then, so it stays unshown until Xwayland commits
  a buffer at the tile, or the bound passes, the X counterpart of xdg's initial
  configure. `Config.HoldOpening` waits for the neighbours too.
- **Barrier**: a commit answering the configure is parked by a
  `surface.Barrier` at the end of its gates, so it counts as ready only once its
  fence, FIFO and commit-timing gates are open. Its frame callback is parked
  too. On xdg-shell the answer is the ack of the last configure with a buffer;
  on X it is a commit at the configured size, plus a raised
  `_NET_WM_SYNC_REQUEST` counter for clients that use it. A null attach unmaps
  at once. Synchronized subsurfaces park with their parent.
- **Landing**: when the last member is ready, or at the bound, placements are
  installed and every barrier released in one loop pass.
- **Bound**: `DefaultHoldBound`, 100 ms, not configurable. A client that misses
  it is marked stalled and not waited for again until it catches up.
- **No queueing**: anything that changes the arrangement during a hold (window
  opens, closes, unmaps, client dies, workspace switch, output goes) lands the
  old change at once and starts over.
- **Mismatched content**: a client that has not answered is scaled to its
  frame (`frame.stretch`), on every renderer. A client that answered with a
  different size is drawn at its own size, clipped to its frame. Hit testing
  uses the client's real geometry.
- **Drags coalesce**: pointer motion only marks a step; the next frame moves
  `wm` state and reconciles, one configure per frame, never while a change is
  in flight. A drag holds for at most `dragHoldBound` (17 ms). Three reused
  `wm.Arranger`s hold the shown, held and next arrangement.

A resized layer surface is placed by the size of the surface it committed, held
to its anchors: the old buffer keeps its old place until the client commits for
the resizing configure, and a buffer of the size asked for in the same commit
shows at that size's place at once. A surface moving under a
still pointer sends its client a motion unless the pointer is locked.

A client commit wakes only the outputs whose last frame drew its surface tree,
unless its placement may have changed (bounds, role geometry, offsets, gaining
or losing a texture, a new surface, a role without a stated placement such as a
cursor). Anything not known to stay put wakes every output.

## Dispatch

One typed `wm.Action` set and one `wm.Dispatch`. Keybinds,
`lysctl compositor dispatch`, the IPC socket and protocol requests such as
foreign-toplevel activate all call it. Nothing else mutates WM state.

An action on a window (`wm.WindowAction`) takes the window it acts on as a
`wm.Target`, resolved once when it runs: the focused node, or the window an
IPC dispatch names (`wm.OnWindowAction`). It acts on a named window where that
window is, and leaves the focus, the shown workspaces and the scratchpads as
they were. Focus follows only when the action is defined to move it
(`movetooutput`, `movetoworkspace ... follow`) or when the window covers its
workspace (fullscreen, maximized), which keeps keys off a window hidden behind
it. A named window that is swallowed or minimized is refused.

## Opening floating

A new toplevel floats when a rule says so, or, unless a rule tiles it, when it
has a parent, a fixed size (min equals max), is an X11 modal or dialog, or is
a popup window (`compositor/popupwindows.go`). No protocol marks a browser's
`window.open` popup: Chromium and Firefox send no parent, the same app ID and
a placeholder title, and never state the size the page asked for. What sets
them apart on the wire is the decoration mode: both ask for client-side
decorations on the windows they draw a tab strip on and for server-side ones
on popups, and Electron's frameless windows ask for client-side ones beside
framed main windows. So a toplevel whose requested mode differs from that of
its client's first open window that requested one is a popup window. The
verdict is taken when the toplevel first commits, so its initial configure is
0x0 and the client picks its size, and kept after map, so a popup does not
tile when its opener closes. A client's first window is never one; a client
that asks the same mode everywhere (a browser with its own title bar turned
off) tiles as before. The placement is centred over the opener and clamped to
the output.

The requested mode is honoured: a toplevel that asks `xdg-decoration` or the
KDE protocol for client-side decorations (or KDE's none) is answered with that
mode and gets no lys-wm title bar. Answering server-side regardless made
Firefox, which asks again on every answer that is not the one it asked for,
ping-pong `request_mode` with lys-wm without end.

## Input objects

- A tablet tool is in proximity of a surface only through a tool object whose
  tablet seat still holds the tablet: `proximity_in` names the tablet, and no
  motion, tip, button or frame reaches a tool object before it. A client left
  with no such object is not the tool's focus and gets the pointer instead.
- A tool's tip and buttons are held on the seat for as long as the device holds
  them, and the surface the tool enters is told of them with `proximity_in`. A
  tip or button let go while the tool has no focus (its surface destroyed
  mid-stroke, the tool over a client without the tablet protocol) is let go on
  the seat too, so the next surface gets a hovering tool, not a stroke.
- Buttons belong to the seat's pointer, not to one `wl_pointer`: a release
  goes to every `wl_pointer` of the focused client, the one made after the
  press and entered since included, as wlroots sends it. `wl_pointer.enter`
  carries no buttons and the protocol pairs no release with a press, so a
  client that replaces its `wl_pointer` under a held button still learns that
  the button was let go.

## Content updates

- Each `wl_surface.commit` makes a content update. Extensions attach gates it
  must pass before applying (explicit-sync acquire point, fifo barrier,
  commit-timing target) and state that becomes current with it (release point,
  alpha multiplier, constraint region, colour description, content type).
- Updates apply strictly in commit order; a held update holds back later ones,
  so fifo queues frames instead of dropping them.
- A synchronized subsurface keeps one cached update that absorbs its commits
  and enters its queue when the parent applies.
- Unapplied state (pending, sync cache, queued update) locks its buffer. A
  client may destroy such a `wl_buffer`; its memory is released only when no
  state holds it. Applied state does not lock its buffer.
- A frame latches what it draws: presentation feedback moves from the surface
  to the frame and is reported at the next vblank. An update that applies
  after the latch is not reported for that refresh.
- The fifo barrier clears at the latch, at once when no powered output shows
  the surface, and when an output powers off or goes away.
- A commit-timing target is due once the earliest next flip of an output
  showing the surface reaches it, or at the target time, guaranteed by a timer.

## GPU

### Devices

- Nothing assumes one GPU. Each DRM card on the seat gets its own `backend/drm`
  instance. Every output is rendered on one primary GPU, since client buffers
  become textures in its context. The primary is passed explicitly, never a
  global.
- Primary (`choosePrimary`, `cmd/lys-wm/native.go`): `gpu` in the config, else
  the boot VGA device with a render node, else the first card with a render
  node, else the first card rendering in software. Choice and reason are
  logged.
- Secondary cards show frames the primary rendered. With a render node: GPU
  blit from a linear buffer the primary renders (or, on NVIDIA, a linear copy
  made by its Vulkan copy engine), ordered by sync files. Without one (vkms,
  DisplayLink): CPU copy into linear dumb buffers. A secondary blits with the
  primary's renderer and nothing else: a Vulkan session's card without a
  Vulkan driver takes the CPU copy, and a lavapipe session's secondaries take
  the primary's linear buffers or the CPU copy, since a blit on the CPU costs
  what the copy does.
- Cards come and go with udev. A removed secondary drops its outputs; losing
  the primary is fatal. Connector names are globally unique across cards.
- GBM gets its own file on the device (the render node, or a second card file
  where it needs dumb buffers), and the Vulkan driver opens its own, because
  GEM handles are per file. KMS imports close their handles
  once the framebuffer holds a reference.

### Renderers

| Renderer | Selected by | Notes |
| --- | --- | --- |
| Vulkan | default for drm and nested; `-renderer vulkan` on headless | The renderer of every hardware path. On drm it needs a Vulkan driver for the primary card, the device behind the card's own DRM node: without one lys-wm stops at startup with `drm.ErrNoVulkan`, naming the card, `-renderer lavapipe` and `LYS_WM_RENDERER=lavapipe`, and never falls back to another device by itself. On drm it takes its scanout buffers from GBM with `GBM_BO_USE_SCANOUT` and imports them to render, since xe refuses ADDFB2 for memory Mesa's Vulkan driver allocates (it binds it into its VM before the scanout flag can be set). Nested: renders into memory it exports, on the device the host's dmabuf feedback names. Headless: tries render nodes first |
| lavapipe | `-renderer lavapipe` on drm only | Vulkan on the CPU (lys-lib `gpu.OpenCPU`, which opens only a device of type CPU that exports dmabufs) for a card without a Vulkan driver: vkms, virtio-gpu without venus, the login screen's software mode. GBM on the card allocates the scanout buffers, as under Vulkan, and lavapipe imports them; the card's node is the main device clients are told. It needs `/dev/udmabuf` (lavapipe shares dmabufs only through it) and fails with `drm.ErrNoLavapipe` without it. Chosen only by name, never by a fallback, and logged at startup |
| Software | default for headless | Reference for every pixel test |

Scanout memory is GBM's under both renderers (`gpuAllocator` over
`gbmMemory`), in a modifier from the primary plane's `IN_FORMATS` the renderer
also draws into. An allocator is vouched for only once its probe buffer, at
least as large as the card's smallest framebuffer (virtio-gpu's is 32x32), has
become a framebuffer on the card, so it is always opened on a card node, never
a render node. GBM's file on the device is the first whose buffers pass that
probe: the render node, then a second card file, or, under lavapipe, the card
file first, since a CPU renderer draws into the card's dumb buffers, which a
render node refuses. The
allocator picks among those; when the modeset's test commit refuses its pick,
the next try drops that modifier, so the list falls down in the driver's order
before the next format is tried, and the winner is reported. Every
renderer is pixel-compared against the software renderer by
`render/rendertest`.

### Scanout and planes

- **Direct scanout** (`compositor/scanout.go`): when the culled frame below the
  cursor is one untransformed, full-alpha client surface covering the output,
  or one inside the letterbox fill, and its colour space passes through to the
  output, its dmabuf goes straight to the primary plane if a test commit takes
  it. Its release waits until a later flip takes it off screen. Viewport
  rectangles map to `SRC_*`/`CRTC_*`; refusals are cached per buffer and
  rectangles.
- **Overlay planes**: opaque, untransformed, unrounded windows of at least
  256x256 go to overlays, up to `backend.MaxOverlayPlanes` (3) per CRTC,
  topmost first, with nothing painted above them. At most one test commit per
  frame; results are cached.
- **Scanout feedback**: a surface that scans out, or is an overlay candidate
  for two frames running, gets a dmabuf feedback tranche of the plane's formats
  and modifiers.
- **Tearing**: with `tearing` on, a fullscreen direct scanout of a surface that
  asks, a rule allows, or is a game without a hint flips async (`FB_ID` only).
- **Bit depth**: composited frames are XRGB8888 unless an output rule sets
  `bitdepth: 10`, which tries XRGB2101010 then XBGR2101010 with the plane's
  modifiers, falling back to 8 bits only when every format's test modeset is
  refused.
- **Panel orientation**: an output on a connector with a `panel orientation`
  property takes the transform that shows a frame upright on the panel as it
  is mounted, as lys-splash turns its frame, so the splash, the greeter and the
  desktop draw at one size. An output rule's `transform` overrides it.
- **Inheriting a splash**: an output keeps the CRTC and primary plane already
  lit in its chosen mode. Nothing commits to it until the desktop is
  assembled: client surfaces cover the output and no frame has been asked for
  on it for `Config.InheritSettle` (150 ms), so a shell still mapping its bar,
  decoding its wallpaper or starting its modules does all of that under the
  inherited frame, and the fade is between two still pictures. Content that
  never covers the output, or never settles, holds it no longer than
  `Config.InheritGrace` (1 s) after the first of it drew, and an output no
  client draws on gives way after `Config.InheritTimeout` (30 s). That first
  frame swaps only the framebuffer, without `ALLOW_MODESET`. The inherited
  framebuffer (the splash's, or the greeter's lys-wm's at a login) is read
  with `GETFB2`, exported as a dmabuf, imported by the renderer or, when it
  cannot import it (a dumb buffer on a display-only card such as vkms),
  copied through a mapping when it is linear 32-bit RGB, and drawn over the
  first frames at an opacity falling from 1 to 0 on the `fade_in` animation,
  which starts on the first frame that reaches the screen, so that frame is
  the inherited one and the desktop fades in from it. The framebuffer holds
  the panel's pixels, so it is drawn under the inverse of the output's
  transform and lands on the panel unturned. An output that does not show the
  greeter's framebuffer (it was lit in another mode), or whose framebuffer
  cannot be read, takes the picture the greeter recorded for it instead
  ([From the greeter to the session](/login/reference/architecture#from-the-greeter-to-the-session)):
  it draws that picture over its frames while it waits, and fades from it the
  same way. With `fade_in` off (the greeter's kiosk turns animations off)
  nothing waits for the desktop to settle and the first frame that covers the
  output replaces it in one cut; a frame that cannot be read is reported and
  cut. Every output a frame was handed to logs its outcome once, from
  `compositor.HandoverFades` and `compositor.HandoverCuts`: the fade and the
  frame it starts from, or the cut and its reason (no record, an unreadable
  or wrong-sized one, `fade_in` off, the frame gone from the screen). The VM
  checks wait on those lines, read from the Go source by
  `wm/nix/handover-log.nix`. Windows and layer surfaces that map while the taken-over frame
  holds or fades skip their own entrance, so the fade is a blend of the two
  frames alone, and the pointer stays hidden until the first pointer event.
- **A colour transform across a hand-over**: a compositor that is leaving
  (`Compositor.Leave`, before its clients are closed) no longer returns an
  output to the identity when the client that set its matrix goes, so the
  night light the greeter showed is still on the CRTC when the session's
  lys-wm takes its frame over. That lys-wm commits no colour property until a
  client sets one, so the tint holds through the inherited frame and the fade,
  and the session's own night light replaces it with the matrix it wants, the
  identity included. An output nobody has set a matrix on
  `Config.InheritColorGrace` (5 s) after its inherited frame gave way is
  cleared, so a session without a night light does not keep the greeter's.
- **The lock's two edges**: a session lock keeps the desktop on screen, with
  input already taken, until every lit output has a lock surface with a
  buffer or `Config.LockGrace` (1 s) has passed, then dissolves the lock in
  over the live desktop on `fade_in`; `locked` is sent when it is opaque. An
  unlock dissolves a snapshot of the lock out over the desktop on `fade_out`.
  Both start on the frame that first draws them, or at the request when no
  frame comes within 100 ms (an output asleep). With the animation off, or
  with no output lit, the lock covers at once. Each edge logs its outcome
  once, as a `compositor.LockFade`: `LockFadesIn` or `LockFadesOut` when its
  fade starts, `LockCoversAtOnce` or `LockLeavesAtOnce` with the reason it
  cuts (the animation off, no output lit, no picture of the lock kept). The
  VM checks wait on those lines, read from the Go source by
  `wm/nix/lock-log.nix`.

### Cursor

The pointer rides a cursor plane where there is one: a linear ARGB8888 dumb
buffer, the one buffer every cursor plane takes. Theme and 1:1 shm cursors are
copied from CPU pixels; scaled or transformed ones are rendered and read back
asynchronously, or stay in the frame on a renderer without async reads. A
cursor commit sets only what changed since the last accepted commit and goes
out at the plane lead before the vblank. An image larger than the plane, or a
refused one, puts the cursor into the frame for the output's lifetime.

### Damage

A frame's damage is the difference between this frame's op list and the last.
Lists are aligned (common prefix and suffix, then a bounded look-ahead); only
unmatched ops damage. Surface damage is clipped by opaque ops above it. Above
`maxDamageRects` (32) rectangles, the pair costing the least area merges.

A frame whose only change in a region is a whole-pixel translation of what
was on screen (a workspace slide, a window drag) copies that region from the
buffer holding the last presented frame (`Frame.Previous`) inside the frame's
own pass, and repaints only what the move exposed and what changed besides.
The full changed region still goes to the backend and the buffer-age history.
HDR, screen shaders, zoom, debug overlays, overlay planes in either frame and
a frame after direct scanout repaint instead.

### Masks and effects

- Every draw takes a coverage mask: a rounded rectangle to keep and one to cut,
  antialiased by signed distance. lys-lib's `gpu` owns the formula once
  (`gpu.MaskGLSL` for Vulkan, `gpu.Mask.Coverage` for software).
- A masked op covers only its solid part for culling; direct scanout never
  takes a rounded window.
- Effects render into a `Renderer.NewTextureTarget` and sample it in a later
  pass. Passes run one at a time; a pass cannot draw its own target.
- **Blur** (`compositor/blur.go`): every blur, from `decoration.blur` or an
  `ext_background_effect_v1` region, is one `drawBlur` sampling a dual-Kawase
  chain kept per surface in the output's scene and freed when unused. Tiled
  windows (unless `live_tiled`) and windows over nothing but the background
  share the output's background chain. `resolveBlurs` draws, after culling and
  in stacking order, only chains a surviving op needs.
- **Look** (`wm.Look`, `compositor/glass.go`): tint is a masked fill, grain
  lys-lib's `render.GrainTile`; colour adjustment and refraction use
  `Pass.DrawGlass` (`GlassGLSL` on GPUs, `render.RefractPlan` in software).
  Mica is the look over a shared chain of the layers below the windows.
- **Overview**: windows draw live; workspace thumbnails are cached targets,
  redrawn at most one per output per frame after a commit damages them. The
  bind or swipe that opens it first draws the active workspace's thumbnail
  and filters the mica backdrop, then starts the animation clock, so no
  animated frame makes targets or runs filter passes.
- **Screen shaders**: the output's ops replay into a retained image drawn
  through the shader. `internal/shader` type-checks a GLSL ES 1.00 subset and
  emits GLSL, SPIR-V (validated by `spirv-val` in tests) and a Go program.
  Captures and a locked session bypass it. See [Screen shaders](./shaders).

## HDR

HDR is per output: the `hdr` rule is `false` (default), `true` or `fullscreen`
(signal HDR only while one HDR-tagged surface fills the output, with
`DefaultHDRHold`, 1 s, before switching back). Off, no pass calls `SetColor`,
no shader variant compiles and no target is float.

- Colour maths is `colorspace`: pure functions from a `Description` and a
  `Target` to an `lgpu.ColorTransform`, evaluated by `gpu.ColorGLSL` on GPUs
  and its Go mirror in software, held together by `rendertest.ColorParity`.
- An HDR frame draws twice: the scene into a per-output half-float working
  target (linear BT.2020, 1 at SDR white, damage only), then one PQ encode into
  the 10-bit swapchain. Blur, shadows and snapshots there run in linear light.
- SDR content decodes as gamma 2.2 on sRGB primaries, tagged content by its
  description. Highlights above the panel compress above 3/4 of the peak on the
  largest channel; out-of-gamut colours clip. Captures and SDR outputs get the
  same transforms to gamma 2.2; a working target's texture is marked `Working`
  so captures convert it.
- `colorApply` turns non-finite values into zero, since a NaN would blend
  through every later draw into a partially repainted target.
- KMS: the modeset is tested with `Colorspace` BT2020_RGB, `max bpc` 10 and
  `HDR_OUTPUT_METADATA` from the EDID; a refusal leaves the output SDR.
- Gamma LUT and CTM act after the encode: on an HDR output gamma clients get
  `failed` (`GammaBlocked`) and the CTM folds into the encode. The cursor plane
  stays in use with its image encoded on the CPU to the output's signal
  (`compositor/hdrcursor.go`).
- Tested against fake KMS and lavapipe only.

## Tiled displays

Connectors with a `TILE` property form a group. When every tile is connected
and no member already lists a whole-picture mode, the group is one output,
named after the top-left connector, with one framebuffer of the whole size.
Every commit sets all tiles' CRTCs and planes together, and the frame is
presented when every CRTC's flip event arrives. Gamma, CTM, HDR, content type
and adaptive sync go to every tile. A tiled output has no cursor or overlay
plane and never flips async. An incomplete group lights each connector as its
own output.

## Variable refresh

An output rule's `vrr` is `off` (default), `on` or `fullscreen`
(`compositor/vrr.go`). `fullscreen` turns it on while one surface alone fills
the output and its content type, from `wp_content_type_v1` or a rule's
`content`, is game or video. A visible window whose rule sets `vrr` turns it on
too. The compositor sets it through `backend.AdaptiveSync` each frame; the DRM
backend writes `VRR_ENABLED` only on change or modeset, never in an async
flip. Capability needs a `vrr_capable` connector on a CRTC with `VRR_ENABLED`.

While on, nothing assumes a fixed interval: frames start when asked, planes
commit at once, animations sample the clock. `wp_presentation` v1 reports
refresh 0; v2 reports the mode's interval. A cursor move commits at once,
except while one surface fills the output (`backend.FrameFilling`): then the
cursor rides the next frame and commits alone only after the panel's longest
frame (`edid.ParseVRR` minimum refresh, else 24 Hz).

## Power saver

While lys-power reports the `power-saver` profile, every output above
`power_saver_frame_rate` presents on every k-th vblank, k the refresh over the
cap rounded up (`backend.Mode.PacedInterval`); under VRR the cap is a minimum
frame interval. A frame's turn counts from the frame last shown, never from
the latest vblank: it aims at the first vblank at least the paced interval after
that flip (`backend.Pacing.Aim`), and its latch starts no earlier than the
refresh before. The vblank anchor and the last flip are separate facts, so
re-anchoring on the CRTC's vblank never moves a turn. Presentation feedback
reports the paced interval; the cursor plane keeps the mode's own. `internal/powerprofile` follows
`ActiveProfile` (`org.freedesktop.UPower.PowerProfiles`, then
`net.hadess.PowerProfiles`) off the loop; no daemon means no cap.

Power saver is lys's Low Power Mode on the internal panel (`eDP-*`): its output
rule picks the slowest mode of the chosen mode's size at or above the cap
(`compositor.lowRefreshMode`), since pacing alone leaves the panel and the
display engine scanning out at the full rate, and `hdr: true` acts as
`hdr: fullscreen`, since HDR raises panel power. External outputs keep their
mode: dropping theirs is a full modeset with a blank. The mode change is an
ordinary commit; a driver that switches refresh rates without a modeset (xe's
seamless switch between timings that differ only in vertical blanking) makes it
invisible, and lys-power changes the profile only at an AC edge.

## Content rate

A surface alone on an output whose content type is video, and whose last two
commits carried `wp_commit_timing_v1` timestamps a video frame apart (24, 25,
30, 48, 50 or 60 Hz, within 0.5%), caps that output at the video's rate
(`compositor/contentrate.go`): under VRR the frame interval is at least the
video's, and at a fixed refresh every k-th vblank is used when the mode's
refresh is k times the video's (`backend.Mode.ContentCap`, k at least 2). A
rate the mode has no whole multiple of keeps the mode's own rate, since
showing it on fewer vblanks would only add judder. The rate comes only from
what the client declares, never from its measured cadence: frame callbacks
follow the cap, so a measured rate would hold itself down. A commit without a
timestamp, a destroyed commit timer, a second surface on the output or a
content type other than video drops the cap at the next frame. With power
saver on as well, the lower of the two caps applies.

## Hidden windows sleep

A window no output draws (minimized, on a workspace no output shows, fully
covered by opaque windows on every output, or on an output that is off) and
that no capture session shares is unseen (`compositor/sleep.go`). For the
first `DefaultSleepGrace`, 2 s and not configurable, its surfaces get frame
callbacks at `hidden_frame_rate`, so a quick workspace flick costs no redraw.
After that it sleeps: an xdg toplevel gets the `suspended` state
(xdg-shell v6), and none of its surfaces, subsurfaces included, get frame
callbacks or have a FIFO barrier cleared, so neither it nor lys-wm wakes for
it. X windows sleep the same way without the state, which X has no word for.

It wakes the moment it would be seen. An arrangement that shows it again
(a workspace switch, a restore) clears `suspended` in the same configure
and holds the change as a resize does (see above), so the frame that shows
it carries what it drew awake. A window uncovered, or a capture session that
starts on it, wakes it before the frame that draws it is presented. Popups
are their own roots and keep the hidden rate.

## The lid

lys-wm holds logind's `handle-lid-switch` inhibitor in block mode and applies
one policy on every relevant change (lid, outputs, power supplies): sleep
when the lid is closed, the laptop is not docked and the machine is on
battery (`compositor/lid.go`). `lid_action` names the sleep, one of logind's
`HandleLidSwitch` values, which `session.Logind.Sleep` (or the holder, in a
worker) asks of logind. Its default, `desktop`, is the sleep the desktop
publishes on the portal's Settings interface (`dev.stubbe.lys.idle`
`suspend-action`, lys-shell's `idle.suspend-action`), followed through
`lib/portalsettings` as the accent is, so one key decides how the lid, the
idle timeout and the power menu sleep, and a change reaches the next lid
close without a reload; `auto` until one is published. `ignore` keeps the inhibitor and never sleeps, as
logind's own `ignore` would. `logind` takes no inhibitor and applies no
policy, so logind's `HandleLidSwitch` acts: the greeter's kiosk runs so, as
the greeter user cannot take the inhibitor under greetd.

Docked is one fact, read by both the clamshell rule (`eDP-*` panels off while
the lid is closed) and the suspend: an external output in the layout that
displays (`backend.Displays`: enabled, and its commits take). A connected
output is not enough: after an undock a connector can stay listed while every
commit to it fails with `EBUSY` (#436).

- A backend output tracks its commits in `backend.Commits`. Every failed
  commit (frame, modeset, cursor or colour planes) starts or extends a failing
  streak; one that takes ends it. A failing streak that has lasted
  `SustainedFor` (1 s) at a failed commit stalls the output: one such commit
  is about 60 frame retries, far past a transient `EBUSY`, and the panel is
  dark for at most a second. A lost device never stalls; the session ends
  instead.
- Recovery is the mirror image: a stalled output displays again only after a
  streak of commits that all took has lasted `SustainedFor`, judged at a
  commit that takes. A failed commit ends that streak, so an output that fails
  for a second, takes one commit and fails again stays stalled instead of
  flipping the panel about once a second.
- The stall and the recovery are reported once each, and reach the compositor
  as `OutputChanged` from an idle callback, never inside a frame; the
  compositor re-applies the output rules and the lid policy.
- For placement a stalled output is a lost one. `compositor.place` is the one
  decision for where an enabled backend output goes: an output that does not
  display leaves the layout through the same `disable` an unplugged output
  takes, so `wm.RemoveOutput` moves its workspaces with the takeover rule of
  [Workspaces](#workspaces), its layer surfaces close and its `wl_output`
  global is withdrawn: clients see what they see on an unplug, and nothing is
  drawn for a screen nobody sees. A "not displaying" state inside the wm was
  rejected: every path that walks the layout (areas, layers, input, capture)
  would need a second case for an output that is listed but empty.
- A stalled output stays enabled and held apart (`Compositor.stalled`, a head
  that is off in wlr-output-management). It is drawn a letterboxed probe frame
  at its frame rate, which is what gives `backend.Commits` the commits it
  judges; a failed probe is that verdict's input, not a dropped frame. Once it
  displays it comes back through `enable`, as a replugged output does: its
  workspaces go home, and the panel's rule, applied after the externals, turns
  the panel off again under a closed lid.
- On a stall the drm backend probes its connectors again, as on a hotplug
  uevent, so a connector that left without one is removed. Removing an output
  whose disabling commit fails is reported, not fatal.
- The output rules apply to external outputs first and panels last, so the
  panel's rule reads where the externals ended up.

- The power read and Suspend run off the loop, one check at a time.
- A sleep is pending from Suspend accepted (or `PrepareForSleep(true)`) until
  `PrepareForSleep(false)`; the policy does not ask again meanwhile.
- A refused Suspend is reported, never fatal. A power supply that disappears
  while read is skipped; any other read error leaves the state unknown and does
  not suspend.
- After a wake the policy runs again once `lidHoldoff` (30 s) passes.
- The policy also runs once at startup, after every card's connectors are
  known, so a session started lid-closed, undocked and on battery suspends
  (#431).

## Xwayland

`internal/xwayland` starts Xwayland lazily:

- At startup lys-wm takes an X display with a lock file in `/tmp`, binds
  `/tmp/.X11-unix/X<n>` and the abstract socket, and exports `DISPLAY`.
- The first connection launches Xwayland `-rootless` with both sockets as
  `-listenfd`, `-displayfd` for readiness, a socketpair as `-wm`, and another
  as `WAYLAND_SOCKET`. After a crash the sockets stay with lys-wm and the next
  connection restarts it.
- Xwayland is on demand at the other end too, and ending it never takes a
  connected client with it: X clients that hold no window (PipeWire's X11
  bell, `xprop -spy`) die with their server as surely as windowed ones.
  Every `xwayland.IdleGrace` (10 seconds) lys-wm lists the connected clients
  through X-Resource 1.2 (`QueryClientIds` with `LocalClientPID`), leaving out
  the server's own and the window manager's connection. When two checks in a
  row find none, the second one under a server grab, so no client completes
  its setup in between, lys-wm kills Xwayland and watches the sockets again;
  connections waiting in the listening sockets stay there for the next
  Xwayland. X-Resource has no events, so lys-wm polls only while Xwayland
  runs. A client's windows are those whose ids carry its resource-id base,
  which names it by `WM_CLASS`.
- The window manager is an X client (`jezek/xgb`) on the `-wm` socket, or, on
  an Xwayland taken over in an upgrade, on its display socket. X requests
  block while Xwayland makes Wayland roundtrips to lys-wm, so it runs on its
  own goroutine and reaches state only through the loop.
- `xwayland_shell_v1` is visible only to Xwayland and maps each window's
  `WL_SURFACE_SERIAL` to its `wl_surface`.

Zero scaling: Xwayland sees each output in physical pixels at scale 1, placed
at its layout position times the largest output scale, so outputs never
overlap in X space. An X window is drawn and hit at the scale of the output
nearest its corner, so its buffer lands pixel for pixel; floating X windows are
limited by `WM_NORMAL_HINTS` converted to logical pixels.

Bridges:

- `CLIPBOARD` and `PRIMARY` (`text/plain;charset=utf-8` is `UTF8_STRING`,
  `text/plain` is `TEXT`), INCR in 64 KiB chunks, 30 s transfer timeout.
- Drag and drop through Xdnd. An X drag reaches Wayland windows through an
  input-only `XdndAware` proxy window mapped over the root while the surface
  under the pointer is not an X one.
- The XEmbed system tray. lys-wm owns `_NET_SYSTEM_TRAY_S0` and embeds each
  docked icon in a hidden container of the icon's own visual, never shown as
  a window. `internal/traysni` presents each icon as a StatusNotifierItem on
  its own session-bus connection, so the bar shows it. Its activations and
  scrolls are real pointer input: lys-wm raises the container, and once the
  raise is processed the seat enters the container's Wayland surface at the
  icon's centre with a press and release (or an axis) for Xwayland alone,
  without moving the cursor or telling the surface under the pointer. Xwayland
  queues the buttons, so the leave, and the re-entry of the client's own
  window the pointer is over, follow an X round trip; the client's other
  pointer input waits until then, and presses that arrive meanwhile queue.
  The container drops back under every window when the pointer leaves it.
  GTK3 and other XInput2 clients take only real input, which no synthetic
  event can give. Its pixels come from DAMAGE and GetImage. Another tray manager taking the selection gets the icons until it
  leaves. A docked icon is a window of its client; an upgrade re-embeds it in
  the new process's tray.

## IPC

`lysctl`, bars and scripts use a Unix socket at
`$XDG_RUNTIME_DIR/lys-wm/<WAYLAND_DISPLAY>.sock`, exported as `LYS_WM_SOCKET`.
One JSON request line, one JSON response line carrying the protocol version; a
`watch` request turns the connection into an event stream.

- One goroutine per connection posts to the loop and waits.
- Events are not raised where state changes. Before the loop waits
  (`BeforeWait`), the server reads the state that events compare (`WatchState`:
  outputs, windows, layers, submap, layout and more) into a kept buffer and
  diffs it against the one before. Only dispatches are reported where they
  happen. No watcher, no reading.
- A watcher `watchBacklog` (256) events behind is disconnected.

[IPC](./ipc) has the protocol.

## Portals

lys-wm ships no portal backend. It sets `XDG_CURRENT_DESKTOP=lys-wm` and
installs `share/xdg-desktop-portal/lys-wm-portals.conf`
(`packaging/xdg-desktop-portal/`):

| Interface | Backends, in order |
| --- | --- |
| InputCapture | lys-shell's `lys-shell-lys-wm.portal`, over the `capture` IPC ([IPC](./ipc#input-capture)) |
| everything else | lys-shell |

lys-shell implements every interface xdg-desktop-portal-wlr and
xdg-desktop-portal-gtk offer, so neither is a fallback or a dependency.

lys-wm reads `org.freedesktop.appearance accent-color` back from the portal
(`cmd/lys-wm/desktop.go`); a change posts a config reload.

## Security and private protocols

`wp_security_context_manager_v1` lets sandbox engines register a socket.
Clients on it do not see the globals listed in `privileged`
(`compositor/sandbox.go`): capture, data control, foreign toplevels, output
management and power, virtual input, session lock, layer shell, workspaces,
global shortcuts, hotkeys, shortcut inhibit, gamma, CTM, input methods and
every `lys_*` protocol.

The private protocols are lys-lib's, in its `protocols` directory:

- **`lys_escape_v1`**: a one-shot claim on the next unmodified Escape. A key
  goes to the first that wants it: compositor bind, lock surface, popup grab,
  exclusive layer, input-method grab or drag, a shortcut-inhibiting focus, the
  armed client when focused, the newest arm, the focused surface. A key the
  window saw go down is never taken.
  Its version 2 adds a press watch: every pointer press and touch down
  outside the surfaces a client ignores, and their subsurfaces, is reported
  and still delivered where it lands, so a dropdown closes on the click that
  also reaches the window under it.
- **`lys_virtual_touch_v1`**: a touchscreen spanning the layout's bounding
  box for remote desktop, with its own block of touch ids.
- **`lys_capture_hint_v1`**: declares a capture a one-shot screenshot; every
  other capture is a screencast. The `block_out_from` rule keeps a surface out
  of screencasts by replaying the frame with its ops replaced by opaque fills
  of the same shape.
- **`lys_commit_deadline_v1`**: tells a surface how long before each vblank
  of the output it was last presented on its commit must arrive to make that
  vblank (`lead`, the output's render budget from its timing samples, capped
  at the refresh and rounded up to 0.25 ms; zero while variable refresh leaves
  no fixed vblank). It is sent after a presentation only when the value
  changed, so a mode change or a change in render cost moves it. lys-ui's
  frame pacer starts a frame that late before the vblank instead of learning
  the latch by missing it; a sandboxed client, which does not see it, learns.

`xx_hotkey_v1` is offered only with `client_hotkeys: true`; hotkeys match
after compositor binds and before anything else, and triggers are exclusive.
`hyprland_focus_grab_v1` acts as an xdg popup grab over a whitelist of
surfaces.

## Protocol bindings

- The XML is lys-lib's `protocols` package, the one source every lys binding
  is generated from; its `sources.json` pins each upstream file.
  `internal/protocol/protocols.json` maps each XML file to a package.
  `go generate ./internal/scanner` regenerates both sides; a test fails when
  the committed tree is stale.
- Each interface becomes a type wrapping `wire.Object`. Incoming messages go to
  a per-interface `Handler` with one typed method each; object arguments are
  looked up and type-checked first. A message that creates an object returns
  that object's handler, so no object exists without one.
- Sending a message newer than the bound version is an error, never a silent
  drop. The server's client and the client-side display implement `wire.Peer`.

## Upgrading a running session

`lysctl compositor upgrade [--notice] <path>` moves a session started with
`--holder` to another lys-wm binary, keeping its clients. Without `--holder`
none of this runs. [Upgrade](./guide/upgrade) is the user guide.

- **Holder and worker**: with `--holder`, the process the display manager
  starts holds the logind session and its devices, forwards signals and exits
  with its worker's status. The compositor is its child and asks it for
  devices (`session/remote.go`). logind ties devices to one D-Bus connection,
  so only the worker can be replaced. The holder protocol is versioned.
- **State is Wayland requests**, never Go structs: the old compositor writes,
  per client, the requests that rebuild its objects; the new one runs them
  through its ordinary handlers while nothing reaches the client.
  `server/journal.go` keeps them by `server/policy.go`;
  `server/testdata/handover-policy.txt` classifies every request of every
  protocol and a test fails on an unclassified one. Surfaces and buffers are
  written from their state (`surface/handover.go`). A surface may show a
  buffer its client destroyed, as Xwayland's cursor does after every change.
  While the compositor still holds the buffer its memory is the buffer's, and
  the handover makes it again under a temporary id from the same pool or
  planes; once released, the memory may hold anything, so the compositor
  reads the surface's texture back into a memfd and makes an shm buffer of
  that. Either is attached and its temporary id dropped after the replay,
  which leaves the buffer destroyed again.
- **Server ids stay in sequence**: libwayland takes a server-allocated id
  only as the next one it has not seen, or one its client freed. The
  objects the replay needs only for itself take ids counted down from the top
  of the server range and are dropped after it, so the new compositor goes on
  from the last id the client saw. For the same reason an event that would
  create an object on an object already gone allocates no id: the generated
  `Send` returns an object born removed (`Dropped…`), everything sent to it is
  dropped, and a destroy hook set on it runs from the loop.
- **The seat moves with the session**: the requests replay before the new
  compositor's input devices appear, since those arrive on the loop after
  it starts. The handover state therefore carries the capabilities the seat
  advertises and those it ever had (`seat/handover.go`). `get_keyboard`,
  `get_pointer` and `get_touch` replay against the history that admitted them,
  and the new seat goes on advertising an inherited capability until a device
  of its own backs it, so no client is told of a loss that did not happen. A
  device unplugged during the handover stays advertised until one of its kind
  has come and gone.
- What cannot be rebuilt is retired with an event any compositor may send
  (popup dismissed, head closed, source cancelled, capture failed). What cannot
  be retired refuses the upgrade up front, naming client and reason: a session
  lock, a sandbox listener or an exported window. An Xwayland no client is
  connected to is stopped before the session quiesces, the same way the idle
  check stops it, and only its listening sockets move to the new process. When
  the session is written out lys-wm checks again: an X client that connected
  meanwhile started a new Xwayland, and the upgrade is refused rather than lose
  it.
- **Xwayland moves with its clients and windows**: the check that finds them
  takes a server grab and keeps it until the old process exits, so no X client
  acts while the state is written out; a failed upgrade releases it. Xwayland's
  Wayland client is kept like any other, and its pid and a pidfd move with the
  listening sockets. Xwayland is spawned without a parent-death signal, so it
  outlives the old process and its spawner, and it still exits when its Wayland
  connection closes. The window manager's state moves with the session: each
  X11 window's `WL_SURFACE_SERIAL` and surface, its managed or override-redirect
  role, frame, stacking, transient-for, ICCCM and EWMH properties and last
  configure, the root properties it owns and its selections and XEmbed icons.
  A Wayland selection source is rebuilt by the journal and stays reachable to
  X11 clients; the new window manager takes over its X selection without
  clearing the owner first, and an X11 owner stays in place.
  Before the commit the new process builds the windows from that state and
  gives them to the compositor; after the commit it connects to Xwayland's
  display, redirects the root, checks the carried windows against the root tree
  under its own grab and adopts any window mapped in the gap. Kept windows are
  never unmapped, mapped or reconfigured. The stacking carried over is merged
  with the root's under the same kind of grab: carried windows nothing moved
  in the gap keep their carried order, and windows made or restacked in the
  gap stay above them; with nothing done in the gap nothing is restacked. The
  upgrade answers its caller only once that window manager is restored, or
  Xwayland was stopped for failing it, so what the caller reads afterwards is
  the restored X state.
- **Following the system**: the display manager session starts with
  `--holder`, and the NixOS and home-manager modules add
  `lys-wm-upgrade.service` to `lys-wm-session.target`. It runs
  `lysctl compositor upgrade --notice` with the package's own lys-wm, so a switch that
  changes the package restarts it. The session's client units
  (`programs.lys-wm.clients`) are restarted by that unit, after the handover
  and only when they run another package than their unit names, never by the
  switch itself; so a switch never leaves the compositor on an older build
  than its clients, and a failed upgrade leaves both on the old one. An upgrade to the file the session already runs changes
  nothing, which makes the unit a no-op at login. With `notice`, a refusal or
  failure shows as a red notice on every output until it is dismissed.
- **Commit point**: the old compositor stays parked until the new one has
  rebuilt every client and presented on every lit output; outputs switched
  off stay off and need no frame. Any earlier failure resumes the old one,
  which restates every output's mode and planes and turns off the planes it
  does not hold, since the new process may have changed them. Both share the holder's DRM file. Client
  connections and listening sockets pass as fds (`handover`), so
  `WAYLAND_DISPLAY` and `DISPLAY` stay valid.

## Testing

- Unit tests for the pure core and every package with logic of its own.
- Golden images, byte-exact, from the software renderer (`golden`).
- `render/rendertest`: every GPU renderer is pixel-compared against the
  software renderer, including `ColorParity` for colour transforms, each
  pixel within one level per over-blend the software renderer's passes
  made there ([parity](/lib/rendering#parity-with-the-cpu)). Into an
  8-bit target the compositing shaders round a draw's colour and coverage to
  bytes before the blend, as the software renderer does, so a GPU that blends
  at a higher precision does not drift a byte per overlapping edge (#995);
  10-bit and float targets blend unrounded.
- `harness` boots the same compositor `cmd/lys-wm` runs on the headless
  backend, in process, with a private `XDG_RUNTIME_DIR`, and drives real
  clients from the dev shell. It runs where `LYS_TEST_HEADLESS` is
  set: in `just docker <recipe>` and in CI, where a missing tool is a failure
  (`testenv`). `just gates`, which CI runs, runs the suite under the race
  detector too.
- Tests that open the machine's DRM cards or render on its GPU carry
  `OnHardware`, `WithoutMaster` or `OnARenderNode` in their names, and those
  that take DRM master `OnASeat`. `just test` and `just race` skip all four
  (`host_skip` in the justfile), so a run beside a desktop session never opens
  a card; `just hardware` refuses to run outside the container `just docker
  hardware` builds, and the `wm-vms-go-tests` check runs the seat tests.
- Commands the compositor execs write to `Config.ExecOutput`, which
  `PlainConfig` sets to the process's stdout and stderr. A test that reads an
  exec's output names a pipe there: the harness tests share one process and
  run in parallel, so none replaces `os.Stderr` or another process global.
- The dev shell points `VK_DRIVER_FILES` at lavapipe, and the GL clients the
  tests start at llvmpipe (`__EGL_VENDOR_LIBRARY_DIRS`,
  `LIBGL_ALWAYS_SOFTWARE=1`). Unset them to test on the machine's driver.
- dmabuf paths need `/dev/udmabuf` on lavapipe, so they run in the
  `wm-vms-go-tests` NixOS check; `just docker hardware` runs them on a real GPU. The `xdnd` scenario of `wm-vms-share` drags files between Wayland and X both ways.
- The DRM backend's tests run a fake device on a loop from `loop.NewManual`,
  whose clock stands still unless a test sets it: with nothing ready and no
  work off the loop on its way back, the rig moves it to the next armed timer,
  and a wait that nothing left can end fails at once. No such test reads the
  wall clock, so latches, flips and missed vblanks land the same on a loaded
  machine; a timer armed for no time at all is due at once, as one always is
  by the time a real loop looks.
- Frame pacing is gated by `lys-wm-pace` ([Frame pacing](./frame-pacing)).

## Reference implementations

Hyprland's backend library [aquamarine](https://github.com/hyprwm/aquamarine),
its binding generator
[hyprwayland-scanner](https://github.com/hyprwm/hyprwayland-scanner) and its
compositor-in-the-loop suite `hyprtester` are the references. Issues link the
relevant files at pinned commits.

Licences decide how they may be used:

- Hyprland, aquamarine and hyprwayland-scanner are BSD-3-Clause; libwayland is
  MIT. Their logic may be ported; ported code keeps the original copyright
  notice and licence in `THIRD_PARTY.md`.
- hy3 is GPL-3.0. Read it to pin down behaviour; never port its code.
- KDE's `server-decoration` XML is LGPL-2.1-or-later, vendored unchanged with
  its licence header; no KDE code is ported.
- FFmpeg's decoders are LGPL-2.1-or-later. Those of the Windows Media codecs,
  which have no public specification, are ported in
  `lib/media/third_party/ffmpeg` and stay under that licence.

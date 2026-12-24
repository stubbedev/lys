# Inspector

The widget tree drawn over the live UI with what each frame cost it, a
pick that selects a widget off the screen, a text dump of the tree, and
a doctor block describing the session. All of it is compiled into every
build and read-only. While off, the inspector draws, traces and
allocates nothing.

## Turning it on

- `LYS_UI_INSPECT=1` (or `true`, `yes`, `on`) arms the inspector at
  startup and turns it on.
- `Application.SetInspect(on)` and `ToggleInspect()` do it from code.

While it is armed these chords are the inspector's, before widgets,
popovers and accelerators:

| Chord | Does |
| --- | --- |
| `ctrl+shift+i` | turns the inspector on or off |
| `ctrl+shift+c` | begins a pick, turning the inspector on, or ends it |
| `ctrl+shift+d` | prints the tree of the surface with the keyboard to stdout, and the selected widget in full |

## The overlay

Every window and popover has the overlay drawn over it:

- each widget outlined, in blue or orange by depth, with its debug name
  (`SetDebugName`) or type and `[F]`, `[H]`, `[P]` for the focus, hover
  and press targets;
- the widgets the last frame cost work washed in the work's color and
  counted: `M` measured (red), `A` arranged (orange), `S` restyled
  (violet), `P` painted (teal), so `M2 A1 P1` is two measures, an arrange
  and a paint. The wash is the first of the four the widget did;
- what the frame changed on screen outlined in yellow, a rect per damage
  rect;
- the hover target outlined in magenta, the focus target in green, the
  selected widget in white.

Widgets are outlined where they are laid out; a layout motion under way
draws them elsewhere until it lands.

## The panel

A panel in a corner of each window says what the last frame cost:

- the widgets measured, arranged, restyled and painted, as
  `widget.MeasureCount`, `ArrangeCount` and `RestyleCount` count them;
- the damage in rects and device pixels, and the pixels repainted;
- on the GPU, every field of `gpu.FrameStats`: primitives, draws,
  uploads.

A popover's frames are told in the panel of its window, which names the
surface that drew last. A pass that laid something out and changed no
pixel says so; one that did nothing leaves the frame before it on show.
The panel keeps out of the way of the pointed-at and selected widgets
and of popovers, and a window too small to hold it, a bar, has it beside
it.

The overlay and the panel are drawn on surfaces of their own above the
one they are about. What they draw is in none of the counts, the frames
they report are the ones the application draws without them, and a window
that stands still under them draws no frame. They need
`wl_subcompositor`; without it the inspector logs an error and turns
off.

## Picking a widget

`ctrl+shift+c` begins a pick. The pointer turns to a crosshair, the
widget under it is highlighted, and a click, a tap or a pen's touch
selects it. The panel then shows the widget's path, CSS node and classes,
bounds, cached measures, what it cost in the last frame, and its computed
style: its own properties, then those it inherits. Rows that do not fit
are counted; `ctrl+shift+d` prints them all.

- The widgets see none of it: nothing is hovered, focused, pressed,
  scrolled or activated, and the state they were in when the pick began,
  hover included, stays. A press held at that moment is cancelled.
- An open popover or menu stays open and is picked in like its window. A
  click on another application's window reaches that application, which
  closes a menu as it always does.
- A pick takes what is on screen, topmost first, whether it takes input
  or not: a button's label, a disabled widget, a child its parent handles
  input for. A widget hidden, scrolled away, clipped or on a page not
  shown is never picked.
- By keyboard, `Up` goes to the widget around, `Down` to the first
  inside, `Left` and `Right` to those beside it, starting from the
  widget under the pointer, else the selected or the focused one; `Tab`
  goes to the next surface and `Enter` selects. The other keys do
  nothing.
- `Escape` or `ctrl+shift+c` ends the pick and keeps the selection, which
  lasts until another is made, the widget leaves the tree or the
  inspector is turned off.

## The tree dump

`widget.DumpTree(root, router)` returns one indented line per widget in
paint order; `widget.DumpTreeTo(w, root, router)` writes it. The
`ctrl+shift+d` dump adds a banner, and after the tree the selected
widget:

    lys-ui tree dump: 5 widgets
    *widget.Box bounds=0,0+400x300
      *widget.Label bounds=4,4+392x16 role=label tooltip="the page title"
      *widget.Button name="toolbar:save" bounds=4,28+392x36 role=button tooltip="saves the thing" focusable hover pressed
      *widget.Entry bounds=4,72+392x27 role=entry focusable
      *widget.Slider name="zoom" bounds=4,107+392x18 role=slider focusable focused

| Field | Meaning |
| --- | --- |
| type | the Go type |
| `name=` | debug name, when set |
| `bounds=` | `X,Y+WxH` in surface pixels |
| `role=` | accessible role, when not none |
| `tooltip=` | accessible name, when any |
| `focusable`, `focused`, `hover`, `pressed` | flags; `hover` and `pressed` mark the router's targets; no flags without a router |

The format is stable (`widget/testdata/dump.golden`). Debug names are
plain data that survive text and state changes.

## The doctor block

`LYS_UI_DOCTOR=1` (or `true`, `yes`, `on`) prints it at startup:

    lys-ui doctor
    go: go1.27.1 (linux/amd64)
    globals: wl_compositor v4, wl_output v2, wl_seat v7, wl_shm v1
    outputs: DP-1 mode 2560x1440 scale 2 logical 0,0+1280x720
    cursor theme: Bibata-Modern-Ice 24px
    fonts: sans="DejaVu Sans" mono="JetBrains Mono" fallback=[Noto Sans CJK JP, Noto Color Emoji]
    buffer: ARGB8888 premultiplied (wl_shm format 0x0)
    fractional scale: yes (wp_viewporter + wp_fractional_scale_v1)

| Line | Shows |
| --- | --- |
| `globals` | every advertised interface and version (`Session.Globals`) |
| `outputs` | xdg-output name, mode, integer scale, logical geometry |
| `cursor theme` | the loaded xcursor theme, or why it failed |
| `fonts` | the resolved sans and monospace faces and installed fallbacks |
| `buffer` | the shm pixel format |
| `fractional scale` | fractional or integer `set_buffer_scale` |

`Application.Session().Inspect()` returns the same values as a struct.

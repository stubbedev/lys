# Inspector

The inspector draws the widget tree over a running app, shows what each frame
cost, and selects widgets off the screen. It is in every build and changes
nothing while off.

```sh
LYS_UI_INSPECT=1 go run ./ui/cmd/lys-ui-gallery
```

<Shot name="ui-inspector" alt="An app with an outline and a name around each widget, one of them selected, and its measures in the panel" />

`Application.SetInspect(on)` and `ToggleInspect()` do it from code. It needs
`wl_subcompositor`.

| Chord | Does |
| --- | --- |
| `ctrl+shift+i` | turns the inspector on or off |
| `ctrl+shift+c` | picks a widget, or ends the pick |
| `ctrl+shift+d` | prints the tree to stdout, with the selected widget in full |

## Reading the overlay

| Mark | Meaning |
| --- | --- |
| Blue and orange outlines | widgets, by depth, with their name or type |
| `[F]`, `[H]`, `[P]` | focused, hovered, pressed |
| `M2 A1 P1` | work in the last frame: `M` measured, `A` arranged, `S` restyled, `P` painted |
| Red, orange, violet, teal wash | that work, in the same order |
| Yellow outline | what the frame changed on screen |
| Magenta, green, white outline | hover target, focus target, selected widget |

A panel in the corner adds up the frame: widgets worked on, damaged pixels
and, on the GPU, draws and uploads.

## Picking a widget

Click, tap or touch with a pen to select. The panel then shows its path, CSS
node and classes, bounds, measures and computed style. The app sees none of
it, and open menus stay open.

| Key while picking | Does |
| --- | --- |
| Up, Down | the widget around, the first inside |
| Left, Right | the widgets beside it |
| Tab | the next window or popover |
| Enter | selects |
| Escape | ends the pick |

## The tree dump

`widget.DumpTree(root, router)` returns one line per widget, in paint order:

```text
*widget.Box bounds=0,0+400x300
  *widget.Label bounds=4,4+392x16 role=label tooltip="the page title"
  *widget.Button name="toolbar:save" bounds=4,28+392x36 role=button tooltip="saves the thing" focusable hover pressed
```

`name=` is set with `SetDebugName`; `tooltip=` is the accessible name.

## The doctor block

`LYS_UI_DOCTOR=1` prints the session at startup. `Session.Inspect()` returns
the same values as a struct.

```text
lys-ui doctor
go: go1.27.1 (linux/amd64)
globals: wl_compositor v4, wl_output v2, wl_seat v7, wl_shm v1
outputs: DP-1 mode 2560x1440 scale 2 logical 0,0+1280x720
cursor theme: Bibata-Modern-Ice 24px
fonts: sans="DejaVu Sans" mono="JetBrains Mono" fallback=[Noto Sans CJK JP, Noto Color Emoji]
buffer: ARGB8888 premultiplied (wl_shm format 0x0)
fractional scale: yes (wp_viewporter + wp_fractional_scale_v1)
```

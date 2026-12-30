# Demos

Each demo is a command under `ui/cmd`:

```sh
go run ./ui/cmd/lys-ui-gallery
```

<Shot name="ui-demo" alt="lys-ui-settings: a page of rows with a text field, a number and a switch" />

| Command | What it shows |
| --- | --- |
| `lys-ui-hello` | core widgets, a context menu, tooltips, Tab focus, drag-to-move |
| `lys-ui-gallery` | every component in one window, in both palettes |
| `lys-ui-glass` | the theme's glass surfaces over a moving backdrop, and a window asking the compositor to blur the desktop behind it |
| `lys-ui-bar` | a layer-shell top bar repainting only what changed each second |
| `lys-ui-panel` | a right-anchored layer-shell panel with live widgets |
| `lys-ui-launcher` | a launcher: a keyboard-exclusive overlay, a filtered app grid, live toplevel thumbnails through `capture` |
| `lys-ui-osd` | an OSD: a transient layer-shell volume or brightness popup over the overlay layer |
| `lys-ui-lock` | a lock screen: one ext-session-lock surface per output with an auth entry |
| `lys-ui-multi` | one loop: per-output layer bars, on-demand windows, close-request veto |
| `lys-ui-invoke` | a spawned command and `Every` feeding a component |
| `lys-ui-messages` | the typed messaging layer and single-instance forwarding |
| `lys-ui-settings` | a settings app: PreferencesView rows, the adaptive shell, typed persisted settings |
| `lys-ui-columns` | ten thousand sorted, filtered rows; the tree view; drag-to-reorder |
| `lys-ui-dialogs` | every dialog constructor: message, prompt, color, font, calendar, file, adaptive, about |
| `lys-ui-dnd` | cross-window drag-and-drop: swatches that drag and drop between two toplevels |
| `lys-ui-draw` | custom painting: a DrawingArea animating straight onto the Canvas |
| `lys-ui-ime` | IME composition: preedit and commit mirrored from an entry and a text area |
| `lys-ui-a11y` | a labeled form served over AT-SPI; builds with `-tags atspi` to force the bridge on |
| `lys-ui-capture` | the capture consumer: list outputs and toplevels, screenshot any of them to PNG, follow one output frame by frame |
| `lys-ui-gpu` | a GPUArea paced by its own frame callbacks, with lys-ui drawing over it |
| `lys-ui-video` | a video with its controls: an MP4 or Matroska/WebM file decoded on the GPU, or a generated clip decoded in pure Go |
| `lys-ui-i18n` | a gettext .po catalog (plurals included) localizing built-in and app strings |

`lys-ui-states`, `lys-ui-multilist`, `lys-ui-popover`, `wlpointer` and
`zz-vpclick` are clients and input tools of the test suite.

# Getting started

lys-ui is a widget toolkit for Wayland in pure Go, without cgo. It runs on
compositors with xdg-shell and is tested on Sway and Hyprland.

```sh
go get github.com/stubbedev/lys
```

## A first app

A counter: typed messages and a view built with the `ui` builders.
`component.Run` opens the window and runs the loop.

<<< @/../ui/component/example_test.go

[Components](../components) covers components, builders, factories, workers
and actions. Without them, use `app.NewApplication` and `NewWindow`:

<<< @/../ui/app/example_test.go

## The gallery

```sh
just ui::gallery
```

opens every component in one window. Ctrl+T switches the palette, Ctrl+K opens
the command palette and Escape quits. The [demos](./demos) show one subject
each.

## Packages

| Package | Contents |
| --- | --- |
| `component` | components, controllers, factories, workers, commands |
| `component/componenttest` | a loop that runs components in tests without a compositor |
| `ui` | typed view builders, one per widget |
| `app` | the session, windows and layer surfaces, dialogs, popovers, desktop services |
| `widget` | the widget tree, theme, CSS, actions, bindings |
| `widget/css` | libadwaita's style classes and named colors as constants |
| `widget/richtext` | the document of `BlockEditor`, read from and written to Markdown |
| `document` | a long flowing document in one scrolling view |
| `anim` | tweens, easing, springs and timelines |
| `media` | video and sound playback |
| `transfer` | clipboard and drag-and-drop content |
| `pdf` | PDF writing |
| `gtksettings` | GTK 4's settings.ini |
| `atspitest` | at-spi2-core for tests of an app's accessibility tree |

[lys-lib](/lib/) has the canvas, the GPU renderer, screen capture, the syntax
highlighters and translations.

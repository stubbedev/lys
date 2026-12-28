# Custom styles

Write CSS for what the config does not cover: the look of one module, spacing, hover and focus states, animations. The file is `~/.config/lys-shell/styles/index.css`; it is layered over the built-in styles and applies as you save.

## Style one module

Give it a class in the layout, and style the class:

```yaml
bar:
  layout:
    - monitor: "*"
      center:
        - {module: clock, class: primary-clock}
        - clock
```

```css
.primary-clock button.bar-button {
  background-color: var(--palette-primary);
}
.primary-clock button.bar-button > box {
  --bar-btn-label-color: var(--palette-bg);
  --bar-btn-label-weight: 700;
}
```

The class is on the module's box, and the button is `button.bar-button` inside it. Set the color variables on the button's content box as here, because the config sets them on the button itself. The variables are `--bar-btn-label-color`, `--bar-btn-icon-color`, `--bar-btn-icon-size`, `--bar-btn-label-weight` and others.

Classes work on modules inside groups too. A group is selected by its name, as `#status`.

## Change the hover color

One pair of variables tints the basic bar buttons, the tray, the task entries and the dock:

```css
:root {
  --bar-item-bg-hover: color-mix(in srgb, var(--accent) 15%, transparent);
  --bar-item-bg-pressed: color-mix(in srgb, var(--accent) 25%, transparent);
}
```

## Find what to select

```sh
lysctl shell inspect
```

This draws the widget tree over every bar and dropdown.

| Key | Does |
| --- | --- |
| <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>C</kbd> | Pick a widget with a click and see its CSS node, classes and computed style. <kbd>Escape</kbd> ends the pick |
| <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>I</kbd> | Turn the inspector on and off |
| <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>D</kbd> | Print the focused surface's tree (bounds, role, hover, focus and press state) to the shell's output |

A dropdown closes on a click outside it, except while you pick. To keep it open, set `bar.dropdown-autohide: false` for the time being. As a service, the shell's output is in `journalctl --user -u lys-shell`. `LYS_UI_INSPECT=1` arms the inspector at startup.

The built-in rules are in [`desktop/styling/css`](https://github.com/stubbedev/lys/tree/main/desktop/styling/css), grouped into tokens, base, primitives, components and modules. They read colors, sizes and spacing from variables: set a variable under a narrower selector rather than copy a rule, and your change lasts longest.

## Start over

Empty the file, and the built-in look is back.

::: details What the CSS can do
The dialect is lys-ui's, which follows [GTK4 CSS](https://docs.gtk.org/gtk4/css-overview.html). Nesting (`&`) works; `@import` does not. The file is made with a starter comment on the first run. `styles/index.scss` is not read, and the log says so while one exists.
:::

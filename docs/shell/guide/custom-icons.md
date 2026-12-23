# Custom icons

Icon fields such as `icon-name: tb-home-symbolic` resolve against lys-shell's icon theme in `~/.local/share/lys-shell/icons/` (`$XDG_DATA_HOME`), then `lys-shell/icons` under each `$XDG_DATA_DIRS` entry and `/usr/share/lys-shell/icons`. Icons installed while the shell runs resolve without a restart.

The bundled icons are [Lucide](https://lucide.dev/icons) (`ld-`), [Simple Icons](https://simpleicons.org) (`si-`) and lys's own (`lys-`), which no source publishes. Everything else is installed with `lysctl icon`.

## Sources

`lysctl icon sets` lists them. Slugs are the names on the upstream site.

| Source | Prefix | Contents | Browse |
|---|---|---|---|
| `tabler` | `tb-` | Outline UI icons | [tabler.io/icons](https://tabler.io/icons) |
| `tabler-filled` | `tbf-` | Filled UI icons | [tabler.io/icons](https://tabler.io/icons) |
| `simple-icons` | `si-` | Brand logos | [simpleicons.org](https://simpleicons.org) |
| `material` | `md-` | Material Symbols (outlined) | [fonts.google.com/icons](https://fonts.google.com/icons) |
| `lucide` | `ld-` | UI icons | [lucide.dev/icons](https://lucide.dev/icons) |

A brand lys bundles that Simple Icons' latest release dropped installs from the last release that had it.

An installed icon is named `<prefix>-<slug>-symbolic`:

```sh
lysctl icon install tabler home settings bell   # tb-home-symbolic, ...
lysctl icon install simple-icons firefox        # si-firefox-symbolic
```

## Local SVGs

```sh
lysctl icon import ~/Downloads/my-logo.svg my-logo   # cm-my-logo-symbolic
lysctl icon import ~/exported-icons/                  # every SVG in the folder
```

A single file needs a name and gets the `cm-` prefix. In a folder, files already named with a known prefix (`tb-`, `tbf-`, `si-`, `md-`, `ld-`, `lys-`, `cm-`) keep their name; the rest get `cm-`. Imported SVGs are converted to symbolic icons so they take the theme's colors.

## Managing

| Command | Does |
| --- | --- |
| `lysctl icon list [QUERY] [--set tabler]` | List the installed icons, or those that match `QUERY`, best match first |
| `lysctl icon remove tb-home-symbolic ...` | Remove icons by full name |
| `lysctl icon missing` | List every icon the config names that is not installed |
| `lysctl icon sync` | Install those: one lys bundles from the bundle, offline (the animated module icons exist only there), any other from its CDN |
| `lysctl icon export <dir>` | Copy all installed icons to a folder |
| `lysctl icon open` | Open the icons folder in the file manager |
| `lysctl icon setup` | Install the bundled icons (needed for source builds) |

## Using icons

Give the full name, prefix and suffix included:

```yaml
modules:
  clock:
    icon-name: ld-clock-symbolic
```

At startup and on every reload, the shell logs each icon the config names that is not installed, with the command that gets it: `lysctl icon sync` for a bundled or CDN icon, `lysctl icon import` for a `cm-` icon.

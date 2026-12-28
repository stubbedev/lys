# Custom icons

Give any module another icon, from a few thousand free ones or your own SVG files.

## Change an icon

Install it, then name it in the config:

```sh
lysctl icon install tabler clock-hour-4
```

```yaml
modules:
  clock:
    icon-name: tb-clock-hour-4-symbolic
```

The name is `<prefix>-<slug>-symbolic`, where the slug is the icon's name on its site:

| Source | Prefix | Contents | Browse |
| --- | --- | --- | --- |
| `lucide` | `ld-` | UI icons | [lucide.dev/icons](https://lucide.dev/icons) |
| `tabler` | `tb-` | Outline UI icons | [tabler.io/icons](https://tabler.io/icons) |
| `tabler-filled` | `tbf-` | Filled UI icons | [tabler.io/icons](https://tabler.io/icons) |
| `material` | `md-` | Material Symbols (outlined) | [fonts.google.com/icons](https://fonts.google.com/icons) |
| `simple-icons` | `si-` | Brand logos | [simpleicons.org](https://simpleicons.org) |

A set of Lucide (`ld-`) and Simple Icons (`si-`) comes with the shell, along with lys's own (`lys-`), so many names work without installing anything. An icon installed while the shell runs shows without a restart.

## Use your own SVG

```sh
lysctl icon import ~/Downloads/my-logo.svg my-logo    # cm-my-logo-symbolic
lysctl icon import ~/exported-icons/                  # every SVG in the folder
```

Imported pictures become symbolic icons, so they take the theme's colors. In a folder, files already named with a known prefix keep their name; the rest get `cm-`.

## Find and install missing icons

```sh
lysctl icon missing    # icons the config names that are not installed
lysctl icon sync       # install them
```

At startup and on every reload the log names each missing icon and the command that gets it. A `cm-` icon has to be imported again.

## Manage icons

| Command | Does |
| --- | --- |
| `lysctl icon list [QUERY] [--set tabler]` | List the installed icons, or those that match `QUERY`, best match first |
| `lysctl icon remove tb-home-symbolic ...` | Remove icons by full name |
| `lysctl icon export <dir>` | Copy all installed icons to a folder |
| `lysctl icon open` | Open the icons folder in the file manager |
| `lysctl icon sets` | List the sources |
| `lysctl icon setup` | Install the bundled icons, needed after a build from source |

::: details Where icons are looked up
In `~/.local/share/lys-shell/icons/` (`$XDG_DATA_HOME`), then `lys-shell/icons` under each entry of `$XDG_DATA_DIRS`, then `/usr/share/lys-shell/icons`.

`sync` takes an icon the shell bundles from the bundle, offline, and any other from its CDN. The animated module icons exist only in the bundle. lys's own icons (`lys-`) are published nowhere else. A brand that the latest release of Simple Icons dropped installs from the last release that had it.
:::

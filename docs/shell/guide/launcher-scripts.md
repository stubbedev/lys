---
title: Scripts and rofi mode
---

# Scripts and rofi mode

Your own commands in the search panel, and `lysctl launcher` in place of rofi and dmenu. [Launcher](/shell/guide/launcher) has the panel itself.

## Script commands

Each executable in `~/.config/lys-shell/launcher/commands` (or `launcher.search.commands-dir`) with a `@lys.title` line is a command. Directives are comment lines at the top of the file:

```sh
#!/bin/sh
# @lys.title Shorten URL
# @lys.subtitle Through my shortener
# @lys.keywords link tiny
# @lys.icon ld-link-symbolic
# @lys.output copy
# @lys.argument url
# @lys.argument slug optional
exec shorten "$1" "$2"
```

| Directive | Meaning |
| --- | --- |
| `@lys.title` | Required. Name shown and searched |
| `@lys.subtitle`, `@lys.keywords`, `@lys.icon` | Optional. The icon is a name or an absolute path |
| `@lys.mode` | `command` (default) runs it when chosen, `list` lists the rows it prints, `inline` shows the first line it prints as its row's subtitle |
| `@lys.output` | A command's: `silent` (default) runs detached, `terminal` in a terminal, `copy` copies stdout, `detail` shows stdout in the preview pane as Markdown |
| `@lys.refresh LENGTH` | An inline script's: how often it runs again (`10m`, `1h30m`; at least `10s`) |
| `@lys.argument NAME [KIND] [optional]` | A command's argument, passed as the next argv element. `KIND` is `text` (default), `password`, `dropdown`, `file`, `date`, `checkbox` or `selection` ([the selection](/shell/guide/launcher-ai#the-selection)) |
| `@lys.option NAME VALUE` | One option of the dropdown argument `NAME`, declared above it; the rest of the line is the value |

Scripts are always run as an argv, never through a shell, with `LYS_SCRIPT_CALL` in their environment saying why: `command`, `list`, `inline` or `action`. A run whose output is read (`copy`, `detail`, a list, an inline script, a row's `run`) is ended after 30 s, and with everything it started when the panel closes or the query changes; stdout over 1 MiB is refused. A file with an invalid directive, or directives that do not go together (`@lys.output` or `@lys.argument` on a list or inline script, an inline script without `@lys.refresh`, a dropdown without options), is left out and logged with its line.

### Arguments

A command with arguments opens a form: a row per argument with its value, **Run** at the top once every argument that is not `optional` has one. Enter on a row edits it: `text` and `password` (shown as dots) are typed, `dropdown` picks one of its options, `date` picks one of the next seven days or takes a `YYYY-MM-DD` typed, `file` takes a path (`~` for home) that is on the disk, and `checkbox` switches between `true` and `false`, which is what it passes. `Tab` on the command's row hands it the query as its first argument.

### List scripts

`@lys.mode list` opens a level of its own. The script runs with the query as its one argument, at once for an empty field and once the query has rested for a quarter of a second otherwise, and prints its rows as JSON:

```json
{"items": [{
  "title": "Rust",
  "subtitle": "A language empowering everyone",
  "icon": "ld-code-symbolic",
  "arg": "https://www.rust-lang.org/",
  "preview": {"markdown": "# Rust\n…"},
  "actions": [
    {"type": "open"},
    {"title": "Copy Link", "type": "copy"},
    {"title": "Search Crates", "type": "query", "arg": "crates "}
  ]
}]}
```

`title` is required; `icon` is a name or an absolute path; `preview` names one of `text` (shown as it is), `markdown` (laid out) or `image` (an absolute path). Each action's `type` is `copy`, `paste`, `open` (a link or an absolute path), `query` (searches for its argument in the level) or `run` (runs the script again with its argument, `LYS_SCRIPT_CALL=action`); its `arg` is the row's unless it names its own, and its `title` the type's own name unless it names one. The first action is Enter's, the rest are in the actions panel; a row without actions copies its `arg`, else its title. At most 200 rows, lines of at most 1 KiB, previews of at most 64 KiB; unknown fields are refused. Output that is not such JSON, or a run that fails, shows one row saying so with the error and the script's stderr in the pane, and **Copy Error**.

### Inline scripts

`@lys.mode inline` with `@lys.refresh 10m` shows the first line the script prints as its row's subtitle in the list, for a status, a price or a counter. It runs as the panel opens once its line is older than its refresh, and again on that schedule while the panel is open; typing runs nothing. The lines are kept while the shell runs. **Refresh** runs it at once, **Copy Output** copies the line; a script that fails says so in its subtitle and in the log.

## rofi mode

With rofi flags, `lysctl launcher` is a rofi-compatible launcher and dmenu: `-show drun`, `-dmenu`, `-e`, custom keybindings and exit codes, script modes and the options in [`launcher`](/shell/config/launcher). It takes the same flags through a symlink named `rofi`, for scripts that call rofi: `ln -s "$(command -v lysctl)" ~/.local/bin/rofi`, or `programs.lys-ctl.rofi = true` in the NixOS or home-manager configuration, which takes the place of an installed rofi's command. `-show search` is the search panel; `-show emoji`, `-show unicode`, `-show wallpaper`, `-show clipboard`, `-show window` and `-show vault` are the modes above. `lysctl launcher -help` lists them.

`lysctl launcher history` lists what was launched in a mode, and `lysctl launcher clear` forgets it for every mode together with what the search panel learned from it, after it asked. With `--yes` it does not ask.

Right-click a row, or press `Menu` or `Shift+F10` on the selected one, for a menu of what its mode does to it, each entry what its key does: **Open** and **Forget** in `drun`, **Run**, **Run in Terminal** and **Forget** in `run`, **Connect** and **Forget** in `ssh`, **Switch to Window**, **Run Window Command** (with `-window-command`) and **Close Window** (with `close-on-delete`) in `window`, **Paste**, **Copy**, **Pin** or **Unpin**, **Forget** and **Clear Unpinned** in `clipboard`, **Copy Result** and **Continue with Result** in `calc`, **Open** and **Reveal in Files** in `files`, **Open** in the file browsers, **Insert** in `emoji`, and **Choose** in `-dmenu` and script modes. **Forget** needs the launcher history. A right click bound in `launcher.mouse-bindings` (`MouseSecondary`) runs its binding instead.

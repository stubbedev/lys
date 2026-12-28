---
title: Scripts and rofi mode
---

# Scripts and rofi mode

Add your own commands to the [launcher](/shell/guide/launcher), and use `lysctl launcher` where a script calls rofi or dmenu.

## Script commands

Put an executable in `~/.config/lys-shell/launcher/commands` with a title in a comment at the top:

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

```sh
chmod +x ~/.config/lys-shell/launcher/commands/shorten
```

Type its title to run it. Another folder goes in `launcher.search.commands-dir`.

| Line | Meaning |
| --- | --- |
| `@lys.title` | The name shown and searched. Required |
| `@lys.subtitle`, `@lys.keywords` | What else is shown and searched |
| `@lys.icon` | An [icon](/shell/guide/custom-icons) name or the path of a picture |
| `@lys.output` | [What to do with what it prints](#use-what-it-prints) |
| `@lys.argument` | [Something to ask for](#arguments) |
| `@lys.option` | A choice of a dropdown argument |
| `@lys.mode` | `command` (default), [`list`](#list-scripts) or [`inline`](#inline-scripts) |
| `@lys.refresh` | How often an inline script runs |

### Use what it prints

| `@lys.output` | Does |
| --- | --- |
| `silent` (default) | Runs in the background and shows nothing |
| `copy` | Copies it |
| `detail` | Shows it in the pane, as Markdown |
| `terminal` | Runs in a terminal |

### Arguments

`@lys.argument NAME [KIND] [optional]` asks for a value and passes it as the next argument of the script:

| `KIND` | Asks for |
| --- | --- |
| `text` (default) | A text |
| `password` | A text shown as dots |
| `dropdown` | One of its options |
| `file` | A path, `~` for home, that exists |
| `date` | One of the next seven days, or `YYYY-MM-DD` |
| `checkbox` | `true` or `false` |
| `selection` | Nothing: it is [the selected text](/shell/guide/launcher-ai#the-selection) |

A dropdown has an `@lys.option NAME VALUE` line for each option, below its argument:

```sh
# @lys.argument host dropdown
# @lys.option host web.example.org
# @lys.option host db.example.org
```

The launcher shows a form with a row for each argument, and **Run** once every one that is not `optional` has a value. `Tab` on the script's row gives it the query as its first argument.

### List scripts

With `@lys.mode list` a script shows rows of its own. It gets the query as its one argument and prints JSON:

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

| Field | Meaning |
| --- | --- |
| `title` | Required |
| `icon` | An icon name or an absolute path |
| `arg` | What the actions work on |
| `preview` | One of `text`, `markdown` or `image` (an absolute path) |
| `actions` | The first is `Enter`'s, the rest are under `Ctrl+K`. Without any, the row copies its `arg`, else its title |

| Action `type` | Does |
| --- | --- |
| `copy`, `paste` | Copies or pastes the `arg` |
| `open` | Opens a link or an absolute path |
| `query` | Searches this list for the `arg` |
| `run` | Runs the script again with the `arg` |

An action has the row's `arg` unless it names its own, and a `title` of its own if you want.

### Inline scripts

With `@lys.mode inline` the first line the script prints is the subtitle of its row, for a status, a price or a counter:

```sh
#!/bin/sh
# @lys.title Load
# @lys.mode inline
# @lys.refresh 10m
cut -d' ' -f1-3 /proc/loadavg
```

It runs as the launcher opens, when its line is older than `@lys.refresh` (`10m`, `1h30m`, at least `10s`), and on that schedule while the launcher is open. **Refresh** runs it at once, and **Copy Output** copies the line.

### When a script does not show or fails

A script with a wrong line is left out, and the log names the line: `journalctl --user -u lys-shell`. These do not go together: `@lys.output` or `@lys.argument` on a list or inline script, an inline script without `@lys.refresh`, a dropdown without options.

A list script that fails, or prints something else than such JSON, shows one row that says so, with its error output in the pane and **Copy Error**.

::: details Limits and environment
- Scripts are run with their arguments as they are, never through a shell. `LYS_SCRIPT_CALL` says why it runs: `command`, `list`, `inline` or `action`.
- A run whose output is read is ended after 30 seconds, and when the launcher closes or the query changes, with everything it started. More than 1 MiB of output is refused.
- A list script runs at once for an empty field, else when you have stopped typing for a quarter of a second. It may print 200 rows, lines of 1 KiB and previews of 64 KiB. Unknown fields are refused.
:::

## rofi mode

With rofi's flags, `lysctl launcher` does what rofi does: `-show drun`, `-dmenu`, `-e`, `-kb-*` bindings, exit codes and script modes.

```sh
printf 'one\ntwo\n' | lysctl launcher -dmenu -p Pick
```

For scripts that call `rofi`, make a link of that name:

::: code-group

```sh [Any system]
ln -s "$(command -v lysctl)" ~/.local/bin/rofi
```

```nix [NixOS or home-manager]
{
  programs.lys-ctl.rofi = true;
}
```

:::

The Nix option takes the place of an installed rofi's command. `lysctl launcher -help` lists the flags, and [`launcher`](/shell/config/launcher) the settings. rofi's themes are not read; give a look of your own a name under `launcher.styles` and use it with `-style NAME`.

### Files in combi

`-show combi` merges modes into one list and finds files by name beside them. Type `!files` before the query to see files alone. `Shift+Enter` shows a file in its folder.

To leave files out:

```yaml
launcher:
  combi:
    files: false
```

### What a right click offers

`Menu` and `Shift+F10` open the same menu on the selected row.

| Mode | Actions |
| --- | --- |
| `drun` | **Open**, **Forget** |
| `run` | **Run**, **Run in Terminal**, **Forget** |
| `ssh` | **Connect**, **Forget** |
| `window` | **Switch to Window**, **Run Window Command** (with `-window-command`), **Close Window** (with `close-on-delete`) |
| `clipboard` | **Paste**, **Copy**, **Pin** or **Unpin**, **Forget**, **Clear Unpinned** |
| `calc` | **Copy Result**, **Continue with Result** |
| `files` | **Open**, **Reveal in Files** |
| File browsers | **Open** |
| `emoji` | **Insert** |
| `-dmenu` and script modes | **Choose** |

**Forget** needs `launcher.history.enable`. A right click bound in `launcher.mouse-bindings` (`MouseSecondary`) runs its binding instead.

### Forget what was launched

```sh
lysctl launcher history run    # what was launched in a mode
lysctl launcher clear          # forget it in every mode, and what searches learned
```

`clear` asks first; `--yes` skips that.

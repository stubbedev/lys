---
title: Launcher
---

# Launcher

One field that finds your apps, windows, files, settings, mail and events, calculates, and runs the desktop. Type a few letters and press `Enter`.

<Shot name="launcher-files" alt="The launcher finding a document and previewing it" />

## Open it

On lys-wm press `SUPER + Space`. On another compositor bind a key to the command:

::: code-group

```ini [Sway]
bindsym $mod+space exec lysctl launcher -show search
```

```lua [Hyprland]
hl.bind("SUPER + SPACE", hl.dsp.exec_cmd("lysctl launcher -show search"))
```

:::

The same key closes it. The shell must be running. The launcher opens on the monitor in use, or always on the one you name in `launcher.monitor`.

## Things to type

| Type | Get |
| --- | --- |
| `fire` | Firefox, and everything else with that in its name |
| `~/Doc` | The files in that folder |
| `48 km to mi` | [A conversion](/shell/guide/launcher-answers) |
| `ws 3` | Workspace 3 |
| `vol 40` | The [volume](/shell/guide/launcher-desktop#audio-keyboard-and-staying-awake) at 40 percent |
| `timer 10m tea` | A [timer](/shell/guide/launcher-desktop#timers-and-reminders) |
| `todo call the bank friday` | A [todo](/shell/guide/launcher-files#todos) |
| `event lunch with Ana friday 12:30` | A new [event](/shell/guide/launcher-files#calendar) |
| `agent fix the failing test` | A session of an [agent](/shell/guide/launcher-files#agents) |
| `note call the bank` | A [note](/shell/guide/launcher-files#notes) |
| `emoji` | The emoji picker |
| `lock`, `sleep`, `restart` | The session |
| `>lys-files` | The command `lys-files`, run; `Ctrl+K` can run it in a terminal |

[What it searches](/shell/guide/launcher-sources) lists everything, with the words that lead to it. The pages after this one go through it:

- [Answers and text](/shell/guide/launcher-answers): sums, units, snippets, dictionaries, emoji and passwords
- [Files, mail and calendar](/shell/guide/launcher-files), with the clipboard, notes and contacts
- [Windows, sound and system](/shell/guide/launcher-desktop)
- [AI chat](/shell/guide/launcher-ai)
- [Scripts and rofi mode](/shell/guide/launcher-scripts)

## Keys

| Key | Does |
| --- | --- |
| `Up`, `Down` | Move the selection; also `Ctrl+P`, and `Ctrl+N` or `Ctrl+J` |
| `Page Up`, `Page Down` | Move by a page |
| `Enter` | Do the row's first action, which the footer names |
| `Ctrl+Enter` | Do its second action |
| `Ctrl+K` | Show everything the row can do; also `Menu`, `Shift+F10` or a right click |
| `Alt+1` … `Alt+9` | Take that visible row |
| `Tab` | Complete a path or a link's keyword. On a row that takes a text, give it the query. With an AI set up, ask it the query. Else show the actions |
| `Ctrl+1` … `Ctrl+9` | [Search one source](#search-one-source) |
| `Shift+Space`, or `Space` in an empty field | [Quick Look](#look-at-a-file-without-opening-it) |
| `Shift+Enter` | Mark the file, or unmark it, and move on |
| `Alt+Up`, `Alt+Right` | [Collect files](/shell/guide/launcher-ai#collect-files-and-act-on-them), then act on all of them |
| `Ctrl+L` | Large Type: show an answer, a copied text, a snippet or a phone number across the whole screen. Any key or a click ends it |
| `Ctrl+Backspace` | Forget the row, on a clipboard entry, a chat, a note and others |
| `Backspace` in an empty field | Remove the source searched, or go back one level |
| `Esc` | Go back one level, then close |

A click outside closes the launcher too.

## Do more with a result

`Enter` does the obvious thing. `Ctrl+K` lists the rest, and you can type to search in it: open a file with another app, reveal it, move a window to another workspace, copy an address.

With rows marked by `Shift+Enter`, `Ctrl+K` lists what can be done with all of them.

## Search one source

Start with `/` and the first letters of a source, then a space:

| Type | Searches |
| --- | --- |
| `/apps fire` | Apps |
| `/win` | Windows |
| `/clip` | The clipboard history |
| `/files report` | Files |
| `/tabs` | Browser tabs |
| `/shots invoice` | The text in your screenshots |

The source shows in the field, and `Backspace` in the empty field removes it. An empty field then lists everything the source has.

::: details Which source a word names
The word is the start of a source's [name](/shell/guide/launcher-sources), of a part of it after a hyphen (`/tabs` for `browser-tabs`), or of an alias (`/shots` for `screenshot-text`). The first in the order of `launcher.search.providers` wins. A path such as `/etc/hosts`, with no space after its first word, is still a path.

A source's own first word narrows to it too and stays in the field: `ws 3`, `vol 40`, `weather berlin`, `note …` or `>command`. `Ctrl+1` … `Ctrl+9` go to the first nine sources that have rows of their own; the calculator and the others that only answer a query have none. A source that asks something beyond the shell, such as mail, still waits for its letters.
:::

## Look at a file without opening it

Rest on a row and a pane beside the list shows it: a picture, the text of a file, a snippet, a copied image, or the window itself. `Shift+Space` opens Quick Look, which shows it large. The arrows go on to the next row, `Space` or `Esc` closes it, and **Open** opens the file in its app.

To do without the pane and Quick Look:

```yaml
launcher:
  search:
    previews: false
```

### Preview pane

| Row | Preview |
| --- | --- |
| File | An image, the text of a text file, or a thumbnail |
| Snippet | Its text |
| Clipboard entry | The text, an image with its type and size, a copied file, or the type and size |
| Window | A capture of the window with its title, app and workspace |

Code is highlighted in the theme's colors. Markdown is laid out, CSV and TSV files show as tables, and fonts as a specimen. In Quick Look, drag over a Markdown text to select it and press `Ctrl+C` to copy. [How previews are drawn](/shell/guide/launcher-internals#previews) has the formats.

## Put your favourites first

Press `Ctrl+K` on a row and pick:

- **Add to Favourites** to list it before you type anything. **Move Up in Favourites**, **Move Down in Favourites** and **Remove from Favourites** keep them in order.
- **Set Alias…** to give it a word. Typing the whole word puts the row first. **Remove Alias** drops it.

They are kept in [`launcher.search`](/shell/config/types#launcher-search-config) as `favourites` and `aliases`. One whose row is gone, because the app was uninstalled or the source turned off, lists nothing.

The launcher also learns by itself: if you keep picking Firefox after `f`, then `f` finds Firefox. When it knows a short word that finds a row and no other, the row shows it (“ff”).

## Run a result with a key

1. Press `Ctrl+K` on the row and pick **Set Hotkey…**. Settings opens on its hotkeys.
2. Press the key there. Settings binds it in lys-wm.

**Change Hotkey…** changes it, and removing it in Settings drops the bind.

From a script or another compositor's bind, run the row by its name:

```sh
lysctl launcher search firefox -n 1
lysctl launcher run apps/app:firefox.desktop
```

The row's first action runs without the launcher showing. If it asks for something more, the launcher opens on that question. A link `lys-launcher://run/<source>/<row>` does the same from anywhere a link opens.

## Search the web or something else

The list ends with a web search. Choose the engine:

```yaml
launcher:
  search:
    web-engine: Kagi
    web-url: https://kagi.com/search?q={query}
```

Other places to search go in `fallbacks`, in the order you want them:

```yaml
launcher:
  search:
    fallbacks: [web, quicklinks, files, scripts, ai]
```

| Fallback | Searches |
| --- | --- |
| `web` | The web, with `web-engine` |
| `quicklinks` | Each quick link whose URL takes `{query}` |
| `files` | Your files |
| `mail` | Your mail |
| `scripts` | Runs each script command that takes an argument with the query |
| `ai` | **Ask AI**, when an [AI provider](/shell/guide/launcher-ai) is set up |

The first one follows whatever matched. All of them show when nothing matches, or when the query is 24 characters or longer.

## Add quick links

```yaml
launcher:
  search:
    quicklinks:
      - {name: GitHub, url: "https://github.com/search?q={query}", keyword: gh}
      - {name: Calendar, url: "https://calendar.example.org"}
```

`gh rust` then searches GitHub for `rust`. The **Launcher Modes** page of Settings edits them.

## What it suggests before you type

- **Current app**: what the window in front offers. Its own actions (**New Window**, **New Private Window**), the entries of its tray menu, and the window's actions (**Move to Workspace…**, **Move to Display…**, **Toggle Floating**, **Toggle Fullscreen**, **Minimize**, **Close Window**, **Copy Title**). What you use with an app comes first the next time it is in front.
- **What you just copied**: **Open Copied Link**, **Write to …** an address, **Call …** a number, **Open …** a path, or **Convert Copied Value** for a color, a date or a timestamp.
- Your favourites, a call about to start, and then what you use most.

Both kinds of suggestion are found by typing two letters too.

## Turn sources off

The **Search Sources** page of Settings has a switch for each source and sets their order. In the config, [`launcher.search.providers`](/shell/guide/launcher-sources) lists the ones to search.

To have the launcher learn nothing, set `launcher.history.enable: false`. `lysctl launcher clear` forgets what it learned so far.

## Change how it looks

```yaml
launcher:
  location: north     # center, north, south, ...
  width: "900px"
  lines: 12
animations:
  launcher: {enter: none}
```

The **Launcher** page of Settings shows a preview. [`launcher`](/shell/config/launcher) has every key.

## Choose the terminal

Terminal apps, commands run in a terminal, scripts with terminal output and `ssh` open in `launcher.terminal`:

```yaml
launcher:
  terminal: foot
```

Without it the launcher takes `$TERMINAL`, else the first it finds of ghostty, foot, kitty, alacritty, wezterm, gnome-terminal, konsole and xterm. With none it says so and runs nothing.

## Open one thing directly

Each of these can have a key of its own:

| Command | Opens |
| --- | --- |
| `lysctl launcher -show clipboard` | [Clipboard history](/shell/guide/launcher-files#clipboard-history) |
| `lysctl launcher -show emoji` | [Emoji](/shell/guide/launcher-answers#emoji-and-characters) |
| `lysctl launcher -show unicode` | Every named character |
| `lysctl launcher -show wallpaper` | [Wallpapers](/shell/guide/everyday#change-the-wallpaper) |
| `lysctl launcher -show window` | Open windows |
| `lysctl launcher -show vault` | The Bitwarden vault |
| `lysctl launcher -show selection` | [What to do with the selected text or files](/shell/guide/launcher-ai#the-selection) |
| `lysctl launcher -show drun` | Apps alone; [rofi mode](/shell/guide/launcher-scripts#rofi-mode) has the other modes |

<Shot name="launcher-windows" alt="The window switcher with a capture of the selected window" />

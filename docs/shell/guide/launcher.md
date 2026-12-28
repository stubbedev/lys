---
title: Launcher
---

# Launcher

`lysctl launcher -show search` toggles the search panel: one field and one ranked list over every source below. The shell must be running; it hosts the panel. The panel opens on the focused output, or on [`launcher.monitor`](/shell/config/launcher) (an unknown name is logged and the focused output used).

<Shot name="launcher-files" alt="The search panel finding a document and previewing it" />

Bind it in your compositor. lys-wm's default config binds `SUPER + Space`.

```ini
# sway
bindsym $mod+space exec lysctl launcher -show search
```

```lua
-- Hyprland
hl.bind("SUPER + SPACE", hl.dsp.exec_cmd("lysctl launcher -show search"))
```

The rest of the launcher has pages of its own:

- [Answers and text](/shell/guide/launcher-answers): sums, units, snippets, dictionaries, emoji and passwords
- [AI chat](/shell/guide/launcher-ai)
- [Windows, sound and system](/shell/guide/launcher-desktop)
- [Files, mail and calendar](/shell/guide/launcher-files)
- [Scripts and rofi mode](/shell/guide/launcher-scripts)

## Sources

[`launcher.search.providers`](/shell/config/types#launcher-search-config) selects them.

| Source | Notes |
| --- | --- |
| Applications | Desktop entries; desktop actions are in the actions panel. An app a [Focus session](/shell/guide/launcher-desktop#focus) blocks is not launched: the panel says for how long |
| Current app | Before anything is typed, and from two typed letters, what the app in front when the panel opened offers. See [Suggestions](#suggestions) |
| Windows | lys-wm, Hyprland, Sway, Niri and Mango; minimized windows too. See [Windows and workspaces](/shell/guide/launcher-desktop#windows-and-workspaces) |
| Window positions | From two typed letters, halves, quarters, thirds, **Center**, **Almost Maximize**, **Maximize**, **Next Display** and **Restore Position** for the focused window, and **Save Layout** and **Restore Layout** for the workspaces, on lys-wm. See [Window positions](/shell/guide/launcher-desktop#window-positions) |
| Workspaces | `ws 3`, or a workspace's name, goes to it. See [Windows and workspaces](/shell/guide/launcher-desktop#windows-and-workspaces) |
| Files | Recent files and the [file index](/shell/guide/launcher-files#file-index); a query starting with `/` or `~` lists that folder. The actions panel offers **Reveal in Files** and, on a file, **Open With…**. See [Drives, trash and projects](/shell/guide/launcher-files#drives-trash-and-projects) |
| File contents | From three typed letters, the files under `launcher.search.content-roots` whose text holds every word typed, the lines that matched marked in the pane. See [Content search](/shell/guide/launcher-files#content-search) |
| Screenshot text | From three typed letters, the screenshots whose text, read by OCR once in the background, holds every word typed: `/shots invoice` or `/screenshot invoice`. See [Content search](/shell/guide/launcher-files#content-search) |
| Contacts | From two typed letters, the people of the [address book](/shell/guide/launcher-files#contacts) and those [lys-mail](/mail/) knows. See [Contacts](/shell/guide/launcher-files#contacts) |
| Mail | From three typed letters, the messages [lys-mail](/mail/) finds for the query, newest first; `Unread Mail` lists every account's newest unread. `Compose Mail`, and a typed address or `mailto:` link, write a new message. See [Mail](/shell/guide/launcher-files#mail) |
| Calendar | From two typed letters, the coming week's events of the [calendars](/shell/config/modules/clock) by title, location, calendar and attendees, and **Agenda**; a call about to start is suggested before anything is typed. See [Calendar](/shell/guide/launcher-files#calendar) |
| Calculator | Arithmetic (`6*7`, `sqrt(16)`), units (`5 km to mi`, `100 f in c`, `1 GiB to MB`), [currencies, times and dates](/shell/guide/launcher-answers#currencies-times-and-dates). The actions panel copies an answer in each way it reads. See [Copying answers and Calculator History](/shell/guide/launcher-answers#copying-answers-and-calculator-history) |
| Weather | `weather` for the [weather](/shell/config/modules/weather) module's location, `weather berlin` for another place. See [Weather, world clock and system](/shell/guide/launcher-desktop#weather-world-clock-and-system) |
| World clock | `time` shows the time in each zone the [world clock](/shell/config/modules/world-clock)'s format names |
| Calculator history | `Calculator History` lists the answers copied or inserted, searchable. See [Copying answers and Calculator History](/shell/guide/launcher-answers#copying-answers-and-calculator-history) |
| Encoding | `base64 …`, `url …` and `hex …` encoded, and decoded when the text decodes; `jwt …` shows a token's header and claims, never verified. See [Developer and text tools](/shell/guide/launcher-answers#developer-and-text-tools) |
| Hashes | `sha256 …`, `sha512 …`, `sha1 …` and `md5 …` of the typed text; **Copy SHA-256** and **Copy MD5** in a file's actions panel |
| Generators | `uuid` and `password` (or `password 32`) drawn fresh; `Enter` copies the value shown |
| Timestamps | A Unix time (ten digits, or thirteen in milliseconds, or `unix …`; `unix` alone for now) or an ISO date with a time, shown in the other forms in UTC and the local zone |
| Colors | `#ff8800`, `rgb(255, 136, 0)` or `oklch(73% 0.18 56)` in Hex, RGB, HSL and OKLCH, a swatch and the contrast against the theme's background in the pane |
| Text transforms | `upper`, `lower`, `title`, `snake`, `kebab`, `camel`, `json`, `minify`, `trim` and `sort` of the text after the word, or alone of the clipboard's newest text |
| Spelling | `spell speling` suggests corrections from the installed Hunspell dictionaries; `Enter` copies one. See [Spelling, definitions and translation](/shell/guide/launcher-answers#spelling-definitions-and-translation) |
| Dictionary | `define serendipity` shows the word's definitions from the installed dictd and StarDict dictionaries in the preview; nothing is fetched |
| Translation | `tr de hello` translates through the configured LibreTranslate server on `Enter`, never while typing. Off until `launcher.search.translate.url` is set |
| AI | From two typed letters, saved chats found by their title and messages, showing their provider, model and last update: **Open** continues the chat, **Copy** copies its last answer, **Copy Transcript** and **Export Markdown** take the whole chat, **Rename** changes its title, **Pin**/**Unpin** keeps it first, **Delete Chat** (`Ctrl+Backspace`) removes it, and **Clear Unpinned** clears the rest. `Tab` on a query asks AI when a provider is configured, and the `ai` fallback offers **Ask AI**. See [AI](/shell/guide/launcher-ai#ai) |
| AI commands | Saved prompts with `{selection}`, `{clipboard}` and `{argument}` placeholders, run on the selection or the clipboard. See [AI](/shell/guide/launcher-ai#ai) |
| Selection | What `lysctl launcher -show selection` offers for the primary selection. See [The selection](/shell/guide/launcher-ai#the-selection) |
| Timers | `timer 10m tea`, `stopwatch`, `remind 17:00 call`, `remind tomorrow 9:00 call bank`; from two typed letters, the running ones with **Cancel**. See [Timers and reminders](/shell/guide/launcher-desktop#timers-and-reminders) |
| Notes | `note …` saves a Markdown note; from two typed letters, **New Note** and the notes, found by their text, laid out in the preview and opened in a floating window. See [Notes](/shell/guide/launcher-files#notes) |
| Focus | `focus 45m` or `focus until 12:00`, optionally followed by a profile's name, starts a Focus session; from two typed letters, each profile's **Start Focus**, and **End Focus** while one runs. See [Focus](/shell/guide/launcher-desktop#focus) |
| System | Lock, **Switch User**, sleep, log out, restart, shut down, through the [`power`](/shell/config/modules/power) commands. Ending the session asks for a second Enter |
| System information | `system`, `cpu`, `memory`, `disk` or `uptime`: the machine's load in the pane, and **Kill Process…**. See [Weather, world clock and system](/shell/guide/launcher-desktop#weather-world-clock-and-system) |
| Compositor commands | From two typed letters, lys-wm's **Overview**, **Overview of All Workspaces**, **Overview of This App**, **Zoom In**, **Zoom Out** and **Reset Zoom** |
| Keybindings | From two typed letters, the compositor's binds, found by chord or action. See [Keybindings](/shell/guide/launcher-desktop#keybindings) |
| Settings | Pages of [lys-settings](/settings/), when installed |
| Clipboard | From three typed letters; `Clipboard History` lists all. See [Clipboard history](/shell/guide/launcher-files#clipboard-history) |
| Clipboard actions | Before anything is typed, and from two typed letters, the obvious action on the newest clipboard entry. See [Suggestions](#suggestions) |
| Emoji | From two typed letters; `Emoji Picker` lists all |
| Unicode characters | From three typed letters (`right arrow` finds →); `Unicode Characters` lists all |
| Bitwarden | `Bitwarden Vault` opens the vault, asking for the master password when locked |
| Passwords | From two typed letters, the logins of the Secret Service's login collection (the [Passwords](/settings/) page's): **Copy Password** and **Copy Username**. See [Passwords and the vault](/shell/guide/launcher-answers#passwords-and-the-vault) |
| Verification codes | From two typed letters, the vault's items with a verification code: `Enter` copies the code and says how many seconds it has left. See [Passwords and the vault](/shell/guide/launcher-answers#passwords-and-the-vault) |
| Password generator | From two typed letters, the [Bitwarden](/shell/config/modules/bitwarden) generator's presets: `Enter` copies a fresh password or passphrase |
| Bitwarden Send | From two typed letters, **Send Text with Bitwarden**: the text becomes a Send deleted after a week and its link is copied; **Send File with Bitwarden** on a file row sends the file and copies its link |
| Quick links, snippets | From `launcher.search`. A snippet pastes into the window the panel leaves focused, its placeholders filled. See [Snippets](/shell/guide/launcher-answers#snippets) |
| Browser bookmarks, history | Firefox and Chromium families. Bookmarks from two letters, history from three; `Browser Bookmarks` and `Most Visited Sites` list all |
| Browser tabs | From two typed letters, the open tabs of the Firefox- and Chromium-family browsers with a window open. See [Browser tabs](/shell/guide/launcher-answers#browser-tabs) |
| Quick toggles | Do not disturb, and `dnd 1h` or `dnd until 17:00` for a time; Wi-Fi, Bluetooth, Airplane Mode, audio output, Choose Wallpaper. See [Audio, keyboard and staying awake](/shell/guide/launcher-desktop#audio-keyboard-and-staying-awake) |
| Audio | From two typed letters, the other microphones to switch to, **Mute Microphone** and each playing app's volume; `vol` shows the output's volume with a slider, `vol 40` sets it. See [Audio, keyboard and staying awake](/shell/guide/launcher-desktop#audio-keyboard-and-staying-awake) |
| Keyboard layouts | From two typed letters, each configured layout but the active one on Hyprland, Sway and Niri |
| Caffeinate | From two typed letters, **Keep Awake** or **Stop Keeping Awake**; `for 30m` or `until 17:00` keeps the session awake that long |
| Brightness | `bright` shows the focused output's brightness with a slider, `bright 60` sets it; from two typed letters, the keyboard backlight's levels. See [Brightness, night light and appearance](/shell/guide/launcher-desktop#brightness-night-light-and-appearance) |
| Night light | From two typed letters, **Turn On Night Light** or **Turn Off Night Light**; `night 4000k` sets its temperature and turns it on |
| Displays | From two typed letters, each display with its mode and scale: **Scale…**, **Rotate…**, **Turn Off Display** or **Turn On Display**, and on lys-wm **Mirror to…** and **Make Primary**; every change reverts on its own unless kept. See [Displays](/shell/guide/launcher-desktop#displays) |
| Appearance | From two typed letters, light, dark or automatic appearance and, with the lys-shell palette, the theme presets and accent colors, the current ones marked |
| Media | Play, pause and skip on the active player |
| Capture | Screenshots, recording, **Record with Microphone** and **Record with Webcam**, **Save Instant Replay** while the [instant replay](/shell/config/modules/recorder) is armed, the color picker; they start once the panel has closed |
| Recent captures | From two typed letters, the newest screenshots and recordings with their thumbnails. See [Recent captures](/shell/guide/launcher-files#recent-captures) |
| Power | From two typed letters, [lys-power](/power/)'s power profiles and charge limits, the current ones marked, and **Charge to Full Once**. See [Power and battery](/shell/guide/launcher-desktop#power-and-battery) |
| Battery | From two typed letters, the battery with its details in the pane, and the last sleep's **Sleep Report**. See [Power and battery](/shell/guide/launcher-desktop#power-and-battery) |
| Wi-Fi | From two typed letters, the networks in range, strongest first, and the saved ones out of range. See [Network, Bluetooth, notifications and the tray](/shell/guide/launcher-desktop#network-bluetooth-notifications-and-the-tray) |
| VPN | From two typed letters, NetworkManager's VPN profiles; `Enter` connects or disconnects one |
| IP address | From two typed letters, **Copy IP Address** with the local addresses under it |
| Bluetooth | From two typed letters, the paired devices with their battery |
| Notifications | From two typed letters, the notification history by app, summary and body, newest first, and **Clear All Notifications** |
| Tray | From two typed letters, every tray item's menu entries as `App › Submenu › Entry`, and each tray item |
| Drives | From two typed letters, the removable drives, mounted or not: **Open in Files**, **Mount** or **Unmount**, **Eject**. See [Drives, trash and projects](/shell/guide/launcher-files#drives-trash-and-projects) |
| Trash | From two typed letters, **Empty Trash** while the trash holds anything; it asks for a second Enter |
| Projects | From two typed letters, the folders of the [file index](/shell/guide/launcher-files#file-index) that hold a `.git`; `Enter` opens a terminal in one |
| Processes | `Kill Process` lists your processes, largest first; ending one asks for a second Enter. The compositor and the shell are not listed |
| User services | From two typed letters, the session's systemd user services, failed ones first. See [User services](/shell/guide/launcher-desktop#user-services) |
| Script commands | Commands, list scripts with rows of their own and inline scripts whose output is their row's subtitle. See [Script commands](/shell/guide/launcher-scripts#script-commands) |
| Shell | `>command` runs a command; the actions panel can run it in a terminal |
| Web | The [fallbacks](#scopes-and-fallbacks) that end the list: a web search unless `launcher.search.fallbacks` names more |

With an empty field the list suggests what the app in front and the clipboard offer, then what you use most ([Suggestions](#suggestions)). Picks are remembered overall and per query, so `f` comes to mean Firefox if you keep choosing it; a use counts half as much after two weeks. The data is in `$XDG_STATE_HOME/lys-shell/launcher-frecency.json`; `launcher.history.enable: false` turns it off.

What runs in a terminal (a `Terminal=true` app, a file or link whose default app is one, a script command with `@lys.output terminal`, the run-in-terminal and open-terminal-here actions, `run` and `ssh`) uses `launcher.terminal`, else `$TERMINAL`, else the first of ghostty, foot, kitty, alacritty, wezterm, gnome-terminal, konsole and xterm on `$PATH`. With none of them nothing is run: the panel stays open and says that there is no terminal emulator.

## Keys

| Key | Does |
| --- | --- |
| `Up`, `Down`, `Ctrl+P`, `Ctrl+N`, `Ctrl+J` | Move the selection |
| `Page Up`, `Page Down` | Move by a page |
| `Enter` | The row's first action |
| `Ctrl+Enter` | The row's second action |
| `Ctrl+K` | Actions panel: everything the row can do, searchable; with rows marked, what can be done with all of them |
| `Shift+Enter` | Mark the selected file, or unmark it, and move on |
| `Alt+Up` | Put the selected file in the file buffer. See [The selection](/shell/guide/launcher-ai#the-selection) |
| `Alt+Right` | Act on every file in the buffer: the actions panel of what can be done with them together |
| `Tab` | Complete a path or link keyword; on a script command that takes an argument, or **Send Text with Bitwarden**, hand it the query; with an AI provider configured, ask AI the query; otherwise the actions panel |
| `Ctrl+1` … `Ctrl+9` | Narrow the search to that source. See [Scopes and fallbacks](#scopes-and-fallbacks) |
| `Alt+1` … `Alt+9` | Take that visible row |
| `Esc` | Back one level, then close |
| `Backspace` | In an empty field, remove the scope, or go back one level |
| `Ctrl+Backspace` | Forget a clipboard row |
| `Ctrl+L` | Large Type: the row's text across the whole screen, wrapped and as large as fits; any key or a click dismisses it. On a calculator answer, a text tool's answer, a clipboard text, a snippet or a contact's phone number |
| `Shift+Space` | Quick Look the selected file or copied picture (the `quick-look` action in `launcher.keybindings`) |
| `Space`, in an empty field | Quick Look, as `Shift+Space` |

While Quick Look shows, `Space`, `Esc` or a second `Shift+Space` close it and the arrows move the rows beneath it; its Open button opens the file in its default app. A Markdown file's text selects with a press and drag, across blocks, and `Ctrl+C` copies the selected runes in reading order. It needs `launcher.search.previews` on. Rofi-style modes keep `Space` for `select-element` and open Quick Look on `Shift+Space` alone.

The footer shows what `Enter` and `Ctrl+Enter` do. Right-click a row for its actions; click outside to close.

## Scopes and fallbacks

A query that starts with `/` and a word narrows the search to one source: `/apps fire`, `/win`, `/clip`, `/set`, `/tabs` or `/files report`. The word is the start of a source's name in [`launcher.search.providers`](/shell/config/types#launcher-search-provider), or of a part of it after a hyphen (`/tabs` for `browser-tabs`), or one of its aliases (`/shots` for `screenshot-text`); the first source in the list it names wins. A source's own leading word narrows to it too, as its chip: `ws 3`, `vol 40`, `weather berlin`, `note …` or `>command`; the word stays in the field. `Ctrl+1` … `Ctrl+9` narrow to the first nine sources that have rows of their own, in the list's order; the calculator and the other tools that only answer a query have none. The source shows as a chip in the field, and `Backspace` in the empty field removes it. Narrowed, a source lists its rows from the first letter, and an empty field lists them all; a source that asks something beyond the shell (mail) still waits for its letters. A `/` path with no space after its first word is still a path.

The list ends with the fallbacks [`launcher.search.fallbacks`](/shell/config/types#launcher-fallback) names, in its order: the first after what matched, every one when nothing matches or the query is 24 characters or longer.

| Fallback | Row |
| --- | --- |
| `web` | Search the web with `web-engine` (the default first) |
| `quicklinks` | Search with each quick link whose URL takes `{query}` |
| `files` | Search the files: the list narrowed to them, with the query |
| `mail` | Search the mail: the list narrowed to it, with the query |
| `scripts` | Each script command that takes an argument, run with the query as its first |
| `ai` | **Ask AI** the query, when an AI provider is configured. See [AI](/shell/guide/launcher-ai#ai) |

```yaml
launcher:
  search:
    fallbacks: [web, quicklinks, files, scripts, ai]
```

## Suggestions

With an empty field, before what you use most, the list suggests:

- **Current app**: what the window focused when the panel opened offers, under its own heading: its desktop entry's actions (**New Window**, **New Private Window**, …), the entries of its tray menu, and its window's actions (**Move to Workspace…**, **Move to Display…**, **Toggle Floating**, **Toggle Fullscreen**, **Minimize**, **Close Window**, **Copy Title**). What you pick is remembered for that app alone, so the action you use with an app in front comes first the next time it is in front. A window closed or a tray entry gone since the panel opened says so instead of acting. The focused window, its desktop entry and its tray menu are read once, as the panel opens; with no window focused, or no compositor to ask, there is no row.
- **Clipboard actions**: when the newest clipboard entry is a web link, an email address, a phone number, a path that is on the disk, or a value the [Colors](/shell/guide/launcher-answers#developer-and-text-tools) or Timestamps answers convert (a color, a Unix time, an ISO date with a time), one row offers the obvious action: **Open Copied Link**, **Write to …** (in [lys-mail-client](/mail/), else the default mail app), **Call …** (the default `tel:` app), **Open …** with **Reveal in Files**, or **Convert Copied Value**, which searches for the value so its answers show. A path removed since the panel opened says so. The entry is read once, as the panel opens, and nothing else on the clipboard is read.

Both are found by typing too, from two letters, and each row's actions are in its actions panel (`Ctrl+K`). They are the `focused-app` and `clipboard-actions` sources of [`launcher.search.providers`](/shell/config/types#launcher-search-config).

## Aliases and favourites

Every row of a source has these in its actions panel (`Ctrl+K`), saved to the config:

- **Set Alias…** takes a word: typing it whole, in any case, puts the row first under its heading. A word another row had moves to this one. **Remove Alias** drops it. Aliases are [`launcher.search.aliases`](/shell/config/types#launcher-search-config).
- **Add to Favourites** lists the row first, before anything is typed; **Move Up in Favourites**, **Move Down in Favourites** and **Remove from Favourites** order and drop it. Favourites are [`launcher.search.favourites`](/shell/config/types#launcher-search-config), each as `<source>/<row>`.

A favourite or an alias whose row is gone (an app uninstalled, a source switched off) lists nothing.

## Hotkeys, links and quick keys

A row runs without the panel open, by its `<source>/<row>`, the same name favourites keep:

- **Set Hotkey…** in its actions panel (**Change Hotkey…** once it has one) keeps the row in [`launcher.search.hotkeys`](/shell/config/types#launcher-search-config) and opens [lys-settings](/settings/) on its hotkeys, where the key is recorded. Settings binds it in lys-wm as `global dev.stubbe.lys.shell:<source>/<row>` (the row's ID escaped as a link path, so `files//home/me/a b.txt` is `files/%2Fhome%2Fme%2Fa%20b.txt`), and the shell registers that shortcut for every hotkey it holds. Removing a hotkey there drops the bind with it.
- `lysctl launcher run <source>/<row>` runs it from a script or another bind; `lysctl launcher search TEXT` lists rows with their names.
- A `lys-launcher://run/<source>/<row>` link runs it from anywhere a link opens: lys-shell's `dev.stubbe.lys.launcher-link.desktop` handles the `lys-launcher` scheme. A link with anything else (a query, a fragment, another host) is refused.

Each runs the row's first action. One that ends what the panel would (opening, copying, typing) does so with no panel shown; one that asks for more (a query, a choice, a confirmation) opens the panel on that question, in place of whatever session was showing. A row whose source is not searched, or that its source no longer lists, runs nothing and says why on the command line.

As the panel opens it reads, from what you picked and what you had typed to find it, the shortest start of a query that picked a row and no other one: the row shows it as a hint (“ff”), so typing it next time finds the row with nothing else lifted beside it.

## Preview pane

Once the selection rests, a pane beside the list previews it:

| Row | Preview |
| --- | --- |
| File | An image, the text of a text file, or a thumbnail |
| Snippet | Its text |
| Clipboard entry | The text, an image with its type and size, a copied file, or the type and size |
| Window | A capture of the window with its title, app and workspace |

Text is shown with line numbers and syntax highlighting in the theme's colors. The language comes from the file name, the `#!` line, the first line, or a vim or Emacs modeline. Known: C, C++, C#, CSS, diff, Dockerfile, Go, HTML, INI and systemd units, Java, JavaScript, JSON, Lua, make, Markdown, Nix, Python, Ruby, Rust, shell, SQL, TOML, TypeScript, XML, YAML. Only the visible lines are read.

A Markdown file is shown laid out, as CommonMark with GitHub's tables, strikethrough, task lists and bare links. Front matter shows as YAML, a code block is highlighted in the language its fence names (or that its text gives away) and scrolls sideways rather than wrap, and raw HTML shows as written. Links do not open. A picture standing on a line of its own shows as the picture, read from the Markdown file's folder at the page's width with its aspect ratio and its description as its alt text, within the pictures' decode budget; one within a line keeps its description there, and one whose file is missing, does not decode or is past the budget shows its description, as a picture on a URL does, which is never fetched. Only the blocks near what shows are laid out, so a long file opens as fast as a short one.

A CSV or TSV file shows as its rows under their first row, and a font as its specimen, its family's sample line at several sizes and the letters, digits and punctuation under them, set in the font itself. Only the rows near what shows are laid out, so a cut table opens as fast as a short one.

These fonts get a specimen:

| Format | Files |
| --- | --- |
| TrueType and OpenType | `.ttf`, `.otf` |
| WOFF and WOFF2 | `.woff`, `.woff2` |
| Collections, a page for each face | `.ttc`, `.otc`, and Mac suitcases (`.dfont`) |
| PostScript Type 1 | `.pfa`, `.pfb` (not CID-keyed fonts) |

The window and clipboard modes (`-show window`, `-show clipboard`) show the same pane. `launcher.search.previews: false` turns it off.


## Configuration

Search options are in [`launcher.search`](/shell/config/types#launcher-search-config):

```yaml
launcher:
  search:
    web-engine: Kagi
    web-url: https://kagi.com/search?q={query}
    file-roots: [~/Documents, ~/src]
    file-exclude: [archive]
    quicklinks:
      - {name: GitHub, url: "https://github.com/search?q={query}", keyword: gh}
      - {name: Calendar, url: "https://calendar.example.com"}
    snippets:
      - {name: Signature, text: "Regards,\nAlex{cursor}", keyword: sig, folder: Mail}
      - {name: Due date, text: "Due {date:%Y-%m-%d +14d}", folder: Work}
    spelling-languages: [en_US, de_DE]
    translate:
      url: https://translate.example.org
      api-key: $LIBRETRANSLATE_KEY
```

With a `keyword`, `gh rust` opens the link with `rust` as the query. Panel animation follows [`animations`](/shell/config/animations), with `animations.launcher` as an override.

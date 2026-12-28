---
title: Launcher
---

# Launcher

`lysctl launcher -show search` toggles the search panel: one field and one ranked list over every source below. The shell must be running; it hosts the panel. The panel opens on the focused output, or on [`launcher.monitor`](/shell/config/launcher) (an unknown name is logged and the focused output used).

Bind it in your compositor. lys-wm's default config binds `SUPER + Space`.

```ini
# sway
bindsym $mod+space exec lysctl launcher -show search
```

```lua
-- Hyprland
hl.bind("SUPER + SPACE", hl.dsp.exec_cmd("lysctl launcher -show search"))
```

## Sources

[`launcher.search.providers`](/shell/config/types#launcher-search-config) selects them.

| Source | Notes |
| --- | --- |
| Applications | Desktop entries; desktop actions are in the actions panel. An app a [Focus session](#focus) blocks is not launched: the panel says for how long |
| Current app | Before anything is typed, and from two typed letters, what the app in front when the panel opened offers. See [Suggestions](#suggestions) |
| Windows | lys-wm, Hyprland, Sway, Niri and Mango; minimized windows too. See [Windows and workspaces](#windows-and-workspaces) |
| Window positions | From two typed letters, halves, quarters, thirds, **Center**, **Almost Maximize**, **Maximize**, **Next Display** and **Restore Position** for the focused window, and **Save Layout** and **Restore Layout** for the workspaces, on lys-wm. See [Window positions](#window-positions) |
| Workspaces | `ws 3`, or a workspace's name, goes to it. See [Windows and workspaces](#windows-and-workspaces) |
| Files | Recent files and the [file index](#file-index); a query starting with `/` or `~` lists that folder. The actions panel offers **Reveal in Files** and, on a file, **Open With…**. See [Drives, trash and projects](#drives-trash-and-projects) |
| File contents | From three typed letters, the files under `launcher.search.content-roots` whose text holds every word typed, the lines that matched marked in the pane. See [Content search](#content-search) |
| Screenshot text | From three typed letters, the screenshots whose text, read by OCR once in the background, holds every word typed: `/shots invoice` or `/screenshot invoice`. See [Content search](#content-search) |
| Contacts | From two typed letters, the people of the [address book](#contacts) and those [lys-mail](/mail/) knows. See [Contacts](#contacts) |
| Mail | From three typed letters, the messages [lys-mail](/mail/) finds for the query, newest first; `Unread Mail` lists every account's newest unread. `Compose Mail`, and a typed address or `mailto:` link, write a new message. See [Mail](#mail) |
| Calendar | From two typed letters, the coming week's events of the [calendars](/shell/config/modules/clock) by title, location, calendar and attendees, and **Agenda**; a call about to start is suggested before anything is typed. See [Calendar](#calendar) |
| Calculator | Arithmetic (`6*7`, `sqrt(16)`), units (`5 km to mi`, `100 f in c`, `1 GiB to MB`), [currencies, times and dates](#currencies-times-and-dates). The actions panel copies an answer in each way it reads. See [Copying answers and Calculator History](#copying-answers-and-calculator-history) |
| Weather | `weather` for the [weather](/shell/config/modules/weather) module's location, `weather berlin` for another place. See [Weather, world clock and system](#weather-world-clock-and-system) |
| World clock | `time` shows the time in each zone the [world clock](/shell/config/modules/world-clock)'s format names |
| Calculator history | `Calculator History` lists the answers copied or inserted, searchable. See [Copying answers and Calculator History](#copying-answers-and-calculator-history) |
| Encoding | `base64 …`, `url …` and `hex …` encoded, and decoded when the text decodes; `jwt …` shows a token's header and claims, never verified. See [Developer and text tools](#developer-and-text-tools) |
| Hashes | `sha256 …`, `sha512 …`, `sha1 …` and `md5 …` of the typed text; **Copy SHA-256** and **Copy MD5** in a file's actions panel |
| Generators | `uuid` and `password` (or `password 32`) drawn fresh; `Enter` copies the value shown |
| Timestamps | A Unix time (ten digits, or thirteen in milliseconds, or `unix …`; `unix` alone for now) or an ISO date with a time, shown in the other forms in UTC and the local zone |
| Colors | `#ff8800`, `rgb(255, 136, 0)` or `oklch(73% 0.18 56)` in Hex, RGB, HSL and OKLCH, a swatch and the contrast against the theme's background in the pane |
| Text transforms | `upper`, `lower`, `title`, `snake`, `kebab`, `camel`, `json`, `minify`, `trim` and `sort` of the text after the word, or alone of the clipboard's newest text |
| Spelling | `spell speling` suggests corrections from the installed Hunspell dictionaries; `Enter` copies one. See [Spelling, definitions and translation](#spelling-definitions-and-translation) |
| Dictionary | `define serendipity` shows the word's definitions from the installed dictd and StarDict dictionaries in the preview; nothing is fetched |
| Translation | `tr de hello` translates through the configured LibreTranslate server on `Enter`, never while typing. Off until `launcher.search.translate.url` is set |
| AI | From two typed letters, saved chats found by their title and messages, showing their provider, model and last update: **Open** continues the chat, **Copy** copies its last answer, **Copy Transcript** and **Export Markdown** take the whole chat, **Rename** changes its title, **Pin**/**Unpin** keeps it first, **Delete Chat** (`Ctrl+Backspace`) removes it, and **Clear Unpinned** clears the rest. `Tab` on a query asks AI when a provider is configured, and the `ai` fallback offers **Ask AI**. See [AI](#ai) |
| AI commands | Saved prompts with `{selection}`, `{clipboard}` and `{argument}` placeholders, run on the selection or the clipboard. See [AI](#ai) |
| Selection | What `lysctl launcher -show selection` offers for the primary selection. See [The selection](#the-selection) |
| Timers | `timer 10m tea`, `stopwatch`, `remind 17:00 call`, `remind tomorrow 9:00 call bank`; from two typed letters, the running ones with **Cancel**. See [Timers and reminders](#timers-and-reminders) |
| Notes | `note …` saves a Markdown note; from two typed letters, **New Note** and the notes, found by their text, laid out in the preview and opened in a floating window. See [Notes](#notes) |
| Focus | `focus 45m` or `focus until 12:00`, optionally followed by a profile's name, starts a Focus session; from two typed letters, each profile's **Start Focus**, and **End Focus** while one runs. See [Focus](#focus) |
| System | Lock, **Switch User**, sleep, log out, restart, shut down, through the [`power`](/shell/config/modules/power) commands. Ending the session asks for a second Enter |
| System information | `system`, `cpu`, `memory`, `disk` or `uptime`: the machine's load in the pane, and **Kill Process…**. See [Weather, world clock and system](#weather-world-clock-and-system) |
| Compositor commands | From two typed letters, lys-wm's **Overview**, **Overview of All Workspaces**, **Overview of This App**, **Zoom In**, **Zoom Out** and **Reset Zoom** |
| Keybindings | From two typed letters, the compositor's binds, found by chord or action. See [Keybindings](#keybindings) |
| Settings | Pages of [lys-settings](/settings/), when installed |
| Clipboard | From three typed letters; `Clipboard History` lists all. See [Clipboard history](#clipboard-history) |
| Clipboard actions | Before anything is typed, and from two typed letters, the obvious action on the newest clipboard entry. See [Suggestions](#suggestions) |
| Emoji | From two typed letters; `Emoji Picker` lists all |
| Unicode characters | From three typed letters (`right arrow` finds →); `Unicode Characters` lists all |
| Bitwarden | `Bitwarden Vault` opens the vault, asking for the master password when locked |
| Passwords | From two typed letters, the logins of the Secret Service's login collection (the [Passwords](/settings/) page's): **Copy Password** and **Copy Username**. See [Passwords and the vault](#passwords-and-the-vault) |
| Verification codes | From two typed letters, the vault's items with a verification code: `Enter` copies the code and says how many seconds it has left. See [Passwords and the vault](#passwords-and-the-vault) |
| Password generator | From two typed letters, the [Bitwarden](/shell/config/modules/bitwarden) generator's presets: `Enter` copies a fresh password or passphrase |
| Bitwarden Send | From two typed letters, **Send Text with Bitwarden**: the text becomes a Send deleted after a week and its link is copied; **Send File with Bitwarden** on a file row sends the file and copies its link |
| Quick links, snippets | From `launcher.search`. A snippet pastes into the window the panel leaves focused, its placeholders filled. See [Snippets](#snippets) |
| Browser bookmarks, history | Firefox and Chromium families. Bookmarks from two letters, history from three; `Browser Bookmarks` and `Most Visited Sites` list all |
| Browser tabs | From two typed letters, the open tabs of the Firefox- and Chromium-family browsers with a window open. See [Browser tabs](#browser-tabs) |
| Quick toggles | Do not disturb, and `dnd 1h` or `dnd until 17:00` for a time; Wi-Fi, Bluetooth, Airplane Mode, audio output, Choose Wallpaper. See [Audio, keyboard and staying awake](#audio-keyboard-and-staying-awake) |
| Audio | From two typed letters, the other microphones to switch to, **Mute Microphone** and each playing app's volume; `vol` shows the output's volume with a slider, `vol 40` sets it. See [Audio, keyboard and staying awake](#audio-keyboard-and-staying-awake) |
| Keyboard layouts | From two typed letters, each configured layout but the active one on Hyprland, Sway and Niri |
| Caffeinate | From two typed letters, **Keep Awake** or **Stop Keeping Awake**; `for 30m` or `until 17:00` keeps the session awake that long |
| Brightness | `bright` shows the focused output's brightness with a slider, `bright 60` sets it; from two typed letters, the keyboard backlight's levels. See [Brightness, night light and appearance](#brightness-night-light-and-appearance) |
| Night light | From two typed letters, **Turn On Night Light** or **Turn Off Night Light**; `night 4000k` sets its temperature and turns it on |
| Displays | From two typed letters, each display with its mode and scale: **Scale…**, **Rotate…**, **Turn Off Display** or **Turn On Display**, and on lys-wm **Mirror to…** and **Make Primary**; every change reverts on its own unless kept. See [Displays](#displays) |
| Appearance | From two typed letters, light, dark or automatic appearance and, with the lys-shell palette, the theme presets and accent colors, the current ones marked |
| Media | Play, pause and skip on the active player |
| Capture | Screenshots, recording, **Record with Microphone** and **Record with Webcam**, **Save Instant Replay** while the [instant replay](/shell/config/modules/recorder) is armed, the color picker; they start once the panel has closed |
| Recent captures | From two typed letters, the newest screenshots and recordings with their thumbnails. See [Recent captures](#recent-captures) |
| Power | From two typed letters, [lys-power](/power/)'s power profiles and charge limits, the current ones marked, and **Charge to Full Once**. See [Power and battery](#power-and-battery) |
| Battery | From two typed letters, the battery with its details in the pane, and the last sleep's **Sleep Report**. See [Power and battery](#power-and-battery) |
| Wi-Fi | From two typed letters, the networks in range, strongest first, and the saved ones out of range. See [Network, Bluetooth, notifications and the tray](#network-bluetooth-notifications-and-the-tray) |
| VPN | From two typed letters, NetworkManager's VPN profiles; `Enter` connects or disconnects one |
| IP address | From two typed letters, **Copy IP Address** with the local addresses under it |
| Bluetooth | From two typed letters, the paired devices with their battery |
| Notifications | From two typed letters, the notification history by app, summary and body, newest first, and **Clear All Notifications** |
| Tray | From two typed letters, every tray item's menu entries as `App › Submenu › Entry`, and each tray item |
| Drives | From two typed letters, the removable drives, mounted or not: **Open in Files**, **Mount** or **Unmount**, **Eject**. See [Drives, trash and projects](#drives-trash-and-projects) |
| Trash | From two typed letters, **Empty Trash** while the trash holds anything; it asks for a second Enter |
| Projects | From two typed letters, the folders of the [file index](#file-index) that hold a `.git`; `Enter` opens a terminal in one |
| Processes | `Kill Process` lists your processes, largest first; ending one asks for a second Enter. The compositor and the shell are not listed |
| User services | From two typed letters, the session's systemd user services, failed ones first. See [User services](#user-services) |
| Script commands | Commands, list scripts with rows of their own and inline scripts whose output is their row's subtitle. See [Script commands](#script-commands) |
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
| `Alt+Up` | Put the selected file in the file buffer. See [The selection](#the-selection) |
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
| `ai` | **Ask AI** the query, when an AI provider is configured. See [AI](#ai) |

```yaml
launcher:
  search:
    fallbacks: [web, quicklinks, files, scripts, ai]
```

## Passwords and the vault

The Passwords source lists the logins of the Secret Service's login collection, lys-secrets' or gnome-keyring's, by label, account and service. **Copy Password** reads the secret only then, unlocking the collection through the provider's prompt when it is locked; **Copy Username** copies the account. The Verification Codes source lists the [Bitwarden](/shell/config/modules/bitwarden) vault's items that hold a verification code while the vault is open; an item behind the master password reprompt asks for it first. A code is copied with the seconds it has left said in the footer, and cleared from the clipboard when it expires. The Password Generator lists the generator's presets, and Bitwarden Send creates a text or file Send deleted after a week, copying its link; on a file row, **Send File with Bitwarden** sends the file.

A password, a code, a generated value and a Send's link are copied marked secret, so the clipboard history keeps none, and cleared after the vault's `clipboard-clear`. No secret is shown in a row, the preview pane or Large Type, logged, or remembered beyond the item's id. Neither the Secret Service nor lys-secrets is started to list them: one that is not running lists nothing. An item gone since it was listed says so.

## Browser tabs

The Browser Tabs source lists the open tabs of the browsers that have a window open, each by title and URL: Firefox, LibreWolf, Zen, Floorp and Waterfox from their profiles' `sessionstore-backups/recovery.jsonlz4`, which Firefox writes at most every fifteen seconds (`browser.sessionstore.interval`), and Chrome, Chromium, Brave, Edge and Vivaldi from their profiles' newest `Sessions/Session_*` file. A session file is read again only once it changed.

`Enter` focuses the browser's window holding the tab, the one whose title shows it when there is one, and copies the tab's URL: no browser lets another program switch its tabs, so pasting the URL into the address bar (`Ctrl+L`, `Ctrl+V`) takes you there. The actions panel offers **Copy URL**, **Copy as Markdown Link** and **Open in Another Browser…**, the other apps that open links. A tab closed, or a browser quit, since it was listed says so.

## Currencies, times and dates

| Query | Answer |
| --- | --- |
| `100 usd in eur`, `$100 to €`, `12.5 dollars in euros` | Converted at the European Central Bank reference rate, with its date |
| `15:00 PST in Copenhagen`, `3pm london to tokyo`, `9:30 am in Europe/Paris` | The time in the other zone, and the day if it differs |
| `time in Tokyo`, `now in new york` | The current time there |
| `today + 90 days`, `2026-12-24 + 2 weeks`, `3 weeks from tomorrow`, `10 days ago` | A date |
| `days until 2027-01-01`, `days since 2026-01-01`, `2026-12-24 - today` | A number of days |

- Currencies are those the ECB publishes, by code, symbol (`$`, `€`, `£`, `¥`) or name. `kr` means the krone or krona of your language.
- Rates are fetched at most once a day, never while typing, into `$XDG_CACHE_HOME/lys-shell/fx.xml`. Offline, the cached rates are used and their age shown. `launcher.search.currency-rates: false` stops fetching.
- Zone abbreviations are fixed offsets (`PST` is always UTC−8); `PT`, `MT`, `CT` and `ET` follow daylight saving. Cities and IANA names work too. A time without a zone is local.
- Adding months keeps to the month's end: January 31 plus one month is the last day of February.

## Copying answers and Calculator History

`Enter` on an answer copies it as shown. The actions panel (`Ctrl+K`) offers each way of copying it that reads differently: **Copy Result** with its unit and the locale's thousands separators, **Copy Without Unit**, **Copy Without Separators**, **Copy Number** (the plain digits a query reads back), **Copy with Precision…** (a level of the answer rounded to 0 through 6 decimals), **Copy Equation** (the whole expression and its answer), **Insert** into the window the panel leaves, and **Continue with Result**.

An answer copied or inserted is kept in `$XDG_STATE_HOME/lys-shell/launcher-calculator-history.json`, the newest hundred, once each. **Calculator History** lists them, searchable by expression and answer; **Copy** copies one again and **Use in New Calculation** goes back to the search with the answer typed. The file is read once, the first time the history is used.

## Developer and text tools

Each tool answers only when the query starts with its word, computed in the shell; nothing leaves the machine, and a query that is no tool's costs nothing. `Enter` copies a tool's answer; the actions panel can also **Insert** it, and `Ctrl+L` shows it in Large Type.

- `jwt` decodes the header and the claims of a compact JSON Web Token (RFC 7515 §7.1). The signature is **not verified**: the rows and the pane say so, and anyone can write such claims.
- A decoded `base64`, `url` or `hex` row appears only when the text decodes to readable text. `base64` reads the standard and the URL-safe alphabets, padded or not.
- `password` draws every character class, 20 characters unless a length from 5 to 128 follows. The value stays the same while the query does.
- A color's pane shows its swatch, whether sRGB holds an `oklch()` color (one outside is shown clipped), and its WCAG 2.x contrast against the theme's background with the level it meets: AAA from 7:1, AA from 4.5:1, AA for large text from 3:1.
- A transform word alone works on the clipboard's newest entry when it is text, up to 64 KiB.

## Snippets

A snippet's text may hold placeholders, filled each time it is used:

| Placeholder | Becomes |
| --- | --- |
| `{clipboard}` | The clipboard's newest text; with none the snippet says so rather than pasting a hole |
| `{date}`, `{time}` | Today's date and the time, as the session's language writes them |
| `{date:%Y-%m-%d}` | The date in a strftime format, in the local zone; `{time:%H:%M}` likewise |
| `{date +3d}` | Moved by an offset: `m`inutes, `h`ours, `d`ays, `w`eeks, `M`onths or `y`ears, `+` or `-`, after the format if there is one (`{date:%d %b -1w}`) |
| `{uuid}` | A fresh random version 4 UUID |
| `{cursor}` | Nothing: the caret is left there once the snippet is pasted. At most one |
| `{argument:name}` | What is typed for `name`: each argument is asked for in turn before the snippet is used, and one named twice is asked once |

A brace that opens no placeholder's name stays as it is, so code keeps its braces; a placeholder written wrongly (`{date:%Q}`, `{date 3d}`) is logged, and the snippet says it cannot be filled when used. `Enter` pastes the snippet: it is entered in the window the panel leaves focused through a virtual keyboard, lines and tabs included, with the caret stepped back to `{cursor}`. The actions panel's **Copy** puts it on the clipboard instead. Snippets are filed under a `folder`, shown beside them and searched, and edited on the Launcher Modes page of lys-settings.

Snippets do not expand as their keyword is typed in other windows: that needs the shell to be the seat's input method, which lys-wm grants one client at a time.

## Spelling, definitions and translation

- `spell speling` checks each word after the word against the Hunspell dictionaries of `launcher.search.spelling-languages`, or those of the session's languages when it is empty, read from `hunspell` under each XDG data directory, `/usr/share/hunspell` and `/usr/share/myspell`. A word spelled right says so and by which dictionary; one that is not lists the corrections, `Enter` copying one. The dictionaries are read on the first spelling query and kept; affixes, REP, KEY and TRY suggestions are read, compound words are not.
- `define serendipity` looks the word up, case aside, in every dictd (`.index` with `.dict` or `.dict.dz`) and StarDict (`.ifo`, `.idx`, `.dict` or `.dict.dz`) dictionary under `dictd` and `stardict/dic` of each XDG data directory and `~/.stardict/dic`, and lays each definition out in the preview. `Enter` copies it. Nothing is fetched: what is not installed is not found.
- `tr de hello` makes a row that sends `hello` to the [LibreTranslate](https://libretranslate.com) server of `launcher.search.translate.url` on `Enter`, the source language detected by the server, and shows the translation to copy or insert. Only an `https://` server is taken, or `http://` on this machine; `launcher.search.translate.api-key` is sent when set. While no server is configured there is no row, and nothing is ever sent while typing.

## AI

AI is configured in [`launcher.search.ai`](/shell/config/types#launcher-a-i-config): nothing is compiled in, and while no provider is configured the `ai` and `ai-commands` sources list nothing, `Tab` does not ask AI and the `ai` fallback offers nothing. The AI page of [lys-settings](/settings/) edits the provider registry, tests a provider, discovers and picks its models, and stores its API key in the Secret Service.

```yaml
launcher:
  search:
    ai:
      provider: claude
      default-model: claude/claude-3-5-sonnet
      recent-models:
        - claude/claude-3-5-sonnet
        - gpt/gpt-4o-mini
      providers:
        claude:
          type: anthropic
          default-model: claude-3-5-sonnet
          models:
            - id: claude-3-5-sonnet
              context-limit: 200000
              capabilities: [tools, vision]
        gpt:
          type: openai
          base-url: https://api.openai.com/v1
          models:
            - id: gpt-4o-mini
        local:
          type: ollama
          base-url: http://127.0.0.1:11434
          discover-models: true
          models:
            - id: llama3.2
      timeout-seconds: 60
      commands:
        - name: Fix Spelling
          keyword: spell
          prompt: "Fix the spelling and grammar of: {selection}"
        - name: Summarise Clipboard
          keyword: sum
          prompt: "Summarise this: {clipboard}"
        - name: Translate
          keyword: tr
          prompt: "Translate to {argument}: {selection}"
```

With stubbedev/harness installed, chat needs no configuration at all: a `harness` backend is added on its own when none is configured, and with no provider or other backend configured it is the default. A chat then runs on harness's own providers, keys, MCP servers and tools, each turn as a headless `harness run --json` that continues the chat's harness session.

Providers are keyed by id under `providers`. Each has a `type` — `anthropic`, `openai`, an OpenAI-compatible endpoint (`openai-compat`) or `ollama` — an optional base `base-url`, extra `headers`, optional `discover-models`, its `models` (each with an `id`, an optional `context-limit` in tokens and `capabilities`), an optional `default-model` and `recent-models` of its own. `base-url` defaults to `https://api.anthropic.com` for `anthropic`, `https://api.openai.com/v1` for `openai` (the endpoint is `url/chat/completions`) and `http://127.0.0.1:11434` for `ollama` (the endpoint is `url/api/chat`); `openai-compat` needs one. An `http://` URL is accepted only for a server on this machine. A request fails once its provider has sent nothing for `timeout-seconds`, which a provider can set for itself; an answer that is still being written goes on for as long as it takes. One that fails, reaches the provider's length limit or is declined keeps what came of it, and the chat says why it ended. Anthropic speaks the Messages streaming API, OpenAI and OpenAI-compatible endpoints the Chat Completions streaming API, and Ollama `/api/chat`.

`provider` chooses the default provider's id, `default-model` the model asked by default (`provider/model`, or a model id of the default provider), and `recent-models` the models picked recently, newest first. The model id may contain slashes. The former list shape of `providers` (`name`, `kind`, `url`, `model`) is migrated when the config loads: `name` becomes the key, `kind` becomes `type`, `url` becomes `base-url` and `model` becomes a one-model `default-model` list.

API keys are never in the config file. A header whose whole value is `$NAME` is read from that environment variable when a request is made, and one that is not set fails the request naming the header and the variable. Any other config text is used as written, never shell-expanded. Keys are read from the Secret Service when a request is made, under the attributes `xdg:schema=dev.stubbe.lys.Launcher.AI` and `provider=<id>`:

```sh
secret-tool store --label='lys-shell AI: claude' xdg:schema dev.stubbe.lys.Launcher.AI provider claude
```

Ollama needs no key. A missing key or a failed request shows that the request failed and sends nothing more; no key is read and no network request is made while typing or listing rows.

**External chat backends:** besides an HTTP provider, [`launcher.search.ai.backends`](/shell/config/types#launcher-a-i-config) registers local chat backends keyed by id, and `backend` picks the default one (`provider` naming a backend selects it too when `backend` is empty):

```yaml
      backend: agent
      backends:
        agent:
          kind: command
          command: harness
          args: [serve, --stdio]
```

Each backend's `kind` reaches it: `command` starts `command` with its literal `args` and speaks over its stdin and stdout, `socket` connects to a Unix `socket`, `peer` reads a socket path from the `peer` file, or uses the file directly when it is a socket, and `harness` finds the live stubbedev/harness and Claude Code sessions through their published peer records. A `command` backend may name a `working-dir`, as may a new `harness` session, and `timeout-seconds` overrides the shared timeout for one turn. Nothing is started or dialled, and no secret is put in argv, until a chat sends a turn; the harness keeps its own configuration and credentials.

```yaml
      backend: harness
      backends:
        harness:
          kind: harness
          working-dir: /home/you/src/project
          timeout-seconds: 120
```

A `harness` backend is only present when `harness` is installed (`command` names another executable when needed). It reads the live session records under `$CLAUDE_CONFIG_DIR/sessions` (else `~/.claude/sessions`) and lists each session with its kind, status, working directory and last activity in chat mode; opening one attaches chat to that session's inbox socket. **New Chat** starts a headless `harness run --json` in the backend's `working-dir`, streams its reply, and continues the same harness session on every later turn, also after the shell restarts; a chat on a session no live peer serves continues it the same way. The launcher advertises its own temporary session record and inbox socket while a turn waits so the receiving agent can answer it. Sending writes one line of JSON to the session's inbox socket: `{"type":"user","from":"<launcher inbox socket>","session_id":"<target session id>","msg_id":"<id>","message":{"content":"<the prompt you typed>"}}`. Nothing else is sent, and the same message is never treated as user consent: a peer message cannot approve a permission prompt in the receiving session, and a command inside it does not run there. Replies arrive as peer messages on the launcher's inbox and are shown as the answer; a busy session queues the message, a departed session or closed socket fails the turn as disconnected, and `Stop` cancels the wait (a message already handed to the receiving session cannot be withdrawn). The adapter implements the documented peer protocol; it copies no harness source (harness is FSL-1.1-MIT, not compatible for copying into lys).

The protocol is one JSON object per line. A turn is `{"type":"turn","id":1,"session":"<id>","prompt":"..."}`, with `session` omitted for a new conversation and the chat's stored session id sent when it resumes one. The backend answers with events: `{"type":"text","text":"..."}` streams answer text, `{"type":"tool_call","id":"c1","name":"...","arguments":{...}}` asks to allow a tool call, `{"type":"tool_result","id":"c1","name":"...","content":"...","status":"ok"}` reports its result, `{"type":"done","session":"<id>"}` ends the turn, and `{"type":"error","message":"..."}` fails it. Each `tool_call` waits for `{"type":"tool_decision","id":"c1","allow":true,"decision":"allow-once","reason":"..."}` from the launcher, where `decision` is `allow-once`, `allow-chat` or `deny` and the reason is set when refused; the same deny and confirm settings decide, a call that names a tool of `lys-mcp` is held to the rules of that tool, and confirmation asks through the shell's dialog with Allow once, Always for this chat and Deny. Any event may report the session id as `session` or `session_id`; a backend that resumes sessions receives it as `session` on the next turn. A `tool_call` may tell with `"public":{"arguments":["path"],"result":true}` which of its arguments may be repeated, and whether its result may: `lys-mcp` lists the same for each of its tools as `_meta["lys.public"]`. What is not told is masked in the transcript, the saved chat and the audit log. A missing command, closed socket, malformed event or unknown kind fails the turn inline with its defined error, isolated to that chat.

**Chat:** with the `ai` source enabled and a provider configured, **New Chat** is suggested before anything is typed and listed first in the `ai` source, also reachable through its scope (`/ai ` or `Ctrl+N`). `Enter` opens the chat as a dialog: its title, provider and model on top, the messages under it, and the field the next message is written in at the bottom. What you write shows as you typed it, with code between ` ``` ` lines set as code; answers show as Markdown, with code blocks in color, tables and pictures, and grow as they arrive. `Esc` leaves to the conversation list with the chat kept.

| Key | In the chat |
| --- | --- |
| `Enter` | Send the message; with something selected, do its first action, or open a tool call to its arguments and result |
| `Shift+Enter` | Add a line |
| `Up`, `Down` | From the first line of the field, select the last message and walk through the others; a message taller than the view scrolls first, and `Down` past the last returns to the field |
| `Tab`, `Shift+Tab` | Select the next or previous code block, picture or link |
| `Home`, `End` | With a message selected, select the first or the last |
| `Page Up`, `Page Down`, `Ctrl+Home`, `Ctrl+End` | Scroll |
| `Ctrl+C` | Copy the text selected with the mouse, or the message, code or link selected, and stay in the chat |
| `Ctrl+V` | Paste text, or attach the picture or the picture files copied |
| `Ctrl+O` | Pick a picture file to attach |
| `Backspace` | In an empty field, let go of the picture attached last |
| `Space` | Show the selected picture in Quick Look |
| `Ctrl+K`, `Menu` | The actions of what is selected, or of the whole chat |
| `Ctrl+.` | Stop the answer and keep what there is of it |
| `Esc` | Let go of what is selected, then of a message being edited, then leave |

Typing always goes to the field. A click selects a message, a second one lets go of it, a right click opens its actions, and the button on a code block copies it. The actions panel has **Paste** (insert the answer or the code into the window the panel leaves), **Replace Selection** and **Copy**; **Edit** and **Ask Again** go back to a message and drop what came after it, except in a chat whose backend keeps the session itself; **Try Again** repeats a turn that failed. A picture shows when it is a file of yours, by a whole path, or part of the message itself; one on the network is never fetched, since its address could carry what was said to whoever serves it, and shows as a link. A link opens only to the web or a mail.

**Pictures:** a message can carry pictures: paste one, drop one on the dialog, or pick a file with `Ctrl+O` or the paperclip, by name or by typing its path. They wait above the field, each with a button that lets go of it, and go with the next message, which needs no text of its own; **Edit** brings those of a message back. A picture is sent as a new PNG or JPEG at most 1568 pixels on its longest side, without what its file told besides, such as where a photo was taken. A model whose `capabilities` are listed without `vision`, and any external backend, takes no pictures and says so when one is attached; a model with none listed is sent them. A model changed later to one without `vision` is told only that an earlier message had a picture.

Provider failures show an inline error in the transcript, with what the provider said was wrong, and leave the input usable; starting a chat without a configured provider says so without sending anything. Each chat has a stable ID and stores its messages' roles, tool calls and results, provider and model, so reopening a saved chat from the `ai` source resumes it.

Chat rows are listed from two typed letters, pinned chats first and then the most recently updated, found by their title and every message body and tool name (up to 64 KiB of searchable text per chat), and show their provider and model, whether they are pinned, and when they were last updated. A chat's actions are **Open**, which continues the chat, **Copy** for its last answer, **Copy Transcript** for the plain-text transcript, **Export Markdown** for a Markdown file with its title, provider, model, created and updated timestamps and messages, **Rename** (a level taking the new title), **Pin** or **Unpin**, and **Delete Chat** (`Ctrl+Backspace`); **Clear Unpinned** on the New Chat row is the bulk clear and keeps pinned chats. A chat deleted since it was listed says so rather than opening nothing.

**Chat storage:** chats are kept as one JSON file per chat in `$XDG_DATA_HOME/lys-shell/launcher-ai-chats/`, named by the URL-safe base64 of the chat id plus `.json`, replacing each file atomically. Each file is `{"version":2,"chat":{...}}`: the chat's `id`, `title`, `provider`, `model`, `session_id`, `pinned`, RFC 3339 `created` and `updated` timestamps, and `messages` (each with `role`, `content`, optional `tool_calls`, `tool_call_id`, `name`, `status`, `added`, `stopped` and `pictures`). The pictures sent in a chat are files in a folder beside its own, named as the chat's file with `.pictures` for `.json`; `pictures` holds their names. A picture goes when an edit drops its message, and all of them with the chat. The former single file `$XDG_DATA_HOME/lys-shell/launcher-ai-chats.json` (`{"version":1,"chats":[...]}`) is migrated on first read: every chat is written to its own file, sanitised, and the old file removed. Exports are written atomically under `$XDG_DATA_HOME/lys-shell/launcher-ai-chats/exports/<title>-<id>.md`. Of the arguments and the result of a tool call, a file and an export hold what the transcript shows of them; a chat of a version that did not say which those are is stored without any.

**Context budget:** a chat's header shows how many tokens it takes of its budget, using the selected model's configured `context-limit` in tokens (without one, what Anthropic tells of its model, asked once before a chat's first request, and 8192 tokens for any other provider), minus room reserved for the answer. A picture counts as 1600 tokens. When a request would exceed that input budget, the oldest messages are trimmed and replaced for that request by a bounded `[Earlier conversation summary]` of what was dropped, keeping the newest message and the two most recent tool-call/result groups so recent tool results survive; the header says how many older messages were summarized. The stored transcript keeps every message. If even the newest message alone exceeds the budget, nothing is sent: the transcript says the context budget is exhausted with the token counts, keeps that as an inline error, and leaves the input usable, so nothing is silently truncated. Historical turns sent to an external backend through its resumed session are managed by that backend; the launcher still passes the trimmed prompt and the header's count applies to the stored conversation.

**Quick AI:** with the `ai` source enabled and a provider configured, `Tab` on any query (unless the row completes a path or link or takes the query as an argument) opens a chat level on it, and the `ai` fallback offers **Ask AI**. It is the same dialog as **New Chat**.

**AI commands:** the `ai-commands` source lists the saved prompts of `launcher.search.ai.commands`, found by name and `keyword`. A prompt's placeholders are filled only when the command runs: `{selection}` is the primary selection's text (read through the same source as [the selection](#the-selection)), `{clipboard}` is the newest clipboard text, and `{argument}` (or `{argument:name}`) asks for a value in a form, one argument at a time before running. The row says whether it will send the selection or the clipboard to the named provider, and only when run: listing and searching commands reads neither and sends nothing. A command needing a missing selection or clipboard text says so and sends nothing; a malformed placeholder is logged and the row says it cannot be used. The answer streams into the preview pane, and its actions panel offers **Paste**, **Copy** and **Replace Selection** (with **Paste** on `Enter`).

**Tools:** a chat offers the [tools of `lys-mcp`](/mcp/tools) to the model while answering. The shell runs those that the model asks for itself, so `lys-mcp` need not be installed. Nothing is called until an answer is asked for, and each round of an answer goes by what the settings allow then.

A request does not carry all of the tools, as each costs tokens on every turn. It starts with two: `tool_find` lists the groups of tools and searches the tools by words, and `tool_add` adds what was found to the chat, where it stays for the rest of the chat, also after reopening it. A tool that the settings deny is not found. A provider of the type `openai` or `openai-compat` gets at most 128 tools with a request; when more were added, the latest are kept and the model is told which were removed.

Every tool call is a visible step in the transcript: its name, whether it is running, succeeded or failed, and, up to a limit, those of its arguments and that output which its tool lets a transcript repeat. The others read `[redacted]`, and a result that may not be repeated is replaced by a marker. A denied or timed-out confirmation, an unknown or denied tool, and a tool call that times out fail that step with the reason inline, and the reason is returned to the model as the tool result. `Stop` ends the wait for a running tool call too, and each call has its own timeout.

The same deny and confirm settings apply live as for any MCP client (`$XDG_CONFIG_HOME/lys-mcp/config.yaml`, or the `mcp:` section of the shell's config): denied groups and tools are not listed, and calling one fails as unknown; denied mail accounts and folders, file paths and applications are hidden; and tools under `confirm`, destructive ones and, while the settings have a rule for no tool, all of them ask for permission through the shell's `DialogQueue1` dialog. A confirmation offers Allow once, Always for this chat and Deny: Allow once applies to that call only, Allow for this chat remembers the tool for that chat across its calls and turns, and the global deny list stays a hard floor that neither can override. Every decision is recorded in the audit log with the tool, chat, decision and outcome, and its arguments as the transcript has them.

The selection and clipboard are sent only for an AI command run that uses them; Quick AI and chats send only what is typed in the conversation, the pictures attached and any tool results the model asks for. Chats, command previews, keys and tool results stay on this machine except for the provider request the user asked for. A failed request is kept as an error message in the chat's transcript, never sent back to the provider, and the next message can be sent at once.

## The selection

`lysctl launcher -show selection`, bound to a key, opens the panel on the primary selection (the text last selected anywhere), read once as it opens, or on the files it names when the window that owns it offers them as a `text/uri-list`; a `text/uri-list` naming no local file falls back to the selection's text when it offers one. Selecting files in lys-files offers their absolute local paths as the primary selection's `text/uri-list`. It lists what can be done with it, each row's actions in its actions panel:

| Selected | Actions |
| --- | --- |
| Text | The web search of `web-engine`, **Copy Transformed…** (the [text transforms](#developer-and-text-tools) of the text), **Translate** into the session's language, **Define** (a single word), **Save Note**, **Send by Mail**, each script command taking the selection, **Copy**; `Ctrl+L` shows it in Large Type |
| A link | **Open Copied Link**, **Open With…**, **Copy as Markdown**, then the text's row |
| An address | **Write to …**, then the text's row |
| A path | **Open …**, **Reveal in Files**, then the text's row |
| Files | **Open With…** (one file), **Move To…**, **Copy To…** (into a folder typed, `~` for home), **Move to Trash**, **Compress** (a zip beside them, under a free name), **Send by Mail**; `Shift+Space` Quick Looks the first |

Each action draws on its source: no web search without `web`, no **Translate** without `translate` and a server, no **Define** without `dictionary`, no note without `notes`, no mail without `mail`. A file moved or deleted by the time an action runs says so. With the `selection` source left out of `launcher.search.providers` the panel says so and reads nothing.

A script command takes the selection with an argument of kind `selection` as its first: `@lys.argument text selection`. It is offered among the text's actions and run with the selected text.

**File buffer:** on any file row of the search panel, `Alt+Up` puts the file in the buffer and `Alt+Right` opens the actions for every file in it: the same **Move To…**, **Copy To…**, **Move to Trash**, **Compress** and **Send by Mail** (and **Send File with Bitwarden** for one file when that source is on). A strip under the field lists the buffered files and the footer says how many it holds; the buffer is cleared after an action that keeps the panel open, and is gone once the panel closes.

## Timers and reminders

`timer 10m tea` (lengths in `h`, `m` and `s`, as `1h30m` or `90s`), `stopwatch` and `remind 17:00 call` (a 24-hour time, the next one to come, or a length as `remind 45m stretch`) start when chosen. A reminder's time can follow a day: `remind tomorrow 9:00 call bank`, `remind today 18:30`, or a weekday (`remind fri 8:15 standup`, the next one to come); a time today that has passed starts nothing. A timer ends in a notification; a reminder's offers **Done** and **Snooze**, which reminds again ten minutes later. A stopwatch runs until **Stop**, whose notification says how long it ran. From two typed letters, the running ones are listed with the time left or run: **Cancel** (`Ctrl+Backspace`) ends one without a notification, and one that ended meanwhile says so. They are timed by the wall clock, so a reminder fires on time across a suspend. Timers and stopwatches last as long as the shell does; reminders outlive a restart, kept in `$XDG_DATA_HOME/lys-shell/reminders.json`, a plain file replaced atomically, and one whose time passed while the shell was not running fires as it starts.

## Notes

`note call the bank about the card` saves a note; **New Note** (from two typed letters) takes one typed in its own level and saves it on Enter. Each note is a Markdown file in `$XDG_DATA_HOME/lys-shell/notes/`, named by when it was made and written atomically, so the folder can be synced or edited elsewhere. From two typed letters the notes are listed, the one changed last first, titled by their first line and found by their text; the preview lays a note out as Markdown. The actions panel offers **Open Note Window**, **Open** (in the default app for Markdown), **Copy Text** and **Delete Note** (`Ctrl+Backspace`). A note deleted or moved since it was listed says so.

**Open Note Window** edits the note in place in a small window of its own, which lys-wm floats and pins to every workspace of its output and opens where the last note window closed (a `rules` entry for the app ID `dev.stubbe.lys.Note` overrides either; see the [lys-wm rules](/wm/config)). Each note has one window: opening a note that is open brings its window to the front. The text saves atomically half a second after the last edit and as the window closes; a save that fails, or a note deleted meanwhile, says so under the text, and a deleted note is not made again. Escape closes the window. The Markdown shortcuts:

| Key | Does |
| --- | --- |
| `Ctrl+B` | Bold: `**` around the selection, or off it |
| `Ctrl+I` | Italic: `_` around the selection, or off it |
| `Ctrl+Shift+X` | Strikethrough: `~~` around the selection, or off it |
| `Ctrl+E` | Inline code: `` ` `` around the selection, or off it |
| `Ctrl+K` | A link: the selection its text, the caret where the target goes |
| `Enter` in a list item | The next item: the same bullet, the number one on, a task unticked; on an empty item, the list's end |

## Suggestions

With an empty field, before what you use most, the list suggests:

- **Current app**: what the window focused when the panel opened offers, under its own heading: its desktop entry's actions (**New Window**, **New Private Window**, …), the entries of its tray menu, and its window's actions (**Move to Workspace…**, **Move to Display…**, **Toggle Floating**, **Toggle Fullscreen**, **Minimize**, **Close Window**, **Copy Title**). What you pick is remembered for that app alone, so the action you use with an app in front comes first the next time it is in front. A window closed or a tray entry gone since the panel opened says so instead of acting. The focused window, its desktop entry and its tray menu are read once, as the panel opens; with no window focused, or no compositor to ask, there is no row.
- **Clipboard actions**: when the newest clipboard entry is a web link, an email address, a phone number, a path that is on the disk, or a value the [Colors](#developer-and-text-tools) or Timestamps answers convert (a color, a Unix time, an ISO date with a time), one row offers the obvious action: **Open Copied Link**, **Write to …** (in [lys-mail-client](/mail/), else the default mail app), **Call …** (the default `tel:` app), **Open …** with **Reveal in Files**, or **Convert Copied Value**, which searches for the value so its answers show. A path removed since the panel opened says so. The entry is read once, as the panel opens, and nothing else on the clipboard is read.

Both are found by typing too, from two letters, and each row's actions are in its actions panel (`Ctrl+K`). They are the `focused-app` and `clipboard-actions` sources of [`launcher.search.providers`](/shell/config/types#launcher-search-config).

## Focus

`focus 45m`, `focus 1h30m` or `focus until 12:00` starts a Focus session; a profile's name, or its start, after the length picks the profile (`focus 45m deep`), and without one each profile is offered. From two typed letters, each profile's **Start Focus** asks how long (25 minutes to two hours, or a length typed). While a session runs:

- do not disturb is on until it ends, letting through only the notifications of the profile's allowed apps and people (a person is matched against the notification's summary, where chat apps name the sender);
- the windows of the profile's blocked apps are minimized, and minimized again when they open or come back;
- launching a blocked app from the panel says it is blocked by Focus and for how many more minutes, and launching it from the [dock](/shell/config/dock) shows the same in a toast; one started from a terminal or by the current app's actions still starts, its windows minimized as they open;
- the [`focus`](/shell/config/modules/focus) bar module shows the minutes left (hidden while no session runs), and a click on it ends the session;
- **End Focus** (suggested before anything is typed, and from two typed letters) stops it early, as `lysctl focus stop` does; `lysctl focus` also starts, shows and follows sessions from outside.

Its end, by time or by hand, turns do not disturb back to what the rules and your own choice say and brings the hidden windows back. The session is kept in `$XDG_STATE_HOME/lys-shell/focus-session.json`: a shell restarted during it takes it up again, and one restarted after it ended restores the windows of its blocked apps. Profiles are [`launcher.search.focus-profiles`](/shell/config/types#launcher-focus-profile), each with a `name`, the `block-apps` it hides (by app id or desktop id, `*` for any run of characters), and the `allow-apps` and `allow-people` whose notifications still show; edited on the [lys-settings](/settings/) launcher page. Without profiles a session is do not disturb alone.

```yaml
launcher:
  search:
    focus-profiles:
      - name: Deep Work
        block-apps: [slack, discord, org.telegram.desktop]
        allow-apps: [calendar]
        allow-people: ["Ada Lovelace"]
```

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

<img src="/launcher-preview-window-mode.png" alt="The window mode previewing a window: its picture, title, app and workspace">
<img src="/launcher-preview-clipboard-mode.png" alt="The clipboard mode previewing a copied text in full">
<img src="/launcher-preview-clipboard-mode-other.png" alt="The clipboard mode previewing an entry by its type and size">
<img src="/launcher-preview-search-mode.png" alt="The search panel previewing a file">

## Windows and workspaces

A window row's actions panel (`Ctrl+K`) offers, after **Switch to Window**, what the compositor can do to a window that is not focused:

| Action | lys-wm | Hyprland | Sway | Niri | Mango |
| --- | --- | --- | --- | --- | --- |
| **Move to Workspace…** | ✓ | ✓ | ✓ | ✓ | |
| **Move to Output…** | ✓ | ✓ | ✓ | ✓ | |
| **Toggle Floating**, **Toggle Fullscreen** | ✓ | ✓ | ✓ | ✓ | |
| **Minimize**, **Restore** | ✓ | | | | |
| **Close Window**, **Copy Title** | ✓ | ✓ | ✓ | ✓ | ✓ |

An action a compositor cannot do is left out. **Move to Workspace…** lists the other workspaces; Enter with a typed number moves the window to that workspace, open or not. **Move to Output…** lists the outputs. Moving leaves the focus where it was. A minimized window is listed as minimized and offers **Restore** where the compositor minimizes. A window closed after it was listed says so instead of being acted on.

The Workspaces source lists the open workspaces of lys-wm, Hyprland, Sway and Niri, by number or name, with their output and how many windows they hold; the focused one is left out, and an empty one too unless it is named. `ws 3` goes to workspace 3 whether it is open or not. A workspace that closed after it was listed says so.

## Window positions

From two typed letters the Window Positions source offers, for the focused window: **Left Half**, **Right Half**, **Top Half**, **Bottom Half**, the four quarters, **Left Third**, **Center Third**, **Right Third**, **Left Two Thirds**, **Right Two Thirds**, **Center**, **Almost Maximize** (nine tenths of the output, centered), **Maximize**, **Next Display** and **Restore Position**. A floating window is placed inside the gaps with lys-wm's [`place`](/wm/actions) and moved with `movetooutput next`. A tiled window moves in its layout where lys-wm has a move for it: the halves `move` it, **Center** centers its column, **Almost Maximize** and **Maximize** maximize it; the quarters and thirds float it there, and **Restore Position** puts it back in the layout. With no window focused, the row says so. The source is offered on lys-wm only: the other compositors' IPC moves no window to a fraction of the output.

**Save Layout** records each workspace's layout as lys-wm reports it: its output, its tiled tree and its floating windows' places, each window by its app ID, in `$XDG_STATE_HOME/lys-shell/layout.json`, replacing the layout saved before. A window naming no app is left out, and the footer says how many. While a layout is saved, **Restore Layout** lays it out again: running windows of the recorded apps move into place at once, an app missing a window is opened from its desktop entry, and each window it opens is placed as it appears, waiting up to 30 seconds per app. Workspaces of an output that is gone go to the primary output. Restoring twice leaves the same arrangement. The footer says how many windows were placed, which apps were opened, which outputs' workspaces moved, and what was left out: an app not installed, an app that did not open its windows in time, a workspace lys-wm refused. Both rows are offered on lys-wm only.

## Keybindings

The Keybindings source lists the compositor's binds, from two typed letters: each row shows the bind's description, else its action, its chord at the end, and its submap when it belongs to one; the chord and the action both find it. Enter runs the bound action through the compositor, as the keys would; **Copy Chord** in the actions panel copies the chord. A bind a config reload took away says so.

lys-wm lists every bind and submap. Hyprland lists the binds of a configuration without Lua, mouse drags left out; a Lua configuration binds Lua functions, which no request can run, so it lists none. Sway and Niri do not list their binds over IPC.

## Mail

The Mail source reaches [lys-mail](/mail/) and lys-mail-client without opening the client first. While lys-mail is not running, or holds no account, it shows no rows and says nothing.

A message row shows its subject over its sender, date and account, and `Unread` at its end while it is unread; the pane lists the account too. lys-mail is asked once the query has stood still for a moment, so typing a word searches once; a query shorter than three letters asks nothing.

`Enter` opens the message in lys-mail-client, raised with the launcher's activation token. The preview pane shows the message as lys-mail makes it safe to show: its text, or its HTML sanitised by lys-mail-body and drawn by lys-docthumb, with remote pictures blocked. Previewing marks nothing read. Quick Look (`Shift+Space`, or `Space` in an empty field) shows the selected message as it shows one from a notification or the mail dropdown, with its actions and attachments, and the arrows step through the rows.

The actions panel (`Ctrl+K`) on a message offers **Open in Mail**, **Reply**, **Reply All**, **Forward**, **Archive**, **Move to Trash**, **Mark as Read** or **Mark as Unread**, **Flag** or **Remove Flag**, and **Attachments**, which lists the message's attachments with their sizes: `Enter` opens one in its default app, `Space` shows it in Quick Look. Archiving, moving, marking and flagging keep the panel open and show a toast whose **Undo** takes it back. A message deleted after it was listed says that it no longer exists instead of opening nothing; a mail client that cannot start says so in a toast.

**Compose Mail** asks whom to write to. **New Message** writes to no one yet; typing completes the recipient from the addresses lys-mail holds, those you write to most first, matched on the start of a name, an address, its domain or a word of them, once the field has stood still for a moment. `Enter` on a row, or on the typed text when no row is selected, opens the new message. Anywhere in the launcher a typed address, as `ada@example.org` or `Ada <ada@example.org>`, or a `mailto:` link offers **Write to** it.

lys-mail-client's **To**, **Cc** and **Bcc** fields complete the same way: the address being typed after the last comma lists the matching addresses under the field.

A file row, and a copied file in the clipboard history, offer **Send by Mail** in the actions panel: a new message in lys-mail-client with the file attached, and **Send File with Bitwarden** when the Bitwarden Send source is on. A copied set of files goes as one message with every file. Several files go in one message too: `Shift+Enter` marks a file row with a ballot (☑, or the session's `-ballot-selected-str`), across as many searches as it takes, and the footer offers it as **Mark** or **Unmark** on every row it marks. The actions panel (`Ctrl+K`) then offers **Send by Mail** with every marked file attached, in the order they were marked. The launcher opens each file and hands lys-mail-client the descriptor, never the path.

## Contacts

The Contacts source lists the people of an address book, read-only: the vCard files of a folder and the folders under it, as vdirsyncer keeps one, and a CardDAV address book, set under [`launcher.search.contacts`](/shell/config/launcher). The address book on the network is asked over HTTPS (plain HTTP only to a server on this machine) and read again at most every fifteen minutes, a failed reading too, which is logged once. With a user name, its password is the one the Secret Service keeps for that address book and user name (schema `dev.stubbe.lys.Contacts.CardDAV`, attributes `url` and `username`), set from the Launcher Modes page of Settings; a missing password and one the server refuses each say so in the log. A row shows the person's name over their first address, phone number or organisation, is found by any of them, and the pane lists them all.

While [lys-mail](/mail/) runs, the people it holds addresses of join the list once the query has stood still for a moment, after the cards it finds, unless a card already lists their address.

The actions panel (`Ctrl+K`) offers **Compose Mail**, a new message to the person in lys-mail-client, and **Show Mail From…**, the messages lys-mail holds from their addresses, newest first, each with a message's actions; then **Copy Address** and **Copy Phone**. A person with several addresses or numbers has one action for each, naming it. A card deleted from its file after it was listed says so instead of acting.

New-mail notifications name a sender the address book holds as the card names them.

## Audio, keyboard and staying awake

The Audio source reads the sound server the bar's [`audio`](/shell/config/modules/audio) module reads. A microphone row switches the input in use, and **Mute Microphone** or **Unmute Microphone** mutes it. Each app playing sound is a row with its volume, a slider in the pane; the actions panel (`Ctrl+K`) offers **Mute** or **Unmute**, **Louder** and **Quieter**, ten percent a step. `vol` answers with the output's volume and a slider, its actions panel muting or unmuting it; `vol 40` sets it to 40 percent. A microphone unplugged, or an app that stopped playing, since it was listed says so instead of acting.

The Keyboard layouts source lists the layouts the compositor is configured with, and switches the keyboard to one. lys-wm and Mango tell no list of layouts over their IPC, so they offer none; Hyprland does not say which layout is active, so all of its layouts are listed there.

The Caffeinate source drives the [`idle-inhibit`](/shell/config/modules/idle-inhibit) module's inhibitor: **Keep Awake** keeps the session awake until **Stop Keeping Awake**. `for 30m`, `for 1h30m` or `until 17:00`, alone or after `caffeinate` or `awake`, keeps it awake that long from when you choose it, without changing the module's stored duration; the run ends on its own. A length is hours and minutes (`2h`, `45m`, `1h30m`); a time is on the 24-hour clock, the next time it comes round.

With quick toggles on, `dnd 1h`, `dnd for 1h30m` or `dnd until 17:00` turns do not disturb on until then, beside the **Turn On Do Not Disturb** toggle; afterwards its rules and the manual state apply again.

## Brightness, night light and appearance

The Brightness source answers `bright` or `brightness` with the focused output's brightness, its output under it and a slider in the pane; the actions panel (`Ctrl+K`) offers **Brighter** and **Dimmer**, ten percent a step. `bright 60` sets the focused output to 60 percent, as `lysctl output brightness 60` does, never below [`min-brightness`](/shell/config/modules/brightness); a number past 100 says so instead. An output that lost its backlight or monitor since it was listed says so instead of acting. On a machine with a keyboard backlight, its levels are rows, **Keyboard Backlight: Off** up to its brightest, the current one marked **Current**; a backlight with more than ten levels is offered in quarters. While the session is idle or the room is bright and the backlight is held off, the level you choose is the one it comes back at.

The Night light source drives the [`nightlight`](/shell/config/modules/nightlight) module: **Turn On Night Light** or **Turn Off Night Light**, beside the temperature it shows at night, overrides its schedule as the module's toggle does. `night 4000k` (or `night 4000`) sets that temperature, keeps it in the config, and turns the night light on; a temperature outside 1000 to 20000 K says so instead. While the night light cannot run, the source offers nothing.

The Appearance source writes the config as [lys-settings](/settings/) does: **Light Appearance**, **Dark Appearance** and **Automatic Appearance** set [`styling.appearance`](/shell/config/styling). While the lys-shell palette themes the desktop (`styling.theme-provider`), each theme preset, the built-ins and those in the config directory's `themes/`, is a **Theme** row that writes its colors, and **Accent: Blue**, **Green**, **Yellow** and **Red** make that color of the palette the accent (`styling.palette.primary`). A theme removed since it was listed, or an accent once another provider themes the desktop, says so instead of acting.

Brightness reads the backlight only once `bright` is typed; the keyboard backlight, the night light and the config are read once as the panel opens, never as you type.

## Displays

The Displays source lists each display the compositor reports, by make and model, with its connector, mode, scale and, on lys-wm, whether it is primary or mirrors another; a display that is off says so. Its actions (`Ctrl+K`): **Scale…** (100 to 300 percent) and **Rotate…** (not rotated, or turned 90°, 180° or 270°), each the current one marked; **Turn Off Display** or **Turn On Display**; and on lys-wm, **Mirror to…** another lit display, **Stop Mirroring**, and **Make Primary**. A change that would leave no display showing the desktop is refused and says so, and nothing is sent. Every change applied shows **Keep Display Settings** with the seconds left and **Revert Display Settings**: unless it is kept within 15 seconds it reverts on its own, whether or not the panel is still open, so a bad mode cannot strand the screen. While one change waits, another action shows that one's countdown instead. A display unplugged, or turned off, since it was listed says so instead of acting. The displays are read once as the panel opens, never as you type.

## Content search

The File contents source finds the files under the folders `launcher.search.content-roots` names by their text: text files (Markdown and source among them), PDFs, and the office documents and e-books [Quick Look](#preview-pane) reads. Nothing is read until a folder is named there (the [Launcher modes](/settings/) page's **Folders Searched by Their Text**), because indexing reads every file; each of `file-roots` is off by default, and naming it or a folder inside it opts that folder in. Each must be one of `file-roots`, or inside one, so the [file index](#file-index)'s inotify watches follow it: a file created, rewritten or deleted is read again or forgotten. Hidden folders, the names a `.hidden` file lists and `file-exclude` are never read. Documents are read by the same confined `lys-docthumb` process Quick Look reads them through, never by the shell itself and never by another program.

The Screenshot text source finds the screenshots in the [screenshot](/shell/config/modules/screenshot) folder by the text OCR reads in them, each read once and again only once it changes; it reads Latin script in the fonts the desktop has. OCR runs while `screenshot-text` is among the sources in [`launcher.search.providers`](/shell/config/types#launcher-search-provider).

Both read in the background, on a thread at the lowest CPU and I/O priority, at most 1 MiB of text of a file and 256 MiB in all, into `$XDG_CACHE_HOME/lys-shell/content-index.db`, an SQLite FTS5 index; a file over 64 MiB, encrypted or damaged is skipped until it changes. A search asks the index from three typed letters, every word typed matched as the start of a word; the pane shows up to twelve lines that matched, the matches marked. A row acts as a file row does, and a file gone since it was found says so.

## Power and battery

The Power source lists lys-power's power profiles, **Power Profile: Saver**, **Balanced** and **Performance**, as far as lys-power offers them, the active one marked **Current**; choosing one switches to it. While lys-power manages the battery's charge, **Charge to Full Once** charges to 100% until the next unplug, for a trip, unless the battery already charges to full, and **Charge Limit 80%** to **100%** choose the charge it holds at, the current limit marked. Without lys-power the source offers nothing, and a profile or limit lys-power no longer offers by the time it is chosen says so instead of acting.

The Battery source's **Battery** row, found by `bat`, `battery` or `charge`, says the charge and the battery's state; the pane lists its charge, the time to full or empty, its health with the charge cycles, and the apps using the most energy, named as the [battery dropdown](/shell/config/modules/battery) names them. **Copy Battery Details** copies them all. **Sleep Report** shows the last sleep lys-power reported on, when it woke, how deeply it slept, what kept it from deep sleep and what woke it, in the pane; **Copy Report** copies it. A machine without a battery has no Battery row, and none before the first sleep report.

Both read lys-power and the battery once as the panel opens, never as you type.

## Network, Bluetooth, notifications and the tray

The Wi-Fi source lists the networks the bar's [`network`](/shell/config/modules/network) module sees, each once at its strongest access point, with its security and signal; the connected one is marked **Connected**, a saved one **Saved**. `Enter` joins a network: a saved or open one at once, a new secured one after asking its password in the launcher, typed masked and handed to NetworkManager, never logged. A password NetworkManager refuses asks again, saying so. An enterprise network is signed in to from the network menu, which the launcher says. The actions panel (`Ctrl+K`) offers **Disconnect** on the connected network and **Forget** on a saved one, which asks for a second Enter. A saved network whose profile asks for secrets again shows the network module's own prompt.

The VPN source lists NetworkManager's VPN profiles with their state, as the network menu names them; `Enter` connects a profile, or disconnects it while it is up or connecting. **Copy IP Address** copies the connected links' local addresses, wired first; its actions panel offers **Copy Local Address** and **Copy Public Address**. The public address is looked up only when that action is chosen, with one request to `https://api.ipify.org` that gives up after five seconds, never while typing.

The Bluetooth source lists the paired and connected devices the [`bluetooth`](/shell/config/modules/bluetooth) dropdown lists, with their kind and battery. `Enter` connects or disconnects one; the actions panel offers **Trust** or **Stop Trusting**, and **Forget**, which asks for a second Enter.

The Notifications source searches the notification history by app, summary and body, newer ones ranked first. `Enter` runs a notification's default action, as clicking it in the [notification dropdown](/shell/config/modules/notifications) does, and dismisses it; a new-mail notification opens the message. The actions panel offers **Open**, **Copy Text**, the notification's own actions and **Dismiss** (`Ctrl+Backspace`). An app that has closed since it sent the notification can no longer answer, and the launcher says so instead of acting. **Clear All Notifications** asks for a second Enter.

The Tray source lists each [tray](/shell/config/modules/systray) item's menu entries by their path, `App › Submenu › Entry`, leaving out hidden, disabled and separator entries. `Enter` chooses an entry as clicking it in the menu does; a checkbox or radio entry shows **On** or **Off** and toggles in place, the panel staying open while the app updates its menu. Each tray item is a row too, whose actions panel offers **Activate** and **Secondary Activate**. An item or entry gone since it was listed says so instead of acting.

Each source reads its service once as the panel opens, and the tray's menus again only when an app says its menu changed; typing reads nothing. A service that is not running offers no rows and no error.

## Drives, trash and projects

The Drives source lists the filesystems on removable drives that UDisks2 sees and the phones and cameras plugged in over USB (MTP), mounted or not, with their size and where they are mounted. `Enter` opens one in Files, mounting it first; the actions panel offers **Mount** or **Unmount**, and **Eject**, which unmounts it and powers the drive off so it can be unplugged. A drive that cannot be unmounted because a program holds files on it says which programs, by the command names of the processes whose working directory or open files are on it. A phone's MTP session is held by the shell, shared with lys-files; a locked phone says to unlock it and allow access. A locked encrypted drive is unlocked from Files.

The Trash source offers **Open in Files** to show the trash in lys-files, and **Empty Trash** while the trash, in the home folder and on every mounted drive, holds anything, with how many items; it asks for a second Enter, and says so when the trash was emptied meanwhile.

The Projects source lists the folders of the [file index](#file-index) that hold a git repository (a `.git` folder, or the `.git` file of a worktree or submodule), each under the folder it is in. `Enter` opens a terminal in the project; the actions panel offers **Open in Editor**, which runs `$VISUAL`, else `$EDITOR`, on the project in the terminal and says so when neither is set, **Open in Files** and **Copy Path**. The projects are found again only once the index changes.

On a file row, **Reveal in Files** shows the file selected in its folder in the file manager, through `org.freedesktop.FileManager1`'s `ShowItems`, and **Open With…** lists the apps that open the file's type, its default first, to open it in one.

Each source reads its service once as the panel opens, never as you type; a service that is not running offers no rows and no error. A drive, project or file gone since it was listed says so instead of acting.

## Calendar

The Calendar source reads the vdir calendars of [`modules.clock.calendars`](/shell/config/modules/clock), as the clock's dropdown does: the same recurrences, exceptions and time zones, compared as instants and shown in the local zone. It lists the events from today through the next week that have not ended, each with its time, title, calendar (the vdir's `displayname`, else the folder's name) and location, found from two typed letters by title, location, calendar or attendee. **Agenda** lists them all in a level of their own, and its pane shows them one after another.

An event's pane shows when it is, its calendar, location, call and attendees, and its description. Its actions:

- **Join on Google Meet** (or Microsoft Teams, Zoom, Jitsi Meet) opens the first call link found in the location, the event's URL or the description: `meet.google.com/…`, `teams.microsoft.com/l/meetup-join/…`, `teams.microsoft.com/meet/…`, `teams.live.com/meet/…`, `*.zoom.us/j/…` (`/my/`, `/w/`, and `zoomgov.com`) and `meet.jit.si/…`.
- **Copy Link** copies that link.
- **Open in Calendar App** opens the event's `.ics` file in the default app for calendars.
- **Email Attendees** opens a new message to the attendees reached by mail in lys-mail-client, when [lys-mail](/mail/) runs.

From 15 minutes before a call starts until 5 minutes after, it is suggested above what you use most while the field is empty. An event deleted from its calendar since it was listed says so instead of acting.

## Recent captures

The Recent Captures source lists the twenty newest screenshots and recordings, newest first: the screenshots are the files of the [screenshot](/shell/config/modules/screenshot) directory that end as its `filename-format` does, the recordings those the [recorder](/shell/config/modules/recorder) saved (`lys-shell-*.mkv` or `.mp4`, instant replays included) in its output directory. No other folder is read. Each shows its thumbnail, and its preview in the pane and in Quick Look. Its actions: **Open**, **Copy** (a screenshot as a picture and as a file, a recording as a file), **Reveal in Files**, **Send by Mail** when lys-mail runs, and **Move to Trash** (`Ctrl+Backspace`), which asks for a second Enter. The list is read again only once a directory changes; a capture gone since it was listed says so.

## User services

The User Services source lists the session's systemd user services (`*.service` units the user manager has loaded) from two typed letters: a failed one first and marked, one [lys-power](/power/) paused on battery marked too. On a running service the actions are **Restart** and **Stop**, on a stopped one **Start** and **Restart**, on a failed one **Restart** first; **Show Log** follows the unit's journal (`journalctl --user --unit=… --follow`) in the terminal. A service the manager no longer knows says so.

## Weather, world clock and system

`weather` asks the [weather](/shell/config/modules/weather) module's provider for its location (the module's own reading when it has one), and `weather berlin` for the place Open-Meteo's geocoder ranks first for the name. Nothing is asked while you type: the provider is asked once the query has rested for a moment, or at once on `Enter`. The pane shows how it feels, the humidity, wind and UV index, and today's and the next three days' highs and lows, in the module's units. A place no one knows says so.

`time` shows the time now in each zone the [world clock](/shell/config/modules/world-clock)'s format names, the day too where it is another, beside the calculator's `time in tokyo`.

`system`, `cpu`, `memory`, `disk` or `uptime` answers with the machine's load: the pane shows the CPU's use over a quarter of a second, memory and the home folder's disk used, how long the machine has run and the three processes using the most memory, read only once the row is selected. **Kill Process…** lists your processes, largest first, to end one.

## Clipboard history

The shell keeps what you copy in memory, up to [`clipboard.history-mib`](/shell/config/clipboard). A selection marked secret by a password manager is never kept.

An app usually offers a copy in several types; the history keeps one of them, the files before an image before the text, and that is the type an entry is put back in. Formatted text comes back as plain text, which every app that takes text can paste.

Scripts reach the history with `lysctl clipboard`: `list` shows the entries, each with a one-line preview, `get` prints one whole, `restore` puts one back.

The clipboard outlives the app you copied from: when that app quits, the shell takes the clipboard over with the copy it kept, so it still pastes. A secret selection, and anything else the history did not keep, is gone with its app.

`Enter` on an entry puts it back on the clipboard and pastes it into the window that was focused before the launcher opened, text, images and files alike. The paste is `Shift+Insert`, which toolkits and terminals both take, so the entry goes on the primary selection as well. `Ctrl+Enter` (`Shift+Enter` in `-show clipboard`) only puts it back. Dismissing the launcher pastes nothing.

- **Pin** an entry from the actions panel (`Ctrl+K`). Pinned entries are listed first and stored, byte for byte, in `$XDG_DATA_HOME/lys-shell/clipboard-pinned/` (readable only by you), within `clipboard.pinned-mib`. A pin over that budget is refused.
- **Forget** a row with `Ctrl+Backspace`; `Clear Unpinned` forgets the rest.
- `clipboard.persist: true` stores the whole history in `$XDG_DATA_HOME/lys-shell/clipboard-history/`; turning it off empties that folder. Stored entries load when first listed.

In `lysctl launcher -show clipboard`, `kb-custom-1` forgets the entry, `kb-custom-2` every unpinned one, `kb-custom-3` pins or unpins it.

## Emoji and characters

Person and hand emoji use `launcher.emoji.skin-tone`. The actions panel on such an emoji lists every tone; picking one makes it the default and saves it to the config.

`-show emoji` opens a grid of every emoji, filtered by name or keyword. `Enter` types the selected one into the previous window; `Ctrl+Enter` copies it.

`-show unicode` searches every named character, including combining and invisible ones (`zero width joiner`, `nbsp`). A query matches the start of words in a name or alias; `U+2192` finds a code point; a typed character finds its name. `Enter` types it; the actions copy the character, its code point or its HTML entity.

## Wallpaper picker

`-show wallpaper`, or the Choose Wallpaper row, opens a grid of the images in `wallpaper.picker-directories` (default: the cycling directory and the `Wallpapers` folder in your pictures directory), filtered as you type. The selected image is previewed on the picker's monitor, and with `styling.theme-provider: wallpaper` re-themes the shell. `Enter` keeps it for that monitor, `Ctrl+Enter` for every monitor, `Esc` restores the previous one. The choice is saved to the config. Thumbnails are shared freedesktop thumbnails in `$XDG_CACHE_HOME/thumbnails/large`.

## Files in combi

`-show combi` finds files by name beside the other modes' rows, from the [file index](#file-index). With an empty query it lists your recently used files; as you type, recent files come first, then the best name matches: the whole name, then its start, then the start of a word in it, then anywhere inside it; then the shorter name, then the shallower file. A query of one character looks only at recent files, and until it is four characters long file rows follow the other modes' rows instead of competing with them. Each row shows the file's name and, dimmed, its folder (`~` for your home), with a thumbnail where one can be made.

Type `!files` before a query to list files alone. `Enter` opens the file in its default app; `Shift+Enter` (the `accept-alt` action in `launcher.keybindings`) shows it selected in its folder in the file manager, lys-files on a lys desktop.

File rows are on by default. Set `launcher.combi.files: false` to leave them out, even when `launcher.combi.modes` names `files`:

```yaml
launcher:
  combi:
    files: false
```

## File index

lys-shell keeps one index of file names for the search panel's files and projects and combi's file search, opened the first time either asks for files and kept for the shell's lifetime. It is walked once, breadth first from each root (default: home), at most 50,000 entries and 8 levels, on one filesystem, skipping hidden names, the names a folder's `.hidden` file lists and `node_modules`, `vendor`, `target`, `build`, `dist`, `venv`, `__pycache__` and `result`; after that it follows every indexed folder through inotify, so a file created, renamed or deleted shows in the next search without a walk. Recent files from `recently-used.xbel` rank higher. Set `launcher.search.file-roots` when the home directory is too large to index fully, and `launcher.search.file-exclude` for more folder names to skip.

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
| `@lys.argument NAME [KIND] [optional]` | A command's argument, passed as the next argv element. `KIND` is `text` (default), `password`, `dropdown`, `file`, `date`, `checkbox` or `selection` ([the selection](#the-selection)) |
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

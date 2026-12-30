---
title: What the launcher searches
outline: [2, 3]
---

# What the launcher searches

Every source of the [launcher](/shell/guide/launcher), what to type for it, and its name in the config. Two letters are enough for most; the ones that need three say so. **Search Sources** in Settings turns them on and off.

To turn sources off in the config, list the ones you want in [`launcher.search.providers`](/shell/config/types#launcher-search-provider):

```yaml
launcher:
  search:
    providers: [apps, windows, files, calculator, system, settings, web]
```

The order counts: `Ctrl+1` … `Ctrl+9` and `/` go by it.

## Apps and windows

| Source | Type | You get |
| --- | --- | --- |
| `apps` | A name | Apps, with their own actions under `Ctrl+K` |
| `focused-app` | Nothing, or two letters | [What the app in front offers](/shell/guide/launcher#what-it-suggests-before-you-type) |
| `windows` | A title or an app | [Open windows](/shell/guide/launcher-desktop#windows-and-workspaces), minimized ones too |
| `window-positions` | `left half`, `center`, `save layout` | [Places for the focused window](/shell/guide/launcher-desktop#window-positions), on lys-wm |
| `workspaces` | `ws 3`, or a name | [Workspaces](/shell/guide/launcher-desktop#windows-and-workspaces) |
| `compositor` | `overview`, `zoom` | lys-wm's **Overview**, **Overview of All Workspaces**, **Overview of This App**, **Zoom In**, **Zoom Out** and **Reset Zoom** |
| `keybindings` | A key or an action | [The compositor's binds](/shell/guide/launcher-desktop#keybindings) |
| `tray` | An app or an entry of its menu | [Tray menus](/shell/guide/launcher-desktop#use-a-tray-menu) |

## Files and people

| Source | Type | You get |
| --- | --- | --- |
| `files` | A name, or a path from `/` or `~` | [Recent files and files by name](/shell/guide/launcher-files#find-a-file-by-name) |
| `file-contents` | Three letters | [Files by the text in them](/shell/guide/launcher-files#content-search), in the folders you name |
| `screenshot-text` | Three letters, or `/shots invoice` | [Screenshots by the text in them](/shell/guide/launcher-files#content-search) |
| `captures` | `screenshot`, `recording` | [The newest screenshots and recordings](/shell/guide/launcher-files#recent-captures) |
| `projects` | A name | [Git repositories](/shell/guide/launcher-files#open-a-project) |
| `drives` | A name | [Removable drives and phones](/shell/guide/launcher-files#open-or-eject-a-drive) |
| `trash` | `trash` | [The trash](/shell/guide/launcher-files#empty-the-trash) |
| `notes` | `note …`, or words in a note | [Notes](/shell/guide/launcher-files#notes) |
| `contacts` | A name, address or number | [People](/shell/guide/launcher-files#contacts) |
| `mail` | Three letters, `Unread Mail`, `Compose Mail`, or an address | [Mail](/shell/guide/launcher-files#mail) |
| `todos` | `todo …`, or words of a todo | [Your todos](/shell/guide/launcher-files#todos) |
| `agents` | `agent …`, or words of a session or its project | [Sessions of your agents](/shell/guide/launcher-files#agents) |
| `calendar` | `event …`, words of an event, or `Agenda` | [The coming week](/shell/guide/launcher-files#calendar) |

## The clipboard and the web

| Source | Type | You get |
| --- | --- | --- |
| `clipboard` | Three letters, or `Clipboard History` | [What you copied](/shell/guide/launcher-files#clipboard-history) |
| `clipboard-actions` | Nothing, or two letters | [What to do with the newest copy](/shell/guide/launcher#what-it-suggests-before-you-type) |
| `selection` | Opened with `-show selection` | [What to do with the selected text](/shell/guide/launcher-ai#the-selection) |
| `links` | A name or keyword | [Quick links](/shell/guide/launcher#add-quick-links) and [snippets](/shell/guide/launcher-answers#snippets) |
| `browser-bookmarks` | A name, or `Browser Bookmarks` | Bookmarks of the Firefox and Chromium families |
| `browser-history` | Three letters, or `Most Visited Sites` | Pages from their history |
| `browser-tabs` | A title or address | [Open tabs](/shell/guide/launcher-answers#browser-tabs) |
| `web` | Anything | [The fallbacks](/shell/guide/launcher#search-the-web-or-something-else) at the end of the list |

## Answers and text

| Source | Type | You get |
| --- | --- | --- |
| `calculator` | `6*7`, `5 km to mi`, `100 usd in eur` | [An answer](/shell/guide/launcher-answers#calculate-and-convert) |
| `calculator-history` | `Calculator History` | [Earlier answers](/shell/guide/launcher-answers#copying-answers-and-calculator-history) |
| `weather` | `weather`, `weather berlin` | [The weather](/shell/guide/launcher-desktop#weather-world-clock-and-system) |
| `world-clock` | `time` | [The time in your zones](/shell/guide/launcher-desktop#weather-world-clock-and-system) |
| `encoding` | `base64 …`, `url …`, `hex …`, `jwt …` | [Encoded and decoded](/shell/guide/launcher-answers#developer-and-text-tools) |
| `hashes` | `sha256 …`, `sha512 …`, `sha1 …`, `md5 …` | The hash. A file has **Copy SHA-256** and **Copy MD5** under `Ctrl+K` |
| `generators` | `uuid`, `password`, `password 32` | A fresh one |
| `timestamps` | `1767225600`, `unix`, or a date with a time | [The other forms](/shell/guide/launcher-answers#developer-and-text-tools) |
| `colors` | `#ff8800`, `rgb(255, 136, 0)` | [The other forms](/shell/guide/launcher-answers#developer-and-text-tools), and the contrast |
| `text-transforms` | `upper …`, `snake …`, `json …` | [The text changed](/shell/guide/launcher-answers#developer-and-text-tools) |
| `spelling` | `spell speling` | [Corrections](/shell/guide/launcher-answers#spelling-definitions-and-translation) |
| `dictionary` | `define serendipity` | [Definitions](/shell/guide/launcher-answers#spelling-definitions-and-translation) |
| `translate` | `tr de hello` | [A translation](/shell/guide/launcher-answers#spelling-definitions-and-translation), once a server is set |
| `emoji` | A name, or `Emoji Picker` | [Emoji](/shell/guide/launcher-answers#emoji-and-characters) |
| `characters` | Three letters, or `Unicode Characters` | [Any named character](/shell/guide/launcher-answers#emoji-and-characters) |

## Passwords

| Source | Type | You get |
| --- | --- | --- |
| `passwords` | A name | [Logins of the keyring](/shell/guide/launcher-answers#passwords-and-the-vault) |
| `vault` | `Bitwarden Vault` | The [Bitwarden](/shell/config/modules/bitwarden) vault, after the master password when it is locked |
| `verification-codes` | A name | [Codes from the vault](/shell/guide/launcher-answers#passwords-and-the-vault) |
| `password-generator` | `password`, `passphrase` | A fresh one from the Bitwarden presets |
| `bitwarden-send` | `send` | **Send Text with Bitwarden** |

## The desktop

| Source | Type | You get |
| --- | --- | --- |
| `system` | `lock`, `sleep`, `restart` | **Lock Screen**, **Switch User**, **Sleep**, **Log Out**, **Restart**, **Shut Down**, through the [`power`](/shell/config/modules/power) commands. What ends the session asks for a second `Enter` |
| `system-info` | `system`, `cpu`, `memory`, `disk`, `uptime` | [The machine's load](/shell/guide/launcher-desktop#weather-world-clock-and-system) |
| `settings` | A page of [Settings](/settings/) | That page |
| `quick-toggles` | `wi-fi`, `bluetooth`, `airplane`, `dnd 1h`, `Choose Wallpaper` | Switches, and [do not disturb for a time](/shell/guide/launcher-desktop#audio-keyboard-and-staying-awake) |
| `audio` | `vol`, `vol 40`, a microphone, an app that plays | [Sound](/shell/guide/launcher-desktop#audio-keyboard-and-staying-awake) |
| `keyboard-layouts` | A layout | [Switch to it](/shell/guide/launcher-desktop#audio-keyboard-and-staying-awake) |
| `caffeinate` | `awake`, `for 30m`, `until 17:00` | [Keep the screen awake](/shell/guide/launcher-desktop#audio-keyboard-and-staying-awake) |
| `brightness` | `bright`, `bright 60`, `keyboard` | [Brightness](/shell/guide/launcher-desktop#brightness-night-light-and-appearance) |
| `night-light` | `night`, `night 4000k` | [Night light](/shell/guide/launcher-desktop#brightness-night-light-and-appearance) |
| `displays` | A monitor | [Scale, rotate, turn off, mirror](/shell/guide/launcher-desktop#displays) |
| `appearance` | `light`, `dark`, a theme, `accent` | [Themes and accents](/shell/guide/launcher-desktop#brightness-night-light-and-appearance) |
| `media` | `play`, `next` | Play, pause and skip on the active player |
| `capture` | `screenshot`, `record`, `color` | Screenshots, recording, **Record with Microphone**, **Record with Webcam**, **Save Instant Replay** while the [instant replay](/shell/config/modules/recorder) is on, and the color picker. They start once the launcher has closed |
| `power` | `power`, `charge` | [Power profiles and the charge limit](/shell/guide/launcher-desktop#power-and-battery) |
| `battery` | `battery`, `sleep report` | [The battery](/shell/guide/launcher-desktop#power-and-battery) |
| `wifi`, `vpn`, `bluetooth` | A network, a profile, a device | [Connect or disconnect](/shell/guide/launcher-desktop#network-bluetooth-notifications-and-the-tray) |
| `ip-address` | `ip` | **Copy IP Address** |
| `notifications` | Words of one | [Earlier notifications](/shell/guide/launcher-desktop#search-your-notifications) |
| `timers` | `timer 10m tea`, `stopwatch`, `remind 17:00 call` | [Timers and reminders](/shell/guide/launcher-desktop#timers-and-reminders) |
| `focus` | `focus 45m` | [A Focus session](/shell/guide/launcher-desktop#focus) |
| `processes` | `Kill Process` | Your processes, largest first. Ending one asks for a second `Enter`. The compositor and the shell are not listed |
| `user-services` | A service | [systemd user services](/shell/guide/launcher-desktop#user-services) |

## AI and your own commands

| Source | Type | You get |
| --- | --- | --- |
| `ai` | `New Chat`, or words of a chat | [Chats](/shell/guide/launcher-ai) |
| `ai-commands` | A name or keyword | [Saved prompts](/shell/guide/launcher-ai#save-prompts-you-use-often) |
| `scripts` | A title | [Your scripts](/shell/guide/launcher-scripts#script-commands) |
| `shell` | `>command` | The command, run. `Ctrl+K` can run it in a terminal |

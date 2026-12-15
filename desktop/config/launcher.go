package config

import "slices"

// LauncherWidthBaseRem is the rem the width multiplier scales (720px).
const LauncherWidthBaseRem = 45

// LauncherConfig is part of the launcher configuration.
//
// Application launcher / dmenu (rofi replacement).
type LauncherConfig struct {
	// Surface position on screen.
	Location LauncherLocation `cfg:"location"`
	// Surface width: a multiplier of the default 720px (`1.0` = default)
	// or absolute pixels (e.g. `"800px"`).
	Width Size `cfg:"width"`
	// Visible result lines.
	Lines uint32 `cfg:"lines"`
	// Output connector to show on ("" = focused output).
	Monitor string `cfg:"monitor,type=Monitor"`
	// Modes enabled by default (order = tab/kb-mode-next order). Script
	// modes are referenced by their `[launcher.scripts]` key.
	Modes []string `cfg:"modes"`
	// Wrap selection at list edges.
	Cycle bool `cfg:"cycle"`
	// Matching method.
	Matching LauncherMatching `cfg:"matching"`
	// Split the query into independently matched words.
	Tokenize bool `cfg:"tokenize"`
	// Token prefix that negates a token.
	NegateChar string `cfg:"negate-char"`
	// Strip accents/normalize Unicode while matching.
	NormalizeMatch bool `cfg:"normalize-match"`
	// Rank results by match quality (off = keep list order, rofi default).
	Sort bool `cfg:"sort"`
	// Ranking method when `sort` is on.
	SortingMethod LauncherSorting `cfg:"sorting-method"`
	// Case handling.
	Case LauncherCase `cfg:"case"`
	// Terminal emulator for terminal apps ("" = autodetect).
	Terminal string `cfg:"terminal,type=Program"`
	// Show row icons.
	ShowIcons bool `cfg:"show-icons"`
	// Icon theme override ("" = system theme).
	IconTheme string `cfg:"icon-theme,type=IconTheme"`
	// Show mode tabs at the bottom of the surface.
	SidebarMode bool `cfg:"sidebar-mode"`
	// Accept automatically when exactly one result remains.
	AutoSelect bool `cfg:"auto-select"`
	// Select the row under the mouse cursor.
	HoverSelect bool `cfg:"hover-select"`
	// Keep the list height fixed at `lines` rows.
	FixedNumLines bool `cfg:"fixed-num-lines"`
	// Per-mode display-name overrides (rofi `display-{mode}`), e.g.
	// `drun: apps`.
	DisplayNames map[string]string `cfg:"display-names"`
	// Custom script modes: name → executable (rofi `name:script`).
	Scripts map[string]string `cfg:"scripts"`
	// Keybinding overrides: action (rofi `kb-` name without the prefix,
	// e.g. `accept`, `cancel`, `mode-next`, `custom-1`, or lys's own
	// `quick-look`, Shift+Space by default, which previews the selected
	// row) → comma-separated key list (e.g. `"Control+Tab,F3"`). Unset
	// actions keep rofi's defaults.
	Keybindings map[string]string `cfg:"keybindings"`
	// Mouse binding overrides: action (rofi's `me-`/`ml-` name, prefix
	// included, e.g. `me-accept-entry`, `ml-row-down`) → comma-separated
	// button list (e.g. `"MouseDPrimary"`, `"ScrollDown"`). Unset actions
	// keep their defaults.
	MouseBindings map[string]string `cfg:"mouse-bindings"`
	// Launcher font, as a Pango description (`"Inter 12"`). Empty keeps the
	// shell's font. rofi's `-font` overrides it per invocation.
	Font string `cfg:"font"`
	// Named looks selectable per invocation with `-style <name>`: name →
	// the CSS applied for that session, on top of `[styling]`.
	//
	// CSS rather than a second copy of the display keys: a preset exists to
	// say "this invocation looks different", and there is no list of the
	// ways someone might want that. `-style compact` then costs one config
	// entry instead of a schema change.
	Styles map[string]string `cfg:"styles"`
	// Launch history / frecency.
	History LauncherHistoryConfig `cfg:"history"`
	// drun (application) mode.
	Drun LauncherDrunConfig `cfg:"drun"`
	// run (command) mode.
	Run LauncherRunConfig `cfg:"run"`
	// window switcher mode.
	Window LauncherWindowConfig `cfg:"window"`
	// ssh mode.
	SSH LauncherSSHConfig `cfg:"ssh"`
	// file browser mode.
	Filebrowser LauncherFilebrowserConfig `cfg:"filebrowser"`
	// combi (combined modes) mode.
	Combi LauncherCombiConfig `cfg:"combi"`
	// The search panel, `lys-shell launcher` with no arguments.
	Search LauncherSearchConfig `cfg:"search"`
	// Emoji in the search panel, the emoji grid and the emoji mode.
	Emoji LauncherEmojiConfig `cfg:"emoji"`
}

// LauncherBuiltinModes are the modes the launcher builds itself; any other
// mode name is a `scripts` key.
var LauncherBuiltinModes = []string{
	"drun", "run", "window", "windowcd", "ssh", "filebrowser", "recursivebrowser", "files",
	"keys", "calc", "clipboard", "emoji", "vault", "combi",
}

// LauncherEmojiConfig is a [launcher] schema type.
//
// How emoji are offered.
type LauncherEmojiConfig struct {
	// The skin tone of person and hand emoji. Picking a tone from an emoji's
	// actions makes it the new default.
	SkinTone LauncherSkinTone `cfg:"skin-tone"`
}

// LauncherSkinTone is a [launcher] schema type.
//
// A skin tone for person and hand emoji.
type LauncherSkinTone string

// LauncherSkinTone values.
const (
	// The default yellow.
	SkinToneNone LauncherSkinTone = "none"
	// Light skin tone.
	SkinToneLight LauncherSkinTone = "light"
	// Medium-light skin tone.
	SkinToneMediumLight LauncherSkinTone = "medium-light"
	// Medium skin tone.
	SkinToneMedium LauncherSkinTone = "medium"
	// Medium-dark skin tone.
	SkinToneMediumDark LauncherSkinTone = "medium-dark"
	// Dark skin tone.
	SkinToneDark LauncherSkinTone = "dark"
)

// LauncherHistoryConfig is part of the launcher configuration.
//
// Launch history / frecency settings.
type LauncherHistoryConfig struct {
	// Record launches and rank frequently used entries first.
	Enable bool `cfg:"enable"`
	// Maximum remembered entries per mode.
	MaxSize uint32 `cfg:"max-size"`
}

// LauncherDrunConfig is part of the launcher configuration.
//
// drun (application) mode settings.
type LauncherDrunConfig struct {
	// Only show apps within these categories (empty = all).
	Categories []string `cfg:"categories"`
	// Hide apps within these categories.
	ExcludeCategories []string `cfg:"exclude-categories"`
	// Desktop-entry fields fed to the matcher.
	MatchFields []LauncherDrunField `cfg:"match-fields"`
	// Row template; `[..]` renders only when its placeholders are non-empty.
	DisplayFormat string `cfg:"display-format"`
	// Expose desktop-file actions as extra rows.
	ShowActions bool `cfg:"show-actions"`
	// Command opening `Type=Link` entries ("" = the built-in opener).
	URLLauncher string `cfg:"url-launcher,type=Program"`
}

// LauncherRunConfig is part of the launcher configuration.
//
// run (command) mode settings.
type LauncherRunConfig struct {
	// Plain accept template (`{cmd}`).
	RunCommand string `cfg:"run-command,type=Command"`
	// Run-in-terminal template (`{terminal}`, `{cmd}`).
	ShellCommand string `cfg:"shell-command,type=Command"`
	// Extra command whose stdout lines add entries.
	ListCommand string `cfg:"list-command,type=Command"`
}

// LauncherWindowConfig is part of the launcher configuration.
//
// window switcher mode settings.
type LauncherWindowConfig struct {
	// Row template.
	Format string `cfg:"format"`
	// Window fields fed to the matcher.
	MatchFields []LauncherWindowField `cfg:"match-fields"`
	// Hide the currently focused window from the list.
	HideActive bool `cfg:"hide-active"`
	// Shift-delete closes the selected window.
	CloseOnDelete bool `cfg:"close-on-delete"`
}

// LauncherSSHConfig is part of the launcher configuration.
//
// ssh mode settings.
type LauncherSSHConfig struct {
	// SSH client binary.
	Client string `cfg:"client,type=Program"`
	// Connect template (`{terminal}`, `{ssh-client}`, `{host}`).
	Command string `cfg:"command,type=Command"`
	// Include hosts from `/etc/hosts`.
	ParseHosts bool `cfg:"parse-hosts"`
	// Include hosts from `~/.ssh/known_hosts`.
	ParseKnownHosts bool `cfg:"parse-known-hosts"`
}

// LauncherFilebrowserConfig is part of the launcher configuration.
//
// file browser mode settings.
type LauncherFilebrowserConfig struct {
	// Start directory ("" = home).
	Directory string `cfg:"directory,type=Directory"`
	// File ordering.
	SortingMethod LauncherFileSort `cfg:"sorting-method"`
	// List directories before files.
	DirectoriesFirst bool `cfg:"directories-first"`
	// Show hidden files.
	ShowHidden bool `cfg:"show-hidden"`
	// Command opening the picked file ("" = the built-in opener).
	Command string `cfg:"command,type=Command"`
}

// LauncherCombiConfig is part of the launcher configuration.
//
// combi mode settings.
type LauncherCombiConfig struct {
	// Modes merged into the combined list.
	Modes []string `cfg:"modes"`
	// Row template.
	DisplayFormat string `cfg:"display-format"`
	// Find files by name in the combined list (`!files` alone), from an
	// index of `search.file-roots` the shell keeps up to date, recently
	// used files first. Off leaves them out even when `modes` names
	// `files`.
	Files bool `cfg:"files"`
}

// LauncherSearchConfig is a [launcher] schema type.
//
// The search panel: one ranked list over apps, windows, files and more.
type LauncherSearchConfig struct {
	// What the list searches, and what it leaves out by omission.
	Providers []LauncherSearchProvider `cfg:"providers"`
	// Web search fallback: the engine's name, shown on the row.
	WebEngine string `cfg:"web-engine"`
	// Web search fallback: the URL, with `{query}` where the search goes.
	WebURL string `cfg:"web-url"`
	// What the list ends with to search elsewhere, in this order: every
	// one when nothing else matches or the query is long, else the first.
	Fallbacks []LauncherFallback `cfg:"fallbacks"`
	// Directories the file index walks (`~` allowed), for the search panel
	// and combi's file search. Empty indexes the home directory.
	FileRoots []string `cfg:"file-roots"`
	// Directory names the file index skips, on top of hidden ones, those a
	// folder's `.hidden` file lists and the built-in list (`node_modules`,
	// `vendor`, `target`, ...).
	FileExclude []string `cfg:"file-exclude"`
	// Directories, each one of `file-roots` or inside one (`~` allowed),
	// whose text files, Markdown, PDFs and office documents are also
	// found by their text (`file-contents`). Reading them reads every
	// file, so none is read unless named here.
	ContentRoots []string `cfg:"content-roots"`
	// Directory of script commands. Empty uses `launcher/commands` in the
	// config directory.
	CommandsDir string `cfg:"commands-dir,type=Directory"`
	// Fetch the European Central Bank's daily reference rates (at most once a day, cached) for currency answers such as `100 usd in eur`.
	CurrencyRates bool `cfg:"currency-rates"`
	// Show the side pane for files, snippets, windows and clipboard entries, in the search panel and the window and clipboard modes.
	Previews bool `cfg:"previews"`
	// Links to open by name or keyword.
	Quicklinks []LauncherQuicklink `cfg:"quicklinks"`
	// Text to paste or copy by name, keyword or folder, its placeholders
	// filled as it is used.
	Snippets []LauncherSnippet `cfg:"snippets"`
	// The installed Hunspell dictionaries `spell` checks against, by
	// name (`en_US`). Empty takes those of the session's languages.
	SpellingLanguages []string `cfg:"spelling-languages"`
	// The translation server `tr de hello` asks, on Enter only.
	Translate LauncherTranslateConfig `cfg:"translate"`
	// AI providers, saved AI commands and tool calling.
	AI LauncherAIConfig `cfg:"ai,noi18n"`
	// What a Focus session blocks and lets through, one profile per kind
	// of work (`focus 45m deep work`); a session without a profile named
	// takes the first.
	FocusProfiles []LauncherFocusProfile `cfg:"focus-profiles"`
	// The address book the Contacts source searches and new-mail
	// notifications name senders from.
	Contacts LauncherContactsConfig `cfg:"contacts"`
	// Words that put a row first when typed exactly, each set from the
	// row's actions panel (**Set Alias…**).
	Aliases []LauncherAlias `cfg:"aliases"`
	// Rows listed first, in this order, before anything is typed, each
	// pinned from the row's actions panel (**Add to Favourites**), as
	// `<source>/<row>`.
	Favourites []string `cfg:"favourites"`
	// Rows a key runs from anywhere, without the panel open, each added
	// from the row's actions panel (**Set Hotkey…**) and its key recorded
	// in Settings, which binds it in lys-wm as
	// `global dev.stubbe.lys.shell:<source>/<row>`.
	Hotkeys []LauncherHotkey `cfg:"hotkeys"`
}

// LauncherHotkey is a [launcher] schema type.
//
// A row of the search panel a key runs.
type LauncherHotkey struct {
	// The row it runs, as `<source>/<row>`.
	Row string `cfg:"row"`
	// The row's title when the hotkey was set, as Settings lists it.
	Title string `cfg:"title"`
}

// LauncherAlias is a [launcher] schema type.
//
// A word that puts a row of the search panel first.
type LauncherAlias struct {
	// What is typed.
	Alias string `cfg:"alias"`
	// The row it puts first, as `<source>/<row>`.
	Row string `cfg:"row"`
}

// LauncherContactsConfig is a [launcher] schema type.
//
// The address book: the vCard files of a folder and a CardDAV address
// book, both read-only.
type LauncherContactsConfig struct {
	// Folder of vCard files, read with the folders under it, as vdirsyncer
	// keeps an address book (`~` allowed). Empty reads no folder.
	Folder string `cfg:"folder,type=Directory"`
	// CardDAV address book URL: `https://`, or `http://` for a server on
	// this machine. Empty reads no address book on the network.
	CarddavURL string `cfg:"carddav-url"`
	// User name the CardDAV server signs in with. Its password is kept in
	// the Secret Service, set from Settings. Empty signs in as nobody.
	CarddavUsername string `cfg:"carddav-username"`
}

// LauncherTranslateConfig is a [launcher] schema type.
//
// The LibreTranslate server the search panel translates through. Nothing
// is sent until a translation is asked for with Enter.
type LauncherTranslateConfig struct {
	// The server's address: `https://`, or `http://` for a server on this
	// machine. Empty leaves translation off.
	URL string `cfg:"url"`
	// The server's API key, empty for a server that asks for none.
	// Supports `$VAR_NAME` syntax to reference environment variables from
	// `.*.env` files in the config directory.
	APIKey string `cfg:"api-key,type=Secret"`
}

// LauncherAIConfig is a [launcher] schema type.
//
// AI providers, saved AI commands and tool calling. Nothing is sent until a
// provider is configured and the user asks.
type LauncherAIConfig struct {
	// Provider asked by default; empty asks the first configured provider.
	Provider string `cfg:"provider"`
	// Providers the launcher can ask, each a name and a kind.
	Providers []LauncherAIProvider `cfg:"providers"`
	// Saved AI commands, each a prompt with placeholders.
	Commands []LauncherAICommand `cfg:"commands"`
	// Timeout in seconds for each AI request; zero uses 60.
	TimeoutSeconds uint32 `cfg:"timeout-seconds"`
}

// LauncherAIProvider is a [launcher] schema type.
//
// One AI provider to ask: Anthropic (`anthropic`), an OpenAI-compatible
// endpoint (`openai`) or local Ollama (`ollama`).
type LauncherAIProvider struct {
	// Name shown and chosen in `launcher.search.ai.provider`.
	Name string `cfg:"name"`
	// Kind: `anthropic`, `openai` or `ollama`.
	Kind string `cfg:"kind"`
	// Base URL of the endpoint; empty uses the kind's default.
	URL string `cfg:"url"`
	// Model name sent in each request.
	Model string `cfg:"model"`
	// Timeout in seconds for requests to this provider; zero uses the shared timeout.
	TimeoutSeconds uint32 `cfg:"timeout-seconds"`
}

// LauncherAICommand is a [launcher] schema type.
//
// A saved AI prompt. `{selection}`, `{clipboard}` and `{argument}` (or
// `{argument:name}`) are filled when it runs.
type LauncherAICommand struct {
	// Name shown and searched.
	Name string `cfg:"name"`
	// Prompt sent to the provider.
	Prompt string `cfg:"prompt"`
	// Extra word it is found by.
	Keyword string `cfg:"keyword"`
}

// LauncherQuicklink is a [launcher] schema type.
//
// A link in the search panel.
type LauncherQuicklink struct {
	// Name shown and searched.
	Name string `cfg:"name"`
	// URL to open, with `{query}` where a query goes if it takes one.
	URL string `cfg:"url"`
	// Word that leads a query for this link: `gh` makes `gh rust` search it.
	Keyword string `cfg:"keyword"`
	// Icon name or file (empty is a link icon).
	Icon string `cfg:"icon"`
}

// LauncherFocusProfile is a [launcher] schema type.
//
// What a Focus session blocks: the apps whose windows it hides and whose
// launches it refuses, and the notifications it still shows.
type LauncherFocusProfile struct {
	// Name shown and typed after the length: `focus 45m deep work`.
	Name string `cfg:"name"`
	// Apps blocked, by app id or desktop id (`slack`, `org.telegram.desktop`); `*` matches any run of characters.
	BlockApps []string `cfg:"block-apps"`
	// Apps whose notifications still pop up, by app name or desktop id; `*` matches any run of characters.
	AllowApps []string `cfg:"allow-apps"`
	// People whose messages still pop up, matched against a notification's summary, where chat apps name the sender; `*` matches any run of characters.
	AllowPeople []string `cfg:"allow-people"`
}

// LauncherSnippet is a [launcher] schema type.
//
// A piece of text in the search panel. Its text may hold placeholders,
// filled as it is pasted or copied: `{clipboard}`, `{date}`, `{time}`,
// `{date:%Y-%m-%d}` (strftime, local zone) with an offset such as
// `{date +3d}`, `{uuid}`, `{cursor}` where the caret is left, and
// `{argument:name}`, asked for in turn.
type LauncherSnippet struct {
	// Name shown and searched.
	Name string `cfg:"name"`
	// The text Enter pastes into the window the panel leaves focused.
	Text string `cfg:"text"`
	// Extra word it is found by.
	Keyword string `cfg:"keyword"`
	// The folder it is filed under, shown beside it and searched.
	Folder string `cfg:"folder"`
}

// LauncherSearchProvider is a [launcher] schema type.
//
// A source of rows in the search panel.
type LauncherSearchProvider string

// LauncherSearchProvider values.
const (
	// Desktop entries, with their actions.
	SearchApps LauncherSearchProvider = "apps"
	// Open windows to jump to, move, float, fullscreen, minimize and restore.
	SearchWindows LauncherSearchProvider = "windows"
	// Put the focused window on a half, quarter or third, center it, almost or fully maximize it, or move it to the next display; on lys-wm, a tiled window moves in its layout, and Save Layout and Restore Layout keep and bring back the workspaces with their apps.
	SearchWindowPositions LauncherSearchProvider = "window-positions"
	// What the app in front when the panel opened offers, before anything is typed: its desktop actions, its tray menu and its window's actions, those picked with it in front first.
	SearchFocusedApp LauncherSearchProvider = "focused-app"
	// Workspaces to switch to: `ws 3`, or a workspace's name; empty ones only when named.
	SearchWorkspaces LauncherSearchProvider = "workspaces"
	// The compositor's keybindings, found by chord or action: Enter runs the action.
	SearchKeybindings LauncherSearchProvider = "keybindings"
	// lys-wm's overview and zoom.
	SearchCompositor LauncherSearchProvider = "compositor"
	// Recent files and the file index.
	SearchFiles LauncherSearchProvider = "files"
	// From three typed letters, the files under `content-roots` whose text holds every word typed, the lines that matched in the preview.
	SearchFileContents LauncherSearchProvider = "file-contents"
	// From three typed letters, the screenshots whose text, read once by OCR in the background, holds every word typed.
	SearchScreenshotText LauncherSearchProvider = "screenshot-text"
	// People of the address book and those lys-mail knows: write to them, copy their addresses and phone numbers, show their mail.
	SearchContacts LauncherSearchProvider = "contacts"
	// Messages lys-mail holds, its unread mail, and writing mail in lys-mail-client.
	SearchMail LauncherSearchProvider = "mail"
	// The calendars of `modules.clock.calendars`: an Agenda of the coming days and their events by title, location and attendees, to join their calls, copy their links, open them in the calendar app or write to their attendees. A call about to start is suggested before anything is typed.
	SearchCalendar LauncherSearchProvider = "calendar"
	// Inline arithmetic, unit and currency conversion, times across time zones and date arithmetic.
	SearchCalculator LauncherSearchProvider = "calculator"
	// `weather` for the weather module's location, or `weather berlin`, from its provider, asked only on Enter or once the query rests.
	SearchWeather LauncherSearchProvider = "weather"
	// `time` shows the zones the world clock's format names.
	SearchWorldClock LauncherSearchProvider = "world-clock"
	// Lock, switch user, suspend, log out, reboot, shut down.
	SearchSystem LauncherSearchProvider = "system"
	// `system`, `cpu`, `memory`, `disk` or `uptime` shows the machine's load, with the processes using the most to end.
	SearchSystemInfo LauncherSearchProvider = "system-info"
	// Pages of lys-settings.
	SearchSettings LauncherSearchProvider = "settings"
	// The clipboard history.
	SearchClipboard LauncherSearchProvider = "clipboard"
	// The obvious action on the newest clipboard entry, before anything is typed: open a link, write to an address, call a number, open or reveal a path, convert a color, a date or a timestamp.
	SearchClipboardActions LauncherSearchProvider = "clipboard-actions"
	// The emoji table.
	SearchEmoji LauncherSearchProvider = "emoji"
	// Every character Unicode names: arrows, maths, currency signs, box drawing.
	SearchCharacters LauncherSearchProvider = "characters"
	// The Bitwarden vault.
	SearchVault LauncherSearchProvider = "vault"
	// Quick links and snippets, a snippet's placeholders filled as it is pasted or copied.
	SearchLinks LauncherSearchProvider = "links"
	// Bookmarks of the installed browsers (Firefox and Chromium families).
	SearchBookmarks LauncherSearchProvider = "browser-bookmarks"
	// The most visited pages in the installed browsers' history.
	SearchVisited LauncherSearchProvider = "browser-history"
	// Do not disturb, and `dnd 1h` or `dnd until 17:00` for a time; Wi-Fi, Bluetooth, Airplane Mode and the audio output.
	SearchToggles LauncherSearchProvider = "quick-toggles"
	// The microphone to use and its mute, `vol 40` and `vol` for the output volume, and each playing app's volume and mute.
	SearchAudio LauncherSearchProvider = "audio"
	// Each configured keyboard layout, to switch to.
	SearchKeyboardLayouts LauncherSearchProvider = "keyboard-layouts"
	// Keeping the screen awake through the idle-inhibit module's inhibitor: on, off, `for 30m` or `until 17:00`.
	SearchCaffeinate LauncherSearchProvider = "caffeinate"
	// `bright 60` and `bright` for the focused output's brightness, and the keyboard backlight's levels.
	SearchBrightness LauncherSearchProvider = "brightness"
	// The night light on or off, and `night 4000k` for its temperature.
	SearchNightLight LauncherSearchProvider = "night-light"
	// From two typed letters, each display with its mode and scale: Scale…, Rotate…, Turn Off or On, and on lys-wm Mirror to… and Make Primary; every change reverts on its own unless it is kept.
	SearchDisplays LauncherSearchProvider = "displays"
	// Light or dark appearance, and the theme presets and accent colors, written to the config as lys-settings writes them.
	SearchAppearance LauncherSearchProvider = "appearance"
	// lys-power's power profiles, Charge to Full Once and the charge limit.
	SearchPower LauncherSearchProvider = "power"
	// The battery's charge, time left, health and the apps using the most energy, and the last sleep's report.
	SearchBattery LauncherSearchProvider = "battery"
	// Visible and saved Wi-Fi networks to join, asking a new network's password in the panel; Disconnect and Forget.
	SearchWifi LauncherSearchProvider = "wifi"
	// NetworkManager's VPN profiles, each connected or disconnected by name.
	SearchVPN LauncherSearchProvider = "vpn"
	// Paired Bluetooth devices with their battery, connected or disconnected by name; Forget and Trust.
	SearchBluetooth LauncherSearchProvider = "bluetooth"
	// Copy IP Address: the local address, or the public one, fetched only when chosen.
	SearchIPAddress LauncherSearchProvider = "ip-address"
	// The notification history by app, summary and body, newest first: its actions, Copy Text, Dismiss and Clear All.
	SearchNotifications LauncherSearchProvider = "notifications"
	// Tray apps' menu entries, `App › Submenu › Entry`, and each tray item's Activate and Secondary Activate.
	SearchTray LauncherSearchProvider = "tray"
	// Removable drives and phones: Open in Files, Mount, Unmount and Eject, naming what holds a busy drive.
	SearchDrives LauncherSearchProvider = "drives"
	// Empty Trash, asking first, and Open Trash.
	SearchTrash LauncherSearchProvider = "trash"
	// Git projects under the file roots: open in the terminal or the editor, in Files, or copy the path.
	SearchProjects LauncherSearchProvider = "projects"
	// `base64`, `url` and `hex` encoded and decoded, and `jwt` shown unverified.
	SearchEncoding LauncherSearchProvider = "encoding"
	// `sha256` and `md5` of the typed text, and of a file from its actions.
	SearchHashes LauncherSearchProvider = "hashes"
	// `uuid` and `password` generated fresh and copied.
	SearchGenerators LauncherSearchProvider = "generators"
	// A Unix time or an ISO date, each shown as the other in UTC and the local zone.
	SearchTimestamps LauncherSearchProvider = "timestamps"
	// `#ff8800`, `rgb(…)` and `oklch(…)` converted, with a swatch and the contrast against the theme's background.
	SearchColors LauncherSearchProvider = "colors"
	// Case, JSON and line transforms of the query or the clipboard's newest text.
	SearchTextTransforms LauncherSearchProvider = "text-transforms"
	// `timer 10m tea`, `stopwatch`, `remind 17:00 call` and `remind tomorrow 9:00 call bank`, each ending in a notification, and the running ones to cancel; reminders outlive a restart.
	SearchTimers LauncherSearchProvider = "timers"
	// `spell speling` suggests corrections from the installed Hunspell dictionaries of `spelling-languages`: Enter copies one.
	SearchSpelling LauncherSearchProvider = "spelling"
	// `define word` shows the word's definitions from the installed dictd and StarDict dictionaries; nothing is fetched.
	SearchDictionary LauncherSearchProvider = "dictionary"
	// `tr de hello` translates through the `translate` server, the text sent only on Enter.
	SearchTranslate LauncherSearchProvider = "translate"
	// AI chats, searchable by their text, each opened to continue or deleted.
	SearchAI LauncherSearchProvider = "ai"
	// Saved AI commands, run on the selection or the clipboard and optionally given an argument.
	SearchAICommands LauncherSearchProvider = "ai-commands"
	// What `lys-shell launcher -show selection` offers for the primary selection: text, a link, an address, a path or files.
	SearchSelection LauncherSearchProvider = "selection"
	// Markdown notes: `note …` saves one, and the notes are searched by their text, each laid out in the preview and opened in a floating window to edit in place.
	SearchNotes LauncherSearchProvider = "notes"
	// Focus sessions: `focus 45m` or `focus until 12:00` turns on do not disturb and hides and blocks a profile's apps until it ends, and End Focus stops it early.
	SearchFocus LauncherSearchProvider = "focus"
	// The calculator's answers copied or pasted, to copy again or calculate on.
	SearchCalculatorHistory LauncherSearchProvider = "calculator-history"
	// Play, pause and skip on the active media player.
	SearchMedia LauncherSearchProvider = "media"
	// Screenshots, screen recording (with the microphone or the webcam), saving the instant replay, and the color picker.
	SearchCapture LauncherSearchProvider = "capture"
	// The newest screenshots and recordings, with their thumbnails: copy, open, reveal, send by mail or delete them.
	SearchCaptures LauncherSearchProvider = "captures"
	// The logins of the Secret Service's login collection: copy the password or the username.
	SearchPasswords LauncherSearchProvider = "passwords"
	// The Bitwarden vault's verification codes, copied with the seconds they have left.
	SearchVerificationCodes LauncherSearchProvider = "verification-codes"
	// The Bitwarden password generator's presets: copy a fresh password or passphrase.
	SearchPasswordGenerator LauncherSearchProvider = "password-generator"
	// Send text or a file with Bitwarden Send and copy its link.
	SearchBitwardenSend LauncherSearchProvider = "bitwarden-send"
	// The open tabs of Firefox- and Chromium-family browsers: show the browser, copy the URL or open it in another browser.
	SearchBrowserTabs LauncherSearchProvider = "browser-tabs"
	// A list of your running processes to end one.
	SearchProcesses LauncherSearchProvider = "processes"
	// The session's systemd user services, failed ones first: start, stop, restart, or show the log of one.
	SearchUserServices LauncherSearchProvider = "user-services"
	// Script commands from the commands directory.
	SearchScripts LauncherSearchProvider = "scripts"
	// `>command` runs a shell command.
	SearchShell LauncherSearchProvider = "shell"
	// The fallbacks that end the list, `fallbacks`.
	SearchWeb LauncherSearchProvider = "web"
)

// LauncherFallback is a [launcher] schema type.
//
// A way to search elsewhere that ends the search panel's list.
type LauncherFallback string

// LauncherFallback values.
const (
	// Search the web with `web-engine`.
	FallbackWeb LauncherFallback = "web"
	// Search with each quick link whose URL takes `{query}`.
	FallbackQuicklinks LauncherFallback = "quicklinks"
	// Search the file index, the list narrowed to files.
	FallbackFiles LauncherFallback = "files"
	// Search lys-mail, the list narrowed to mail.
	FallbackMail LauncherFallback = "mail"
	// Run each script command that takes an argument with the query.
	FallbackScripts LauncherFallback = "scripts"
	// Ask AI the query.
	FallbackAI LauncherFallback = "ai"
)

// LauncherLocation is part of the launcher configuration.
//
// Launcher surface position (rofi `-location` 0-8 grid).
type LauncherLocation string

// LauncherLocation values.
const (
	// Centered (rofi location 0).
	LauncherCenter LauncherLocation = "center"
	// Top-left (1).
	LauncherNorthWest LauncherLocation = "north-west"
	// Top edge (2).
	LauncherNorth LauncherLocation = "north"
	// Top-right (3).
	LauncherNorthEast LauncherLocation = "north-east"
	// Right edge (4).
	LauncherEast LauncherLocation = "east"
	// Bottom-right (5).
	LauncherSouthEast LauncherLocation = "south-east"
	// Bottom edge (6).
	LauncherSouth LauncherLocation = "south"
	// Bottom-left (7).
	LauncherSouthWest LauncherLocation = "south-west"
	// Left edge (8).
	LauncherWest LauncherLocation = "west"
)

// LauncherMatching is part of the launcher configuration.
//
// Matching method (rofi `-matching`).
type LauncherMatching string

// LauncherMatching values.
const (
	// Tokenized substring matching.
	MatchingNormal LauncherMatching = "normal"
	// Regular expression.
	MatchingRegex LauncherMatching = "regex"
	// Glob patterns per token.
	MatchingGlob LauncherMatching = "glob"
	// fzf-style fuzzy matching.
	MatchingFuzzy LauncherMatching = "fuzzy"
	// Tokenized prefix matching.
	MatchingPrefix LauncherMatching = "prefix"
)

// LauncherSorting is part of the launcher configuration.
//
// Result sorting method (rofi `-sorting-method`).
type LauncherSorting string

// LauncherSorting values.
const (
	// Levenshtein distance to the query (rofi "normal").
	SortingLevenshtein LauncherSorting = "levenshtein"
	// fzf match-quality score.
	SortingFzf LauncherSorting = "fzf"
)

// LauncherCase is part of the launcher configuration.
//
// Case handling (collapses rofi `-case-sensitive`/`-case-smart`).
type LauncherCase string

// LauncherCase values.
const (
	// Always case-insensitive.
	CaseInsensitive LauncherCase = "insensitive"
	// Sensitive only when the query contains an uppercase char.
	CaseSmart LauncherCase = "smart"
	// Always case-sensitive.
	CaseSensitive LauncherCase = "sensitive"
)

// LauncherDrunField is part of the launcher configuration.
//
// Desktop-entry fields searched by drun (rofi `-drun-match-fields`).
type LauncherDrunField string

// LauncherDrunField values.
const (
	// Localized Name.
	DrunFieldName LauncherDrunField = "name"
	// GenericName.
	DrunFieldGeneric LauncherDrunField = "generic"
	// Exec command line.
	DrunFieldExec LauncherDrunField = "exec"
	// Categories list.
	DrunFieldCategories LauncherDrunField = "categories"
	// Comment.
	DrunFieldComment LauncherDrunField = "comment"
	// Keywords list.
	DrunFieldKeywords LauncherDrunField = "keywords"
)

// LauncherWindowField is part of the launcher configuration.
//
// Window fields searched by window mode (rofi `-window-match-fields`).
type LauncherWindowField string

// LauncherWindowField values.
const (
	// Window title.
	WindowFieldTitle LauncherWindowField = "title"
	// Application class/app-id.
	WindowFieldClass LauncherWindowField = "class"
	// Window name.
	WindowFieldName LauncherWindowField = "name"
	// Window role.
	WindowFieldRole LauncherWindowField = "role"
	// Workspace/desktop name.
	WindowFieldDesktop LauncherWindowField = "desktop"
)

// LauncherFileSort is part of the launcher configuration.
//
// File sorting in the file browser (rofi filebrowser `sorting-method`).
type LauncherFileSort string

// LauncherFileSort values.
const (
	// By file name.
	FileSortName LauncherFileSort = "name"
	// By modification time.
	FileSortMtime LauncherFileSort = "mtime"
	// By access time.
	FileSortAtime LauncherFileSort = "atime"
	// By creation time.
	FileSortCtime LauncherFileSort = "ctime"
)

var (
	_ = registerEnum(LauncherCenter, LauncherNorthWest, LauncherNorth, LauncherNorthEast,
		LauncherEast, LauncherSouthEast, LauncherSouth, LauncherSouthWest, LauncherWest)
	_ = registerEnum(MatchingNormal, MatchingRegex, MatchingGlob, MatchingFuzzy, MatchingPrefix)
	_ = registerEnum(SortingLevenshtein, SortingFzf)
	_ = registerEnum(CaseInsensitive, CaseSmart, CaseSensitive)
	_ = registerEnum(DrunFieldName, DrunFieldGeneric, DrunFieldExec, DrunFieldCategories, DrunFieldComment, DrunFieldKeywords)
	_ = registerEnum(WindowFieldTitle, WindowFieldClass, WindowFieldName, WindowFieldRole, WindowFieldDesktop)
	_ = registerEnum(FileSortName, FileSortMtime, FileSortAtime, FileSortCtime)
	_ = registerEnum(SkinToneNone, SkinToneLight, SkinToneMediumLight, SkinToneMedium, SkinToneMediumDark, SkinToneDark)
	_ = registerEnum(searchProviders...)
	_ = registerEnum(FallbackWeb, FallbackQuicklinks, FallbackFiles, FallbackMail, FallbackScripts, FallbackAI)
)

// ParseLauncherSearchProvider reads s as a source of the search panel.
func ParseLauncherSearchProvider(s string) (LauncherSearchProvider, error) {
	return parseVariant("search source", searchProviders, s)
}

// searchProviders are every source of the search panel, in the order
// its default list names them.
var searchProviders = []LauncherSearchProvider{
	SearchApps, SearchFocusedApp, SearchWindows, SearchWindowPositions, SearchWorkspaces, SearchFiles, SearchFileContents, SearchScreenshotText, SearchContacts, SearchMail, SearchCalendar, SearchCalculator, SearchWeather, SearchWorldClock,
	SearchSystem, SearchSystemInfo, SearchCompositor, SearchKeybindings, SearchSettings,
	SearchClipboard, SearchClipboardActions, SearchEmoji, SearchCharacters, SearchVault, SearchPasswords, SearchVerificationCodes, SearchPasswordGenerator, SearchBitwardenSend,
	SearchLinks, SearchBookmarks, SearchVisited, SearchBrowserTabs, SearchToggles,
	SearchAudio, SearchKeyboardLayouts, SearchCaffeinate, SearchBrightness, SearchNightLight, SearchDisplays, SearchAppearance, SearchPower, SearchBattery,
	SearchWifi, SearchVPN, SearchBluetooth, SearchIPAddress, SearchNotifications, SearchTray,
	SearchDrives, SearchTrash, SearchProjects, SearchEncoding, SearchHashes, SearchGenerators, SearchTimestamps, SearchColors,
	SearchTextTransforms, SearchSpelling, SearchDictionary, SearchTranslate, SearchAI, SearchAICommands, SearchSelection, SearchTimers, SearchNotes, SearchFocus, SearchCalculatorHistory,
	SearchMedia, SearchCapture, SearchCaptures, SearchProcesses, SearchUserServices, SearchScripts, SearchShell, SearchWeb,
}

// launcherLocations is rofi's -location numbering: 0 center, then
// clockwise from the top-left corner.
var launcherLocations = []LauncherLocation{
	LauncherCenter, LauncherNorthWest, LauncherNorth, LauncherNorthEast,
	LauncherEast, LauncherSouthEast, LauncherSouth, LauncherSouthWest, LauncherWest,
}

// LauncherLocationFromRofi maps rofi's numeric -location onto the
// schema enum; false outside 0..8.
func LauncherLocationFromRofi(n int) (LauncherLocation, bool) {
	if n < 0 || n >= len(launcherLocations) {
		return "", false
	}
	return launcherLocations[n], true
}

// DefaultsLauncher returns the schema defaults.
func DefaultsLauncher() LauncherConfig {
	return LauncherConfig{
		Location:       LauncherCenter,
		Width:          Scale(1),
		Lines:          10,
		Modes:          []string{"drun", "run", "window"},
		Cycle:          true,
		Matching:       MatchingNormal,
		Tokenize:       true,
		NegateChar:     "-",
		NormalizeMatch: true,
		SortingMethod:  SortingLevenshtein,
		Case:           CaseInsensitive,
		ShowIcons:      true,
		FixedNumLines:  false,
		DisplayNames:   map[string]string{},
		Scripts:        map[string]string{},
		Keybindings:    map[string]string{},
		MouseBindings:  map[string]string{},
		Styles:         map[string]string{},
		History:        LauncherHistoryConfig{Enable: true, MaxSize: 25},
		Emoji:          LauncherEmojiConfig{SkinTone: SkinToneNone},
		Drun: LauncherDrunConfig{
			MatchFields: []LauncherDrunField{
				DrunFieldName, DrunFieldGeneric, DrunFieldExec, DrunFieldCategories, DrunFieldKeywords,
			},
			DisplayFormat: "{name} [<span weight='light' size='small'><i>({generic})</i></span>]",
		},
		Run: LauncherRunConfig{
			RunCommand:   "{cmd}",
			ShellCommand: "{terminal} -e {cmd}",
		},
		Window: LauncherWindowConfig{
			Format:        "{w}   {c}   {t}",
			MatchFields:   []LauncherWindowField{WindowFieldTitle, WindowFieldClass},
			CloseOnDelete: true,
		},
		SSH: LauncherSSHConfig{
			Client:          "ssh",
			Command:         "{terminal} -e {ssh-client} {host}",
			ParseKnownHosts: true,
		},
		Filebrowser: LauncherFilebrowserConfig{
			SortingMethod:    FileSortName,
			DirectoriesFirst: true,
		},
		Combi: LauncherCombiConfig{
			Modes:         []string{"window", "drun", "run"},
			DisplayFormat: "{text}",
			Files:         true,
		},
		Search: LauncherSearchConfig{
			Providers:         slices.Clone(searchProviders),
			WebEngine:         "DuckDuckGo",
			WebURL:            "https://duckduckgo.com/?q={query}",
			Fallbacks:         []LauncherFallback{FallbackWeb, FallbackAI},
			Previews:          true,
			CurrencyRates:     true,
			FileRoots:         []string{},
			FileExclude:       []string{},
			ContentRoots:      []string{},
			Quicklinks:        []LauncherQuicklink{},
			Snippets:          []LauncherSnippet{},
			SpellingLanguages: []string{},
			FocusProfiles:     []LauncherFocusProfile{},
			Aliases:           []LauncherAlias{},
			Favourites:        []string{},
			Hotkeys:           []LauncherHotkey{},
			AI: LauncherAIConfig{
				Providers:      []LauncherAIProvider{},
				Commands:       []LauncherAICommand{},
				TimeoutSeconds: 60,
			},
		},
	}
}

func (LauncherSSHConfig) configSchemaName() string { return "LauncherSshConfig" }

---
title: Answers and text
---

# Answers and text

What the search panel works out, looks up and types for you. [Launcher](/shell/guide/launcher) has the panel itself.

<Shot name="launcher-convert" alt="The search panel converting 48 kilometres to miles" />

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

## Emoji and characters

Person and hand emoji use `launcher.emoji.skin-tone`. The actions panel on such an emoji lists every tone; picking one makes it the default and saves it to the config.

`-show emoji` opens a grid of every emoji, filtered by name or keyword. `Enter` types the selected one into the previous window; `Ctrl+Enter` copies it.

`-show unicode` searches every named character, including combining and invisible ones (`zero width joiner`, `nbsp`). A query matches the start of words in a name or alias; `U+2192` finds a code point; a typed character finds its name. `Enter` types it; the actions copy the character, its code point or its HTML entity.

## Passwords and the vault

The Passwords source lists the logins of the Secret Service's login collection, lys-secrets' or gnome-keyring's, by label, account and service. **Copy Password** reads the secret only then, unlocking the collection through the provider's prompt when it is locked; **Copy Username** copies the account. The Verification Codes source lists the [Bitwarden](/shell/config/modules/bitwarden) vault's items that hold a verification code while the vault is open; an item behind the master password reprompt asks for it first. A code is copied with the seconds it has left said in the footer, and cleared from the clipboard when it expires. The Password Generator lists the generator's presets, and Bitwarden Send creates a text or file Send deleted after a week, copying its link; on a file row, **Send File with Bitwarden** sends the file.

A password, a code, a generated value and a Send's link are copied marked secret, so the clipboard history keeps none, and cleared after the vault's `clipboard-clear`. No secret is shown in a row, the preview pane or Large Type, logged, or remembered beyond the item's id. Neither the Secret Service nor lys-secrets is started to list them: one that is not running lists nothing. An item gone since it was listed says so.

## Browser tabs

The Browser Tabs source lists the open tabs of the browsers that have a window open, each by title and URL: Firefox, LibreWolf, Zen, Floorp and Waterfox from their profiles' `sessionstore-backups/recovery.jsonlz4`, which Firefox writes at most every fifteen seconds (`browser.sessionstore.interval`), and Chrome, Chromium, Brave, Edge and Vivaldi from their profiles' newest `Sessions/Session_*` file. A session file is read again only once it changed.

`Enter` focuses the browser's window holding the tab, the one whose title shows it when there is one, and copies the tab's URL: no browser lets another program switch its tabs, so pasting the URL into the address bar (`Ctrl+L`, `Ctrl+V`) takes you there. The actions panel offers **Copy URL**, **Copy as Markdown Link** and **Open in Another Browser…**, the other apps that open links. A tab closed, or a browser quit, since it was listed says so.

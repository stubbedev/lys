---
title: Answers and text
---

# Answers and text

Type a sum, a date, a color or a word into the [launcher](/shell/guide/launcher) and read the answer. `Enter` copies it.

<Shot name="launcher-convert" alt="The launcher converting 48 kilometres to miles" />

## Calculate and convert

| Type | Answer |
| --- | --- |
| `6*7`, `sqrt(16)` | The result |
| `5 km to mi`, `100 f in c`, `1 GiB to MB` | The other unit |

`Ctrl+K` has other ways to copy it, and **Insert**, which types it into the window you came from.

### Currencies, times and dates

| Type | Answer |
| --- | --- |
| `100 usd in eur`, `$100 to €`, `12.5 dollars in euros` | The other currency, at the European Central Bank's rate |
| `15:00 PST in Copenhagen`, `3pm london to tokyo`, `9:30 am in Europe/Paris` | The time there, and the day if it is another |
| `time in Tokyo`, `now in new york` | The time there now |
| `today + 90 days`, `2026-12-24 + 2 weeks`, `3 weeks from tomorrow`, `10 days ago` | A date |
| `days until 2027-01-01`, `days since 2026-01-01`, `2026-12-24 - today` | A number of days |

::: details How these are read
- Currencies go by code, symbol (`$`, `€`, `£`, `¥`) or name. `kr` is the krone or krona of your language.
- Rates are fetched at most once a day, never while you type. Offline, the last rates are used and their age is shown. `launcher.search.currency-rates: false` stops the fetching.
- Zone abbreviations are fixed: `PST` is always UTC−8. `PT`, `MT`, `CT` and `ET` follow daylight saving. Cities and names such as `Europe/Paris` work too. A time without a zone is yours.
- January 31 plus one month is the last day of February.
:::

### Copying answers and Calculator History

`Ctrl+K` on an answer offers what differs from it:

| Action | Copies |
| --- | --- |
| **Copy Result** | The answer with its unit and thousands separators |
| **Copy Without Unit**, **Copy Without Separators** | The answer without them |
| **Copy Number** | The plain digits |
| **Copy with Precision…** | The answer with 0 to 6 decimals |
| **Copy Equation** | The sum and its answer |

**Continue with Result** goes on calculating with it. **Calculator History** lists the last hundred answers you copied or inserted, and **Use in New Calculation** starts from one of them.

## Emoji and characters

Type a word for an emoji, or open the grid with **Emoji Picker** or `lysctl launcher -show emoji`. In the grid `Enter` types it into the window you came from and `Ctrl+Enter` copies it.

<Shot name="launcher-emoji" alt="The emoji grid" />

`Ctrl+K` on a person or a hand lists the skin tones. The one you pick becomes the default, which is `launcher.emoji.skin-tone`.

For arrows, currency signs and any other character Unicode names, type three letters or open `lysctl launcher -show unicode`. `right arrow` finds →, `U+2192` finds it by its code point, and a character you paste finds its name. Invisible ones such as `nbsp` are there too. `Ctrl+K` copies the character, its code point or its HTML entity.

## Snippets

Keep text you type often, and paste it by name or keyword:

```yaml
launcher:
  search:
    snippets:
      - {name: Signature, text: "Regards,\nSam{cursor}", keyword: sig, folder: Mail}
      - {name: Due date, text: "Due {date:%Y-%m-%d +14d}", folder: Work}
```

`Enter` pastes it into the window you came from; **Copy** under `Ctrl+K` puts it on the clipboard. The **Launcher Modes** page of Settings edits them. `folder` is shown beside the snippet and searched.

| Placeholder | Becomes |
| --- | --- |
| `{clipboard}` | The text you copied last. With none the snippet says so and pastes nothing |
| `{date}`, `{time}` | Today's date and the time, as your language writes them |
| `{date:%Y-%m-%d}`, `{time:%H:%M}` | The same in a format of yours |
| `{date +3d}` | A date moved by `m`inutes, `h`ours, `d`ays, `w`eeks, `M`onths or `y`ears, with `+` or `-`. It goes after the format: `{date:%d %b -1w}` |
| `{uuid}` | A new random UUID |
| `{cursor}` | Where the caret ends up, once at most |
| `{argument:name}` | What you type when the launcher asks for `name`. One named twice is asked once |

::: details Details
- A brace that opens no placeholder stays, so code keeps its braces. A placeholder written wrongly (`{date:%Q}`) is logged, and the snippet says it cannot be filled.
- The text is typed through a virtual keyboard, lines and tabs included.
- Snippets do not expand as you type their keyword in other windows. That needs the shell to be the seat's input method, which lys-wm grants one client at a time.
:::

## Developer and text tools

Start with the tool's word:

| Type | Get |
| --- | --- |
| `base64 …`, `url …`, `hex …` | The text encoded, and decoded when it decodes to readable text |
| `jwt …` | The header and claims of a token |
| `sha256 …`, `sha512 …`, `sha1 …`, `md5 …` | The hash |
| `uuid` | A new UUID |
| `password`, `password 32` | A password, 20 characters long or 5 to 128 |
| `1767225600`, `unix 1767225600`, `unix`, or an ISO date with a time | The time in the other forms, in UTC and yours. `unix` alone is now |
| `#ff8800`, `rgb(255, 136, 0)`, `oklch(73% 0.18 56)` | The color in Hex, RGB, HSL and OKLCH, with a swatch |
| `upper`, `lower`, `title`, `snake`, `kebab`, `camel` | The text after the word in that case |
| `json`, `minify`, `trim`, `sort` | JSON laid out or packed, and lines trimmed or sorted |

The text tools take what you copied last when nothing follows the word. Nothing leaves the machine.

::: warning
`jwt` does **not** check the signature. Anyone can write such claims.
:::

::: details Details
- `base64` reads the standard and the URL-safe alphabet, padded or not.
- `password` uses every class of characters.
- A Unix time has ten digits, or thirteen in milliseconds.
- A color shows its WCAG 2.x contrast against the theme's background and the level it meets: AAA from 7:1, AA from 4.5:1, AA for large text from 3:1. An `oklch()` color outside sRGB is shown clipped, and says so.
- The clipboard is read up to 64 KiB.
:::

## Spelling, definitions and translation

| Type | Get |
| --- | --- |
| `spell speling` | Corrections, or that the word is right |
| `define serendipity` | Definitions |
| `tr de hello` | The text in German, on `Enter` |

The first two use dictionaries installed on your machine: Hunspell for spelling, dictd or StarDict for definitions. Name the spelling languages when they are not those of your session:

```yaml
launcher:
  search:
    spelling-languages: [en_US, de_DE]
```

Translation needs a [LibreTranslate](https://libretranslate.com) server, and is off without one:

```yaml
launcher:
  search:
    translate:
      url: https://translate.example.org
      api-key: $LIBRETRANSLATE_KEY   # if the server asks for one
```

The text is sent when you press `Enter`, never while you type. The [key](/shell/guide/editing-config#keep-secrets-out-of-the-config) is read from an environment variable.

::: details Where dictionaries are found
- Hunspell: `hunspell` under each XDG data directory, `/usr/share/hunspell` and `/usr/share/myspell`. Compound words are not checked.
- dictd (`.index` with `.dict` or `.dict.dz`) and StarDict (`.ifo`, `.idx`, `.dict` or `.dict.dz`): `dictd` and `stardict/dic` under each XDG data directory, and `~/.stardict/dic`.
- The translation server must be `https://`, or `http://` on this machine. It detects the language you wrote in.
:::

## Passwords and the vault

| Type | Get |
| --- | --- |
| The name of a login | **Copy Password** and **Copy Username**, from the keyring that the [Passwords](/settings/) page of Settings shows |
| The name of a site with two-step sign-in | Its code from the Bitwarden vault, and how many seconds it lasts |
| `Bitwarden Vault` | The whole vault |
| `password`, `passphrase` | A fresh one from the Bitwarden generator's presets |
| `send` | **Send Text with Bitwarden**: a link to the text, which is deleted after a week. A file has **Send File with Bitwarden** under `Ctrl+K` |

Verification codes show while the vault is open. The [`bitwarden`](/shell/config/modules/bitwarden) module sets the vault up.

What you copy here is marked secret: the clipboard history does not keep it, and it is cleared after the vault's `clipboard-clear`, a code when it expires.

::: details Details
- The logins are those of the Secret Service's login collection, of lys-secrets or gnome-keyring. A password is read only as you copy it, after its owner's own prompt when the collection is locked. A service that is not running is not started, and lists nothing.
- A vault item with the master password reprompt asks for it first.
- No secret is shown in a row, the pane or Large Type, or logged, or remembered beyond the item's id.
:::

## Browser tabs

Type the title or address of an open tab. `Enter` brings up the browser's window and copies the tab's address, because no browser lets another program switch its tabs: press `Ctrl+L`, `Ctrl+V` and `Enter` to go there.

`Ctrl+K` has **Copy URL**, **Copy as Markdown Link** and **Open in Another Browser…**. Firefox, LibreWolf, Zen, Floorp, Waterfox, Chrome, Chromium, Brave, Edge and Vivaldi are read, while they have a window open. A tab of a Firefox browser can take fifteen seconds to appear.

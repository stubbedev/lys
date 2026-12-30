# Desktop

The packages the lys apps share, under `github.com/stubbedev/lys/desktop`,
built on [lys-ui](/ui/) and [lys-lib](/lib/). They change with the apps; for a
program of your own, start from those two.

```sh
go get github.com/stubbedev/lys
```

Read lys-shell's config, for example:

```go
cfg, err := config.LoadFile(config.DiscoverMain(dir))
if err != nil {
	log.Print(err) // bad values keep their defaults, the rest applies
}
```

The API is on [pkg.go.dev](https://pkg.go.dev/github.com/stubbedev/lys/desktop).

## Config and look

| Package | Holds |
| --- | --- |
| `config` | lys-shell's config: its sections, imports, JSON schema and the [reference](/shell/config/) |
| `styling`, `tokens` | palettes, themes, design values and the colours of a wallpaper |
| `i18n` | translations: English, German, Spanish, French, Italian, Dutch, European Portuguese |
| `icons` | installing icons from Tabler, Simple Icons, Material and Lucide |
| `settingspage` | the command line and page list of lys-settings |

`i18n` picks the language from `LANGUAGE`, `LC_ALL`, `LC_MESSAGES` and `LANG`,
and falls back to English.

## Widgets

| Package | Holds |
| --- | --- |
| `shell/barview`, `shell/dockview` | the bar and the dock, drawn from a config |
| `shell/launcherview`, `launchermatch` | the launcher's panel, and its matching and sorting |
| `shell/notifyview`, `shell/osdview`, `shell/cavaview` | the notification card, the on-screen display, the audio visualizer |
| `shell/lockview` | the login and lock screen |
| `shell/widgets` | controls the apps share |
| `shell/panes`, `shell/places`, `shell/keymap` | an app window: its panes, its sidebar and its shortcuts |
| `shell/preview` | Quick Look |
| `shell/transcript` | a conversation |

The views take a config and no services, so lys-settings previews what
lys-shell shows.

## Services

| Package | Speaks to |
| --- | --- |
| `service/pulse` | PulseAudio or PipeWire |
| `service/mpris` | media players |
| `service/network`, `service/bluetooth`, `service/rfkill` | NetworkManager, BlueZ, the radio switches |
| `service/outputs`, `service/backlight` | outputs over wlr-output-management, screen brightness |
| `service/powersupply`, `service/powerprofiles` | batteries, power profiles |
| `service/lyswm`, `service/hyprland`, `service/niri`, `service/sway` | the compositor |
| `service/workspaces` | the workspaces of Hyprland, niri and sway |
| `service/clipboard` | the clipboard history |

## Files

| Package | Does |
| --- | --- |
| `desktopentry`, `mime`, `opener` | desktop entries, file types, opening a file with its default app |
| `fileops` | copy, move, rename, delete and trash, with progress, conflicts and undo |
| `vfs`, `mtp` | folders on SFTP, SMB, WebDAV and FTP, and on phones |
| `thumbnail` | thumbnails in the freedesktop cache |
| `imagedecode`, `model`, `docrender` | pictures, 3D models, documents |
| `argpaths` | the files on an app's command line |

## Text and commands

| Package | Does |
| --- | --- |
| `spawn`, `shlex`, `terminal` | runs configured commands, splits command lines, finds the terminal |
| `jinja`, `strftime`, `pango`, `glob` | label templates, time formats, Pango markup, blocklists |
| `ocr`, `qrcode` | text and QR codes in a picture |

## Document thumbnails

`lys-docthumb` draws the first page of PDF, EPUB, MOBI, FB2, CHM and Office
files in a process of its own, because it reads untrusted input. Nothing else
links the document renderer.

```sh
CGO_ENABLED=0 GOEXPERIMENT=nogreenteagc go build -o lys-docthumb ./desktop/cmd/lys-docthumb
./lys-docthumb -size 1024 -memory 805306368 -zone UTC -now 2026-01-01T00:00:00Z -- in.pdf out.png
```

It needs that `GOEXPERIMENT`: Go's Green Tea collector crashes at a memory
limit.

| | |
| --- | --- |
| Looked up | beside the program, then in `<prefix>/libexec/<program>/` |
| Memory | 768 MiB for a thumbnail |
| Time | 10 seconds for a thumbnail |
| Missing | documents keep their icon, and the log says why |
| A failure | is remembered in the thumbnail cache until the file changes |

| Exit status | Meaning |
| --- | --- |
| 3 | damaged |
| 4 | encrypted |
| 5 | too large, or out of memory |
| 6 | unsupported |

### Checking the renderer

After a change to the renderer in `lib/third_party/folio`, also draw these
documents, which the repository does not hold:

| File | Source |
| --- | --- |
| lshort.pdf | <https://mirrors.ctan.org/info/lshort/english/lshort.pdf> |
| pgfmanual.pdf | <https://mirrors.ctan.org/graphics/pgf/base/doc/generic/pgf/pgfmanual.pdf> (every shading type is on page 778) |
| ctex.pdf | <https://mirrors.ctan.org/language/chinese/ctex/ctex.pdf> |
| f1040.pdf | <https://www.irs.gov/pub/irs-pdf/f1040.pdf> |
| wikipdf.pdf | <https://en.wikipedia.org/api/rest_v1/page/pdf/PDF> |
| LVRR 1874 Report | <https://archive.org/details/LVRR_1874_Report> |
| comptesrendusdel00athn_10 | <https://archive.org/details/comptesrendusdel00athn_10> |
| b97429879 | <https://archive.org/details/b97429879> |

```sh
for f in *.pdf; do
  timeout 10 ./lys-docthumb -size 1024 -memory 805306368 -zone UTC -now 2026-01-01T00:00:00Z -- "$f" "$f.png"
  timeout 10 mutool draw -c rgb -w 1024 -h 1024 -o "$f.mupdf.png" "$f" 1
done
```

Each run exits 0; compare each pair for missing text, shadings and scans. Then
damage a few bytes of some and run again: the status is 0 or 3 to 6, never a
crash or a timeout.

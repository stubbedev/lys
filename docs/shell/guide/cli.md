# CLI

Every command takes `--help`. Commands that act on the shell need it running. A `MONITOR` or `NAME` argument is a connector name such as `DP-1`.

## panel

| Command | Does |
| --- | --- |
| `panel start` / `stop` / `restart` / `status` | Manage the shell process (`start` runs `lys-shell shell` in the background) |
| `panel settings` | Open lys-settings |
| `panel inspect` | Open the widget inspector (see [Custom styles](/shell/guide/custom-styles#finding-selectors)) |
| `panel hide` / `show` / `toggle [MONITOR]` | Bar visibility; all monitors when omitted |
| `panel reveal [MONITOR]` | Show an auto-hiding bar for a few seconds |
| `panel dashboard [MONITOR]` | Toggle the dashboard; focused monitor when omitted |
| `panel focus [MONITOR]` | Move the keyboard into the bar: arrows walk modules, Enter or Space opens one, Esc leaves |

## config

| Command | Does |
| --- | --- |
| `config get PATH` | Print a value (`bar.scale`) |
| `config set PATH VALUE` | Write an override to `runtime.yaml`; `VALUE` is YAML |
| `config reset PATH` | Remove the override |
| `config schema [--stdout]` | Write `schema.json` to the config directory, or print it |
| `config default [--stdout]` | Write `config.yaml.example`, or print it |
| `config docs [--out DIR] [--only MODULE]` | Generate this manual's config reference pages (default `docs/shell/config`, run from the repository root) |

See [Editing config](/shell/guide/editing-config).

## audio

| Command | Does |
| --- | --- |
| `audio output-volume [LEVEL]` / `input-volume [LEVEL]` | Print, or set: `50` absolute, `+5` / `-10` relative |
| `audio output-mute` / `input-mute` | Toggle mute |
| `audio sinks` / `sources` / `status` | List outputs, inputs, current state |

## Brightness and night light

```sh
lysctl output brightness +10
lysctl output brightness 50 --output DP-1
lysctl output resume-auto-brightness
lysctl output night-light toggle
lysctl output preview-night-light 3000
```

These are commands of [`lysctl`](/wm/ipc), over the running shell. `N` sets, `+N` raises, `-N` lowers, in percent, on the focused output or `--output`/`-o`. Never below `modules.brightness.min-brightness`. Laptop panels change through logind (no root needed); external monitors over DDC/CI when `modules.brightness.enable-external` is on. The shell applies the change, so the OSD and the bar module follow. The new level is printed, and without `N` the current one; the focused output is then the one lys-wm names.

`resume-auto-brightness` hands the backlight back to [lys-power's automatic brightness](/power/#automatic-brightness) after a manual change paused it. It fails when automatic brightness is not running.

`night-light` prints or sets the night light, `preview-night-light` shows a colour temperature for five seconds.

## media

| Command | Does |
| --- | --- |
| `media list` | List players |
| `media play-pause` / `stop` / `next` / `previous [PLAYER]` | Control a player |
| `media shuffle [on\|off\|toggle] [PLAYER]` | Shuffle; toggles when omitted |
| `media loop none\|track\|playlist [PLAYER]` | Loop mode |
| `media active [PLAYER]` | Print or set the active player |
| `media info [PLAYER]` | Show player details |

`PLAYER` is a number or part of a name; the active player when omitted. A player that reports `CanControl` false refuses every control, and one that reports it cannot go to a next or previous track, shuffle or loop refuses that. `next` and `previous` show the now-playing OSD (see [`osd.media`](/shell/config/osd)).

## idle

| Command | Does |
| --- | --- |
| `idle on [MINUTES] [-i]` | Inhibit idle for `MINUTES`, the default duration, or indefinitely with `--indefinite` |
| `idle off` | Stop inhibiting |
| `idle toggle [-i]` | Toggle |
| `idle duration VALUE` | Adjust the default duration, in minutes: `N`, `+N`, `-N`; `0` is indefinite. A running inhibition starts over with it |
| `idle remaining VALUE` | Adjust the running timer, in minutes, up to the default duration: `N`, `+N`, `-N`; none left turns it off. Fails without a running timer |
| `idle status` | Print the state |

## focus

| Command | Does |
| --- | --- |
| `focus end` | End the Focus session running; says so when none was |
| `focus status` | Print the session's profile, the minutes it has left and when it ends, or `Inactive` |

Sessions are started from the launcher (see [Focus](/shell/guide/launcher#focus)) or with [`lysctl`](/wm/ipc): `lysctl focus start [PROFILE]`, for 25 minutes or as `--for` or `--until` say. Both commands fail while the shell runs no notification service, which a session holds do not disturb through. The [`focus`](/shell/config/modules/focus) module's default click is `focus end`, run in-process.

## power, notify, systray

| Command | Does |
| --- | --- |
| `power status` / `list` / `cycle` | Current profile, available profiles, next profile |
| `power set PROFILE` | `power-saver`, `balanced` or `performance` |
| `notify list` / `status` | List notifications, print state |
| `notify dismiss ID` / `dismiss-all` | Dismiss one notification, or empty the history |
| `notify dnd [--until TIME]` | Toggle Do Not Disturb; `--until` turns it on until `HH:MM` or for `30m`, `1h` |
| `systray list` / `status` | List tray items, print how many there are |
| `systray activate ID` | Activate a tray item |

## wallpaper

| Command | Does |
| --- | --- |
| `wallpaper set PATH [--fit MODE] [--monitor NAME]` | Set an image; `MODE` is `fill`, `fit`, `center` or `stretch`; all monitors when omitted |
| `wallpaper cycle DIR [-i SECONDS] [-m MODE]` | Cycle a folder every `SECONDS` (default 300), `sequential` (default) or `shuffle` |
| `wallpaper next` / `previous` / `stop` | Control cycling |
| `wallpaper info [--monitor NAME]` | Print the wallpaper of every monitor, or of one, and whether they cycle |
| `wallpaper theming-monitor NAME` | Monitor whose wallpaper drives color extraction; `""` for the default |

`lys-shell launcher -show wallpaper` opens the [wallpaper picker](/shell/guide/launcher#wallpaper-picker). Wallpapers resampled for an output are cached in `$XDG_CACHE_HOME/lys-shell/wallpaper` (up to 256 MiB). An image that fails to decode, or takes over a second, shows the built-in wallpaper meanwhile and is logged.

## recorder

| Command | Does |
| --- | --- |
| `recorder start` / `stop` / `toggle` | Record; `start` returns once the output is picked and recording began, `stop` once the file is written |
| `recorder pause` / `resume` | Pause a recording |
| `recorder status` | Print the state |
| `recorder replay start` | Arm the instant replay |
| `recorder replay save` | Save the buffered seconds; prints the file |
| `recorder replay stop` | Disarm it and free its memory |

The instant replay keeps the last `modules.recorder.replay.seconds` (default 30) of an output encoded in memory, with keyframes every 2 s. `replay save` writes from the oldest keyframe to now as `lys-shell-replay-<time>.<format>` in the output directory, without interrupting the capture. Memory use is the bitrate times the seconds plus one keyframe interval; the recorder dropdown shows it. A normal recording can run at the same time on its own encoder. See [`modules.recorder`](/shell/config/modules/recorder).

## screenshot

| Command | Does |
| --- | --- |
| `screenshot region` | Drag a region or click a window, adjust, Enter |
| `screenshot output [NAME]` | A whole output; the focused one when omitted |
| `screenshot window` | The active window |
| `screenshot text` | Copy the text in a dragged region |
| `screenshot qr` | Decode the QR code in a dragged region |

`text` and `qr` save no image and print what they read. `text` reads Latin script drawn in the UI's fonts (Geist, Geist Mono) or the installed sans-serif, serif and monospace ones, copies the text and shows its first line in a toast; Esc stops it. A blank region, or one with nothing that reads as text, copies nothing. `qr` offers Copy, and Open for a link; with no code found nothing is copied.

## colorpicker

```sh
lys-shell colorpicker                        # print and copy, in colorpicker.format
lys-shell colorpicker --format oklch         # hex, rgb, hsl, hsv, oklch or cmyk
lys-shell colorpicker --no-copy --no-loupe   # print only; crosshair instead of the magnifier
```

Tab cycles the readout format; the format shown at the click is printed and copied, and the next pick starts in it. The recent swatches at the bottom can be picked again. Esc prints nothing and exits with status 1.

## icons

See [Custom icons](/shell/guide/custom-icons).

## widget, toast

```sh
lys-shell widget update gpu '{"text":"72°C","alt":"hot"}'
lys-shell toast "Volume" --icon audio-volume-high-symbolic --percentage 65
```

`widget update ID OUTPUT` pushes output to a [custom module](/shell/guide/custom-modules#pushing-updates). `toast [LABEL]` shows an on-screen toast styled and placed like the OSD:

| Flag | Effect |
| --- | --- |
| `--icon NAME` | Icon beside the text |
| `--percentage N` | Progress bar, 0-100 |
| `--duration MS` | Display time; the OSD's when unset |
| `--preset ID` | Start from an [`osd.presets`](/shell/config/toast-preset) entry, which may supply the label |
| `--class NAME` | Extra CSS class |

## launcher

`lys-shell launcher` opens the search panel; with rofi flags it is a rofi-compatible launcher and dmenu. `lysctl launcher` takes the same flags, and searches, runs a row and clears the history. See [Launcher](/shell/guide/launcher).

## lock, logout

| Command | Does |
| --- | --- |
| `lock` | Lock the session through the shell, and return once the compositor has locked it. `lys-lock` does the same as a single executable, for configs that take one word. Both fail, with status 1, when `login.lock.enabled` is off, the lock screen cannot be started or ends early, or the compositor refuses the lock |
| `logout` | End the session through lys-wm when running, otherwise logind |

[`lysctl session`](/wm/ipc) does both, and suspends, reboots and shuts down:

```sh
lysctl session lock
lysctl session suspend suspend-then-hibernate
lysctl session logout --yes
```

`lock` exits 3 without a running lys-shell and 4 when the lock is refused. `logout`, `reboot` and `shutdown` ask first; `--yes` answers. `suspend` without a way to sleep picks what logind allows (`auto`); it does not read [`idle.suspend-action`](/shell/config/idle).

## portal

| Command | Does |
| --- | --- |
| `portal` / `portal run` | Run the xdg-desktop-portal backend (what the D-Bus and systemd units start) |

These are commands of [`lysctl`](/wm/ipc):

| Command | Does |
| --- | --- |
| `lysctl portal list-permissions` | List what each app was granted |
| `lysctl portal revoke-permission APP TABLE [ENTRY]` | Take back a table of grants, or one entry |
| `lysctl portal show-dialog DIALOG` | Show a portal dialog without an app that asks: `access`, `account`, `app-chooser`, `authenticate`, `color`, `install-launcher`, `open-file`, `open-files`, `open-folder`, `open-folders`, `print`, `save-file`, `screenshot`, `share-source`, `share-sources`, or `wallpaper`, with `--image FILE`. Prints `accepted`, `declined` or what was chosen; nothing comes of it |

Permission tables: `background`, `devices`, `gamemode`, `global-shortcuts`, `inhibit`, `input-capture`, `location`, `notifications`, `realtime`, `remote-desktop`, `screencast`, `screenshot`, `usb`, `wallpaper`.

`portal share-picker` and `vpn sso-callback` are started by xdg-desktop-portal and by the browser after a VPN sign-in, not by hand.

## shell, completions

| Command | Does |
| --- | --- |
| `shell` | Run the shell in the foreground |
| `completions SHELL` | Print completions for `bash`, `elvish`, `fish`, `powershell` or `zsh` |

## IPC

The CLI talks to the running shell over these interfaces, which scripts can use directly.

**D-Bus** (session bus):

The shell serves its interfaces under the one name `dev.stubbe.lys.Shell1`, which it takes once all of them are up. No owner of that name means the shell is not running; an unknown object means it runs with that feature off.

| Object | Interface |
| --- | --- |
| `/dev/stubbe/lys/Audio` | `dev.stubbe.lys.Audio1`: properties `Outputs`, `Inputs`, `Streams` and `Cards`, announced when they change, at most ten times a second. `SetOutputVolume`, `AdjustOutputVolume`, `SetOutputMuted`, `ToggleOutputMuted` and `SetDefaultOutput` take the name of an output, `""` for the default one, and have twins for inputs; `SetStreamVolume`, `SetStreamMuted` and `MoveStream` take the id of a stream, `SetCardProfile` the index of a card. Volumes are in percent |
| `/dev/stubbe/lys/Bar` | `dev.stubbe.lys.Bar1`: `Show`, `Hide`, `Toggle`, `Reveal`, `Focus`, `ToggleDashboard`, each on an output, `""` for every one or, for the last two, the focused one; property `Outputs`, each output that has a bar and whether that is hidden |
| `/dev/stubbe/lys/Brightness` | `dev.stubbe.lys.Brightness1`: `Set` with an output and a level and `Adjust` with an output and a step, `""` for the focused output, both in percent, answer the level the output then has; property `Levels`, each output that can be dimmed and its level, announced at most ten times a second |
| `/dev/stubbe/lys/Calendar` | `dev.stubbe.lys.Calendar1` |
| `/dev/stubbe/lys/Clipboard` | `dev.stubbe.lys.Clipboard1`: `Copy` puts a text on the clipboard; `List` with a limit lists what it remembers, newest first, each with an id, MIME type, kind (`text`, `files`, `image` or `other`), whether it is pinned, size in bytes and a one-line preview; `Read`, `CopyEntry`, `Pin`, `Unpin` and `Remove` take an entry's id, `Clear` forgets all that is not pinned; property `Count`. `Read` returns a pipe with the content. `CopyEntry` answers once the entry is on the clipboard, in the one type the history keeps of it, a text as every type of text. A selection marked secret is not listed. Without a history only `Copy` is available |
| `/dev/stubbe/lys/DialogQueue` | `dev.stubbe.lys.DialogQueue1`: `Decide` asks the user whether a tool may be used and answers `allow-once`, `allow-chat` for a question that names a chat, or `deny`; `Dismiss` takes a question of the caller's own back, as leaving the bus does |
| `/dev/stubbe/lys/FileChooser` | `dev.stubbe.lys.FileChooser1` |
| `/dev/stubbe/lys/Focus` | `dev.stubbe.lys.Focus1`: `Start` with a profile, `""` for the first, and an end in Unix seconds, `End`; properties `Session` (running, profile, start, end) and `Profiles` |
| `/dev/stubbe/lys/IdleInhibit` | `dev.stubbe.lys.IdleInhibit1`: `Enable` for a number of seconds, 0 for no end, `Disable`, `SetDuration` for how long the shell itself turns it on, `Hold` with an app and a reason and `Release` of the id it answers, a hold ending when its caller leaves the bus; properties `Active`, `Ends` in Unix seconds, `Duration` and `Holds` |
| `/dev/stubbe/lys/Launcher` | `dev.stubbe.lys.Launcher1`: `Search` with a query and a limit lists what the search panel does, each row with an id, title, subtitle and section, once every source has answered or after three seconds; `Run` does the default action of the row with an id, or of a `lys-launcher://` link, and answers what it did (`closed`, `copied`, `typed`, `pasted` or `done`) and a message; `History` with a mode, as `drun`, lists what was launched in it, the last first; `ClearHistory` forgets that for every mode, with what the search learned from it. A row without an id cannot be run. `Run` is `Unavailable` for a row that needs the launcher's window and `Cancelled` for one called off. Generated passwords, the clipboard history and what is made of the clipboard are not listed |
| `/dev/stubbe/lys/Media` | `dev.stubbe.lys.Media1`: properties `Players`, each player with its track, state (`playing`, `paused`, `stopped`), length in ms, loop mode (`none`, `track`, `playlist`), shuffle (`on`, `off`), volume in percent and whether it can seek, go next and go previous, and `ActivePlayer`, announced together when they change, at most ten times a second. `Play`, `Pause`, `PlayPause`, `Stop`, `Next`, `Previous`, `Position`, `SetPosition` (both in ms; one past the end of the track is refused), `SetShuffle`, `ToggleShuffle`, `SetLoop` and `SetActivePlayer` take the id of a player, `""` for the active one |
| `/dev/stubbe/lys/MTP` | `dev.stubbe.lys.MTP1` |
| `/dev/stubbe/lys/Nightlight` | `dev.stubbe.lys.Nightlight1`: `SetEnabled`, and `Preview` with a colour temperature in kelvin, answer once the display took the change; properties `Enabled` and `Temperature`, 0 while it is off |
| `/dev/stubbe/lys/Notifications` | `dev.stubbe.lys.Notifications1`: `List`, `Dismiss`, `Clear`, `Invoke`, `SetDnd`, `ToggleDnd`, `SetDndUntil`; properties `Count`, `PopupCount`, `Dnd`, `DndReason`, `DndUntil`; signal `Changed` when the history changed |
| `/dev/stubbe/lys/PortalDialogs` | `dev.stubbe.lys.PortalDialogs1` |
| `/dev/stubbe/lys/Print` | `dev.stubbe.lys.Print1` |
| `/dev/stubbe/lys/Recorder` | `dev.stubbe.lys.Recorder1` |
| `/dev/stubbe/lys/Screenshot` | `dev.stubbe.lys.Screenshot1` |
| `/dev/stubbe/lys/SharePicker` | `dev.stubbe.lys.SharePicker1` |
| `/dev/stubbe/lys/Shell` | `dev.stubbe.lys.Shell1`: `Lock`, `Quit`, `Inspect`; `Lock` answers `dev.stubbe.lys.Error.Refused` while locking is disabled; property `Started`, true once every bar has shown its first frame, the dropdowns they open are built and the tray has read the items already on the bus |
| `/dev/stubbe/lys/Tray` | `dev.stubbe.lys.Tray1`: `Activate`, `Menu` and `Invoke`, each of an item's id; property `Items` |
| `/dev/stubbe/lys/Vpn` | `dev.stubbe.lys.Vpn1`: `CompleteSignIn` with the address the browser was sent to |
| `/dev/stubbe/lys/Wallpaper` | `dev.stubbe.lys.Wallpaper1`: `Set` with an absolute path and `SetFit` with `fill`, `fit`, `center` or `stretch`, each of an output, `""` for every one; `StartCycling` with an absolute directory, seconds and `sequential` or `shuffle`, `StopCycling`, `Next` and `Previous`, the last two refused with `NotFound` while nothing cycles; `SetThemingOutput`, `""` for the first by name, and `ExtractColors`; properties `Outputs` (output, path, fit), what is set and not what the picker previews, `Cycling` (running, directory, seconds, order) and `ThemingOutput`, announced when they change; signal `ColorsExtracted` |
| `/dev/stubbe/lys/Widget` | `dev.stubbe.lys.Widget1`: `Update` a custom module by id, `ShowToast` with preset, label, icon, class, percentage (`-1` for no bar) and duration in milliseconds (`0` for the configured one), where an empty text takes the preset's; properties `Widgets`, the ids, and `Presets`, the id, label and icon of each of `osd.presets` |

D-Bus starts the shell for a call to that name. Pass `--auto-start=no` to `busctl` (`G_DBUS_CALL_FLAGS_NO_AUTO_START` in GDBus) to ask a shell that may not be running.

An output, profile, widget or preset the shell does not have is refused with `dev.stubbe.lys.Error.NotFound`.

The application id `dev.stubbe.lys.shell` is a name of its own, held by the one shell of the session from the moment it starts.

```sh
busctl --user --auto-start=no call dev.stubbe.lys.Shell1 /dev/stubbe/lys/Widget \
  dev.stubbe.lys.Widget1 Update ss gpu '72°C'
```

# D-Bus interfaces

The shell's interfaces on the session bus, for programs that talk to it directly. In a script, [`lysctl`](/ctl/) is easier: it uses the same interfaces.

```sh
busctl --user --auto-start=no call dev.stubbe.lys.Shell1 /dev/stubbe/lys/Widget \
  dev.stubbe.lys.Widget1 Update ss gpu '72°C'
```

## The name

Every interface is under the one name `dev.stubbe.lys.Shell1`, which the shell takes once all of them are up.

- D-Bus starts the shell for a call to that name. To ask a shell that may not be running, pass `--auto-start=no` to `busctl` (`G_DBUS_CALL_FLAGS_NO_AUTO_START` in GDBus).
- Without an owner of the name the shell is not running. An unknown object means it runs with that feature off.
- An output, profile, widget or preset the shell does not have is refused with `dev.stubbe.lys.Error.NotFound`.
- The application id `dev.stubbe.lys.shell` is another name, held by the one shell of the session from the moment it starts.

## The objects

Each object is `/dev/stubbe/lys/<Name>` with the interface `dev.stubbe.lys.<Name>1`. Beside those described below there are `Calendar`, `FileChooser`, `MTP`, `PortalDialogs`, `Print`, `Recorder`, `Screenshot` and `SharePicker`.

### Audio

| Member | Does |
| --- | --- |
| Properties `Outputs`, `Inputs`, `Streams`, `Cards` | Announced when they change, at most ten times a second |
| `SetOutputVolume`, `AdjustOutputVolume`, `SetOutputMuted`, `ToggleOutputMuted`, `SetDefaultOutput` | Take the name of an output, `""` for the default one. Each has a twin for inputs |
| `SetStreamVolume`, `SetStreamMuted`, `MoveStream` | Take the id of a stream |
| `SetCardProfile` | Takes the index of a card |

Volumes are in percent.

### Bar

| Member | Does |
| --- | --- |
| `Show`, `Hide`, `Toggle`, `Reveal` | Act on an output, `""` for every one |
| `Focus`, `ToggleDashboard` | Act on an output, `""` for the focused one |
| Property `Outputs` | Each output that has a bar, and whether that is hidden |

### Brightness

| Member | Does |
| --- | --- |
| `Set` | Takes an output and a level, `Adjust` an output and a step, both in percent, `""` for the focused output. They answer the level the output then has |
| Property `Levels` | Each output that can be dimmed and its level, announced at most ten times a second |

### Clipboard

| Member | Does |
| --- | --- |
| `Copy` | Puts a text on the clipboard. Without a history only this is available |
| `List` | Takes a limit and lists what is remembered, newest first: an id, MIME type, kind (`text`, `files`, `image` or `other`), whether it is pinned, size in bytes and a one-line preview |
| `Read` | Takes an entry's id and returns a pipe with the content |
| `CopyEntry` | Takes an entry's id and answers once the entry is on the clipboard, in the one type the history keeps of it, a text as every type of text |
| `Pin`, `Unpin`, `Remove` | Take an entry's id |
| `Clear` | Forgets all that is not pinned |
| Property `Count` | How many entries there are |

A selection marked secret is not listed.

### DialogQueue

| Member | Does |
| --- | --- |
| `Decide` | Asks the user whether a tool may be used, and answers `allow-once`, `allow-chat` for a question that names a chat, or `deny` |
| `Dismiss` | Takes a question of the caller's own back, as leaving the bus does |

### Focus

| Member | Does |
| --- | --- |
| `Start` | Takes a profile, `""` for the first, and an end in Unix seconds |
| `End` | Ends the session |
| Property `Session` | Running, profile, start, end |
| Property `Profiles` | The profiles configured |

### IdleInhibit

| Member | Does |
| --- | --- |
| `Enable` | Takes a number of seconds, 0 for no end |
| `Disable` | Turns it off |
| `SetDuration` | Sets how long the shell itself turns it on |
| `Hold` | Takes an app and a reason and answers an id. A hold ends when its caller leaves the bus |
| `Release` | Takes the id of a hold |
| Properties `Active`, `Ends`, `Duration`, `Holds` | `Ends` is in Unix seconds |

### Launcher

| Member | Does |
| --- | --- |
| `Search` | Takes a query and a limit and lists what the search panel does, each row with an id, title, subtitle and section, once every source has answered or after three seconds. A row without an id cannot be run |
| `Run` | Does the default action of the row with an id, or of a `lys-launcher://` link, and answers what it did (`closed`, `copied`, `typed`, `pasted` or `done`) and a message |
| `History` | Takes a mode, as `drun`, and lists what was launched in it, the last first |
| `ClearHistory` | Forgets that for every mode, with what the search learned from it |

`Run` is `Unavailable` for a row that needs the launcher's window and `Cancelled` for one called off. Generated passwords, the clipboard history and what is made of the clipboard are not listed.

### Media

| Member | Does |
| --- | --- |
| Property `Players` | Each player with its track, state (`playing`, `paused`, `stopped`), length in ms, loop mode (`none`, `track`, `playlist`), shuffle (`on`, `off`), volume in percent and whether it can seek, go next and go previous |
| Property `ActivePlayer` | Announced together with `Players`, at most ten times a second |
| `Play`, `Pause`, `PlayPause`, `Stop`, `Next`, `Previous`, `SetShuffle`, `ToggleShuffle`, `SetLoop`, `SetActivePlayer` | Take the id of a player, `""` for the active one |
| `Position`, `SetPosition` | The same, in ms. A position past the end of the track is refused |

### Nightlight

| Member | Does |
| --- | --- |
| `SetEnabled` | Answers once the display took the change |
| `Preview` | Takes a color temperature in kelvin and answers once the display took it |
| Properties `Enabled`, `Temperature` | `Temperature` is 0 while it is off |

### Notifications

| Member | Does |
| --- | --- |
| `List`, `Dismiss`, `Clear`, `Invoke` | Work on the history |
| `SetDnd`, `ToggleDnd`, `SetDndUntil` | Set do not disturb |
| Properties `Count`, `PopupCount`, `Dnd`, `DndReason`, `DndUntil` | |
| Signal `Changed` | The history changed |

### Shell

| Member | Does |
| --- | --- |
| `Lock` | Locks the session. It answers `dev.stubbe.lys.Error.Refused` while locking is disabled |
| `Quit`, `Inspect` | End the shell, open the [inspector](/shell/guide/custom-styles#find-what-to-select) |
| Property `Started` | True once every bar has shown its first frame, the dropdowns they open are built and the tray has read the items already on the bus |

### Tray

| Member | Does |
| --- | --- |
| `Activate`, `Menu`, `Invoke` | Take an item's id |
| Property `Items` | The tray's items |

### Vpn

| Member | Does |
| --- | --- |
| `CompleteSignIn` | Takes the address the browser was sent to |

### Wallpaper

| Member | Does |
| --- | --- |
| `Set` | Takes an absolute path and an output, `""` for every one |
| `SetFit` | Takes `fill`, `fit`, `center` or `stretch` and an output, `""` for every one |
| `StartCycling` | Takes an absolute directory, seconds and `sequential` or `shuffle` |
| `StopCycling` | Ends it |
| `Next`, `Previous` | Refused with `NotFound` while nothing cycles |
| `SetThemingOutput` | Takes an output, `""` for the first by name |
| `ExtractColors` | Takes the colors from the wallpaper again. The signal `ColorsExtracted` follows |
| Property `Outputs` | Output, path and fit: what is set, not what the picker previews |
| Properties `Cycling` (running, directory, seconds, order), `ThemingOutput` | Announced when they change |

### Widget

| Member | Does |
| --- | --- |
| `Update` | Takes the id of a [custom module](/shell/guide/custom-modules) and its output |
| `ShowToast` | Takes preset, label, icon, class, percentage (`-1` for no bar) and duration in milliseconds (`0` for the configured one). An empty text takes the preset's |
| Property `Widgets` | The ids of the custom modules |
| Property `Presets` | The id, label and icon of each of `osd.presets` |

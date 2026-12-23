# D-Bus interfaces

[`lysctl`](/ctl/) talks to the running shell over the session bus, on interfaces that a script or a program can also use directly.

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

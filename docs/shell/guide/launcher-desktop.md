---
title: Windows, sound and system
---

# Windows, sound and system

What the search panel does to the desktop: its windows, displays, sound, power and connections. [Launcher](/shell/guide/launcher) has the panel itself.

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

## Timers and reminders

`timer 10m tea` (lengths in `h`, `m` and `s`, as `1h30m` or `90s`), `stopwatch` and `remind 17:00 call` (a 24-hour time, the next one to come, or a length as `remind 45m stretch`) start when chosen. A reminder's time can follow a day: `remind tomorrow 9:00 call bank`, `remind today 18:30`, or a weekday (`remind fri 8:15 standup`, the next one to come); a time today that has passed starts nothing. A timer ends in a notification; a reminder's offers **Done** and **Snooze**, which reminds again ten minutes later. A stopwatch runs until **Stop**, whose notification says how long it ran. From two typed letters, the running ones are listed with the time left or run: **Cancel** (`Ctrl+Backspace`) ends one without a notification, and one that ended meanwhile says so. They are timed by the wall clock, so a reminder fires on time across a suspend. Timers and stopwatches last as long as the shell does; reminders outlive a restart, kept in `$XDG_DATA_HOME/lys-shell/reminders.json`, a plain file replaced atomically, and one whose time passed while the shell was not running fires as it starts.

## User services

The User Services source lists the session's systemd user services (`*.service` units the user manager has loaded) from two typed letters: a failed one first and marked, one [lys-power](/power/) paused on battery marked too. On a running service the actions are **Restart** and **Stop**, on a stopped one **Start** and **Restart**, on a failed one **Restart** first; **Show Log** follows the unit's journal (`journalctl --user --unit=… --follow`) in the terminal. A service the manager no longer knows says so.

## Weather, world clock and system

`weather` asks the [weather](/shell/config/modules/weather) module's provider for its location (the module's own reading when it has one), and `weather berlin` for the place Open-Meteo's geocoder ranks first for the name. Nothing is asked while you type: the provider is asked once the query has rested for a moment, or at once on `Enter`. The pane shows how it feels, the humidity, wind and UV index, and today's and the next three days' highs and lows, in the module's units. A place no one knows says so.

`time` shows the time now in each zone the [world clock](/shell/config/modules/world-clock)'s format names, the day too where it is another, beside the calculator's `time in tokyo`.

`system`, `cpu`, `memory`, `disk` or `uptime` answers with the machine's load: the pane shows the CPU's use over a quarter of a second, memory and the home folder's disk used, how long the machine has run and the three processes using the most memory, read only once the row is selected. **Kill Process…** lists your processes, largest first, to end one.

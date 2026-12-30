---
title: Windows, sound and system
---

# Windows, sound and system

Run the desktop from the [launcher](/shell/guide/launcher): place windows, change the volume, join a network, set a timer. Type two letters of what you want, `Enter` does the first thing and `Ctrl+K` shows the rest.

## Windows and workspaces

Type part of a window's title or app to switch to it. `ws 3` goes to workspace 3, open or not; a workspace's name works too.

To move a window you are not in, select it and press `Ctrl+K`:

| Action | lys-wm | Hyprland | Sway | Niri | Mango |
| --- | --- | --- | --- | --- | --- |
| **Move to Workspace…** | ✓ | ✓ | ✓ | ✓ | |
| **Move to Output…** | ✓ | ✓ | ✓ | ✓ | |
| **Toggle Floating**, **Toggle Fullscreen** | ✓ | ✓ | ✓ | ✓ | |
| **Minimize**, **Restore** | ✓ | | | | |
| **Close Window**, **Copy Title** | ✓ | ✓ | ✓ | ✓ | ✓ |

**Move to Workspace…** lists the other workspaces, and a typed number goes to one that is not open yet. You stay where you are.

::: details Which workspaces are listed
The open ones of lys-wm, Hyprland, Sway and Niri, by number or name, with their monitor and how many windows they hold. The one you are on is left out, and so is an empty one unless you name it.
:::

## Window positions

On lys-wm, type where the focused window should go:

- **Left Half**, **Right Half**, **Top Half**, **Bottom Half**, and the four quarters
- **Left Third**, **Center Third**, **Right Third**, **Left Two Thirds**, **Right Two Thirds**
- **Center**, **Almost Maximize** (nine tenths of the monitor), **Maximize**
- **Next Display**
- **Restore Position**, which undoes it

::: details What happens to a tiled window
A tiled window moves in its layout where lys-wm has a move for it: the halves move it, **Center** centers its column, and **Almost Maximize** and **Maximize** maximize it. The quarters and thirds float it, and **Restore Position** puts it back in the layout. A floating window is placed inside the gaps with lys-wm's [`place`](/wm/actions). Other compositors have no way to move a window to a part of the monitor.
:::

### Bring back a set of windows

On lys-wm, arrange the windows of a project, then type **Save Layout**. **Restore Layout** later puts them back: running windows move into place, and apps that are missing are opened.

One layout is kept, and saving again replaces it. [How it works](/shell/guide/launcher-internals#window-layouts) says what is recorded.

## Keybindings

Forgot a key? Type what it does, or type the key to see what it does. `Enter` runs it, and **Copy Chord** copies the keys.

lys-wm lists every bind and submap. Hyprland lists the binds of a configuration without Lua, mouse drags left out. Sway and Niri tell no other program their binds.

## Audio, keyboard and staying awake

| Type | Does |
| --- | --- |
| `vol` | Shows the volume with a slider |
| `vol 40` | Sets it to 40 percent |
| An app that plays sound | Its volume; `Ctrl+K` has **Mute**, **Louder** and **Quieter** |
| `mute` | **Mute Microphone** or **Unmute Microphone** |
| A microphone's name | Switches to it |
| A keyboard layout's name | Switches to it, on Hyprland, Sway and Niri |
| `keep awake` | Keeps the screen on until **Stop Keeping Awake** |
| `for 30m`, `until 17:00` | Keeps it on that long, also after `awake` or `caffeinate` |
| `dnd 1h`, `dnd until 17:00` | Do not disturb until then |

A length is hours and minutes (`2h`, `45m`, `1h30m`). A time is on the 24-hour clock, the next time it comes round.

::: details Details
- Staying awake uses the same switch as the [`idle-inhibit`](/shell/config/modules/idle-inhibit) module and leaves the module's own duration alone.
- After `dnd 1h`, do not disturb is again what its rules and your own switch say.
- lys-wm and Mango give no list of keyboard layouts to other programs. Hyprland does not say which one is active, so it lists all of them.
:::

## Brightness, night light and appearance

| Type | Does |
| --- | --- |
| `bright` | Shows the focused monitor's brightness with a slider |
| `bright 60` | Sets it to 60 percent, never below [`min-brightness`](/shell/config/modules/brightness) |
| `keyboard backlight` | Its levels, from off to brightest |
| `night light` | **Turn On Night Light** or **Turn Off Night Light**, over its [schedule](/shell/config/modules/nightlight) |
| `night 4000k` | Sets the warmth (1000 to 20000 K), keeps it, and turns the night light on |
| `light`, `dark`, `automatic` | Changes the [appearance](/shell/guide/themes#switch-between-light-and-dark) |
| A theme's name | Switches to that [theme](/shell/guide/themes) |
| `accent` | **Accent: Blue**, **Green**, **Yellow** or **Red** |

Themes and accents show while the colors come from a palette, not from the wallpaper or another tool.

## Displays

Type `display` or the name of a monitor. `Ctrl+K` on it has:

- **Scale…**, from 100 to 300 percent
- **Rotate…**, by 90°, 180° or 270°
- **Turn Off Display** or **Turn On Display**
- **Mirror to…**, **Stop Mirroring** and **Make Primary**, on lys-wm

After a change, choose **Keep Display Settings**. Otherwise it goes back after 15 seconds, so a wrong choice cannot leave you without a picture. A change that would leave no monitor with the desktop is refused.

## Power and battery

| Type | Does |
| --- | --- |
| `power profile` | Switches between **Saver**, **Balanced** and **Performance** |
| `charge limit` | Holds the battery at 80 to 100 percent |
| `charge` | **Charge to Full Once**, until the next unplug |
| `battery` | Charge, time left, health and the apps that use the most energy. **Copy Battery Details** copies it |
| `sleep report` | How deeply the machine last slept, what kept it from deep sleep and what woke it. **Copy Report** copies it |

Profiles, limits and the sleep report come from [lys-power](/power/); without it they do not show.

## Network, Bluetooth, notifications and the tray

| Type | `Enter` | `Ctrl+K` |
| --- | --- | --- |
| A Wi-Fi network | Joins it, asking for the password of a new one | **Disconnect**, **Forget** |
| A VPN | Connects or disconnects it | |
| `ip` | **Copy IP Address** | **Copy Local Address**, **Copy Public Address** |
| A Bluetooth device | Connects or disconnects it | **Trust**, **Stop Trusting**, **Forget** |

Forgetting asks for a second `Enter`. An enterprise Wi-Fi network has to be signed in to from the network dropdown.

::: details What is sent where
A Wi-Fi password goes to NetworkManager and is never logged. The public address is looked up only when you choose that action, with one request to `https://api.ipify.org` that gives up after five seconds.
:::

### Search your notifications

Type words of a notification you remember. `Enter` opens what it is about and dismisses it, as a click does. `Ctrl+K` has its buttons, **Copy Text** and **Dismiss** (`Ctrl+Backspace`), and **Clear All Notifications** empties the history. An app that has closed since can no longer answer.

### Use a tray menu

The entries of every tray menu are listed as `App › Submenu › Entry`, so `mute` may find your chat app's own switch. A checkbox shows **On** or **Off** and switches without closing the launcher. Each tray icon is a row too, with **Activate** and **Secondary Activate**.

## Focus

A Focus session turns on do not disturb and hides the apps that distract you:

| Type | Does |
| --- | --- |
| `focus 45m` | Starts one for that long |
| `focus until 12:00` | Until then |
| `focus 45m deep` | With the profile whose name starts so |
| `end focus` | Stops it early |

Set up what each profile hides and lets through on the **Launcher Modes** page of Settings, or here:

```yaml
launcher:
  search:
    focus-profiles:
      - name: Deep Work
        block-apps: [slack, discord, org.telegram.desktop]
        allow-apps: [calendar]
        allow-people: ["Ada Lovelace"]
```

The [`focus`](/shell/config/modules/focus) module shows the minutes left in the bar, and a click on it ends the session. `lysctl focus start 'Deep Work' --for 1h30m` starts one from a script. Without profiles a session is do not disturb alone.

A session can also follow your calendars: it begins with an event that says you are busy and ends with it. Turn on **Focus During Meetings** on Settings' Focus page, and pick the profile there, or:

```yaml
modules:
  focus:
    during-meetings: true
    meeting-profile: Deep Work
```

Whole-day events, events marked free and invitations you have not accepted begin none. A session you started yourself is left as it is, and one you end stays ended for the rest of that meeting.

::: details What happens during a session
- Notifications show only from the allowed apps and people. A person is matched against the notification's title, where chat apps put the sender.
- Windows of blocked apps are minimized, and again when they open or come back.
- Starting a blocked app from the launcher or the [dock](/shell/config/dock) says that Focus blocks it and for how long. One started from a terminal or by the current app's actions still starts, its windows minimized as they open.
- At the end the windows come back, and do not disturb is what its rules and your own choice say. A restart of the shell does not end the session.
- Apps are named by app id or desktop id, and `*` stands for any characters.
:::

## Timers and reminders

| Type | Does |
| --- | --- |
| `timer 10m tea` | A notification in ten minutes. Lengths are `1h30m`, `10m`, `90s` |
| `stopwatch` | Runs until **Stop**, and says how long it ran |
| `remind 17:00 call` | Reminds you the next time it is 17:00 |
| `remind 45m stretch` | Reminds you in 45 minutes |
| `remind tomorrow 9:00 call bank` | Also `today`, or a weekday, as `fri` |

A reminder is a [todo](/calendar/#todos) with an alarm, so it is on your list too. Its notification has **Done** and **Snooze**, which asks again after ten minutes. Type two letters to see what is running, and **Cancel** (`Ctrl+Backspace`) to stop it. Reminders to come are among [your todos](/shell/guide/launcher-files#todos).

Reminders survive a restart. One that came due while the machine slept or was off is shown at once. Timers and stopwatches last as long as the shell runs.

## User services

Type the name of a systemd user service for **Restart**, **Stop** or **Start**, and **Show Log**, which follows its journal in a terminal. Failed services come first, and one [lys-power](/power/) paused on battery is marked.

## Weather, world clock and system

| Type | Shows |
| --- | --- |
| `weather` | The [weather](/shell/config/modules/weather) at your place: how it feels, humidity, wind, UV, today and the next three days |
| `weather berlin` | The same for another place |
| `time` | The time in the zones of the [world clock](/shell/config/modules/world-clock) |
| `system`, `cpu`, `memory`, `disk`, `uptime` | The load, the memory and disk in use, how long the machine has run and the three largest processes |

**Kill Process…** lists your processes, largest first, to end one.

The weather is asked for once you stop typing or press `Enter`, never at every letter.

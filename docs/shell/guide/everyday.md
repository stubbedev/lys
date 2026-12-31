---
title: Everyday use
---

# Everyday use

The things you do with the shell many times a day. Each works from the bar or the [launcher](/shell/guide/launcher), and each has a command to bind to a key.

## Open a dropdown

Click a module in the bar. `Esc` or a click outside closes its dropdown. A right click often does something of its own, such as the weather on the clock.

<Shot name="dropdown-network" alt="The network dropdown: the connection in use and the networks in range" />

The dashboard gathers the switches used most. Open it with `SUPER + A` on lys-wm, or bind:

```sh
lysctl bar dashboard
```

The arrow keys move between its controls, `Enter` or `Space` presses one, and `Left` and `Right` change a slider.

## See the day

Click the clock for the month, and pick a day to see its events and todos.

<Shot name="dropdown-clock" alt="The clock's dropdown with the month, and the events and todos of the day" themed />

| To | Do |
| --- | --- |
| Open an event or a todo in [Calendar](/calendar/) | Click it |
| Join a call | Click the event's camera |
| Check a todo off | Click its circle. **Undo** at the bottom of the screen takes it back |
| Add a todo to that day | Type it in the field below, as `Call Ana friday 9:00 !high #work` ([how to write one](/calendar/#todos)) |

The next event shows beside the clock before it starts; a click joins its call, or opens it. **Clock** in Settings has how long before.

The `todos` module counts what is overdue or for today, and hides while there is nothing. Its dropdown has every open todo. Add it under **Bar** in Settings.

<Shot name="dropdown-todos" alt="The todos that are late, for today and for later, each with a circle to check it off" themed />

## See what your agents do

The `agents` module says how many sessions of your [agents](/agents/) work, and stands out when one waits for you. Add it under **Bar**; it shows once you have used Agents.

Its dropdown lists the sessions; click one to open it. A command that asks for permission has **Allow Once** and **Deny** there. A change to a file, or a form to fill in, opens in Agents.

<Shot name="dropdown-agents" alt="A session that asks whether it may run a command, one at work and two others" themed />

## Read notifications you missed

Click the bell in the bar. The history is grouped by app and survives a restart; **Clear All** empties it.

<Shot name="dropdown-notifications" alt="The notifications dropdown with the messages of two apps" />

```sh
lysctl notification list
lysctl notification clear
```

Popups from one app stack up; hover the stack to fan it out. The buttons on a popup are the app's own; one with an arrow opens its choices.

<Shot name="notification-buttons" alt="A notification with the buttons Restart and Later" />

## Turn on do not disturb

Right-click the bell, or flip the switch in its dropdown. Notifications then go to the history without a popup.

```sh
lysctl notification dnd toggle
lysctl notification dnd --until 17:30
lysctl notification dnd --until 45m
```

In the launcher, `dnd 1h` and `dnd until 17:00` do the same.

It comes on by itself while you share or record the screen. For other times, use **Notifications** in Settings or the config:

```yaml
modules:
  notifications:
    dnd:
      allow-apps: ["Signal*"]
      schedule:
        - {days: [mon, tue, wed, thu], from: "22:00", to: "07:00"}
      while-fullscreen: true
```

Critical notifications come through unless you turn that off. To hide the distracting apps as well, start a [Focus session](/shell/guide/launcher-desktop#focus).

## Move or shorten popups

```yaml
modules:
  notifications:
    popup-position: bottom-right
    popup-duration-ms: 8000        # milliseconds
    popup-stack: off            # a card for every notification
    blocklist: ["*chromium*"]   # never show these apps
```

<Shot name="settings-notifications" alt="The Notifications page of Settings" />

Every key is under [`modules.notifications`](/shell/config/modules/notifications).

## Take a screenshot

```sh
lysctl capture region    # drag a region, or click a window
lysctl capture output    # the monitor in use
lysctl capture window    # the focused window
lysctl capture screen    # all monitors side by side
```

The picture goes to your Pictures folder and to the clipboard. Click the thumbnail in the corner to crop, draw, write or pixelate, drag it into an app, or close it to delete the picture.

<Shot name="shell-markup" alt="A screenshot with an arrow and a circle drawn on it, under a row of tools, colors and widths" />

Bind the keys you want, on lys-wm for example:

```yaml
binds:
  - {chord: Print, action: exec lysctl capture region}
  - {chord: SHIFT + Print, action: exec lysctl capture output}
```

The [`screenshot`](/shell/config/modules/screenshot) module puts a button in the bar, and sets the folder and the file name.

## Copy text, a QR code or a color off the screen

```sh
lysctl capture text            # copy the text in a region
lysctl capture qr              # read a QR code
lysctl capture color --copy    # pick a color; Tab changes the format
```

## Record the screen

```sh
lysctl capture toggle          # start, or stop and save
lysctl capture pause
```

Pick what to record when asked. Recordings go to your Videos folder. The [`recorder`](/shell/config/modules/recorder) module puts a button in the bar, and a right click on it has the microphone, the sound and the webcam.

To save what just happened, keep the last seconds in memory:

```yaml
modules:
  recorder:
    replay:
      enable: true
      seconds: 30
```

```sh
lysctl capture save-replay
```

## Share your screen

When a call or a recorder wants your screen, pick a window, a monitor or a region:

<Shot name="dialog-share" alt="The share dialog with a card for each open window" />

[`share-picker`](/shell/config/share-picker) sets its size and the page it opens on.

## Change the wallpaper

Type `Choose Wallpaper` in the launcher, or run:

```sh
lysctl launcher -show wallpaper
```

The arrows preview a picture, `Enter` keeps it on this monitor, `Ctrl+Enter` on all of them, and `Esc` goes back to the old one.

<Shot name="launcher-wallpaper" alt="The wallpaper picker, a grid of pictures" />

The picker shows the `Wallpapers` folder in your Pictures folder. Name others, or let the pictures change by themselves:

::: code-group

```yaml [One picture]
wallpaper:
  wallpaper: /home/sam/Pictures/Wallpapers/ridge.png
  fit-mode: fill
```

```yaml [Change every half hour]
wallpaper:
  cycling-directory: /home/sam/Pictures/Wallpapers
  cycling-interval-minutes: 30
  cycling-mode: shuffle
```

```yaml [One per monitor]
wallpaper:
  monitors:
    - {name: DP-1, wallpaper: /home/sam/Pictures/ridge.png}
    - {name: HDMI-A-1, wallpaper: /home/sam/Pictures/fog.jpg, fit-mode: fit}
```

```yaml [Other folders in the picker]
wallpaper:
  picker-directories: [/home/sam/Pictures/Hiking]
```

:::

<Shot name="settings-wallpaper" alt="The Wallpaper page of Settings" />

The **Wallpaper** page of Settings has the same. `lysctl wallpaper set FILE` shows a picture until the shell ends or its config changes. To take the desktop's colors from the picture, see [Themes](/shell/guide/themes#take-the-colors-from-the-wallpaper).

### Put your day and a note on it

Pick the events of today and your todos under **Widgets** on Settings' Wallpaper page, or:

```yaml
wallpaper:
  widgets:
    show: [agenda, todos]
    position: top-right
```

A click checks a todo off, joins a call, or opens the entry in Calendar.

For a note, press `Ctrl+K` on one in the launcher and pick **Show on Wallpaper**, later **Take off Wallpaper**. A click on it opens the note. Nothing of this shows on the lock screen.

<Shot name="wallpaper-widgets-day" alt="The events of the day, the todos and a packing list on the wallpaper" themed />

## Paste something you copied earlier

Type `Clipboard History` in the launcher, or bind:

```sh
lysctl launcher -show clipboard
```

`Enter` pastes the entry into the window you came from. [Clipboard history](/shell/guide/launcher-files#clipboard-history) covers pinning and keeping it across restarts.

## Volume and brightness

Scroll and click the modules in the bar, or bind the media keys to these commands:

```sh
lysctl audio volume +5
lysctl audio mute toggle
lysctl audio mute toggle --input    # the microphone
lysctl output brightness +10
```

[Keys and clicks](/ctl/guide/keys-and-clicks) has a ready set of binds.

## Warm the screen at night

```sh
lysctl output night-light toggle
```

To follow the sun of your time zone's city:

```yaml
modules:
  nightlight:
    auto-schedule: true
    temperature: 4000
```

Set your own hours with `schedule: custom` and `custom-hours: {from: "21:30", to: "06:30"}`. In the launcher, `night 4000k` sets the warmth and turns it on.

## Keep the screen awake

```sh
lysctl idle on 1h30m
lysctl idle off
```

The screen does not dim, lock or sleep until then. In the launcher type `for 30m` or `until 17:00`, or add the [`idle-inhibit`](/shell/config/modules/idle-inhibit) module to the bar.

## Dim, lock or sleep sooner

Set the times on **Idle & Power** in Settings, or in the config, for mains and battery apart:

```yaml
idle:
  dim: {ac: 4m, battery: 2m}
  lock: {ac: 5m, battery: 3m}
  screen-off: {ac: 10m, battery: 5m}
  suspend: {ac: never, battery: 15m}
```

<Shot name="settings-idle" alt="The Idle & Power page of Settings" />

These are the defaults. [`idle`](/shell/config/idle) has the rest.

## Lock, log out or shut down

Click the power button in the bar, or type `lock`, `sleep` or `restart` in the launcher.

<Shot name="shell-power-menu" alt="The power menu: lock, log out, suspend, reboot and shut down" />

```sh
lysctl session lock
lysctl session suspend
lysctl session logout
```

To leave a button out of the menu, turn it off, as `modules.power.show-suspend: false`.

## Switch off every radio

The airplane switch in the dashboard and the control center turns off Wi-Fi, Bluetooth, mobile data and every other radio that sends, also after a reboot. GPS and FM receivers stay on.

```sh
lysctl network airplane toggle
```

::: details The switch goes back by itself
The shell needs to write to `/dev/rfkill`, which logind allows in an active local session. A session started outside a display manager or over SSH is refused.

Register the session with logind (`pam_systemd`), or add your user to the group of a udev rule:

```
KERNEL=="rfkill", GROUP="rfkill", MODE="0664"
```
:::

## Add a dock

```yaml
dock:
  enabled: true
  pinned: [firefox, dev.stubbe.lys.files]
  auto-hide: true
```

<Shot name="shell-dock" alt="The dock at the foot of the screen: five apps, a dot under the two that are open" />

Pinned apps start on a click, and open windows show under their app's icon. The **Dock** page of Settings picks the apps from a list; [`dock`](/shell/config/dock) has every key.

## Send a notification from a script

```sh
lysctl notification create "Backup done" "42 files"
lysctl notification ask "Restart now?" --action yes=Restart --action no=Later
lysctl widget toast Saved --icon ld-check-symbolic
```

`ask` prints the key of the button pressed. `toast` shows a short message in the middle of the screen's lower edge, where the volume shows.

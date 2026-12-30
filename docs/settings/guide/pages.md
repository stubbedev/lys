# All pages

Every page of Settings, with the ID `lys-settings --page` takes. The sidebar groups them
by what they are for, so one page may hold settings of the shell and of the window
manager side by side.

```sh
lys-settings --page wm-outputs
```

## You and your apps

| Page | ID | What you change there |
| --- | --- | --- |
| Overview | `overview` | A tile per group, where the window opens |
| Accounts | `accounts` | The accounts of your mail, calendars, contacts and todos |
| Users | `users` | Your name, picture, password and fingerprints; for administrators, the other accounts |
| Default Apps | `default-apps` | The app per category and file type, and the terminal |
| Login Items | `login-items` | What starts when you log in |
| Calendar | `calendar` | Where new events and todos go, which calendars show and in what color, the first day of the week, week numbers, work hours, a second time zone, when new events and todos remind you, the sound of reminders |
| Contacts | `contacts` | The address book new contacts go to |
| Notes | `notes` | The folder your notes are in |
| Agents | `agents` | The models of the [coding agents](/agents/), when a new session asks, who searches the web for them, the projects you trust and what you always allow in them |
| Launcher | `launcher` | Its look, size and place |
| Launcher Modes | `launcher-modes` | Its modes, contacts, scripts and Focus profiles |
| Search Sources | `launcher-sources` | What a search looks in, and in which order |
| AI | `launcher-ai` | The providers and models of [AI chat](/shell/guide/launcher-ai) |

## Connections and sound

| Page | ID | What you change there |
| --- | --- | --- |
| Wi-Fi & Network | `wifi` | Networks, airplane mode, VPN and WireGuard |
| Bluetooth | `bluetooth-devices` | Pair, connect, rename and forget devices |
| Sound | `sound` | Devices, volume, balance, each app's volume, alert sounds |

## Look

| Page | ID | What you change there |
| --- | --- | --- |
| Theme | `theme` | Light or dark, palette, accent |
| Wallpaper | `wallpaper` | The picture, and how often it changes |
| Fonts & Scale | `fonts` | Fonts and sizes |
| Motion | `motion` | Animations of the shell and the windows, the overview, hot corners |

## Displays and input

| Page | ID | What you change there |
| --- | --- | --- |
| Displays | `wm-outputs` | Arrangement, resolution, scale, night light, brightness |
| Keyboard | `wm-keyboard` | Layouts, typing, accessibility, the cursor |
| Mouse & Touchpad | `wm-pointer` | Mouse, touchpad, gestures, trackpoint |
| Keyboard Shortcuts | `wm-binds` | Shortcuts, app shortcuts, modes |

## Notifications and power

| Page | ID | What you change there |
| --- | --- | --- |
| Notifications | `notifications` | How they show, Do Not Disturb |
| OSD | `osd` | The toast for volume and brightness |
| Battery & Power Mode | `power-battery` | Charge limit, power mode, alerts, what pauses on battery |
| Idle & Power | `idle` | When to dim, lock, turn the screens off and sleep |

## Privacy, time and language

| Page | ID | What you change there |
| --- | --- | --- |
| Privacy | `privacy` | What each app may do, the screen share picker |
| Passwords | `passwords` | The passwords kept in your keyring |
| Login & Lock Screen | `lock` | Their background, clock and look |
| MCP | `mcp` | What an AI assistant may do through [MCP](/mcp/) |
| Date & Time | `date-time` | Time zone, network time, 12 or 24 hours |
| Language & Region | `region` | Language, formats, console keymap |

## Desktop

| Page | ID | What you change there |
| --- | --- | --- |
| Bar | `bar` | The layout of the bar, its buttons and dropdowns |
| Dock | `dock` | The dock |
| Warning Levels | `thresholds` | When CPU, memory, disk and battery turn to a warning |
| Windows | `wm-windows` | Gaps, borders, focus, floating windows |
| Shadow & Blur | `wm-effects` | Shadows and blur |
| Tiling & Tabs | `wm-tiling` | Layout of new workspaces, tabs |
| Rules & Session | `wm-session` | Window rules, environment, Xwayland |

## Bar items

| Group | IDs |
| --- | --- |
| Status | `audio`, `background-apps`, `battery`, `bluetooth`, `brightness`, `control-center`, `cpu`, `dashboard`, `idle-inhibit`, `keybind-mode`, `keyboard-input`, `microphone`, `netstat`, `network`, `nightlight`, `notification-bell`, `power`, `power-profiles`, `ram`, `storage`, `systray` |
| Media | `cava`, `media`, `recorder`, `screenshot` |
| Productivity | `agent-sessions`, `bitwarden`, `clock`, `custom`, `focus-session`, `mail`, `separator`, `todos`, `treeman`, `weather`, `world-clock` |
| Workspaces & Windows | `minimized-windows`, `window-title`, `workspaces` |

A bar item's page only sets how the item looks and acts in the bar. Where the feature
itself has a page, a **Related** link at its foot opens it. Every option is in the
[config reference](/shell/config/).

## Pages that change the system

These act at once on the system, not on a config file.

<Shot name="settings-users" alt="The Users page: your picture and name, your password, and the other users" themed />

| Page | What else it does |
| --- | --- |
| Users | Changing your password also re-keys the keyring. Administrators add users with a first password, change another's name, type or password, and remove them, keeping or deleting their home folder |
| Wi-Fi & Network | Connects to networks in range and hidden ones, shows the wired link's speed and address, switches VPN profiles, adds, edits and removes them, and imports a WireGuard `.conf`. Sign in to enterprise networks from the bar's network menu |
| Battery & Power Mode | Shows charge, time left and health. Picks the charge limit and the services, containers and timers [Power](/power/) pauses on battery, and shows which are paused and what failed |
| Bluetooth | Sets the name other devices see and pairs nearby ones, answering the PIN or passkey on the page |
| Date & Time | Finds a time zone on a map or by city, country or abbreviation |
| Language & Region | Sets the system language, the console keymap, the login screen's keyboard layout, and your date, number, currency, measurement and paper formats |
| Login Items | Lists autostart entries and your systemd services |
| Passwords | Filters, reveals, copies, adds and deletes keyring items, and sets how long until a reveal asks for the password again |
| Privacy | Switches an app's background and notification grants, and revokes others. GameMode and realtime are read-only. Links to the online lyrics, which send every track played to lrclib.net |
| Login & Lock Screen | **Apply to login screen** sends the settings to the [login screen](/login/), and the footer says whether they were applied |
| Notifications | **Send Test Notification** shows one with the settings on the page |
| OSD | **Show OSD** shows a volume toast; each preset's **Show** names the `lysctl widget toast --preset` line that does the same |
| Displays | [Tries a layout](/settings/guide/window-manager#arrange-your-displays) before it keeps it |

::: details What each page needs

| Page | Needs |
| --- | --- |
| Users | The `lys-users` service. Changing other accounts takes an administrator's password; fingerprints take fprintd |
| Wi-Fi & Network | NetworkManager |
| Battery & Power Mode | [lys-power](/power/) |
| Bluetooth | BlueZ |
| Date & Time, Language & Region | systemd-timedated and systemd-localed |
| Sound | PipeWire's PulseAudio server, or PulseAudio |
| Passwords | A Secret Service, such as [lys-secrets](/secrets/) |
| Privacy | xdg-desktop-portal |
| Login & Lock Screen | [lys-login](/login/) as the display manager |
| Displays | A compositor with wlr-output-management |
:::

::: details When you remove a user
Removing an account with its home folder removes its mail in `/var/mail` too. The files in
`/etc` are backed up first, beside themselves with a trailing `-`, as `/etc/passwd-`.
:::

## Pages or rows that are missing

- With only the shell or only the window manager installed, the other's rows are hidden,
  and a page left with nothing to show is gone, in search too.
- A row that has no effect is greyed out or hidden, as the dock's rows while the dock is
  off. Searching for a hidden row lands on the row that hides it.
- **External monitors** on the Brightness page needs the `i2c-dev` module loaded, and you
  in the `i2c` group. The line beneath it says which is missing.
- "No fingerprint reader found" greys out the hands on the Users page.

::: details How some controls work
- **Times** are picked from common durations. **Custom…** takes any other.
- **Displays** are chosen from a list. One that is not connected stays until you remove it.
- **Lists where the order counts** have a switch for each item, which moves up or down.
- **The CPU temperature alarm** on the Dashboard page has two stops, for warning and error.
  The dashboard's other colors come from Warning Levels.
:::

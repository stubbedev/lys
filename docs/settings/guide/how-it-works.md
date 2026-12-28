# How it works

What is behind [Settings](/settings/). It holds no copy of the shell's or the window
manager's config rules: each one's parser is the single source of truth.

## The shell's config

lys-settings reads lys-shell's config through the packages of
[lys-desktop](/desktop/), built from the same commit as the shell:

| Package | Used for |
| --- | --- |
| `desktop/config` | Fields, defaults, config layers and runtime overrides |
| `desktop/styling`, `desktop/shell/apptheme` | The window's theme, matching the shell |
| `desktop/i18n` | Field labels; the app's own messages sit on top |
| `desktop/settingspage` | The launcher contract below |
| `desktop/shell/barview` | The previews: the bar and a bar item's button, drawn by lys-shell's own code from the config being edited, every module holding sample state |
| `desktop/shell/osdview` | The OSD preview: the toast Show OSD flashes, drawn by lys-shell's own code where `osd.position` puts it |
| `desktop/shell/notifyview` | The notification preview: the popup Send test notification sends, drawn by lys-shell's own code where `popup-position` puts it |
| `desktop/shell/lockview` | The lock screen preview: lys-login's own lock screen or greeter drawn from the config being edited, its background blurred as lys-login blurs it, at a fixed moment for sample accounts, with a sample track, battery charge and the fingerprint prompt where the config shows them |
| `desktop/shell/cavaview` | The Cava preview: lys-shell's own visualizer drawn from the config being edited, in its style, direction, bars and colour, holding a sample frame |
| `desktop/shell/launcherview` | The launcher preview: lys-shell's own panel drawn from the config being edited where `launcher.location` puts it, at its width and lines, with its mode tabs, font and a chosen style preset, listing sample apps a test query filters |

## The window manager's config

lys-settings does not link lys-wm. It runs the `lys-wm` on `PATH`, and asks the
running one to reload over its [socket](/wm/ipc):

| Command | Gives |
| --- | --- |
| `lys-wm --config-schema` | Every key, with its choices, bounds, format and default |
| `lys-wm --default-config` | The built-in config, which applies under the overrides when there is no `config.yaml` |
| `lys-wm --check-config --runtime <file>` | Whether a reload would accept the override file over the real config, and why not |

lys-wm merges overrides over `config.yaml`, or over its built-in config when there
is none: mappings key by key, scalars and lists whole.

## What a change to the window manager does

1. The override file is read fresh, so hand edits made while the window is open
   are kept.
2. Only the bytes of the key's value change. Comments, blank lines and key order
   stay.
3. The result is written to a temporary file beside it and checked with
   `lys-wm --check-config --runtime <file>`, over the real `config.yaml`.
4. If the file changed during the check, the change starts over, up to three tries.
5. The override file is replaced atomically, keeping its mode.
6. A running lys-wm is asked over its socket to read it, and what it did not apply
   of its config is on the page. With no lys-wm running, the page says the change
   is saved for the next one.

Changes made in quick succession to the same key are written once.

A change lys-wm refuses leaves the file and the session unchanged, and the message on the
page names the file and line. A new or edited card (a bind, rule, output or gesture) is
checked before it is written.

### Values shown

A key without an override shows the value lys-wm uses: its built-in config, else
its schema's default. The acceleration profile is one such key per device class:
**Mouse** shows `flat` and **Touchpad** `adaptive` until either is changed. Keys
lys-wm leaves to the system, such as the keyboard layout or a touchpad setting
libinput decides, show **Inherited**. The focus border
defaults to `accent`, which follows the desktop accent set on the **Theme** page.

A value written by hand that its control cannot show, such as a word where a list
belongs, stays in the file as it is; the row says what it holds until it is reset
or set again.

Without a `config.yaml`, lys-wm's built-in config applies under the overrides, so
its default binds keep working.

A key that `config.yaml` sets and a control takes away, such as the profile a
drawn acceleration curve replaces, is overridden with `null`, which lys-wm reads
as unset; a key only the override file sets is removed from it.

An acceleration curve replaces the profile: it is the pointer's speed at each multiple of
the step, written as `accel_points`, starting from the line of a pointer that moves as far
as the device. While it is in use the profile row is hidden. A curve the editor cannot read
is kept and marked.

A device's own values go to [`input.devices`](/wm/config#input_devices) under its name and
win over its class for that device alone. Forgetting a device clears only the keys of that
page.

The terminals picked for swallowing are written as
[`swallow.terminals`](/wm/config#swallow), matching exactly their app ids:
`^(com\.mitchellh\.ghostty|org\.wezfurlong\.wezterm)$`. A pattern written by hand that no
list of apps expresses is shown as written and kept until **Replace with a list** clears it.

`lid_action`'s default, Same as Sleep, makes the lid sleep the way `idle.suspend-action`
says, and follows it as soon as it changes.

### Limits

- **A read-only override file** is not written. The page names it, and the link's
  target when it is a link.
- **A writable link** is written through and stays a link.
- **A dangling link** is an error.
- **YAML anchors and aliases**: an edit through one is refused, naming the line.
  Change it by hand.
- **A file that does not parse** is not written; the page shows the error.
- **Lists and multi-form keys** (`binds`, `rules`, `outputs`, a gradient border) are
  written whole: changing one item overrides the whole value.

### Displays

The Displays page works over wlr-output-management. **Keep** writes the layout to `outputs`,
matching each monitor by its description when known, else by connector.
[`primary_output`](/wm/config#primary_output) is matched the same way. Only a display that
is on can be made primary, and as the key names one display, making another primary moves
the mark.

### Shortcuts

Each bind reads as what it does, with its chord as keycaps beside it: the action
lys-wm names with its arguments filled in, such as *Switch to workspace 3* or
*Move window left*, *Launch Firefox* for a command an installed app is started
with, or the bind's own `description` when it has one. An action lys-wm does not
know reads as written and is marked **Unknown action**.

Binds are grouped by what they are for: **Windows**, **Workspaces**, **Layout**,
**Apps**, **Screenshots**, **Media**, **System**, and **Custom** for an action
lys-wm does not know. An app's bind counts as a screenshot or media one by its
key (Print, the volume, media and brightness keys) or by the program it runs
(such as `grim`, `wpctl` or `playerctl`). The search field above finds a bind by
what it does, its group, its action as written or its keys.

Each mode (`submaps`) follows the groups as one of its own, headed by its name
and the chord that enters it, a recorder writing the bind `submap <name>`; a
mode no bind enters says so. Its binds are listed under it and edited like any
other. **Add mode** asks for a name and the chord that enters it, and writes
the mode with `Escape` leading back out (`submap reset`) beside the bind
entering it, in one change lys-wm checks first. A name already taken, or
`reset` (which leaves every mode), is refused, as is a chord another bind holds.
Renaming a mode renames every bind entering it, in the binds and in other modes,
keeping the rest of each bind. Deleting one asks first, then drops it and every
bind entering it. A mode `config.yaml` or the built-in config defines cannot be
removed by an override, so a deleted one is written as `name: null`, which
lys-wm reads as a mode with no binds and the table leaves out.

A bind's action is picked from lys-wm's actions, grouped the same way, and its
arguments are set by the form lys-wm describes for that action: a direction or
other fixed choice is a row of segments or a dropdown, a workspace a number or a
name, a word such as `follow` a switch, and the command of `exec` the command
picker with its app picker. Arguments outside the action's form stay editable
as text and are marked **Not a form of this action**; an action whose form the
editor does not build (`debug`) takes its arguments as text.

A chord bound twice is marked on every row that holds it, naming the other: two
binds in one list (with **Replace** to keep this one), a bind and a submap's
bind (*Close window in mode resize*; while that mode is on, its bind wins), or an
app shortcut and a bind or submap.

A bind that differs from lys-wm's built-in ones (`lys-wm --default-config`) has a
reset button that puts it back: to the built-in bind it repeats with other flags
or description, else to the built-in bind doing its action on a chord no bind
holds, else to the built-in bind on its chord. A bind of your own, with no
built-in one to go back to, has none.

## The launcher

lys-shell's launcher runs `lys-settings --list-pages`. It prints every page and
each setting's path, title and keywords as JSON, in the desktop's language,
without a session and without reading any config. The launcher opens a page with
`--page <id>` and a setting with `--setting <path>`. The window focuses the
setting's control and highlights its label, in the running window when there is
one. Search synonyms for a row are a `.keywords` attribute on its label in the
locale files.

## Editors

A row's editor comes from its field's type: lys-shell's field type (`Monitor`,
`IconTheme`, `Directory`, `Command`, `Secret`, `StrftimeFormat`, ...) or the
`format` lys-wm's schema gives a key (`lys-wm-color`, `lys-wm-font-file`,
`lys-wm-xkb-layout`, ...).

Where the system can list the values, the editor offers the list, with special
values (`auto`, `primary`, the default) first:

- connected outputs from `/sys/class/drm` and DRM cards under `/dev/dri`;
- icon and cursor themes;
- xkeyboard-config layouts, variants, options, models and rules;
- network interfaces and hwmon sensors;
- audio sources;
- PAM services in `/etc/pam.d`;
- font files, programs on `PATH` and terminal emulators.

The entry still accepts any value; one the list lacks is kept and marked as not
found. A format field offers its placeholders and previews the result.

## System pages

What the pages that act on the system talk to:

| Page | Through |
| --- | --- |
| Users | passwd database, lys-users (D-Bus), PAM, fprintd |
| Wi-Fi & Network | NetworkManager, rfkill |
| Battery & Power Mode | lys-power, systemd |
| Bluetooth | BlueZ |
| Date & Time | systemd-timedated |
| Language & Region | systemd-localed; your own formats in `~/.config/locale.conf` |
| Sound | PulseAudio protocol |
| Login Items | Autostart directories, systemd user manager |
| Default Apps | `mimeapps.list` |
| Passwords | Secret Service |
| Privacy | xdg-desktop-portal permission store |
| Login & Lock Screen | `/run/lys-login/apply.sock` |
| Notifications | org.freedesktop.Notifications |
| OSD | lys-shell |
| Displays | wlr-output-management |

- **Bluetooth:** the page's pairing agent answers only the pairing the page starts;
  lys-shell stays BlueZ's default agent for requests from other devices.
- **Wi-Fi & Network:** VPN profiles may be WireGuard or any installed NetworkManager VPN
  plugin, with each plugin's fields checked as they are filled and a key = value editor for
  the rest. The secret agent that answers NetworkManager for enterprise networks is the
  bar's network menu.
- **Battery & Power Mode:** the units to pause are picked from those systemd has loaded, the
  system's and your own.
- **Login & Lock Screen:** lys-login's display manager asks polkit when you are not the
  logged-in user. The footer says whether the settings were applied, invalid, not
  authorized, or the authentication was dismissed, and whether the login screen has changes
  not applied yet. The last applied settings are kept in
  `~/.local/state/lys-settings/greeter-applied.yaml`.
- **Language & Region:** the login screen's keyboard layout is copied from lys-wm.

### Users

The accounts are read from `/etc/passwd`, `/etc/group` (administrators are in `wheel`, else
`sudo`) and the `UID_MIN`–`UID_MAX` of `/etc/login.defs`. A change goes to the `lys-users`
system service (`dev.stubbe.lys.Users1` on the system bus), whatever the display manager. It
asks polkit first:

| Action | For |
| --- | --- |
| `dev.stubbe.lys.settings.users.self` | Your own name and picture, allowed in an active session |
| `dev.stubbe.lys.settings.users.others` | Other accounts, with an administrator's password |

The service edits the files in Go, under `/etc/.pwd.lock`. Each changed file is first backed
up beside itself with a trailing `-` (`/etc/passwd-`, `/etc/shadow-`, …) as the shadow tools
do, then replaced atomically with its owner, mode and SELinux label. After every change it
has a running nscd forget its passwd and group caches.

A new account gets ranges in `/etc/subuid` and `/etc/subgid` as useradd gives them: the
`SUB_UID_*` and `SUB_GID_*` of `/etc/login.defs`, where those files exist and no `subid` NSS
module keeps them. Never on NixOS, whose activation rewrites both. They are removed with the
account.

Removing an account with its home folder removes its mail spool too (`MAIL_DIR/<login>`,
`/var/mail` by default). The unit may write only `/var/spool/mail` and `/var/mail`, so a
`MAIL_DIR` elsewhere needs a `ReadWritePaths=` drop-in.

Pictures go to `/var/lib/lys/avatars/<login>`, where the greeter reads them.

## Icons

The icons the pages use are installed under `share/lys-settings/icons`, which the
app adds to its icon search path. No file is shared with lys-shell's package.

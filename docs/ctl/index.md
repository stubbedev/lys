# CLI

`lysctl` does from a terminal, a script or a key what you do on the desktop with
the mouse. Every command is a noun and a verb: `lysctl audio mute`.

<Shot name="ctl-first-steps" alt="A terminal with the network, the windows, the song that plays and the Wi-Fi networks, each printed by a command" />

Copy what you need, or start with the [first steps](./guide/getting-started).
The headings link to all commands of a noun.

## Sound and music

```sh
lysctl audio volume +5                  # louder
lysctl audio mute toggle
lysctl audio mute toggle --input        # the microphone
lysctl audio volume 30 --app Firefox    # one app
lysctl audio use "HDMI Audio"           # play through another device
lysctl media toggle                     # play or pause
lysctl media next
```

More: [`audio`](/ctl/reference/audio), [`media`](/ctl/reference/media).

## Screenshots and recordings

```sh
lysctl capture region                   # drag an area, or click a window
lysctl capture output                   # the whole display
lysctl capture text                     # copy the text in an area
lysctl capture color --copy             # pick a color
lysctl capture toggle                   # start or stop a recording
```

More: [`capture`](/ctl/reference/capture).

## Displays and light

```sh
lysctl output brightness +10
lysctl output night-light toggle
lysctl output scale eDP-1 1.5
lysctl output mirror HDMI-A-1 eDP-1     # the projector shows the laptop
lysctl wallpaper set beach.jpg
```

More: [`output`](/ctl/reference/output), [`wallpaper`](/ctl/reference/wallpaper),
and the [displays guide](/wm/guide/displays).

## Windows and workspaces

```sh
lysctl window list
lysctl window float toggle
lysctl window place right               # half the screen
lysctl window move-to-workspace 3
lysctl workspace focus 3
lysctl compositor overview toggle
```

More: [`window`](/ctl/reference/window), [`workspace`](/ctl/reference/workspace),
and [Arrange windows](/wm/guide/windows).

## Notifications and focus

```sh
lysctl notification create "Tea is ready"
lysctl notification dnd toggle          # do not disturb
lysctl notification dnd --until 17:30
lysctl focus start --for 45m            # a focus session
```

More: [`notification`](/ctl/reference/notification), [`focus`](/ctl/reference/focus).

## Wi-Fi and Bluetooth

```sh
lysctl wifi list
lysctl wifi connect Lighthouse --passphrase -    # asks for it
lysctl bluetooth list
lysctl bluetooth connect "Harbour Headphones"
lysctl network airplane toggle
```

More: [`wifi`](/ctl/reference/wifi), [`bluetooth`](/ctl/reference/bluetooth),
[`network`](/ctl/reference/network), [`vpn`](/ctl/reference/vpn).

## Lock, sleep and power

```sh
lysctl session lock
lysctl session suspend
lysctl idle on 1h30m                    # keep the screen awake that long
lysctl power profile next
lysctl power full                       # charge to 100% until the next unplug
```

More: [`session`](/ctl/reference/session), [`idle`](/ctl/reference/idle),
[`power`](/ctl/reference/power).

## Files and the clipboard

```sh
lysctl file search invoice --in ~/Documents
lysctl file trash old-notes.txt
lysctl file eject STICK
lysctl clipboard list
lysctl clipboard copy "See you at 8"
```

More: [`file`](/ctl/reference/file), [`clipboard`](/ctl/reference/clipboard).

## Apps

```sh
lysctl app start firefox https://example.org
lysctl app default .pdf                 # what opens a PDF
lysctl app default https: firefox       # open links in Firefox
```

More: [`app`](/ctl/reference/app).

## Mail and calendar

```sh
lysctl mail list --unread
lysctl mail search tickets
lysctl mail send sam@example.org --subject "The report" --text "Here it is." --attach report.pdf
lysctl calendar next
lysctl calendar create lunch with Ana friday 12:30 at Noma
lysctl todo create buy milk monday
lysctl todo edit "buy milk" tuesday
lysctl contact search ada
lysctl note create "# Groceries"
lysctl note search flour
```

<Shot name="ctl-mail" alt="A terminal with the messages of the inbox, and a search that finds one of them" />

More: [`mail`](/ctl/reference/mail), [`calendar`](/ctl/reference/calendar), [`todo`](/ctl/reference/todo),
[`contact`](/ctl/reference/contact), [`note`](/ctl/reference/note).

## Coding agents

```sh
lysctl agent run "Why does the build fail?"
lysctl agent list --project ~/work/shop
lysctl agent watch                      # the list again whenever it changes
lysctl agent show 3kq                   # the beginning of an id is enough
lysctl agent models
```

More: [`agent`](/ctl/reference/agent), [Work with agents](/agents/window).

## Settings

```sh
lysctl config list
lysctl config get bar.location
lysctl config set bar.location bottom
lysctl config reset bar.location
```

More: [`config`](/ctl/reference/config) and
[Editing config](/shell/guide/editing-config).

## Where to go next

| Page | What it is for |
| --- | --- |
| [First steps](./guide/getting-started) | Finding a command, reading and setting with it, completions |
| [Keys, clicks and the bar](./guide/keys-and-clicks) | Put a command on a key, a click or in the bar |
| [Scripts](./guide/scripts) | JSON, following changes, exit statuses, running without questions |
| [Moving from the old commands](./reference/former-commands) | What took over each command that `lys-shell`, `lys-wmctl` and the others had |
| [Reference](/ctl/reference/) | A page for each noun: its commands, their options and the fields of their JSON |

## Install

`lysctl` is in the `lys-ctl` package, and comes along with the Shell.

::: code-group

```nix [NixOS and home-manager]
# with lys.nixosModules.lys-ctl or lys.homeModules.lys-ctl imported
programs.lys-ctl.enable = true;
```

```sh [Go]
go install github.com/stubbedev/lys/ctl/cmd/lysctl@latest
```

:::

| System | How |
| --- | --- |
| NixOS and home-manager | The modules of `lys-wm` and `lys-shell` install it too |
| Debian, Ubuntu and Fedora | The `lys-ctl` package of the [release](/install/). `lys-shell` needs it, and `lys-wm` recommends it |
| Other systems | The `lys-ctl` tarball of the release, or `go install` |

The packages bring its completions for bash, fish and zsh, and its manual page,
`man lysctl`.

::: details A rofi command for scripts
`programs.lys-ctl.rofi = true` also installs a `rofi` command that is lysctl's
launcher, for scripts that call rofi. See
[rofi mode](/shell/guide/launcher-scripts#rofi-mode).
:::

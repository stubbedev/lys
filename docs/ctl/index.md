# lysctl

lysctl is the lys desktop from a terminal, a script or a key: the volume, the
windows, the network, the mail, the wallpaper and the rest, over the services
the desktop runs. It is one command with one form, a noun and a verb:

```sh
lysctl audio volume +5
lysctl window list
lysctl wifi connect Home
```

| Page | What it is for |
| --- | --- |
| [First steps](./guide/getting-started) | Finding a command, reading and setting with it, completions |
| [Scripts](./guide/scripts) | JSON, following changes, exit statuses, running without questions |
| [Keys, clicks and the bar](./guide/keys-and-clicks) | Keybindings, click actions and modules of the bar |
| [Moving from the old commands](./reference/former-commands) | What took over each command that lys-shell, lys-wmctl and the others had |
| [Reference](/ctl/reference/) | A page for each noun: its commands, their options and the fields of their JSON |

## Install

lysctl is in the `lys-ctl` package.

| System | How |
| --- | --- |
| NixOS and home-manager | Import `lys.nixosModules.lys-ctl` or `lys.homeModules.lys-ctl` and set `programs.lys-ctl.enable = true`. The modules of lys-wm and lys-shell install it too. |
| Debian, Ubuntu and Fedora | Install the `lys-ctl` package of the [release](/install/). lys-shell needs it, and lys-wm recommends it. |
| Other systems | The `lys-ctl` tarball of the release, or `go install github.com/stubbedev/lys/ctl/cmd/lysctl@latest` |

The packages bring its completions for bash, fish and zsh, and its manual page,
`man lysctl`.

`programs.lys-ctl.rofi = true` also installs a `rofi` command that is lysctl's
launcher, for scripts that call rofi. See
[rofi mode](/shell/guide/launcher-scripts#rofi-mode).

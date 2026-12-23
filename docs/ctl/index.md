# lysctl

lysctl is the lys desktop from a terminal, a script or a key: the volume, the
windows, the network, the mail, the wallpaper and the rest, over the services
the desktop runs. It is one command with one form, `lysctl NOUN VERB`:

```sh
lysctl audio volume +5
lysctl window list
lysctl wifi connect Home
```

The [reference](/ctl/reference/) has a page for each noun, with its commands,
their options and the fields of their JSON.

## Install

lysctl is in the `lys-ctl` package.

| System | How |
| --- | --- |
| NixOS and home-manager | Import `lys.nixosModules.lys-ctl` or `lys.homeModules.lys-ctl` and set `programs.lys-ctl.enable = true`. The lys-wm modules install it too. |
| Debian, Ubuntu and Fedora | Install the `lys-ctl` package of the [release](/install/). The lys-wm package recommends it. |
| Other systems | The `lys-ctl` tarball of the release, or `go install github.com/stubbedev/lys/ctl/cmd/lysctl@latest` |

The packages bring its completions for bash, fish and zsh, and its manual page,
`man lysctl`.

`programs.lys-ctl.rofi = true` also installs a `rofi` command that is lysctl's
launcher, for scripts that call rofi. See
[rofi mode](/shell/guide/launcher#rofi-mode).

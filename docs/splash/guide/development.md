# Development

How to build and test the splash. [Developing lys](/development/) covers what every
component shares.

```sh
nix develop .#splash
go build ./splash/cmd/lys-splash
just in splash test                    # the unit tests
just gates splash                      # what CI runs
just packages lys-splash               # the package: outputs out and compat
just in splash plymouth-client         # nixpkgs' plymouth client against the server
just splash::initramfs-tools-checks    # the initramfs-tools hook, which needs Docker
just checks splash-vms-greeter         # one VM check, which needs KVM
```

Do not start the daemon on your desktop: it takes the display from your session.

| Under `splash/` | Holds |
| --- | --- |
| `cmd/lys-splash` | Picks the role; starts the daemon or the client |
| `internal/daemon`, `internal/ask` | The life of the splash from boot to quit; prompts and passwords |
| `internal/server`, `client`, `protocol` | plymouthd's socket and plymouth's command line |
| `internal/theme`, `internal/kms` | `theme.yaml` and the frames; the outputs they are shown on |
| `internal/console`, `key`, `keymap` | The virtual terminal and the keyboard |
| `units/`, `initramfs-tools/` | What starts it, on systemd and on Debian's initramfs |

| VM check | Covers |
| --- | --- |
| `splash-vms-greeter` | A boot, and the hand-over to the login screen and the session |
| `splash-vms-luks`, `splash-vms-luks-headless` | Encrypted disks, with a display and without |
| `splash-vms-firmware` | From the firmware's framebuffer to the graphics driver |

The expected frames are `internal/theme/testdata/golden`, and this manual shows them as
its pictures. The grid and the logo are in `desktop/splashframe`, because the login
screen draws the same first frame.

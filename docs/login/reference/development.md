# Development

How to build and test the login and lock screens. [Developing lys](/development/)
covers what every component shares.

```sh
nix develop .#login
go build ./login/cmd/lys-login ./login/cmd/lys-login-daemon
just in login test                    # the tests, those with a display skipped
just gates login                      # what CI runs
just checks login-vms-greeter         # one VM check, which needs KVM
just login::distro-vm debian          # install the .deb and log in, in a VM
```

| Under `login/` | Holds |
| --- | --- |
| `cmd/lys-login` | The login screen, the lock screen and the kiosk under greetd |
| `cmd/lys-login-daemon`, `internal/dm` | The display manager: VTs, workers, PAM sessions, upgrades |
| `internal/greeter`, `internal/lock` | The two screens; `internal/screen` is what they share |
| `internal/auth`, `internal/fprint` | PAM conversations and fprintd |
| `internal/kiosk` | The `lys-wm` config the login screen runs in |
| `greeterconfig`, `cursorrecord`, `dmsocket` | What Settings and `lysctl` use |

| VM check | Covers |
| --- | --- |
| `login-vms-greeter` | A login, the hand-over to the session, accessibility |
| `login-vms-keyboard` | X11 sessions, keyboard layouts, the keyring |
| `login-vms-sessions` | The lock screen, switching users, upgrades |
| `login-vms-greetd` | The login screen under greetd |
| `login-vms-autologin` | Autologin, and the disk's passphrase for the keyring |

A VM has no Vulkan driver, so the checks set `LYS_WM_RENDERER=lavapipe`. The login
screen logs `greeter: ready:` when it can take keys. Wait for that line before a test
types.

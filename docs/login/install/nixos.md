# Install on NixOS

With the lys flake as an input ([NixOS](/install/nixos)), import
`lys.nixosModules.lys-login`. With
[the whole desktop](/install/nixos#the-whole-desktop), the login and lock screens
are on already.

## Display manager

```nix
programs.lys-login.greeter = {
  enable = true;
  settings = {
    styling.appearance = "dark";
    login.background-mode = "color";
    login.background-color = "#1e1e2e";
  };
};
```

The login screen is the `display-manager.service` after the next
`nixos-rebuild switch` and reboot. `settings` becomes `/etc/lys-shell/config.yaml`:
[Change the login screen](/login/guide/configuration). Sessions come from every
installed compositor.

## Lock screen

```nix
programs.lys-login = {
  enable = true;
  lock.enable = true;
};
```

`enable` (or `greeter.enable`) puts `lys-login` on the PATH. `lock.enable` adds
`lys-shell`, the [PAM service](/login/guide/pam#the-lock-screen-s-service) the
lock screen uses by default.

## The desktop's own `lys-wm`

The login screen runs in the flake's `lys-wm`. To use the one your desktop runs:

```nix
programs.lys-login.greeter.compositorPackage = config.programs.lys-wm.package;
```

## Fade in from the boot splash

```nix
programs.lys-login.greeter.splashPackage = config.boot.lys-splash.package;
```

With [Splash](/splash/) as boot splash, the login screen then fades in over the
splash's logo with no blank frame between them
([how](/login/reference/architecture#taking-over-from-the-splash)).

## Log in without typing

```nix
programs.lys-login.autologin.user = "sam";
```

See [Autologin](/login/guide/sign-in#autologin), and
[Fingerprint](/login/guide/sign-in#log-in-with-a-fingerprint) for the reader.

## On a virtual machine

`lys-wm` stops on a card without a Vulkan driver, such as a VM's virtio-gpu
without venus. Draw on the CPU instead:

::: code-group

```nix [Login screen only]
programs.lys-login.greeter.renderer = "software";
```

```nix [Login screen and sessions]
environment.sessionVariables.LYS_WM_RENDERER = "lavapipe";
```

:::

lavapipe is Mesa's CPU driver for Vulkan. It shares buffers through
`/dev/udmabuf`, which systemd grants the seat's sessions.

## Under greetd

```nix
programs.lys-login.greeter.displayManager = "greetd";
```

greetd then runs the login screen in the same `lys-wm` kiosk, started by
`lys-login kiosk`, with state owned by greetd's `greeter` user.

## Upgrades

`nixos-rebuild switch` never restarts the display manager, so your session stays.
When it changed, the switch reloads it, which
[upgrades it in place](/login/reference/architecture#upgrading-in-place). If the
upgrade fails the old one keeps running, the switch exits 4 and lists
`lys-login-upgrade-failed.service`, whose status has the reason.

::: details What the module sets up
- `lys-login-daemon` as `display-manager.service` with the flake's `lys-wm`.
- The `lys-login`, `lys-login-autologin` and `lys-login-fingerprint`
  [PAM services](/login/guide/pam), with `pam_fprintd` off in `lys-login`.
- The `lys-greeter` user and `/var/lib/lys-greeter`.
- With `splashPackage`, a unit that conflicts with `lys-splash-quit.service`,
  which `multi-user.target` no longer wants, so a switch leaves the session
  alone. It runs `lys-splash deactivate` before `lys-wm` starts, and the daemon
  runs `lys-splash quit --retain-splash` once the first frame is presented.
- A login that [does not wait for the network](/login/reference/architecture#logging-in-before-the-network).
:::

## Options

All under `programs.lys-login`.

| Option | Type | Default | Effect |
| --- | --- | --- | --- |
| `enable` | bool | `false` | `lys-login` on the PATH. |
| `package` | package | the flake's `lys-login` | The `lys-login` package. |
| `autologin.user` | null or string | `null` | Account logged in once per boot before the first login screen ([Autologin](/login/guide/sign-in#autologin)). Requires `displayManager = "lys-login"`. |
| `autologin.session` | null or string | `null` | Session id to start (a session file's name, `-x11` suffix for X11); null takes the last session, else the first. |
| `lock.enable` | bool | `false` | Declare `lys-shell`, the lock screen's PAM service. |
| `greeter.enable` | bool | `false` | Run the greeter via `greeter.displayManager`. |
| `greeter.displayManager` | `"lys-login"` or `"greetd"` | `"lys-login"` | `lys-login`: the daemon on `greeter.vt`. `greetd`: greetd running `lys-login kiosk`. Both show the greeter in the `lys-wm` kiosk. |
| `greeter.compositorPackage` | package | the flake's `lys-wm` | `lys-wm` for the greeter kiosk, under either display manager. |
| `greeter.splashPackage` | null or package | `null` | Splash, when it is the boot splash. |
| `greeter.vt` | positive int | `1` | VT the daemon runs on. |
| `greeter.settings` | YAML | `{}` | Written to `/etc/lys-shell/config.yaml` when non-empty. |
| `greeter.session.dirs` | list of strings | NixOS `wayland-sessions` | Directories of Wayland session files. |
| `greeter.session.x11Dirs` | list of strings | NixOS `xsessions` | X11 session files, started through `startx` (needs it on the PATH, e.g. `services.xserver.enable`). `[]` disables X11. |
| `greeter.session.command` | string | `""` | Fallback session offered as "Custom"; the only entry when no session files exist. |
| `greeter.session.environment` | list of strings | `[]` | Extra `KEY=value` for every session. |
| `greeter.renderer` | `"auto"` or `"software"` | `"auto"` | `software` needs no GPU driver: the greeter draws on the CPU, `lys-wm` renders with Vulkan on lavapipe (`LYS_WM_RENDERER=lavapipe`). Sessions are not affected. |
| `greeter.graphicsWrapper` | list of strings | `[]` | greetd only: command prefix around the launch, e.g. nixGL. |

Evaluation fails when no session can be offered, when `autologin.user` is set
under greetd, or when `graphicsWrapper` is set under the daemon.

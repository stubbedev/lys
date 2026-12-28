# Install on other systems

Install the display manager from the release archive, or run only the login screen
under greetd.

## Display manager from the archive

1. Download `lys-login-<version>-<arch>-linux.tar.gz` (`x86_64`, `aarch64`) and
   the window manager's archive from the
   [latest release](https://github.com/stubbedev/lys/releases/latest). The unit
   expects `/usr/bin/lys-login-daemon`, `/usr/bin/lys-login` beside it and
   `/usr/bin/lys-wm`.
2. From the unpacked directory, install the files and make the user and
   directories:

   ```sh
   sudo install -m 0755 lys-login lys-login-daemon /usr/bin/
   sudo install -m 0644 lys-login.service /usr/lib/systemd/system/
   sudo install -D -m 0644 lys-login.sysusers /usr/lib/sysusers.d/lys-login.conf
   sudo install -D -m 0644 lys-login.tmpfiles /usr/lib/tmpfiles.d/lys-login.conf
   sudo install -D -m 0644 dev.stubbe.lys.login.policy /usr/share/polkit-1/actions/dev.stubbe.lys.login.policy
   sudo systemd-sysusers lys-login.conf
   sudo systemd-tmpfiles --create lys-login.conf
   sudo systemctl daemon-reload
   ```

3. Write `/etc/pam.d/lys-login`, `lys-login-fingerprint` and `lys-shell` (and
   `lys-login-autologin` for autologin) from the closest files under `pam/`:
   [PAM services](/login/guide/pam).
4. Make it the display manager and reboot:

   ```sh
   sudo systemctl disable gdm   # or your current display manager
   sudo systemctl enable lys-login
   ```

The archive holds the binaries, the unit, the sysusers and tmpfiles files, the
polkit action and both distributions' PAM files. The binaries use the standard
program interpreter.

## Greeter under greetd

```toml
# /etc/greetd/config.toml
[default_session]
command = "lys-login kiosk -- --config /etc/lys-shell/config.yaml --state /var/lib/lys-greeter/last-session"
user = "greeter"
```

Create the state directory:

```sh
sudo install -d -o greeter -g greeter -m 0700 /var/lib/lys-greeter
```

- The arguments after `--` are [`lys-login greet`'s](/login/reference/cli#lys-login-greet).
  `--compositor PATH`, before it, names `lys-wm` when it is not on the `PATH`.
- Sessions come from `wayland-sessions` and `xsessions` in each
  `$XDG_DATA_DIRS` directory (`/usr/local/share` and `/usr/share` when it names
  none); `--sessions DIR` and `--xsessions DIR` replace them, and
  `--no-sessions` and `--no-xsessions` leave a kind out.
- `-- sway` appends a fallback session offered as "Custom".
- There is no daemon, so `record-cursor` and the `lys-settings` apply button are
  unavailable, and `apply-config` needs root.
- [How it works](/login/reference/architecture#the-kiosk-under-greetd) has what
  `lys-login kiosk` does.

### home-manager

`lys.homeModules.lys-login` options, under `programs.lys-login`:

| Option | Type | Default | Effect |
| --- | --- | --- | --- |
| `enable` | bool | `false` | Install `lys-login`. |
| `package` | package | the flake's `lys-login` | The `lys-login` package. |
| `lock.enable` | bool | `false` | Warn with the steps to create the lock screen's PAM service. |
| `greeter.enable` | bool | `false` | Install the `lys-greeter-session` wrapper, and warn with the greetd setup left to do. |
| `greeter.compositorPackage` | package | the flake's `lys-wm` | `lys-wm` for the greeter kiosk. |
| `greeter.renderer` | `"auto"` or `"software"` | `"auto"` | `software` bakes the CPU and lavapipe variables into the wrapper's `lys-wm`. |
| `greeter.settings` | YAML | `{}` | Written to `$XDG_CONFIG_HOME/lys-shell/greeter.yaml`; copy it where the greetd user can read it. |

`lys-greeter-session` runs `lys-login kiosk` with that `lys-wm`, passing its
arguments to `lys-login greet`:

```text
lys-greeter-session --config /etc/lys-shell/config.yaml --state /var/lib/lys-greeter/last-session
```

### Rendering without a GPU

The login screen draws on the CPU when Vulkan is unavailable;
`LYS_UI_RENDERER=cpu` forces it. Its `lys-wm` stops on a card without a Vulkan
driver, such as a VM's virtio-gpu, unless it renders with lavapipe, Mesa's CPU
driver:

::: code-group

```sh [/etc/environment]
LYS_WM_RENDERER=lavapipe
```

```toml [greetd]
command = "env LYS_WM_RENDERER=lavapipe lys-login kiosk -- --config /etc/lys-shell/config.yaml --state /var/lib/lys-greeter/last-session"
```

```nix [home-manager]
programs.lys-login.greeter.renderer = "software";
```

:::

- `lys-wm` gets its environment from PAM (`pam_env`), not from the unit, so
  `/etc/environment` reaches the login screen and the sessions.
- The home-manager option sets both variables, for the wrapper's `lys-wm` and
  login screen.
- lavapipe needs `/dev/udmabuf`, which systemd grants to the seat's sessions.
- Mesa 25.0, Debian 13's, has a lavapipe that cannot draw into virtio-gpu's
  buffers; the Mesa in `trixie-backports` can.

On a non-NixOS host, run the nix-built package under
[nixGL](https://github.com/nix-community/nixGL) for GPU rendering:

```sh
nixGLIntel lys-greeter-session --config /etc/lys-shell/config.yaml --state /var/lib/lys-greeter/last-session
```

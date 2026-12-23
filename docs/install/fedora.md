# Fedora

Download the `.rpm` of each app you want from the
[latest release](https://github.com/stubbedev/lys/releases/latest). On
x86_64 they end in `.x86_64.rpm`, on aarch64 in `.aarch64.rpm`. The RPMs are
built for the current `fedora:latest`. Install them in one command, so dnf
resolves their dependencies together. lys-shell needs lys-ctl, the package of
`lysctl`:

```sh
sudo dnf install ./lys-wm-<version>-*.x86_64.rpm ./lys-shell-<version>-*.x86_64.rpm \
  ./lys-login-<version>-*.x86_64.rpm ./lys-settings-<version>-*.x86_64.rpm \
  ./lys-viewer-<version>-*.x86_64.rpm ./lys-files-<version>-*.x86_64.rpm \
  ./lys-power-<version>-*.x86_64.rpm ./lys-secrets-<version>-*.x86_64.rpm \
  ./lys-mail-<version>-*.x86_64.rpm ./lys-ctl-<version>-*.x86_64.rpm
```

lys-polkit has no `.deb` or `.rpm`: install it with
`go install github.com/stubbedev/lys/polkit/cmd/lys-polkit@latest`, or through
the flake ([Other systems](/install/other)), and copy its user unit from
`polkit/dist/lys-polkit.service.in` with `@bindir@` replaced.

The packages install binaries, units, PAM services and data files, and enable
nothing.

## Switch the display manager

```sh
sudo systemctl disable gdm   # or your current display manager
sudo systemctl enable lys-login
```

Reboot. The greeter offers the `lys-wm` session. With SELinux enabled,
`/usr/bin/lys-login-daemon` and `/usr/bin/lys-login` are labelled `xdm_exec_t`.
[lys-login on Debian, Ubuntu and Fedora](/login/install/packages) covers the
greeter's config, autologin and how to revert.

## Enable the session services

Disable any other Secret Service provider and polkit agent first, then:

```sh
systemctl --user enable lys-shell lys-secrets lys-polkit
```

They start with your next session. The lock screen uses the `lys-shell` PAM
service the lys-login package installs.

## Battery charging

On a laptop, enable lys-power's system service, after disabling TLP or any
other tool that sets the battery's charge thresholds:

```sh
sudo systemctl enable --now lys-power
```

## Boot splash

lys-splash ships a NixOS module and an initramfs-tools hook, but no dracut
module, so it does not run in Fedora's initramfs.

## Dependencies

Each package requires the libraries it loads and recommends the services it
talks to. The app pages list them:
[lys-wm](/wm/guide/install#fedora),
[lys-shell](/shell/guide/getting-started#runtime-dependencies),
[lys-login](/login/install/packages),
[lys-power](/power/#other-distributions),
[lys-secrets](/secrets/guide/getting-started#debian-ubuntu-fedora).

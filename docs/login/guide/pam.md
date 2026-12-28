# PAM services

PAM decides who may log in and unlock. Login runs a PAM conversation and shows
whatever PAM asks; it has no authentication of its own. The packages and the
NixOS module set the services up, so most people need nothing here.

## Test a service

Check that the lock screen can unlock you through a service, without a password:

```sh
lysctl login check-pam lys-shell
```

[pamtester](https://pamtester.sourceforge.net/) runs one with your password,
without logging out:

```sh
pamtester lys-shell "$USER" authenticate
```

## The lock screen's service

The lock screen uses `lys-shell`, or the service `login.lock.pam-service` names.
Debian, Ubuntu and Fedora packages install it, and NixOS declares it with:

```nix
programs.lys-login.lock.enable = true;
```

Elsewhere, create `/etc/pam.d/lys-shell`, or name an existing service in
`login.lock.pam-service`:

```text
auth     required   pam_unix.so
auth     optional   pam_gnome_keyring.so
account  required   pam_unix.so
password required   pam_unix.so
password optional   pam_gnome_keyring.so use_authtok
session  required   pam_unix.so
session  optional   pam_gnome_keyring.so auto_start
```

`pam_unix` must be `required`: `sufficient` skips the keyring lines. The keyring
lines are `optional` and do nothing without gnome-keyring (Debian package
`libpam-gnome-keyring`).

::: details What the packaged service holds
- **Debian, Ubuntu, Fedora**: `pam_unix` over `common-account` on Debian,
  `password-auth` on Fedora. `pam_fprintd` never sits in it, so a typed password
  is checked at once while the lock screen scans for a fingerprint itself.
  Fedora's `system-auth` carries `pam_fprintd` when authselect's
  `with-fingerprint` is on, which makes a typed password wait for the scan.
- **NixOS**: its gnome-keyring lines are enabled unless
  `services.lys-secrets.enable` is set.
- **home-manager**: `lock.enable` only prints the steps above.
:::

## Accounts from LDAP, SSSD or Kerberos

On Debian and Ubuntu, add the module's `auth` line after `pam_unix` in
`/etc/pam.d/lys-login`. The file does not include `common-auth`, because
`pam-auth-update` gives that `pam_fprintd` once `libpam-fprintd` is installed.

::: warning Keep `pam_fprintd` out of `lys-login`
It blocks the password until it times out. Login
[asks the reader itself](/login/guide/sign-in#log-in-with-a-fingerprint).
:::

## All services

| Service | Used by | PAM calls |
| --- | --- | --- |
| `lys-login` (`--service`) | Each login through the daemon | authenticate, account, credentials, open session |
| `lys-login` (`--service`) | The login screen's own session | credentials, open session |
| `lys-login-autologin` | [Autologin](/login/guide/sign-in#autologin) | as `lys-login`, authenticating with `pam_permit` |
| `lys-login-fingerprint` | A [fingerprint login](/login/guide/sign-in#log-in-with-a-fingerprint) | as `lys-login-autologin` |
| `login.lock.pam-service` | The lock screen | authenticate, account |

Under greetd, greetd authenticates with its own service.

The Debian, Ubuntu and Fedora packages install `lys-login`,
`lys-login-autologin`, `lys-login-fingerprint` and `lys-shell` into `/etc/pam.d`,
from
[`resources/pam/`](https://github.com/stubbedev/lys/tree/main/login/resources/pam).
The NixOS module declares them. On other systems, adapt one of those files.

## The display manager's service

It needs a session stack with `pam_systemd`, which registers the login screen and
each login with logind.

- **Debian, Ubuntu**: `pam_unix` for the password, then `common-account`,
  `common-session` and `common-password`.
- **Fedora**: `password-auth` and `postlogin`. authselect puts `pam_fprintd`
  in `system-auth` and `fingerprint-auth`, never in `password-auth`.
- **NixOS**: `security.pam.services.lys-login.startSession = true`, and
  `fprintAuth = false`, since `services.fprintd.enable` adds it to every service.

`lys-login-fingerprint` is `pam_nologin`, `pam_systemd_loadkey`, then
`pam_permit`; `lys-login-autologin` is `pam_systemd_loadkey`, then `pam_permit`.
Both take the account, session and password stacks of `lys-login`.

The PAM environment holds:

| Variable | Value |
| --- | --- |
| `XDG_SESSION_TYPE` | `wayland` for the login screen and Wayland sessions, `x11` for X11 sessions; a custom session is `wayland` unless `--env` overrides it |
| `XDG_SESSION_CLASS` | `greeter` or `user` |
| `XDG_SEAT` | `seat0` |
| `XDG_VTNR` | The session's VT |

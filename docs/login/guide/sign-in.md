# Fingerprint, autologin and keyring

Ways to get in without typing a password, and what they mean for the passwords
your apps have saved.

## Log in with a fingerprint

1. Turn on fprintd: `services.fprintd.enable = true;` on NixOS, or the
   `fprintd` package elsewhere.
2. Enrol a finger on Settings' **Users** page.
3. At the login screen, pick your user and touch the reader.

The password works at the same time; whichever comes first logs you in. Without a
reader or an enrolled finger, and with the lid closed, only the password does.

::: warning A finger opens no keyring
No password is typed, so the [keyring](#the-keyring) stays locked until you unlock
the lock screen with your password. The exception is an encrypted disk whose
passphrase is also the keyring's, as with [autologin](#autologin).
:::

To log in with the password alone, set this in
[the login screen's config](/login/guide/configuration#in-a-config-file):

```yaml
login:
  greeter:
    fingerprint: false
```

The lock screen has its own key, `login.lock.fingerprint`.

## Autologin

Logs one user in once per boot, before the first login screen. After a logout the
login screen shows.

::: code-group

```nix [NixOS]
programs.lys-login.autologin.user = "sam";
```

```ini [Debian, Ubuntu, Fedora]
# sudo systemctl edit lys-login
[Service]
Environment="LYS_LOGIN_DAEMON_ARGS=--vt 1 --service lys-login --greeter-user lys-greeter --compositor /usr/bin/lys-wm --splash /usr/bin/lys-splash --autologin sam -- --config /etc/lys-shell/config.yaml --state /var/lib/lys-greeter/last-session"
```

:::

The last session you used starts, or the first there is.
`programs.lys-login.autologin.session` or `--autologin-session` picks one.

### One passphrase for disk, login and keyring

With an encrypted disk whose passphrase is also your login password, the one
prompt at boot unlocks the disk, logs you in and opens the keyring. Nothing needs
setting: Login takes the passphrase systemd-cryptsetup left in the kernel's
keyring.

It does not work with a TPM unlock or initramfs-tools' cryptroot, which leave no
passphrase. The keyring then stays locked until you unlock the lock screen.

### Start locked

```yaml
login:
  lock:
    lock-on-start: true
```

In your own config. The session is up at once, and your password is asked for by
the lock screen, which also opens the keyring.

## The keyring

The password you log in or unlock with also opens the `login` collection of
[Secrets](/secrets/), or gnome-keyring. No PAM module is needed, and a changed
password is carried over to Secrets.

If apps still ask for a keyring password, look for the reason:

```sh
journalctl -b -u lys-login -p warning
```

| It says | Do |
| --- | --- |
| The keyring refused the password | Give the keyring your login password |
| Another program keeps the passwords, such as KeePassXC | Unlock it there |
| KWallet | Put `pam_kwallet` in the PAM stack: it takes a password from nowhere else |
| No provider | Install [Secrets](/secrets/) or gnome-keyring |

The password is handed to the keyring over a socket, never over D-Bus, a command line
or the environment.

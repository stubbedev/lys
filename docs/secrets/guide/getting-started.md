# Getting started

Secrets keeps the passwords your apps save, encrypted, and opens them when you log
in. Browsers, git, mail and other apps find it by themselves, through the
[Secret Service](https://specifications.freedesktop.org/secret-service-spec/latest/).

<Shot name="settings-passwords" alt="The Passwords page of Settings with the login keyring and its items" />

## Install

[The whole desktop](/install/) has it already. On its own:

### NixOS

```nix
imports = [inputs.lys.nixosModules.lys-secrets];
services.lys-secrets.enable = true;
```

Evaluation fails if `services.gnome.gnome-keyring.enable` is also set, or if
`sshAgent.enable` and `programs.ssh.startAgent` are both set.

### home-manager

```nix
imports = [inputs.lys.homeModules.lys-secrets];
services.lys-secrets.enable = true;
```

It does not check for gnome-keyring; turn that off yourself. Both modules have the
same [options](/secrets/guide/configuration#nix-options).

### Debian, Ubuntu, Fedora

Install the `.deb` or `.rpm` from the
[latest release](https://github.com/stubbedev/lys/releases/latest), then:

```sh
systemctl --user enable --now lys-secrets
```

::: details Start it when an app first asks
Copy the D-Bus activation files:

```sh
install -D -m 0644 -t ~/.local/share/dbus-1/services/ \
  /usr/share/lys-secrets/org.freedesktop.secrets.service \
  /usr/share/lys-secrets/dev.stubbe.lys.Vault1.service
```
:::

### Other distributions

From the archive of the release (`x86_64` or `aarch64`):

```sh
tar xzf lys-secrets-<version>-<arch>-linux.tar.gz
cd lys-secrets-<version>-<arch>-linux
sudo install -m 0755 lys-secrets /usr/bin/lys-secrets
sudo install -m 0644 lys-secrets.service /usr/lib/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now lys-secrets
```

The unit expects `/usr/bin/lys-secrets`. For GnuPG, use `lys-secrets pinentry` as the pinentry.

## Check it

```sh
journalctl --user -u lys-secrets -b
```

The log says `serving org.freedesktop.secrets and dev.stubbe.lys.Vault1`. If it
says `org.freedesktop.secrets is already served by <owner>`, turn that other
keyring off; until then only the Bitwarden vault works.

::: warning Passwords in gnome-keyring are not imported
Your apps ask for theirs again once Secrets has taken over.
:::

## Open the keyring

Log in through [Login](/login/), or unlock its lock screen, with your password.
The first time, that creates the `login` keyring with the same password, and your
apps save to it. From then on, logging in opens it.

With another login manager, the keyring asks for its password when an app first
needs it.

::: details An app saved something before the first login through Login
Secrets then asks for a new password and creates a separate default keyring. Your session
password does not open that one, and it stays the default.
:::

## See, add and delete passwords

Settings' **Passwords** page lists every keyring and its items: show, copy, add or
delete one, lock a keyring, or change its password. In a terminal:

```sh
lysctl secret list
lysctl secret set "Router" -     # asks for the password
lysctl secret get "Router"
lysctl secret remove "Router"
```

Programs written for the Secret Service work too:

```sh
secret-tool store --label='An example' app example
secret-tool lookup app example
secret-tool clear app example
```

Browsers, git (`git-credential-libsecret`) and python-secretstorage need no setup. Flatpak apps
go through the Secret portal.

## Change your password

Change your login password on Settings' **Users** page and the keyring follows.

After `passwd` it cannot: at the next login or unlock, Secrets asks once for the
previous password. Press **Update** to carry the keyring over. **Keep the old
password** leaves it as it is.

To change only a keyring's password, use **Change Password…** on the
**Passwords** page.

## Lock it when you step away

An open keyring stays open until you log out. To close it with the screen, or
after a while without use:

::: code-group

```nix [NixOS, home-manager]
services.lys-secrets.collections = {
  lockOnScreenLock = true;
  lockAfter = 30; # minutes
};
```

```ini [Packages]
# systemctl --user edit lys-secrets; keep every flag you use on the last line
[Service]
ExecStart=
ExecStart=/usr/bin/lys-secrets --collection-lock-on-screen-lock --collection-lock-after=30m
```

:::

With Login, unlocking the screen opens it again.

## Ask before a program reads another's password

By default any program you run can read every password in an open keyring. To be asked before
a program reads what another one stored:

::: code-group

```nix [NixOS, home-manager]
services.lys-secrets.collections.confirmForeignReads = true;
```

```ini [Packages]
# systemctl --user edit lys-secrets; keep every flag you use on the last line
[Service]
ExecStart=
ExecStart=/usr/bin/lys-secrets --confirm-foreign-reads
```

:::

[Confirming reads](/secrets/guide/security#confirming-reads) says what that stops and what it
does not.

## Next

- [SSH and GnuPG](/secrets/guide/ssh-and-gnupg): type each key's passphrase once.
- [Bitwarden](/secrets/guide/bitwarden): your vault in the bar and the launcher.
- [Options](/secrets/guide/configuration): every flag and Nix option.

## What it needs

- A D-Bus session bus and a systemd user session.
- No other owner of `org.freedesktop.secrets`, such as gnome-keyring. While there is one,
  Secrets serves the Bitwarden vault alone, without the SSH agent.
- [Shell](/shell/) for the password dialogs. Without it a prompt fails, is
  logged, and the app sees it as dismissed. Unlocking through Login needs no
  dialog.

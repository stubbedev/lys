# Bitwarden

Your vault in the bar, the launcher and the terminal, from bitwarden.com,
bitwarden.eu, a server of your own or Vaultwarden. Secrets is the one process that
holds its keys.

## Sign in

1. On Settings' **Bitwarden** page, press **Sign In** and give your email and
   master password, and the second factor if you have one. To sign in with an
   API key, use the vault's dropdown in the bar.
2. Put the vault in the bar, on Settings' **Bar** page or in Shell's config:

   ```yaml
   bar:
     layout:
       - monitor: "*"
         right: [bitwarden]
   ```

   Keep the modules you already have in `right`.

<Shot name="settings-bitwarden" alt="The Bitwarden page of Settings, signed in with the vault open" themed />

For your own server, set its address first; it must be `https://`:

```yaml
modules:
  bitwarden:
    server: https://vault.example.org
    email: sam@example.org
```

After a restart only the master password is asked for. The vault opens online
only, since every unlock syncs first.

## Copy a password

<Shot name="dropdown-bitwarden" alt="The vault in the bar: a search field and five items, each with buttons to copy from it" themed />

- **In the bar**: click the vault, search, and copy the username, password or
  one-time code.
- **In the launcher**: `lysctl launcher -show vault`. <kbd>Enter</kbd> copies the
  password, <kbd>Shift</kbd>+<kbd>Enter</kbd> lists the other fields.
- **In a terminal**:

  ```sh
  lysctl vault list git
  lysctl vault get GitHub          # the password
  lysctl vault get GitHub totp     # the code of this moment
  ```

What you copy leaves the clipboard after 30 seconds and stays out of its history.
[The module's page](/shell/config/modules/bitwarden) has these settings, the
password generator and Sends.

## Choose when it locks

The vault locks after 15 minutes without use, and with the screen. To change the
first:

::: code-group

```nix [NixOS, home-manager]
services.lys-secrets.vault.lockAfter = 60; # minutes, 0 never
```

```ini [Packages]
# systemctl --user edit lys-secrets; keep every flag you use on the last line
[Service]
ExecStart=
ExecStart=/usr/bin/lys-secrets --vault-lock-after=1h
```

:::

and the second, in Shell's config:

```yaml
modules:
  bitwarden:
    lock-with-session: false
```

Lock or sync it by hand with `lysctl vault lock` and `lysctl vault sync`.

## Open it with the lock screen

If the master password is also your login password, set
`modules.bitwarden.unlock-with-session: true`
([The lock screen](/login/guide/lock-screen#open-the-bitwarden-vault-with-it)).

## Let other apps read one folder

Apps that use the Secret Service can see the logins of one vault folder, read-only:

::: code-group

```nix [NixOS, home-manager]
services.lys-secrets.vault.collectionFolder = "Desktop";
```

```ini [Packages]
# systemctl --user edit lys-secrets; keep every flag you use on the last line
[Service]
ExecStart=
ExecStart=/usr/bin/lys-secrets --vault-collection-folder=Desktop
```

:::

```sh
secret-tool lookup username sam
```

It works while the vault is open. Any program you run can then read those logins
without asking.

An item has the attributes `name`, `username`, `uri`, `folder`, `bitwarden:id` and
`xdg:schema`. Logins without a password, or behind a master password reprompt, are left out.

## Sign out

Press **Sign Out** on Settings' **Bitwarden** page. Bitwarden's servers cannot revoke the
session; if it may have leaked, use "Deauthorize sessions" on Bitwarden's site.
[More about that](/secrets/guide/security#bitwarden-vault).

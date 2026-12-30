# Options

Every flag of `lys-secrets` and the Nix option that sets it. There is no
configuration file.

## Nix options

Under `services.lys-secrets`, for both the NixOS and home-manager module:

| Option | Default | Effect |
| --- | --- | --- |
| `enable` | `false` | Install and start the service |
| `package` | the flake's `lys-secrets` | Package to run |
| `collections.lockAfter` | `0` (minutes) | `--collection-lock-after` |
| `collections.lockOnScreenLock` | `false` | `--collection-lock-on-screen-lock` |
| `collections.confirmForeignReads` | `false` | `--confirm-foreign-reads` |
| `sshAgent.enable` | `false` | `--ssh-agent`, and `SSH_AUTH_SOCK` for login shells |
| `pinentry.enable` | `false` | Makes `pinentry-lys` gpg-agent's pinentry (home-manager `services.gpg-agent.pinentry.package`, NixOS `programs.gnupg.agent.pinentryPackage`) |
| `vault.lockAfter` | `15` (minutes) | `--vault-lock-after` |
| `vault.syncInterval` | `30` (minutes) | `--vault-sync-interval` |
| `vault.collectionFolder` | `""` | `--vault-collection-folder` |

A NixOS or home-manager switch leaves a running Secrets alone, so open keyrings stay open. To
apply a change before the next login, which locks them:

```sh
systemctl --user restart lys-secrets
```

## Flags

```text
lys-secrets [flags]
lys-secrets pinentry        # or pinentry-lys; see SSH and GnuPG
```

| Flag | Default | Effect |
| --- | --- | --- |
| `--unlock-fd N` | none | Read the login password from inherited descriptor `N` and unlock `login`, creating it if absent |
| `--collection-lock-after D` | `0` | Lock a collection after no secret was read from it and nothing in it changed for `D`; `0` never |
| `--collection-lock-on-screen-lock` | off | Lock every collection when logind reports the session locked |
| `--confirm-foreign-reads` | off | Ask before a program reads an item another program stored; see [Confirming reads](/secrets/guide/security#confirming-reads) |
| `--ssh-agent` | off | Serve an SSH agent on `$XDG_RUNTIME_DIR/lys-secrets/ssh`; see [SSH and GnuPG](/secrets/guide/ssh-and-gnupg) |
| `--vault-lock-after D` | `15m` | Lock the vault after no field was read for `D`; `0` never |
| `--vault-sync-interval D` | `30m` | Sync the open vault this often; `0` only on unlock and on request |
| `--vault-collection-folder NAME` | empty | Show this vault folder's logins as the read-only `bitwarden` collection; empty shows none |

- Durations are written as `90s` or `1h30m`. One that passes during a suspend acts on resume.
- `--unlock-fd` reads the whole descriptor and drops one trailing newline. An empty password,
  or one over 4096 bytes, is an error.
- `--collection-lock-on-screen-lock` leaves the vault alone. Shell locks that one, with
  [`modules.bitwarden.lock-with-session`](/secrets/guide/bitwarden#choose-when-it-locks).
- `--vault-collection-folder` refuses to start while a keyring named `bitwarden` exists.

### Flags for the packaged unit

```sh
systemctl --user edit lys-secrets
```

Put every flag you want on the second `ExecStart` line:

```ini
[Service]
ExecStart=
ExecStart=/usr/bin/lys-secrets --vault-lock-after=30m --vault-collection-folder=Desktop
```

Then restart it, which locks every keyring and the vault:

```sh
systemctl --user restart lys-secrets
```

## Files

| Path | Contents |
| --- | --- |
| `$XDG_DATA_HOME/lys-secrets/<id>.keyring` | One collection |
| `$XDG_DATA_HOME/lys-secrets/aliases.json` | Alias to collection id |
| `$XDG_STATE_HOME/lys-secrets/bitwarden/session.json` | Bitwarden server, email, client id |
| `$XDG_STATE_HOME/lys-secrets/bitwarden/device-id` | Device id known to the Bitwarden server |
| `$XDG_RUNTIME_DIR/lys-secrets/control` | Unlock socket |
| `$XDG_RUNTIME_DIR/lys-secrets/ssh` | SSH agent socket (`--ssh-agent`) |

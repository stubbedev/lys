# Mail

Mail reads, sorts and sends the mail of all your accounts. New mail shows in
the bar and as a notification, and the launcher finds messages.

<Shot name="mail" alt="The inbox beside a message with a picture, a table and a button" />

- [Read and write mail](/mail/client): read, search, file, write, attach, and every key
- [Accounts](/accounts/): adding one, passwords, Google and Microsoft 365

## Get started

1. Install it: it comes with [the whole desktop](/install/), or alone as under
   [Running it](#running-it).
2. Open the **Accounts** page of [Settings](/settings/) and press **Add Account**:
   your address and password. The servers are found by themselves.

   ```sh
   lys-settings --page accounts
   ```

3. Open **Mail** from the launcher.

[Accounts](/accounts/) has the rest, Google and Microsoft 365 among it.

## Show unread mail in the bar

Press **Add to Bar** on the Mail page of Settings, or add `mail` to the bar's
layout. `notify` shows a notification for each new message; it is off until you
turn it on.

```yaml
# ~/.config/lys-shell/config.yaml
bar:
  layout:
    - monitor: "*"
      right: [mail]
modules:
  mail:
    notify: true
```

A `layout` replaces the one you have, so add `mail` to your own list. Every
option is in the [mail module's reference](/shell/config/modules/mail).

## Use it from a terminal

<Shot name="ctl-mail" alt="lysctl listing the newest messages and searching them" />

```sh
lysctl mail list --unread                    # what is new
lysctl mail show 4711                        # read one
lysctl mail send-reply 4711 --text "Thanks." # answer it
lysctl mail watch                            # print each message that arrives
```

[`lysctl mail`](/ctl/reference/mail) has every command.

## What is stored, and what is fetched

- **Stored:** accounts, folders, message headers, the beginning of each text and a search
  index, in `~/.local/share/lys-mail/mail.db`. Whole messages are in
  `~/.cache/lys-mail/messages`, 256 MiB at most.
- **Passwords:** in your keyring, never in these files. See
  [Accounts](/accounts/#passwords).
- **Active content:** scripts, frames, embedded objects and `javascript:` links are taken out
  of every message.
- **Pictures from the internet are fetched when you open a message**, so its sender can learn
  that you did. No cookies are sent, and addresses in your own network are never asked.
- **Encryption:** servers are reached over TLS only. An encrypted message is not decrypted,
  and a signature is not checked; a line over the message says so.
- **Bcc** is in the draft, never in the message sent.

A message is synced at once in the inbox and in the folders you
[`watch`](/accounts/file#choose-which-folders-show-and-sync-at-once), and every 15 minutes
elsewhere.

## When something is wrong

| You see | Do this |
| --- | --- |
| An account needs signing in | Open **Accounts…** and give the password or sign in again |
| An account stays offline | Press **F5**, or `lysctl mail sync`. It stops trying by itself after 20 attempts |
| A folder is missing | It is under [`hide`](/accounts/file#every-key), or the server marks it as holding no messages |

The service and the client have a log each:

```sh
journalctl --user -u lys-mail
journalctl --user -t lys-mail-client
```

## Running it

Mail comes with [the whole desktop](/install/). On its own:

::: code-group

```nix [NixOS]
{
  imports = [inputs.lys.nixosModules.lys-mail];
  services.lys-mail.enable = true;
}
```

```nix [home-manager]
{
  imports = [inputs.lys.homeModules.lys-mail];
  services.lys-mail.enable = true;
}
```

```sh [Other systems]
systemctl --user enable --now lys-mail.service
```

:::

Both Nix modules make Mail the app for `mailto:` links unless another is set, and enable
[lys-accounts](/accounts/#running-it).

| `lys-mail` option | Default |
| --- | --- |
| `-store FILE` | `$XDG_DATA_HOME/lys-mail/mail.db` |
| `-cache DIR` | `$XDG_CACHE_HOME/lys-mail/messages` |
| `-body-parser PATH` | the `lys-mail-body` installed beside `lys-mail` |

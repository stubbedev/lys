# Mail

Mail reads, sorts and sends the mail of all your accounts. New mail shows in
the bar and as a notification, and the launcher finds messages.

<Shot name="mail" alt="The inbox beside a message with a picture, a table and a button" />

- [Read and write mail](/mail/client): read, search, file, write, attach, and every key
- [Accounts](/mail/accounts): examples to copy, passwords, Google and Microsoft 365
- [How it works](/mail/service): the sync, the store and the D-Bus API

## Get started

1. Install it: it comes with [the whole desktop](/install/), or alone as under
   [Running it](#running-it).
2. Open the **Mail** page of [Settings](/settings/) and press **Add Account**:
   your name, address, password and the two servers your provider names.

   ```sh
   lys-settings --page mail
   ```

3. Open **Mail** from the launcher.

An account can also be [written in a file](/mail/accounts).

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

## Running it

The package holds two programs: the service `lys-mail`, which syncs and sends,
and the client `lys-mail-client`, the window. The service starts with the
graphical session, or when something first asks for mail.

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
  services.lys-mail = {
    enable = true;
    accounts = [
      {
        id = "home";
        identity = {
          name = "Sam Rivers";
          address = "sam@example.org";
        };
        imap.host = "imap.example.org";
        smtp.host = "smtp.example.org";
      }
    ];
  };
}
```

```sh [Other systems]
systemctl --user enable --now lys-mail.service
```

:::

Both Nix modules make Mail the app for `mailto:` links unless another is set.
`services.lys-mail.accounts` and `services.lys-mail.oauthClients` are
home-manager's alone and write the [accounts file](/mail/accounts).

```
lys-mail [-config FILE] [-store FILE] [-cache DIR] [-body-parser PATH]
lys-mail-client [--service] [MAILTO]
```

| `lys-mail` option | Default |
| --- | --- |
| `-config` | `$XDG_CONFIG_HOME/lys-mail/accounts.yaml` |
| `-store` | `$XDG_DATA_HOME/lys-mail/mail.db` |
| `-cache` | `$XDG_CACHE_HOME/lys-mail/messages` |
| `-body-parser` | the `lys-mail-body` installed beside `lys-mail` |

A second `lys-mail-client` raises the one running. The client's log is in the
journal under its own name:

```sh
journalctl --user -t lys-mail-client
```

[What the package installs](/mail/service#programs-and-units) lists the units
and activation files.

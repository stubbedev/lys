# lys-mail

lys-mail reads, sorts and sends the mail of all your accounts. New mail shows in
the bar and as a notification, and the launcher finds messages.

<Shot name="mail" alt="The inbox beside a message with a picture, a table and a button" />

- [The mail client](/mail/client): reading, filing and writing
- [Accounts](/mail/accounts): adding them, passwords, and Google and Microsoft 365
- [How it works](/mail/service): the sync, the store and the D-Bus API

It is two programs in one package. `lys-mail` is a service on the session bus
that owns the accounts, their connections, the sync and the local store. The
client `lys-mail-client`, the shell and Settings all talk to it as
`dev.stubbe.lys.Mail1`, through the `mail/mailapi` package. It is pure Go, links
no mail library in C and runs no other program but its own body parser.

## Running it

The package installs `lys-mail.service`, a systemd user unit started with the
graphical session, and the D-Bus activation file that starts it on first use;
and lys-mail-client, its desktop entry, its own activation file and
`lys-mail-client.service`, the user unit that activation starts it in, so its
log is in the journal under its own name (`journalctl --user -t
lys-mail-client`), with lys-docthumb beside it (or in `libexec/lys-mail-client`). On NixOS,
`services.lys-mail.enable = true;`, which also makes the client the default
`mailto:` handler; with home-manager the same option, plus
`services.lys-mail.accounts` and `services.lys-mail.oauthClients` to write the
accounts file.

```
lys-mail [-config FILE] [-store FILE] [-cache DIR] [-body-parser PATH]
lys-mail-client [--service] [MAILTO]
```

`lys-mail-client --service` is how D-Bus activation starts the client: it
serves `dev.stubbe.lys.MailClient1` and opens its window once asked to show a
message. A second `lys-mail-client` raises the one running.

`lysctl mail` reads, files and sends mail from a terminal or a script, over the
same two services: `lysctl mail list --unread`, `lysctl mail show 4711`,
`lysctl mail send-reply 4711 --text "Thanks."`, `lysctl mail watch`. A draft
that `lysctl mail save-draft` keeps opens in the client, to go on with, on
`lysctl mail open`. `lysctl mail --help` lists every command.

# How it works

`lys-accounts` owns the accounts of a session: the file they are in, their
passwords, their sign-ins and how each service does. Mail and everything else
that uses an account ask it over D-Bus, through the `accounts/accountsapi`
package, and read neither the file nor the keyring themselves.

The package installs:

| File | What it does |
| --- | --- |
| `lys-accounts` | The service |
| `lys-accounts.service` | The systemd user unit D-Bus activation starts it in |
| `dev.stubbe.lys.Accounts1.service` | D-Bus activation file that starts it on first use |

## The file

[`~/.config/lys/accounts.yaml`](/accounts/file) is followed while the service runs. A
mistake in it is logged and answered to whoever lists the accounts, and the
accounts from before it stay in use. The service writes the file whole, through a
temporary one, when an account is changed over D-Bus, and never when it is a
link.

## Finding the servers

Only the address is needed, and nothing is asked with the password. In turn:

1. the domain is one of a provider in the table (`accounts/provider`);
2. the domain's `MX` is a provider's, for an address of your own that it hosts;
3. at the same time: Autoconfig at `https://autoconfig.<domain>` and
   `https://<domain>/.well-known/autoconfig`, and Mozilla's directory, which is
   told only the domain; the `SRV` records `_imaps`, `_imap`, `_submissions`,
   `_submission`, `_caldavs` and `_carddavs`; and `/.well-known/caldav` and
   `/.well-known/carddav`.

Only encrypted servers and `https` addresses are taken. What was tried, and why
it failed, comes with the answer.

## Passwords and tokens

Passwords are in the Secret Service. The narrowest that is there is used:

| Attribute | Value |
| --- | --- |
| `xdg:schema` | `dev.stubbe.lys.Accounts.Password` |
| `account` | the account's `id` |
| `service` | `all`, or the one service whose own it is |

A password Mail stored for `imap` or `smtp` before, under
`dev.stubbe.lys.Mail.Password`, is still found first, and gives way to a new
one.

Signing in is the authorization-code flow with PKCE (S256) and a loopback
redirect. `SignIn` listens on a free port of `127.0.0.1` and answers with the
provider's page. A redirect with any other `state` is refused, and the sign-in
waits for at most ten minutes. The tokens are one item under
`dev.stubbe.lys.Mail.OAuth`, with the scopes that were allowed.

Every sign-in asks for the scopes of all services in use, since Google adds none
to an earlier one for an installed app. A service that was not allowed gets
`NotAllowed`, and the others go on.

A token is refreshed five minutes before it expires, or when a server refused
it. Whoever asks meanwhile gets the result of the one refresh. When the provider
refuses the refresh token, the item is deleted, every service of the account
becomes `sign-in`, and one notification offers to sign in again.

## D-Bus API

`dev.stubbe.lys.Accounts1` at `/dev/stubbe/lys/Accounts`, interface
`dev.stubbe.lys.Accounts1`. `accounts/accountsapi` holds its types and a client.

| Method | |
| --- | --- |
| `Accounts()` | every account, with its identities, services and servers |
| `Status()` | for each service in use: account, service, state (`offline`, `syncing`, `connected`, `sign-in`), the reason, and when it was last synced in Unix seconds, 0 for never |
| `Discover(s address)` | the servers of an address, the protocols (`imap`, `smtp`, `caldav`, `carddav`) to ask for, and what was tried |
| `Save(account, ay password)` | adds the account, or replaces the one of its id; an empty password keeps the stored one |
| `Remove(s account)` | forgets the account, its passwords and its sign-in |
| `SetPassword(s account, s service, ay password)` | stores the account's password, or that of one service |
| `Sync(s account)` | has every service of the account look for news now, starting the programs that are not running |
| `Password(s account, s protocol)` | the password for a server |
| `SignIn(s account)` | begins a sign-in and answers with the page to open |
| `Token(s account, s service)` | an access token and when it ends, in Unix seconds |
| `RefreshToken(s account, s service, s refused)` | another token than the refused one |
| `OAuthClients()` | each provider that is signed in to, with its guide and your client id |
| `SetOAuthClient(s provider, s id, s secret)` | sets that client |
| `Report(status)` | how a service does, from the program that runs it, until that leaves the bus |

`AccountsChanged()`, `StatusChanged(a(ssssx))`, `CredentialsChanged(s account)` and
`SyncAsked(s account)` are its signals. Its errors are `NoSuchAccount`, `BadAddress`, `Linked`,
`BadFile`, `NoFile`, `Refused`, `NoClient`, `NoPassword`, `SignIn` and
`NotAllowed`, under `dev.stubbe.lys.Accounts1.Error`. `Accounts()` fails with
`NoFile` where there is no accounts file, which a program must not take for
every account being removed.

## Who may ask

Any program of your session can list the accounts and see how they do. For the
rest, `lys-accounts` looks at the executable behind the connection:

| Program | May |
| --- | --- |
| `lys-mail` | `Password`, `Token` and `RefreshToken` for mail, and `Report` on it |
| `lys-calendar` | the same for calendar and todos |
| `lys-contacts` | the same for contacts |
| `lys-settings`, `lysctl`, `lys-mcp` | `Save`, `Remove`, `SetPassword`, `SignIn`, `Sync` and `SetOAuthClient` |
| any other | none of these: it gets `Refused`, which names it, and the log says so once |

The path has to be exactly that of the program beside `lys-accounts`, or in a
directory given with `--programs`; a program of the same name elsewhere is
refused, and so are a Flatpak and one that cannot be identified. The Nix package
names `/run/current-system/sw/bin` and `/etc/profiles/per-user/<you>/bin`, and
home-manager's module adds your profile. A program from before an update goes on
working until `lys-accounts` itself restarts; then start it again.

This stops a program from getting your passwords by asking `lys-accounts`, also
when you let `lys-accounts` read them under
[Confirming reads](/secrets/guide/security#confirming-reads).

It does not stop a program that runs as you and is out to get them. That one can
start `lys-mail` with code of its own in it, attach to it, or change the files
that say what is started. It can also run `lysctl`, and so remove an account or
point it at another server, where `lys-mail` then logs in. `lysctl` and the MCP
server have no command that shows a password or a token.

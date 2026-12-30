---
title: account
outline: 2
---

<div v-pre>

# lysctl account

The accounts of the mail, the calendars and the contacts.

## list

List the accounts and how their services do. It changes nothing.

```sh
lysctl account list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].name` | string |
| `[].address` | string |
| `[].provider` | string |
| `[].aliases` | array of objects |
| `[].aliases[].name` | string |
| `[].aliases[].address` | string |
| `[].aliases[].signature` | string |
| `[].imap` | object |
| `[].imap.host` | string |
| `[].imap.port` | integer |
| `[].imap.security` | string (tls, starttls) |
| `[].imap.username` | string |
| `[].smtp` | object |
| `[].smtp.host` | string |
| `[].smtp.port` | integer |
| `[].smtp.security` | string (tls, starttls) |
| `[].smtp.username` | string |
| `[].caldav` | object |
| `[].caldav.url` | string |
| `[].caldav.username` | string |
| `[].carddav` | object |
| `[].carddav.url` | string |
| `[].carddav.username` | string |
| `[].services` | array of objects |
| `[].services[].account` | string |
| `[].services[].service` | string (mail, calendar, contacts, todos) |
| `[].services[].state` | string |
| `[].services[].error` | string |
| `[].services[].synced` | integer |

## show

Show an account with its servers. It changes nothing.

```sh
lysctl account show ACCOUNT [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ACCOUNT` | The name, the address or the id of an account |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `name` | string |
| `address` | string |
| `provider` | string |
| `aliases` | array of objects |
| `aliases[].name` | string |
| `aliases[].address` | string |
| `aliases[].signature` | string |
| `imap` | object |
| `imap.host` | string |
| `imap.port` | integer |
| `imap.security` | string (tls, starttls) |
| `imap.username` | string |
| `smtp` | object |
| `smtp.host` | string |
| `smtp.port` | integer |
| `smtp.security` | string (tls, starttls) |
| `smtp.username` | string |
| `caldav` | object |
| `caldav.url` | string |
| `caldav.username` | string |
| `carddav` | object |
| `carddav.url` | string |
| `carddav.username` | string |
| `services` | array of objects |
| `services[].account` | string |
| `services[].service` | string (mail, calendar, contacts, todos) |
| `services[].state` | string |
| `services[].error` | string |
| `services[].synced` | integer |

## add

Add an account by its address. It changes what can be changed back.

```sh
lysctl account add ADDRESS [OPTION]...
```

Its servers are looked for, and only those that are not found have to be given. An account of Google or Microsoft 365 needs no password: sign in to it with sign-in afterwards.

| Argument | Meaning |
| --- | --- |
| `ADDRESS` | The mail address |

| Option | Meaning |
| --- | --- |
| `--caldav STRING` | The https address of the CALDAV server |
| `--carddav STRING` | The https address of the CARDDAV server |
| `--imap STRING` | The IMAP server, as HOST or HOST:PORT; the port of STARTTLS chooses it |
| `--name STRING` | What to call the account, its address unless given |
| `--password -` | The password of the account (- asks for it, or reads standard input) |
| `--person STRING` | Your name, as those you write to see it |
| `--service STRING` | What the account is used for, as often as needed; mail unless given (mail, calendar, contacts, todos) |
| `--smtp STRING` | The SMTP server, as HOST or HOST:PORT; the port of STARTTLS chooses it |
| `--username STRING` | The user name on the servers, the address unless given |

```sh
# set up mail and calendars and ask for the password
lysctl account add ada@example.org --service mail --service calendar --password -
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `name` | string |
| `address` | string |
| `provider` | string |
| `aliases` | array of objects |
| `aliases[].name` | string |
| `aliases[].address` | string |
| `aliases[].signature` | string |
| `imap` | object |
| `imap.host` | string |
| `imap.port` | integer |
| `imap.security` | string (tls, starttls) |
| `imap.username` | string |
| `smtp` | object |
| `smtp.host` | string |
| `smtp.port` | integer |
| `smtp.security` | string (tls, starttls) |
| `smtp.username` | string |
| `caldav` | object |
| `caldav.url` | string |
| `caldav.username` | string |
| `carddav` | object |
| `carddav.url` | string |
| `carddav.username` | string |
| `services` | array of objects |
| `services[].account` | string |
| `services[].service` | string (mail, calendar, contacts, todos) |
| `services[].state` | string |
| `services[].error` | string |
| `services[].synced` | integer |

## remove

Forget an account with its passwords and its sign-in. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl account remove ACCOUNT [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ACCOUNT` | The name, the address or the id of an account |

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `account` | string |

## use

Turn a service of an account on or off. It changes what can be changed back.

```sh
lysctl account use ACCOUNT SERVICE STATE [OPTION]...
```

A server that is missing for it is looked for. If the sign-in does not allow the service yet, the next sign-in asks for it.

| Argument | Meaning |
| --- | --- |
| `ACCOUNT` | The name, the address or the id of an account |
| `SERVICE` | The service (mail, calendar, contacts, todos) |
| `STATE` | Whether the account is used for it (on, off, toggle) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `name` | string |
| `address` | string |
| `provider` | string |
| `aliases` | array of objects |
| `aliases[].name` | string |
| `aliases[].address` | string |
| `aliases[].signature` | string |
| `imap` | object |
| `imap.host` | string |
| `imap.port` | integer |
| `imap.security` | string (tls, starttls) |
| `imap.username` | string |
| `smtp` | object |
| `smtp.host` | string |
| `smtp.port` | integer |
| `smtp.security` | string (tls, starttls) |
| `smtp.username` | string |
| `caldav` | object |
| `caldav.url` | string |
| `caldav.username` | string |
| `carddav` | object |
| `carddav.url` | string |
| `carddav.username` | string |
| `services` | array of objects |
| `services[].account` | string |
| `services[].service` | string (mail, calendar, contacts, todos) |
| `services[].state` | string |
| `services[].error` | string |
| `services[].synced` | integer |

## password

Change the password of an account. It changes what can be changed back.

```sh
lysctl account password ACCOUNT PASSWORD [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ACCOUNT` | The name, the address or the id of an account |
| `PASSWORD` | The password of the account (- asks for it, or reads standard input) |

| Option | Meaning |
| --- | --- |
| `--service STRING` | Only for this service, which has a password of its own then (mail, calendar, contacts, todos) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `account` | string |
| `service` | string (mail, calendar, contacts, todos), left out when empty |

## sign-in

Begin to sign in to an account in a browser. It changes what can be changed back.

```sh
lysctl account sign-in ACCOUNT [OPTION]...
```

It prints the address of the page to sign in on. The services of the account connect once that is done there; list shows how they do.

| Argument | Meaning |
| --- | --- |
| `ACCOUNT` | The name, the address or the id of an account |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `account` | string |
| `address` | string |

## sync

Sync an account now. It changes what can be changed back.

```sh
lysctl account sync ACCOUNT [OPTION]...
```

It returns once the services of the account have begun to look, not once they are done; list shows how they do.

| Argument | Meaning |
| --- | --- |
| `ACCOUNT` | The name, the address or the id of an account |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `name` | string |
| `address` | string |
| `provider` | string |
| `aliases` | array of objects |
| `aliases[].name` | string |
| `aliases[].address` | string |
| `aliases[].signature` | string |
| `imap` | object |
| `imap.host` | string |
| `imap.port` | integer |
| `imap.security` | string (tls, starttls) |
| `imap.username` | string |
| `smtp` | object |
| `smtp.host` | string |
| `smtp.port` | integer |
| `smtp.security` | string (tls, starttls) |
| `smtp.username` | string |
| `caldav` | object |
| `caldav.url` | string |
| `caldav.username` | string |
| `carddav` | object |
| `carddav.url` | string |
| `carddav.username` | string |
| `services` | array of objects |
| `services[].account` | string |
| `services[].service` | string (mail, calendar, contacts, todos) |
| `services[].state` | string |
| `services[].error` | string |
| `services[].synced` | integer |

## clients

List the OAuth clients that accounts sign in through. It changes nothing.

```sh
lysctl account clients [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].provider` | string |
| `[].title` | string |
| `[].guide` | string |
| `[].id` | string |

## set-client

Set the OAuth client of a provider. It changes what can be changed back.

```sh
lysctl account set-client PROVIDER ID [OPTION]...
```

lys has no client of its own. clients shows the guide on getting one.

| Argument | Meaning |
| --- | --- |
| `PROVIDER` | The provider, as clients shows it |
| `ID` | The client id |

| Option | Meaning |
| --- | --- |
| `--secret -` | The client secret, when the provider gives one (- asks for it, or reads standard input) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `provider` | string |
| `id` | string |

## watch

Print the accounts and how they do, now and when that changes. It changes nothing.

```sh
lysctl account watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].name` | string |
| `[].address` | string |
| `[].provider` | string |
| `[].aliases` | array of objects |
| `[].aliases[].name` | string |
| `[].aliases[].address` | string |
| `[].aliases[].signature` | string |
| `[].imap` | object |
| `[].imap.host` | string |
| `[].imap.port` | integer |
| `[].imap.security` | string (tls, starttls) |
| `[].imap.username` | string |
| `[].smtp` | object |
| `[].smtp.host` | string |
| `[].smtp.port` | integer |
| `[].smtp.security` | string (tls, starttls) |
| `[].smtp.username` | string |
| `[].caldav` | object |
| `[].caldav.url` | string |
| `[].caldav.username` | string |
| `[].carddav` | object |
| `[].carddav.url` | string |
| `[].carddav.username` | string |
| `[].services` | array of objects |
| `[].services[].account` | string |
| `[].services[].service` | string (mail, calendar, contacts, todos) |
| `[].services[].state` | string |
| `[].services[].error` | string |
| `[].services[].synced` | integer |

</div>

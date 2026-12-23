---
title: login
outline: 2
---

<div v-pre>

# lysctl login

The login screen, and switching to another user.

## switch-user

Lock the sessions that run and show the login screen for another user. It changes what can be changed back.

```sh
lysctl login switch-user [OPTION]...
```

Only root and the users with a session started from the login screen may.

With `--json` it prints an empty object.

## apply-config

Change the login screen to the login settings of a file. It changes what can be changed back.

```sh
lysctl login apply-config FILE [OPTION]...
```

The file holds a login table, or its keys at the top level. It answers with the file the change was written to. Without a session started from the login screen, polkit asks for an administrator. Where greetd runs the login screen, root changes it with lys-login apply-config.

| Argument | Meaning |
| --- | --- |
| `FILE` | The YAML file |

```sh
# show what greeter.yaml sets on the next login screen
lysctl login apply-config greeter.yaml
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `path` | string |

## record-cursor

Have the next login screen show the cursor of this session. It changes what can be changed back.

```sh
lysctl login record-cursor [OPTION]...
```

It reads XCURSOR_THEME, and XCURSOR_SIZE or HYPRCURSOR_SIZE. lys-shell does this as it starts.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `path` | string, left out when empty |

## check-pam

Check that the lock screen can unlock you through a PAM service. It changes nothing.

```sh
lysctl login check-pam SERVICE [OPTION]...
```

It asks for no password and counts no failed attempt. It fails with the reason when the service cannot.

| Argument | Meaning |
| --- | --- |
| `SERVICE` | The PAM service |

```sh
# check the service before login.lock.pam-service names it
lysctl login check-pam login
```

With `--json` it prints an empty object.

</div>

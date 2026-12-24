---
title: notification
outline: 2
---

<div v-pre>

# lysctl notification

The notifications, and do-not-disturb.

## list

List the notifications that arrived, newest first. It changes nothing.

```sh
lysctl notification list [OPTION]...
```

One that an app sends as transient shows once, and is not remembered.

| Option | Meaning |
| --- | --- |
| `-n, --limit INTEGER` | How many notifications to list (20 when left out) |
| `-m, --match STRING` | List only those with this text in their app, summary or body, in any case |

```sh
# list the last five that mention an invoice
lysctl notification list --match invoice -n 5
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | integer |
| `[].arrived` | string |
| `[].app` | string |
| `[].summary` | string |
| `[].body` | string |
| `[].actions` | array of objects |
| `[].actions[].key` | string |
| `[].actions[].label` | string |

## show

Show a notification in full, with its actions. It changes nothing.

```sh
lysctl notification show ID [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ID` | The ID of a notification, as list shows it |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | integer |
| `arrived` | string |
| `app` | string |
| `summary` | string |
| `body` | string |
| `actions` | array of objects |
| `actions[].key` | string |
| `actions[].label` | string |

## status

Show how many notifications there are, and do-not-disturb. It changes nothing.

```sh
lysctl notification status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `count` | integer |
| `popups` | integer |
| `dnd` | boolean |
| `until` | string or null |
| `reason` | string |

## create

Send a notification, and print its ID. It changes what can be changed back.

```sh
lysctl notification create SUMMARY [BODY] [OPTION]...
```

A critical one stays until it is dismissed, and passes do-not-disturb unless the settings keep it back.

| Argument | Meaning |
| --- | --- |
| `SUMMARY` | Its title, on one line |
| `BODY` | What it says below the title |

| Option | Meaning |
| --- | --- |
| `-a, --app STRING` | The name of the app it comes from, instead of the program that sends it |
| `-i, --icon STRING` | The name of an icon, or the path of an image |
| `-t, --timeout STRING` | How long it stays, instead of as long as the settings say |
| `-u, --urgency STRING` | How much it matters (low, normal, critical) (normal when left out) |

```sh
# tell that a backup is done
lysctl notification create "Backup done" "42 files"
# warn of a full disk
lysctl notification create "Disk full" --urgency critical --icon ld-hard-drive-symbolic
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | integer |

## ask

Send a notification with buttons, and print the key of the one that is pressed. It changes what can be changed back.

```sh
lysctl notification ask SUMMARY [BODY] [OPTION]...
```

A notification that is closed instead, or not answered in time, ends the command with status 4. default is the key of a click on the notification itself.

| Argument | Meaning |
| --- | --- |
| `SUMMARY` | Its title, on one line |
| `BODY` | What it says below the title |

| Option | Meaning |
| --- | --- |
| `--action STRING` | A button, as KEY=LABEL or a label alone |
| `-a, --app STRING` | The name of the app it comes from, instead of the program that sends it |
| `-i, --icon STRING` | The name of an icon, or the path of an image |
| `-t, --timeout STRING` | How long to wait for an answer, instead of until there is one |
| `-u, --urgency STRING` | How much it matters (low, normal, critical) (normal when left out) |

```sh
# print yes or no
lysctl notification ask "Restart now?" --action yes=Restart --action no=Later
# wait a minute for a press
lysctl notification ask "Tea is ready" --action Thanks --timeout 1m
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | integer |
| `action` | string |

## invoke

Pick an action of a notification, as a press on its button does. It changes what can be changed back.

```sh
lysctl notification invoke ID ACTION [OPTION]...
```

The app that sent it has to be running still. default is a click on the notification itself.

| Argument | Meaning |
| --- | --- |
| `ID` | The ID of a notification, as list shows it |
| `ACTION` | The key of the action, as show prints it |

```sh
# open what notification 12 is about
lysctl notification invoke 12 default
```

With `--json` it prints an empty object.

## dismiss

Close notifications and forget them. It changes what can be changed back.

```sh
lysctl notification dismiss ID... [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ID` | The ID of a notification, as list shows it |

With `--json` it prints an empty object.

## clear

Close every notification and forget them. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl notification clear [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an empty object.

## dnd

Print, set or toggle do-not-disturb. It changes what can be changed back.

```sh
lysctl notification dnd [STATE] [OPTION]...
```

While it is on, notifications are remembered without being shown.

| Argument | Meaning |
| --- | --- |
| `STATE` | Whether to be left alone, instead of printing it (on, off, toggle) |

| Option | Meaning |
| --- | --- |
| `-u, --until STRING` | Turn it on until a time of day such as 17:30, or for a while such as 1h |

```sh
# turn it on, or off if it is on
lysctl notification dnd toggle
# turn it on until half past five
lysctl notification dnd --until 17:30
# turn it on for 45 minutes
lysctl notification dnd --until 45m
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `dnd` | boolean |
| `until` | string or null |

## watch

Print what status shows now, and whenever that changes. It changes nothing.

```sh
lysctl notification watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `count` | integer |
| `popups` | integer |
| `dnd` | boolean |
| `until` | string or null |
| `reason` | string |

## incoming

Print each notification that arrives. It changes nothing.

```sh
lysctl notification incoming [OPTION]...
```

One that replaces another is printed as well, under the same ID, but none that an app sends as transient.

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `id` | integer |
| `arrived` | string |
| `app` | string |
| `summary` | string |
| `body` | string |
| `actions` | array of objects |
| `actions[].key` | string |
| `actions[].label` | string |

</div>

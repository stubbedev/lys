---
title: app
outline: 2
---

<div v-pre>

# lysctl app

The installed apps, and which of them opens what.

## list

List the apps. It changes nothing.

```sh
lysctl app list [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-a, --all` | List the apps that menus leave out too |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].name` | string |
| `[].comment` | string, left out when empty |
| `[].icon` | string, left out when empty |
| `[].actions` | array of objects, left out when empty |
| `[].actions[].id` | string |
| `[].actions[].name` | string |
| `[].hidden` | boolean |
| `[].default` | boolean, left out when empty |

## show

Show an app, its command and its actions. It changes nothing.

```sh
lysctl app show APP [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `APP` | The id or the name of an app, as list shows them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `name` | string |
| `comment` | string, left out when empty |
| `icon` | string, left out when empty |
| `actions` | array of objects, left out when empty |
| `actions[].id` | string |
| `actions[].name` | string |
| `hidden` | boolean |
| `default` | boolean, left out when empty |
| `command` | string, left out when empty |
| `opens` | array of strings, left out when empty |
| `file` | string |

## start

Start an app, on files or links if any are given. It changes what can be changed back.

```sh
lysctl app start APP [TARGET...] [OPTION]...
```

The app outlives the terminal it is started from.

| Argument | Meaning |
| --- | --- |
| `APP` | The id or the name of an app, as list shows them |
| `TARGET` | A file or a link to open |

| Option | Meaning |
| --- | --- |
| `--action STRING` | One of the actions of the app |

```sh
# open a link in Firefox
lysctl app start firefox https://example.org
# start it with one of the actions show lists
lysctl app start firefox --action new-private-window
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `name` | string |
| `comment` | string, left out when empty |
| `icon` | string, left out when empty |
| `actions` | array of objects, left out when empty |
| `actions[].id` | string |
| `actions[].name` | string |
| `hidden` | boolean |
| `default` | boolean, left out when empty |

## run

Run a command that outlives the terminal. What it does cannot be undone.

```sh
lysctl app run COMMAND... [OPTION]...
```

The command runs without a shell and without input or output, in the current directory. Put -- before one that has options of its own.

| Argument | Meaning |
| --- | --- |
| `COMMAND` | The program, then its arguments |

```sh
# play a file until mpv is closed
lysctl app run -- mpv --loop rain.ogg
# run a line of shell
lysctl app run -- sh -c "sleep 60; notify-send done"
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `command` | array of strings |

## openers

List the apps that open a type and mark the default. It changes nothing.

```sh
lysctl app openers TYPE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `TYPE` | A type such as image/png, a file name's ending such as .png, or a link's beginning such as https: |

```sh
# list what opens a PDF document
lysctl app openers .pdf
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].name` | string |
| `[].comment` | string, left out when empty |
| `[].icon` | string, left out when empty |
| `[].actions` | array of objects, left out when empty |
| `[].actions[].id` | string |
| `[].actions[].name` | string |
| `[].hidden` | boolean |
| `[].default` | boolean, left out when empty |

## default

Print or set the app that opens a type. It changes what can be changed back.

```sh
lysctl app default TYPE [APP] [OPTION]...
```

Without APP the default is printed.

| Argument | Meaning |
| --- | --- |
| `TYPE` | A type such as image/png, a file name's ending such as .png, or a link's beginning such as https: |
| `APP` | The id or the name of the app to use from now on |

```sh
# print what opens a PDF document
lysctl app default .pdf
# open links in Firefox
lysctl app default https: firefox
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `type` | string |
| `app` | object or null |
| `app.id` | string |
| `app.name` | string |
| `app.comment` | string, left out when empty |
| `app.icon` | string, left out when empty |
| `app.actions` | array of objects, left out when empty |
| `app.actions[].id` | string |
| `app.actions[].name` | string |
| `app.hidden` | boolean |
| `app.default` | boolean, left out when empty |

## reset-default

Let the system choose the app that opens a type again. It changes what can be changed back.

```sh
lysctl app reset-default TYPE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `TYPE` | A type such as image/png, a file name's ending such as .png, or a link's beginning such as https: |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `type` | string |
| `app` | object or null |
| `app.id` | string |
| `app.name` | string |
| `app.comment` | string, left out when empty |
| `app.icon` | string, left out when empty |
| `app.actions` | array of objects, left out when empty |
| `app.actions[].id` | string |
| `app.actions[].name` | string |
| `app.hidden` | boolean |
| `app.default` | boolean, left out when empty |

</div>

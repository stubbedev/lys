---
title: icon
outline: 2
---

<div v-pre>

# lysctl icon

The icons of the bar and the menus.

## list

List the installed icons. It changes nothing.

```sh
lysctl icon list [QUERY] [OPTION]...
```

The icons that match QUERY come best match first.

| Argument | Meaning |
| --- | --- |
| `QUERY` | Only those whose name matches this, as in the launcher |

| Option | Meaning |
| --- | --- |
| `-s, --set STRING` | Only those of this set (tabler, tabler-filled, simple-icons, material, lucide, lys, imported) |

```sh
# find an icon to turn things off with
lysctl icon list power
# list the icons that were imported
lysctl icon list --set imported
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].set` | string |

## install

Fetch icons of a set. It changes what can be changed back.

```sh
lysctl icon install SET SLUG... [OPTION]...
```

icon sets lists the sets, with the sites that show their icons.

| Argument | Meaning |
| --- | --- |
| `SET` | The set to fetch them from (tabler, tabler-filled, simple-icons, material, lucide) |
| `SLUG` | What the set calls the icon |

```sh
# install tb-home-symbolic and tb-settings-symbolic
lysctl icon install tabler home settings
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `icons` | array of strings |
| `failed` | array of objects |
| `failed[].icon` | string |
| `failed[].error` | string |
| `skipped` | array of strings, left out when empty |

## import

Install icons from SVG files of your own. It changes what can be changed back.

```sh
lysctl icon import PATH [NAME] [OPTION]...
```

An icon is called cm-NAME-symbolic. Those of a directory are named after their files, and keep the prefix of a set.

| Argument | Meaning |
| --- | --- |
| `PATH` | The SVG file or a directory of them |
| `NAME` | What to call the icon of a single file |

```sh
# install cm-logo-symbolic
lysctl icon import logo.svg logo
# install every icon in a directory
lysctl icon import exported-icons
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `icons` | array of strings |
| `failed` | array of objects |
| `failed[].icon` | string |
| `failed[].error` | string |
| `skipped` | array of strings, left out when empty |

## remove

Remove installed icons. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl icon remove NAME... [OPTION]...
```

Only those in your own directory: what lys ships stays.

| Argument | Meaning |
| --- | --- |
| `NAME` | The icon, as list shows it |

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `icons` | array of strings |

## export

Copy every installed icon to a directory. It changes what can be changed back.

```sh
lysctl icon export DIRECTORY [OPTION]...
```

On another machine, icon import takes them from it.

| Argument | Meaning |
| --- | --- |
| `DIRECTORY` | Where to copy them, made when it is not there |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `directory` | string |
| `icons` | array of strings |

## sets

List the icon sets to install from. It changes nothing.

```sh
lysctl icon sets [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].title` | string |
| `[].prefix` | string |
| `[].description` | string |
| `[].website` | string |

## missing

List the icons that the config names and nobody installed. It changes nothing.

```sh
lysctl icon missing [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].set` | string |
| `[].from` | string |

## sync

Install the icons that the config names and nobody installed. It changes what can be changed back.

```sh
lysctl icon sync [OPTION]...
```

For a config that is shared between machines. Imported icons are nowhere to be fetched from; it names those.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `icons` | array of strings |
| `failed` | array of objects |
| `failed[].icon` | string |
| `failed[].error` | string |
| `skipped` | array of strings, left out when empty |

## setup

Install the icons that lys ships. It changes what can be changed back.

```sh
lysctl icon setup [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `directory` | string |
| `icons` | array of strings |

## open

Open the directory of your icons in the file manager. It changes what can be changed back.

```sh
lysctl icon open [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `directory` | string |

</div>

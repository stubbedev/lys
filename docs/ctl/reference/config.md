---
title: config
outline: 2
---

<div v-pre>

# lysctl config

The settings of the desktop.

## list

List the settings with their values and what set them. It changes nothing.

```sh
lysctl config list [UNDER] [OPTION]...
```

A setting is as the desktop ships it (default), set by the config file (config), or overridden on top of it (runtime). API keys and the header values of an AI provider are hidden.

| Argument | Meaning |
| --- | --- |
| `UNDER` | Only the settings of this section |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].path` | string |
| `[].value` | any JSON |
| `[].source` | string, left out when empty |

## get

Print the value of a setting or of a whole section. It changes nothing.

```sh
lysctl config get PATH [OPTION]...
```

What it prints, config set takes back.

| Argument | Meaning |
| --- | --- |
| `PATH` | The setting or the section |

```sh
# print where the bar is
lysctl config get bar.location
# print all of the clock's settings
lysctl config get modules.clock
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `path` | string |
| `value` | any JSON |
| `source` | string, left out when empty |

## set

Override a setting on top of the config file. It changes what can be changed back.

```sh
lysctl config set PATH VALUE [OPTION]...
```

A setting that holds text takes the value as it is, and any other takes it as YAML. A running shell follows at once.

| Argument | Meaning |
| --- | --- |
| `PATH` | The setting or the section |
| `VALUE` | The value, as get prints it (- reads standard input) |

```sh
# move the bar
lysctl config set bar.location bottom
# set the section that standard input holds
lysctl config set modules.clock -
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `path` | string |
| `value` | any JSON |
| `source` | string, left out when empty |
| `problems` | array of strings, left out when empty |

## reset

Drop the override of a setting. It changes what can be changed back.

```sh
lysctl config reset PATH [OPTION]...
```

What the config file says applies again, or else the default.

| Argument | Meaning |
| --- | --- |
| `PATH` | The setting |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `path` | string |
| `value` | any JSON |
| `source` | string, left out when empty |
| `problems` | array of strings, left out when empty |
| `cleared` | boolean |

## reset-all

Drop every override. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl config reset-all [OPTION]...
```

The config file is left as it is.

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `cleared` | boolean |

## sections

List the sections that the settings are in. It changes nothing.

```sh
lysctl config sections [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].path` | string |
| `[].summary` | string |

## default

Print what a setting is until it is set. It changes nothing.

```sh
lysctl config default [PATH] [OPTION]...
```

Without PATH it is every setting, as a config file that changes nothing.

| Argument | Meaning |
| --- | --- |
| `PATH` | The setting or the section |

```sh
# print where the bar is until it is moved
lysctl config default bar.location
# keep every setting with its default in a file
lysctl config default > config.yaml.example
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `path` | string, left out when empty |
| `value` | any JSON |

## schema

Print the JSON Schema of the config file. It changes nothing.

```sh
lysctl config schema [OPTION]...
```

An editor checks and completes the file with it. The shell keeps a copy beside the file, as schema.json.

With `--json` it prints any JSON.

</div>

---
title: fruit
outline: 2
---

<div v-pre>

# lysctl fruit

A noun with every kind of operation.

It takes the options of juicer too, each with one dash.

## list

List the fruit. It changes nothing.

```sh
lysctl fruit list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].origin` | string |
| `[].count` | integer |
| `[].ripe` | boolean |

## show

Show the first fruit. It changes nothing.

```sh
lysctl fruit show [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `origin` | string |
| `count` | integer |
| `ripe` | boolean |

## add

Add fruit. It changes what can be changed back.

```sh
lysctl fruit add NOTE [OPTION]...
```

The basket takes any fruit. It holds as many as fit, and a longer explanation is wrapped where the terminal ends rather than in the middle of a word.

| Argument | Meaning |
| --- | --- |
| `NOTE` | What to remember (- reads standard input) |

| Option | Meaning |
| --- | --- |
| `-c, --count INTEGER` | How many (1 when left out) |
| `--fruit-kind STRING` | A kind of fruit, as often as needed |

```sh
# add two, with a note from standard input
lysctl fruit add - --count 2
```

With `--json` it prints an integer.

## remove

Throw fruit away. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl fruit remove [NAMES...] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `NAMES` | The fruit |

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an array of strings.

## paint

Paint a picture. It changes nothing.

```sh
lysctl fruit paint COLOUR [FILE] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `COLOUR` | The colour (red, green) |
| `FILE` | Where to |

| Option | Meaning |
| --- | --- |
| `--shade STRING` | How dark |

With `--json` it prints a string.

## seal

Seal the basket. It changes what can be changed back. It may ask first, and `--yes` answers yes.

```sh
lysctl fruit seal [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `--passphrase -` | What opens it again (- asks for it, or reads standard input) |
| `-y, --yes` | Do it without asking |

With `--json` it prints a string.

## watch

Follow the fruit. It changes nothing.

```sh
lysctl fruit watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `origin` | string |
| `count` | integer |
| `ripe` | boolean |

</div>

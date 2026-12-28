---
title: Editing the config
---

# Editing the config

The shell reads `~/.config/lys-shell/config.yaml`, and a change applies as you save. The [Settings](/settings/) window changes the same things without a file.

## Change something

Write only what you want different; every key has a default:

```yaml
bar:
  scale: 1.25
modules:
  clock:
    format: "%H:%M"
```

The [config reference](/shell/config/) lists every key. An editor that knows YAML schemas completes and checks them, see [Editor setup](#editor-setup).

## Change it from the command line

```sh
lysctl config get bar.scale
lysctl config set modules.clock.format "%H:%M"
lysctl config reset modules.clock.format
lysctl config default    # every key with its default
lysctl config schema     # the JSON Schema
```

`set` keeps the change in `runtime.yaml`, on top of `config.yaml`, which neither `lysctl` nor Settings ever writes. `reset` drops it again. Both also take one field of a group, such as `animations.osd.enter`.

## Undo a change made in Settings

A value in `runtime.yaml` wins over `config.yaml`. If an edit to `config.yaml` does nothing, look for an override:

```sh
lysctl config list
lysctl config reset bar.scale
lysctl config reset-all    # drop every override
```

## Sizes

A size is a number that multiplies, or pixels as a string:

```yaml
bar:
  button-icon-size: "20px"   # pixels, whatever bar.scale is
  group-spacing: 1.5         # a multiplier, times bar.scale
```

Pixels are logical, so they grow with the scale of the monitor.

## Split the config into files

```yaml
imports: [themes/nord.yaml, modules/clock.yaml]
bar:
  scale: 1.25
```

- Paths are relative to the importing file. Without an extension, `.yaml` is used, or `.yml` when only that exists.
- Imports merge in order, then the importing file on top. Mappings merge key by key; scalars and lists replace.
- An imported file may import others. A cycle is an error.
- `runtime.yaml` does not resolve imports.

## Keep secrets out of the config

A key of type [`Secret`](/shell/config/types#secret), such as an API key, takes `$NAME` to read an environment variable. Put the variable in a file beside the config:

```sh
# ~/.config/lys-shell/.env
LIBRETRANSLATE_KEY=0123456789
```

```yaml
launcher:
  search:
    translate:
      url: https://translate.example.org
      api-key: $LIBRETRANSLATE_KEY
```

`.env` and every `.*.env` file are read at startup and when they change. A variable already set in the environment is kept.

## Editor setup

The `config.yaml` the shell creates starts with this line, which points a YAML language server at the schema:

```yaml
# yaml-language-server: $schema=./schema.json
```

VS Code needs the [YAML extension](https://marketplace.visualstudio.com/items?itemName=redhat.vscode-yaml); Neovim, Helix and Zed use [`yaml-language-server`](https://github.com/redhat-developer/yaml-language-server). The shell keeps `schema.json` up to date by itself, and the repository has [the same schema](https://github.com/stubbedev/lys/blob/main/shell/schema/lys-shell-config.schema.json).

## When a change does not work

The log says why: `journalctl --user -u lys-shell`.

| What is wrong | What happens |
| --- | --- |
| The file does not load: bad YAML, a missing or circular import | The running config stays, or the defaults at startup |
| A key has an invalid value | That key keeps its default; the rest applies |
| A value in `runtime.yaml` is not taken | It is skipped, and stays in the file until you set or reset that key |
| There is a `config.toml` and no `config.yaml` (or a `runtime.toml` and no `runtime.yaml`) | It is reported as an error until you convert it: the shell reads no TOML |

## Files and layers

Everything is in `$XDG_CONFIG_HOME/lys-shell/`, by default `~/.config/lys-shell/`.

| File | Written by | Role |
| --- | --- | --- |
| `config.yaml` (or `config.yml`) | you | Your settings. When missing it is made with only the schema line |
| `runtime.yaml` | `lysctl config`, Settings | Changes on top of `config.yaml` |
| `schema.json` | the shell, at startup | JSON Schema for editors |
| `.env`, `.*.env` | you | Variables for `$NAME` secrets |
| `themes/*.yaml` | you | Your [themes](/shell/guide/themes#theme-files) |
| `styles/index.css` | you | [Custom CSS](/shell/guide/custom-styles) |

A key takes the first value found in `runtime.yaml`, then `config.yaml`, then the default.

::: details How runtime.yaml is written
- `set` reads the value as YAML (`true`, `5`, `[a, b]`, `{module: clock}`); a key that holds text takes it as it is.
- Programs that change settings at the same time keep each other's changes; of two to the same key the later one stays. They take turns through `runtime.yaml.lock`, which stays in the directory.
- A `runtime.yaml` that cannot be read or parsed is never written over: a change fails with the reason until the file is fixed or every override is reset.
:::

## Commands that lysctl took over

Older configs name commands the shell no longer has, such as `lys-shell screenshot region`, which is now `lysctl capture region`. [Former commands](/ctl/reference/former-commands) lists what each became.

| Where the old command is | What happens |
| --- | --- |
| A line that lys itself wrote, as a default or from Settings | It runs as its `lysctl` form. `runtime.yaml` gets that form at its next change, and a line in `config.yaml` is reported as a warning |
| Any other line | It stays as you wrote it, and is reported with the command to use instead |

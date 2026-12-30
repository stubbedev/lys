# First steps

Learn the form once and you can guess most commands. For ready-made ones, see
[the first page](/ctl/).

<Shot name="ctl-first-steps" alt="A terminal with the network, the windows, the song that plays and the Wi-Fi networks, each printed by a command" />

## Write a command

A noun and a verb, then arguments and options:

```sh
lysctl audio status
lysctl window list
lysctl notification create "Tea is ready"
```

A noun is what the command is about, in the singular: `audio`, `window`,
`wifi`. A verb is what to do with it, and means the same everywhere:

| Verb | Does |
| --- | --- |
| `list` | Lists the things there are, and marks the one in use |
| `show` | Shows one of them |
| `status` | Shows how all of it is |
| `create`, `remove` | Makes one, and takes it away |
| `start`, `stop`, `toggle` | Begins it, ends it, or does whichever of the two is due |
| `watch` | Prints how it is now, and again whenever that changes, until you stop it |

## Find a command

`--help` works at every level:

```sh
lysctl --help
lysctl audio --help
lysctl audio volume --help
```

The first lists the nouns, the second the verbs of one, and the third the
arguments, options and examples of a command. A misspelled word is answered with
the one you may have meant.

`man lysctl` has all of it on one page, and the [reference](/ctl/reference/) a
page for each noun.

## Read and set

What can be read and set is one command. Without a value it prints, with one it
sets:

```sh
lysctl audio volume
lysctl audio volume 50
lysctl audio volume +5
lysctl audio volume -5 --input
```

A level is a number from 0 to 100, or a step up or down from where it is. What
is on or off takes `on`, `off` or `toggle`:

```sh
lysctl audio mute
lysctl audio mute toggle
lysctl notification dnd on
lysctl output night-light off
```

## Change a setting

Each setting of the Shell has a path. A change shows at once, and `config.yaml` is
left as it is; see [Editing config](/shell/guide/editing-config):

```sh
lysctl config get bar.location
lysctl config set bar.location bottom
lysctl config reset bar.location
```

## Name a thing

Things go by the names you know them by: a sound device by its description, a
network by its name, an app by its name. Quote a name that has spaces:

```sh
lysctl audio use "HDMI Audio"
lysctl wifi connect "Cafe Guest"
lysctl app start firefox
```

With the completions installed, Tab lists the names there are right now.

## Complete with Tab

The packages install the completions for bash, fish and zsh. Without a package,
as after `go install`, the command `completion` prints them:

::: code-group

```sh [bash]
mkdir -p ~/.local/share/bash-completion/completions
lysctl completion bash > ~/.local/share/bash-completion/completions/lysctl
```

```sh [fish]
mkdir -p ~/.config/fish/completions
lysctl completion fish > ~/.config/fish/completions/lysctl.fish
```

```sh [zsh]
mkdir -p ~/.zfunc
lysctl completion zsh > ~/.zfunc/_lysctl
```

:::

zsh also needs the directory in its `fpath`, in `~/.zshrc` before `compinit`:
`fpath+=~/.zfunc`.

## Answer questions and give passwords

What deletes, sends or ends something asks first, on a terminal:

```sh
lysctl wifi forget "Cafe Guest"
lysctl session reboot
```

A password is never typed on the command line, where other programs and the
history of the shell can read it. Give `-` in its place, and lysctl asks for it
without showing what you type:

```sh
lysctl wifi connect Home --passphrase -
```

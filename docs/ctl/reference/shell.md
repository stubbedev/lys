---
title: shell
outline: 2
---

<div v-pre>

# lysctl shell

The shell itself: whether it runs, starting and stopping it.

## status

Show whether the shell runs. It changes nothing.

```sh
lysctl shell status [OPTION]...
```

It is stopped, starting, or running once every bar is on screen. A session without a shell is an answer and no failure.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `state` | string |

## start

Start the shell, and return once it answers. It changes what can be changed back.

```sh
lysctl shell start [OPTION]...
```

A shell that already runs is left as it is.

With `--json` it prints an empty object.

## stop

Stop the shell, and return once it has ended. It changes what can be changed back.

```sh
lysctl shell stop [OPTION]...
```

The bars, the notifications and what else the shell shows are gone until it is started again.

With `--json` it prints an empty object.

## restart

Stop the shell and start it again. It changes what can be changed back.

```sh
lysctl shell restart [OPTION]...
```

Without a running shell it only starts one. A shell that could not be started again is not stopped.

With `--json` it prints an empty object.

## inspect

Open the widget inspector. It changes what can be changed back.

```sh
lysctl shell inspect [OPTION]...
```

It shows the names and classes that a custom style selects widgets by.

With `--json` it prints an empty object.

</div>

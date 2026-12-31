# Agents in a terminal

Run `lys-agent` in the folder of a project. It shows the same sessions as the
[window](/agents/window), also over ssh and without a desktop. Work goes on when you close
it with **Ctrl+C**.

<Shot name="agents-terminal" alt="The same session in a terminal, with the question under it" themed />

The last line names the keys that work where you are. **Ctrl+P** finds every other action by
its name, such as **Goal…** to have a session work until something is
[reached](/agents/window#set-a-goal).

| Key | What it does |
| --- | --- |
| **Enter**, **Shift+Enter** or **Ctrl+J** | Sends, begins a line |
| **Esc** | Stops the work, and gives back what waited |
| **Up**, in the first line | Takes back what waits, with its files |
| **Tab** | Goes from the field to the question and to the conversation |
| **PgUp**, **PgDn** | Scroll the conversation |
| **Ctrl+N** | Begins a session |
| **Ctrl+S**, **Ctrl+O** | Finds another session, another project |
| **Ctrl+L** | Chooses the model |
| **F2** | Renames the session |
| **Ctrl+G** | Opens what you write in `$VISUAL` or `$EDITOR` |
| **Ctrl+F** | Finds text in the conversation; **Up** and **Down** step through it |
| **Ctrl+R** | Goes back to before something you said |
| **Ctrl+Z** | Undoes the last change |
| **Ctrl+C** | Clears what you wrote, or closes the client |

In the conversation **Up** and **Down** go from one thing to the next, **Enter** opens it
and **Ctrl+Y** copies it. Paste the path of a picture to send it along. `@` and `/` work as
in the window.

## Answer a question

| Key | What it does |
| --- | --- |
| **1** | Allows the call once |
| **2** or **Esc** | Denies it |
| **3** | Allows what is listed under it from now on |
| **Tab** | Goes to the question when you have begun to write |

A password that a program asks for is typed there too. It does not show, and the agent never
sees it. **Esc** gives none. **Ctrl+T**, where it is offered, says that it is no password, so
that the agent types.

For [notifications](/agents/window#when-you-are-elsewhere) the terminal has to report its
focus. In tmux:

```sh
set -g focus-events on
```

## Sessions and models from a command line

```sh
lysctl agent list --project . -n 5   # the last changed first
lysctl agent watch                   # the list again whenever it changes
lysctl agent show 3kq                # the beginning of an id is enough
lysctl agent rename 3kq "Green build"
lysctl agent stop 3kq                # what it is doing, and what waits
lysctl agent delete 3kq              # restore brings it back for 30 days
lysctl agent restore 3kq
lysctl agent models                  # with their context and what they cost
```

`--json` prints [each of these](/ctl/reference/agent) for programs.
[`lysctl agent run`](/agents/#ask-from-a-script) asks from a script.

## Limits

- The client uses the sixteen colors of your terminal, and none with `NO_COLOR` set.
- Trusting a project and taking back what you allowed need the window.

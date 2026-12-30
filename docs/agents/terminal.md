# Agents in a terminal

Run `lys-agent` in the folder of a project. It shows the same sessions as the
[window](/agents/window), also over ssh and without a desktop. Work goes on when you
close it with **Ctrl+C**.

<Shot name="agents-terminal" alt="The same session in a terminal, with the question under it" themed />

It begins with a field for a new session, and lists your latest ones below it. The last
line always names the keys that do something where you are, and **Ctrl+P** finds every
other action by its name.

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
| **Ctrl+G** | Opens what you write in your editor, `$VISUAL` or `$EDITOR` |
| **Ctrl+F** | Finds text in the conversation |
| **Ctrl+R** | Goes back to before something you said |
| **Ctrl+Z** | Undoes the last change |
| **Ctrl+C** | Clears what you wrote, or closes the client |

In the conversation **Up** and **Down** go from one thing to the next, **Enter** opens the
steps of a tool, its output or a difference, and **Ctrl+Y** copies it.

**Ctrl+F** begins with the latest place that has the text. **Up** or **Enter** goes to
earlier ones, **Down** to later ones, and steps and output open where they hide it.
**Esc** leaves you at the one that shows.

Going back first tells what happens to the files and what cannot be undone. Choose the
conversation, the files or both. Your message is in the field again.

Paste the path of a picture to send the picture along. `@` and `/` work as they do in the
window.

**Goal…** under **Ctrl+P** has the session work until something is
[reached](/agents/window#set-a-goal).

## When it asks

A question stands where the field is. **1** allows the call once, **2** or **Esc** denies
it, and **3** allows from now on what is listed under it. When you have begun to write,
your keys go on writing: press **Tab** to answer first.

A password that a program asks for is typed there too. It does not show, and the agent
never sees it. **Esc** gives none, and **Ctrl+T**, where it is offered, says that no
password is asked for, so that the agent types.

[Notifications](/agents/window#when-you-are-elsewhere) tell you of a session while you are in
another window. The terminal has to say where the keyboard is, as most do; in tmux
`set -g focus-events on` lets it.

## Sessions and models from a command line

```sh
lys-agent sessions                      # the last changed first
lys-agent sessions list --project . -n 5
lys-agent sessions show 3kq             # the beginning of an id is enough
lys-agent sessions delete 3kq           # the window brings it back for 30 days
lys-agent models                        # with their context and what they cost
```

With `--json` each answers for programs. [`lysctl agent`](/ctl/reference/agent) does the
same.

## Colors

The client takes the colors of your terminal, light or dark. With `NO_COLOR` set it uses
none, and nothing is told by color alone. Code is colored within its sixteen colors.

These need the window: trusting a project, taking back what you allowed, and restoring a
deleted session.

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
| **Ctrl+Z** | Undoes the last change |
| **Ctrl+C** | Clears what you wrote, or closes the client |

In the conversation **Up** and **Down** go from one thing to the next, **Enter** opens the
steps of a tool, its output or a difference, and **Ctrl+Y** copies it.

Paste the path of a picture to send the picture along. `@` and `/` work as they do in the
window.

## When it asks

A question stands where the field is. **1** allows the call once, **2** or **Esc** denies
it, and **3** allows from now on what is listed under it. When you have begun to write,
your keys go on writing: press **Tab** to answer first.

[Notifications](/agents/window#when-you-are-elsewhere) tell you of a session while you are in
another window. The terminal has to say where the keyboard is, as most do; in tmux
`set -g focus-events on` lets it.

## Colors

The client takes the colors of your terminal, light or dark. With `NO_COLOR` set it uses
none, and nothing is told by color alone.

These need the window: going back to an earlier message, trusting a project, taking back
what you allowed, and restoring a deleted session.

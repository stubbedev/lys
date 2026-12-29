# Work with agents

Open **Agents** from the launcher, or run `lys-agents` with the folder of a project. It
reopens on the session you left, where you left it. Work goes on when you close the window.

Press **F1** in the window for its list of keys.

## Begin

**Ctrl+O** opens the folder of a project, and **Ctrl+N** begins a session in the one you
are in. Each project is listed with its latest sessions. A session says beside its title
that it works, that it waits for you or that it failed.

## Write

**Enter** sends and **Shift+Enter** begins a line.

- **Files:** drop or paste them, or press **Ctrl+Shift+A**. Pictures and short texts go
  along, ten at most. Of a file of the project, and of any other, the message names the path.
- **`@`** finds a file of the project by its name.
- **`/`** at the beginning runs a [command or a skill](/agents/how-it-works#skills-and-commands).
- **Model:** choose it below the text, and its effort. More effort takes longer and costs more.
- **While it works** what you send waits until the model gets to it. **Take Back** has
  it in the field again. **Ctrl+.** stops the work, and gives back what waited too.

What you have written in one session is still there when you come back from another.

## Answer

When something needs your word, the question stands over the text you write. It shows the
whole command and its folder, or the change of the file.

| Answer | What it allows |
| --- | --- |
| **Once** | This, and nothing after it |
| **Always for This Project** | All that is listed over the button, in every session of the project |
| **Deny** | Nothing. The model is told, and goes on |

The question never takes the keyboard, and does not take an answer in its first moment, so
that nothing you type or press for something else allows it. **F8** goes to it, first to
**Deny**. What can be dangerous each time has no **Always**.

**What Is Always Allowed…** in the menu of a session lists what you allowed for the
project. **Ask Again** takes it back.

A server may have you sign in on a page. The button names its host, and it opens only when
you press it.

## Go back

**Alt+Left** lists what you said. Choose a message to go back to before it, or press the
conversation with the right button. The window first shows which files of the project
would change, and which of them you or another program wrote last. Take back the
conversation, the files or both. Your message is in the field again, to say it better.

What commands did, files outside the project and files that git ignores cannot be taken
back. The window lists the commands that ran since. **Ctrl+Z** undoes going back, until
the session goes on.

## Context and cost

The line below the field says how full the context of the model is and what the session
has cost. Press it for the details. **Sum Up Now** makes the conversation shorter for the
model; it also happens by itself when the context is nearly full.

## Keep order

- **Rename a session:** **F2**. A title you gave is never replaced.
- **Delete a session:** **Delete** in the list. **Ctrl+Z** brings it back. After 30 days it
  is gone for good, with the versions of files it kept. Until then it is also in **Recently
  Deleted** at the end of the sidebar.
- **Find a session:** **Ctrl+Shift+F**, by the words of its title.

More than three steps in a row that went well are one line, as **7 steps**. Press it to see
each of them. What runs or failed always shows.

**F9** hides the sidebar, and **F6** goes from it to the text and to the conversation.

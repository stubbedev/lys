# Work with agents

Open **Agents** from the launcher, or run `lys-agents` with the folder of a project. It
reopens on the session you left, where you left it. Work goes on when you close the window.

<Shot name="agents" alt="A session that found why the wind is wrong, and asks whether it may run the tests and commit" themed />

Press **F1** in the window for its list of keys.

## Begin

**Ctrl+O** opens the folder of a project, and **Ctrl+N** begins a session in the one you
are in, or choose another project under the field of the new one. Each project is listed
with its latest sessions, and folds with a click on its name or with **Left** and
**Right**. A session shows beside its title that it works, that it waits for you or that
it failed.

In a git repository you also choose where the session works, under its field:

| Choice | What happens to your files |
| --- | --- |
| **In** the project | The session changes them as it goes |
| **In a Copy** | They stay as they are until you bring the changes over |

A copy begins with your files as they are now, or with a branch you pick. It is made when
you send the first message, and the session stays there. The branch of the copy stands
beside the title. Press it for what to do with the copy:

- **Bring Changes Over** puts what changed in the copy into your files, uncommitted.
  **Ctrl+Z** takes it back. When both sides changed the same place, nothing is brought over
  and the window lists the files.
- **Open the Folder** shows the files of the copy.
- **Throw the Copy Away…** first lists the files, commits and ignored files that are nowhere
  else. The session then goes on in the project.

If you do none of these, the copy stays. [More about copies](/agents/how-it-works#copies-of-a-project).

## Write

**Enter** sends and **Shift+Enter** begins a line.

- **Files:** drop or paste them, or press **Ctrl+Shift+A**. Pictures and short texts go
  along, ten at most. Of a file of the project, and of any other, the message names the path.
- **`@`** finds a file of the project by its name.
- **`/`** at the beginning runs a [command or a skill](/agents/how-it-works#skills-and-commands).
- **Model:** choose it below the text, and its effort. More effort takes longer and costs more.
- **When it asks:** choose it below the text too, for this session alone. A new one begins
  with what the **Agents** page of Settings says.

  | Choice | What the session does |
  | --- | --- |
  | **Ask First** | Asks before commands, and before the changes of files that your rules ask about |
  | **Edit Freely** | Never asks before it changes files in the project, and still asks before commands |
  | **Never Ask** | Runs any command and changes any file you can, without asking |

  What your [rules](/mcp/) deny is denied with each of them.
- **While it works** what you send waits until the model gets to it. **Take Back** has
  it in the field again. **Ctrl+.** stops the work, and gives back what waited too.

What you have written in one session is still there when you come back from another.

## Set a goal

**Ctrl+G** gives the session a goal: what it is to reach, as *every test passes*. It begins at
once, and works on until a model finds the goal reached. The line over the field shows how
the goal stands and why. Change it there, or clear it.

The session stops earlier when it needs something of you, when it fails, when you stop it,
or when the goal was checked 20 times since you last wrote. Your next message has it go on.
[More about goals](/agents/how-it-works#goals).

## Answer

When something needs your word, the question stands where you write, or over your text
once there is some. It shows the whole command and its folder, or the change of the file.

| Answer | What it allows |
| --- | --- |
| **Allow Once** (Enter) | This, and nothing after it |
| **Always for This Project** | All that is listed over the button, in every session of the project |
| **Deny** (Escape) | Nothing. The model is told, and goes on |

The question takes no answer in its first moment, and the keyboard only from an empty
field, so that nothing you type or press for something else allows it. **F8** goes to it.
Just write to say something else first. What can be dangerous each time has no **Always**.

**Always Allowed…** in the menu of a session lists what you allowed for the
project. **Ask Again** takes it back.

A program that asks for a password, as `sudo` does, asks you: type it there and press
Enter. It goes to that program alone, and the agent never sees it. **Skip** gives it
nothing, and **Not a Password**, where that can be, lets the agent type. [More about programs that ask](/agents/how-it-works#programs-that-ask).

A server may have you sign in on a page. The button names its host, and it opens only when
you press it.

## When you are elsewhere

A notification tells you when a session is done, failed or waits for you, unless you have
it before you in a window or terminal with the keyboard. **Open** shows it. A question
whether something may run is answered in the notification when all of it stands there,
with its folder; a longer one, a form and a change of a file are answered in the session.
Each session has one notification, which goes when you look at the session or answer
elsewhere. Do Not Disturb and Focus hold for them as for those of any app.

**Notifications** on the **Agents** page of Settings limits them to questions or turns them
off. What `lys-agent run` begins on its own tells you nothing: its command does when it ends.

## Go back

Point at a message to copy it, or to go back to before it. **Alt+Left** lists what you
said, to choose from. The window first shows which files of the project
would change, and which of them you or another program wrote last. Take back the
conversation, the files or both. Your message is in the field again, to say it better.

What commands did, files outside the project and files that git ignores cannot be taken
back. The window lists the commands that ran since. **Ctrl+Z** undoes going back, until
the session goes on.

## Context and cost

The ring below the field shows how full the context of the model is. Press it for the
details and for what the session has cost. A model whose price lys does not know is said to
cost an unknown amount; [enter its price](/shell/guide/launcher-ai#options-of-a-provider) and
later answers count. A plan at a flat rate has no charge by the token. **Summarize Now** makes the conversation shorter for the
model; it also happens by itself when the context is nearly full.

## Keep order

- **Rename a session:** **F2**. A title you gave is never replaced.
- **Delete a session:** **Delete** in the list. **Ctrl+Z** brings it back. After 30 days it
  is gone for good, with the versions of files it kept. Until then it is also in **Recently
  Deleted** at the end of the sidebar.
- **Find a session:** **Ctrl+Shift+F**, by the words of its title, also mistyped.

Three steps or more in a row that went well are one line, as **Read 7 files**. Press it to
see each of them. What runs or failed always shows.

The counts of lines at the top, as **+12 −3**, open what the session changed, file by file.

**F9** hides the sidebar, and **F6** goes from it to the text and to the conversation.

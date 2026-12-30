# Work with agents

Open **Agents** from the launcher, or run `lys-agents` with the folder of a project. Work
goes on when you close the window. **F1** lists the keys.

<Shot name="agents" alt="A session that found why the wind is wrong, and asks whether it may run the tests and commit" themed />

## Begin

1. **Ctrl+O** opens the folder of a project.
2. **Ctrl+N** begins a session in it.
3. In a git repository, choose under the field where the session works:

| Choice | What happens to your files |
| --- | --- |
| **In** the project | The session changes them as it goes |
| **In a Copy** | They stay as they are until you bring the changes over |

A copy is a git worktree in `.worktrees`, on a branch of its own. Files that git ignores are
not in it. Press its branch beside the title:

- **Bring Changes Over** puts what changed into your files, uncommitted. When both sides
  changed the same place, nothing is brought over and the window lists the files.
- **Open the Folder** shows the files of the copy.
- **Throw the Copy Away…** first lists what is nowhere else.

## Write

**Enter** sends and **Shift+Enter** begins a line.

| To | Do this |
| --- | --- |
| Add files | Drop or paste them, or **Ctrl+Shift+A**; ten at most |
| Name a file of the project | Type `@` |
| Run a [command or a skill](/agents/extend#commands) | Type `/` at the beginning |
| Choose the model, its effort and [how much it asks](/agents/permissions#choose-how-much-it-asks) | Press them below the field |
| Say something while it works | Send it: it waits, and **Take Back** returns it |
| Stop the work | **Ctrl+.** |

## Set a goal

**Ctrl+G** gives the session a goal, such as *every test passes*. It works on until the small
model finds the goal reached. The line over the field shows how it stands.

It stops earlier when it needs you, fails, or was checked 20 times since you last wrote. Your
next message has it go on.

## Answer

A question stands where you write. It shows the whole command and its folder, or the change
of the file.

| Answer | What it allows |
| --- | --- |
| **Allow Once** (Enter) | This, and nothing after it |
| **Always for This Project** | All that is listed over the button, in every session of the project |
| **Deny** (Escape) | Nothing. The model is told, and goes on |

**F8** goes to the question. **Always Allowed…** in the menu of a session lists what you
allowed, and **Ask Again** takes it back. [What agents may do](/agents/permissions) says what
is asked about.

When a program asks for a password, type it there and press Enter. It goes to that program
alone. **Skip** gives it nothing.

## When you are elsewhere

A notification tells you when a session is done, failed or waits for you. **Open** shows it,
and a short question can be answered there. Do Not Disturb and Focus hold for them.

**Notifications** on the **Agents** page of Settings limits them to questions or turns them
off.

## Go back

**Alt+Left** lists what you said, to go back to before it. Take back the conversation, the
files or both. The window first shows which files would change. **Ctrl+Z** undoes going back,
until the session goes on.

These cannot be taken back:

- files outside the project, and what commands did there
- files that git ignores, `.env` files, keys and files over 8 MiB
- files of a project with more than 50,000 files or 1 GiB

## Context and cost

The ring below the field shows how full the context of the model is. Press it for what the
session has cost.

- **Summarize Now** makes the conversation shorter for the model. It happens by itself when
  the context is three quarters full. You still see all of it.
- When a price is unknown, [enter it](/shell/guide/launcher-ai#options-of-a-provider) and
  later answers count.

## Keep order

| To | Do this |
| --- | --- |
| Find a session | **Ctrl+Shift+F** |
| Rename a session | **F2** |
| Delete a session | **Delete** in the list; **Ctrl+Z** or **Recently Deleted** brings it back for 30 days |
| See what a session changed | Press the counts at the top, such as **+12 −3** |
| Hide the sidebar | **F9** |

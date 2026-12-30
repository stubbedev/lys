# How it works

`lys-agentd` owns every session: it talks to the models, runs the tools, asks
what has to be asked and stores what was said. Clients show it and may come and
go; an answer goes on without them.

The package installs:

| File | What it does |
| --- | --- |
| `lys-agentd` | The service |
| `lys-agent` | The client in a terminal, which also asks once for scripts |
| `lys-agentd.socket` | The systemd user unit that listens on `$XDG_RUNTIME_DIR/lys-agents/service.sock` |
| `lys-agentd.service` | The unit the socket starts |

Only processes of the same user are heard on the socket. `agents/agentsapi` is
the contract and `agents/agentsock` its client in Go.

## Commands

A command has the environment its client had when it opened the project, so a
development shell or `direnv` holds for it. A command line is read before it
runs. It runs at once when each program in it is known to only read, with flags
and operands that are listed for it in `agents/tool/shell`. A flag that is not
listed, a wildcard that could become one, a variable that is set or a file that is
written makes it a question.

What can be allowed for good is as narrow as the command: `git commit` allows
`agent_shell_git_commit`, not all of git. For a program that runs others, as
`python`, `make` or `find -exec`, only the same text in the same directory can be
allowed.

Of several programs in one line, as `go vet ./... && go test ./...`, each is allowed by
its own name. What was allowed one by one runs together too, and the question names only
what was not.

A change below `.git`, or of a directory that holds one, is asked about each time,
as git runs what some of the files there name. So is one of a start-up file, also
when `cp` or another program that changes files was allowed, and a command of such a
program that does not tell which files it changes, as with a wildcard.

What an agent reads goes to the provider of the model. Outside the project it is
asked about reading a hidden entry of the home folder, a folder that holds them, and
what is below the config, data and runtime directories.

Of what a command writes, the first 6,000 bytes and the last 128 KiB are held in
memory, up to 64 MiB are kept in a file, and the model reads at most 30,000 bytes
at once. The memory and time of the command itself are not limited.

### Programs that ask

The model can run a command on a terminal, for a program that asks something, and type into
it. Typing is approved as the command is, and beside that by a permission of its own for
this command in this folder.

While a program asks for a password, the model cannot type. You are asked instead, with the
command and the last line it wrote. What you answer goes to the program. It is not stored
or logged, and is left out of what the program writes after that when it has four bytes or
more. The question goes when the program asks for no password any more, or ends. In a
session that nobody answers, the program gets nothing.

A program asks for a password when it has the terminal hide the line that is typed. Programs
that edit their line themselves, as `python3` and `bash` do, hide it too but read each key:
the model types into those, unless the line they wrote last has a word like password,
passphrase, PIN or code, in one of the languages of lys. That is a guess. If it is wrong,
choose **Not a Password**: the model may then type at that prompt for as long as the program
runs. A program of this kind that asks in other words, or on a line above, is not noticed.

## Instructions of a project

A session begins with `AGENTS.md` and `CLAUDE.md` of the project, with their `.local.md`
beside them, and with `~/.agents/AGENTS.md` and `~/.claude/CLAUDE.md`. Those deeper in the
project are read when a tool first touches something below their folder, the outer ones
first, and again once a summary has taken their place. Those in a folder that git
ignores, as the dependencies of a project often are, are not read.

Of one file the model gets 32 KiB, and 96 KiB of all at the beginning and of all that
come later. It is told where a file goes on.

## Pages from the web

Fetching a page is asked about for each host. The address is checked after the name
was looked up and again for each redirect: one of this machine or of a private
network is reached only when the model asks for it as such, and then you are asked
every time. A redirect to another host is not followed; the model is told of it. A
page may hold 8 MiB. The model gets it as Markdown, and a long one is put in a file.
It may ask for some lines alone, or for those that match an expression. A host that
refuses because it is asked too much is asked once more, after the time it names if that is
at most 20 seconds.

## Searching the web

The model can search the web once you choose with whom, under **Web Search** on the
**Agents** page of [Settings](/settings/) or in
[`agents.search`](/shell/config/agents). Nobody is asked otherwise.

| Provider | What it needs |
| --- | --- |
| `brave` | an API key of Brave Search |
| `tavily` | an API key of Tavily |
| `searxng` | the `url` of your instance, which has to answer with JSON (`search.formats` in its settings). It is reached with https, or with http on this machine |

Settings keeps a key in the [Secret Service](/secrets/). This does the same from the
terminal:

```sh
lysctl secret set "Brave Search" - -a xdg:schema=dev.stubbe.lys.Agents.Search -a provider=brave
```

You are asked before the first search with a provider, as for a new host, and are shown
what is searched for. A page that was found is fetched like any other.

## Language servers

With `gopls`, `rust-analyzer`, `clangd`, `typescript-language-server`, `pyright`,
`zls`, `lua-language-server` or `shell-lsp` on the path, the model can ask for the
problems of a file, for definitions and for uses, and can rename a name everywhere.
A server may run programs that the project names, so it starts only in a trusted
project, and you are asked before.

Name others, or replace one of these, in `$XDG_CONFIG_HOME/lys-agents/lsp.json`:

```json
{
  "servers": {
    "biome": {
      "command": ["/opt/biome/bin/biome", "lsp-proxy"],
      "languages": { ".json": "json", ".css": "css" },
      "roots": ["biome.json", ".git"],
      "settings": { "biome": { "requireConfiguration": true } }
    },
    "typescript-language-server": { "command": ["tsc", "--lsp", "--stdio"] }
  }
}
```

| Key | What it is |
| --- | --- |
| `command` | A program and its arguments, found on the path or named from the root of the file system |
| `languages` | The id of the language, by the ending or the whole name of a file |
| `roots` | What a project of it has at its top. The nearest folder with one is where it works, else the project |
| `options` | What it is sent as it starts, its `initializationOptions` |
| `settings` | Its settings by their sections |

What you leave out of a server that is known stays as it is. Yours are tried before the
known ones, and only one of them may read a kind of file. A project cannot name any. You
are asked about yours as about the others, and again when a file of `roots`, the command
or the settings change.

## Goals

A session with a goal is judged each time its model is done, after its agents have ended and
your `Stop` hooks let it end. The small model reads the goal and the last 24 KiB of the
conversation, with the results of tools, and says that the goal is reached, that it is not,
or that you are needed, and why. What it says is shown to you, and told the session when it
goes on. When the small model fails, that of the session is asked.

An answer that is none of the three stops the goal, as an error does. So does the 20th check
since you last wrote. What judging costs counts for the session. A turn that another session
asked for is not judged.

The goal is stored with the session. After the service was restarted it goes on with your
next message, not by itself.

## Skills and commands

A skill is a directory with a `SKILL.md` that tells how a kind of task is done, and
files beside it. The model sees the names and descriptions of the skills when a
session begins, and opens one when it fits. A command is a Markdown file whose text is
said as your prompt when you run it. You can run a skill like a command.

| Looked for in | Whose |
| --- | --- |
| `$XDG_CONFIG_HOME/lys-agents`, `~/.agents`, `~/.claude` | yours |
| `.agents`, `.claude` in the project | the project's, once you trust it |

They are below `skills/<name>/SKILL.md` and `commands/<path>.md` there. Of two skills
with one name the first in this order counts, so a project cannot take the place of
yours. Commands are told apart as `user:git:commit` and `project:git:commit`, skills are
`skill:<name>`. A file of a project that is a link out of it is not read.

Both begin with front matter:

| Setting | Of | What it does |
| --- | --- | --- |
| `description` | both | Says what it is for. A skill needs it |
| `argument-hint` | both | Shows which arguments it takes |
| `name` | skills | Must be the name of the directory if it is given |
| `disable-model-invocation` | skills | `true` keeps it for you: the model is not offered it |
| `user-invocable` | skills | `false` keeps it for the model: it is no command |

In a command `$ARGUMENTS` stands for all you typed after its name. Other names in
capitals, as `$ISSUE`, take a word each in their order, and the last one takes what is
left. Arguments that nothing stands for are added at the end. Shell commands in the text
are not run.

A skill allows nothing: what it has the model run is approved as usual. When a command
runs a file of a skill that the project brings, you are asked again whenever a file of
that skill is new or changed, also if you allowed the command for good.

## Hooks

A hook is a program that runs at a moment of a session and may refuse what is about to
happen. Yours are in `$XDG_CONFIG_HOME/lys-agents/hooks.json`, those of a project in its
`.agents/hooks.json`:

```json
{
  "hooks": {
    "PreToolUse": [{"name": "no-lockfile", "matcher": "edit|write", "command": ["/home/me/bin/check", "--strict"], "timeout": 10}],
    "Stop": [{"command": ["/home/me/bin/tests-pass"]}]
  }
}
```

`command` is a program and its arguments, not a line for a shell. Your own programs are
found on the path or named from the root of the file system. `matcher` is a regular
expression for the whole name of the tool. A hook may take 30 seconds unless `timeout`
says otherwise, 600 at most, and write 64 KiB.

| Event | When | Refusing it |
| --- | --- | --- |
| `SessionStart` | before the first prompt | does nothing |
| `UserPromptSubmit` | before the model is told a prompt | ends the turn without it |
| `PreToolUse` | before a call is approved | denies the call |
| `PostToolUse` | after a call | tells the model the reason |
| `Stop` | when the model is done | has it go on with the reason, five times in a turn |
| `SubagentStop` | when an agent that a session started is done; `matcher` is for its kind | has it go on, as `Stop` does |
| `PreCompact` | before a summary | prevents one that you asked for |
| `PostCompact` | after a summary | does nothing |

It reads a JSON object with `event`, `session_id`, `cwd` and, as they apply, `tool_name`,
`tool_input`, `tool_response`, `prompt`, `message`, `trigger` and `agent_type`, the kind of
agent that another session started. It answers by its exit
status: 2 refuses, with its error output as the reason, and 49 ends the turn. With 0 it
may write an object with `decision` (`deny`), `halt`, `reason` and `context`, which the
model is told.

A hook that is missing, takes too long, ends with another status or writes what cannot be
read has given no answer. At `PreToolUse` that denies the call and at `UserPromptSubmit`
it ends the turn, as what it was to refuse would pass otherwise. The reason names the hook
and the file that has it: mend or remove it there and go on, as the file is read each
time. At the other events the failure is shown and stops nothing.

A hook allows nothing. A call that it lets pass is approved as if there were none. A
file of hooks that cannot be read ends the turn, as what it was to refuse would pass.

The hooks of a project run once you trust it and allowed them, and you are asked again
when they, or the files they name, change. When you do not allow them, the session goes
on without them. A hook of yours that runs a file of the project counts as the
project's: without trust it gives no answer. In a project you do not trust your hooks
start in the directory that the session has for its own files.

## Agents that help a session

A session may start others with the tool `agent`, and leads them with `agents`. Each has
a conversation of its own and is told only what the session writes to it. What it answers
last is the result of the call. One in the background is told of when it ends.

There are the kinds `general`, with the model and the tools of its session, and `explore`,
which finds things out on the small model and changes nothing. Yours are Markdown files in
`agents` of the directories that hold skills, those of a project count once you trust it:

```markdown
---
description: Reviews a change
tools: read, search, shell
model: small
isolation: worktree
---
Look for what breaks, not for style.
```

`tools` are all that it has, `disallowedTools` what it has not. `model` is `large`, the one
of the session, `small`, or a provider and a model; one that is not set up is replaced by
that of the session, which the result says. `skills` are those it begins with. A
`permissionMode` is ignored: a kind cannot say that less is asked about.

An agent never may more than the session that started it: it has no tool which that has
not, and it is at least as careful as each session above it: with **Edit Freely** it changes
the files of its own folder without asking, and only below **Never Ask** can it ask nothing. You are asked in your own session, where the question names the
agent. What you always allow holds for every session of the project and their agents, until
you take it back or no longer trust the project. When the agent that asks, or one above it,
has a worktree of its own, it holds only for the agent with that worktree
and those below it: a yes to what happens in a copy is none for your own files. The
question says which. So it is with the hooks, servers and programs of the project that you
let such an agent start, and with a no to its hooks. What you allow in a worktree, or for
what another session asks, is forgotten when the service ends.

Agents may start agents, which may not. Eight work at a time at each of the two depths, and
a session has 24 at most that work or wait. When you cancel a session, all below it end.

With `worktree`, in a project you trust, an agent works in a git worktree in `.worktrees` of
the repository, on a branch `agent/…` of its own. It begins with what is not committed too,
but not with files that git ignores. You are asked first, as making one runs the filters
that the repository configures. A worktree in which nothing was changed, committed or left
is removed with its branch when the agent ends. Any other stays, and the result says where.
There is none of a repository that holds other ones, or that has no commit.

## Copies of a project

A session [in a copy](/agents/window#begin) works in a git worktree too, in `.worktrees` of
the repository, on a branch `agent/copy-…`. Files that git ignores are not in it, so what
was installed or built has to be made again there. What you always allow for the project
holds in the copy; what you allow in the copy holds only for that session, until the
service ends.

Bringing changes over merges what changed since the copy was made, or since you last did so,
into your files. It leaves your branch, your commits and what you have staged alone.

A copy is thrown away only as you last saw it: if it changed since, you are asked again.
When a deleted session goes for good after 30 days, its copy goes with it only if all it
holds is in the project or on another branch.

A project you do not trust gets no copy when the settings of the repository itself name
programs that git would run for it, such as filters.

## Sessions that tell each other something

A session can list your other sessions in the same project and tell one something with the
tool `peers`. You are asked before it does, for each session it tells. The other one hears it
in a turn of its own, after the one it is in, and the message is shown with the session that
said it.

What another session says is not your word. The model is told so, and in that turn nothing is
allowed by what you allowed the session before. It is also no less careful than the session
that said it: one with **Never Ask** still asks about what one with **Ask First** has it do,
and the question names the session that led to it. Between two sessions with **Never Ask**
nothing is asked. What you allow then holds for what that session has this one do. No `UserPromptSubmit` hook runs for it.

A message has 16 KiB at most, five wait in a session at most, and after you said something to
a session ten may come of it in all, however many sessions answer each other. Then one of you
has to say something again. Agents that help a session have no peers, and neither has a
session of `lys-agent run`, in which nobody would be asked.

## Notes

The model keeps notes for later sessions, of one project or of all. You are asked
before one is kept or deleted. A session begins with their titles, at most 4,000
characters of them. Clones of a trusted project share its notes by the address of
their origin. A scope holds 500 notes; the least used go first. Values of variables
with names such as `API_TOKEN`, and what looks like a key or a password, are left
out.

## Long sessions

A model takes only so much at once. When half of that is used, long results of old
calls and old pictures are no longer sent, and long old answers only in part. When
three quarters are used, the oldest turns are replaced by a summary that the small
model writes, with the todos that are left, the jobs that run and the files that were
used last. Both change only what the model is sent: the session shows and stores all
of it.

## What a model costs

lys carries a list of the models of many providers, from the public catalogue
[models.dev](https://models.dev): how much each reads and writes at once, whether it sees
pictures and calls tools, and what it costs. A model is found by the address of its
provider and its name. The list comes with each release and nothing is fetched for it.

What the config says of a model wins, then what the provider itself tells, then the list.
A price can also depend on how long a request is, as with some models past 200,000 tokens.
When nobody knows a price, the cost is said to be unknown and never to be nothing. Models of
Ollama on your own computer cost nothing.

## Going back

The files of a project are kept before each prompt, so that a client can put the
conversation, the files or both back to how they were. That also undoes what you
changed in them since; the client is told first which files it would change, and which
of them were last written by you or by a command rather than by the session's own tools.
lys-agents keeps them itself, below `$XDG_DATA_HOME/lys-agents/checkpoints` where only
you can read them, and neither runs `git` nor changes what it keeps.

Going back can be undone, also after a restart. The files are kept as they are first,
and nothing is put back when that fails. A file that is written in the meantime is left
alone and named. What was dropped of the conversation can come back until the session
goes on with another prompt or a summary.

What is not kept is not touched either:

- what `.gitignore` names, and `.git`
- files past 8 MiB
- `.env` files, keys and files of passwords, by their names, and files that hold the
  value of a variable such as `API_TOKEN`

The files are kept for the latest 100 times you asked or went back in a project, and
take 5 GiB for all projects together: the oldest go first, but never those that undo
the latest time you went back in a project. A project that is gone loses its own after
30 days. Nothing is kept of a project with more than 50,000 files or 1 GiB, or of one
that holds your home folder.

## What is stored

Sessions, messages, usage and the prompts that wait are in one SQLite database
below `$XDG_DATA_HOME/lys-agents`. A prompt is stored before it is accepted. When
the service ends while prompts wait, they are shown again afterwards, and go on
with the next prompt or an empty one; nothing is sent to a model by itself.

A session that you delete is kept for 30 days, with those that it started, and can be
brought back whole. Then all of it goes, with the files it kept.

# What agents may do

An agent runs as you. It asks before it does anything but read and change the project.

| It wants to | It |
| --- | --- |
| Read a file, or run a command that only reads | goes ahead |
| Change a file of the project | goes ahead, unless your rules ask |
| Read hidden entries of your home folder, or the config, data and runtime folders | asks |
| Run any other command | asks |
| Change `.git` or a start-up file | asks every time |
| Fetch a page from the web | asks for each host, and every time for this machine or a private network |
| Search the web | asks before the first search with a provider |

**Always for This Project** allows only what the question lists: `git commit`, not all of
git. For a program that runs others, such as `python` or `make`, it is that exact command
in that folder.

## Choose how much it asks

Choose it under the field of a session, or for new sessions with
[`agents.approvals`](/agents/#set-what-a-new-session-begins-with):

| Choice | What the session does |
| --- | --- |
| **Ask First** | Asks before commands, and before the changes of files that your rules ask about |
| **Edit Freely** | Changes files in the project without asking; still asks before commands and changes of `.git` |
| **Never Ask** | Runs any command and changes any file you can, without asking |

## Write rules

The rules of [MCP](/mcp/) hold for the agents too. These ask before every change of a file
and never run `sudo`:

```yaml
mcp:
  confirm: [agent_write]
  deny:
    tools: ["agent_shell_sudo_*"]
```

What `deny` names is denied with every choice above.

## Trust a project

A project can bring MCP servers, language servers, hooks, commands, skills and agents. None
of them is used until you trust it.

1. A line over the field says what the project brings. **Review…** shows each thing word for
   word.
2. **Trust This Project** takes it as you saw it. You are asked again when any of it changes.
3. Begin a new session: one that runs keeps the servers it began with.

<Shot name="agents-review" alt="The review of a project: a hook, an MCP server and a command word for word, and the button that trusts them" themed />

**What the Project Brings…** in the menu of a session has **Stop Trusting**. The **Agents**
page of Settings lists every project you trust or always allow something in, and takes
either back.

## Passwords

- When a program such as `sudo` asks for a password, you type it. The agent never sees it,
  and it is not stored or logged.
- **Not a Password** lets the agent type at that prompt. For a program that edits its line
  itself, such as `python3`, a password prompt is recognised by its words, which can fail.
- An MCP server that asks for a password, a key or a card number is refused.

## What leaves your computer

| What | Goes to |
| --- | --- |
| What you write, the files the agent reads, the output of commands | The provider of the model |
| `AGENTS.md` and `CLAUDE.md` of the project and of your home folder, and the titles of notes | The provider of the model |
| What a search looks for | The search provider you chose |
| The arguments of a tool, and your answers to its form | The MCP server it belongs to |

With a model in Ollama on this machine, nothing goes to a provider. Prices and limits of
models come with lys and are not fetched.

## What is stored

| Where | What |
| --- | --- |
| `~/.local/share/lys-agents` | Sessions, messages and usage |
| `~/.local/share/lys-agents/checkpoints` | The project's files before each prompt, to [go back](/agents/window#go-back) |
| Your keyring | API keys and sign-ins |

- A deleted session is gone for good after 30 days.
- Checkpoints keep the latest 100 prompts of a project and 5 GiB in all.
- The agent asks before it keeps a note for later sessions. Notes leave out what looks like
  a key or a password.

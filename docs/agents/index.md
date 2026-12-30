# Agents

Coding agents work on a project with a language model: they read and change its
files, run commands and keep every session.

<Shot name="agents" alt="A session that found why the wind is wrong, and asks whether it may run the tests and commit" themed />

- [Work with agents](/agents/window): the window
- [Agents in a terminal](/agents/terminal): the same sessions, also over ssh
- [How it works](/agents/how-it-works): the service, what is asked about, what is stored

## Choose a model

The agents use the providers of the launcher: add one on the **AI** page of
[Settings](/settings/) or in the config, as [AI chat](/shell/guide/launcher-ai#ai)
says: Claude, OpenAI, Gemini, Amazon Bedrock, any server that speaks as OpenAI does, or
Ollama. A key of a provider is read from the [Secret Service](/secrets/). A model
in Ollama needs none.

A new session asks the model of the launcher, and writes titles and summaries with it.
The **Agents** page of Settings chooses others for the agents, and whether a new session
asks before it edits.

## Ask from a script

```sh
lys-agent run "Why does the build fail?"
git diff | lys-agent run -q "Write a commit message for this"
```

| Option | What it does |
| --- | --- |
| `-C directory` | Works in this directory instead of the current one |
| `-m provider/model` | Asks this model |
| `-reasoning-effort effort` | How much the model thinks |
| `-s id` | Goes on with a session; the beginning of its id is enough |
| `-q` | Prints only the last answer |
| `-json` | Prints one JSON object a line: text, tool calls, results, usage and the outcome |
| `-approve-all` | Allows every tool call without asking, but for what `deny` names |

Nobody is there to answer a question in a script, so a call that needs an
approval is denied. `-approve-all` allows all of them: the model can then run any
command as you. `lys-agent -approve-all` begins the client in the terminal with a session
that never asks, and later sessions go by your settings again.

## What it may do

Reading files, changing those of the project and commands that only read run at
once, but not reading the hidden entries of your home folder or where programs keep
their settings and data. Everything else is asked about, and you allow it once or always
for the project. The question shows what exactly that allows, and the window lists it to
be taken back. The rules of [MCP](/mcp/) hold for the agents too:

```yaml
mcp:
  confirm: [agent_write]
  deny:
    tools: ["agent_shell_sudo_*"]
```

These ask before every change of a file, and never run `sudo`.

A session in the [window](/agents/window) can ask less: **Edit Freely** no longer asks
before a change of a file in the project, whatever `confirm` says, and **Never Ask** asks
nothing. What `deny` names stays denied in both, and Edit Freely still asks before a
change of what git keeps in `.git`.

## What a session begins with

What a new session begins with is on the **Agents** page of Settings, or in the config:

<Shot name="settings-agents" alt="The Agents page of Settings: the models, and new sessions that never ask" themed />

```yaml
agents:
  model: claude/claude-opus-5-6
  effort: medium
  small-model: claude/claude-haiku-5-5
  small-effort: low
  max-output: 64000
  approvals: never
  notifications: questions
```

`effort` and `small-effort` are `default`, `none`, `minimal`, `low`, `medium`, `high`,
`xhigh` or `max`. The small one is for titles, summaries and [goals](/agents/how-it-works#goals), and for agents that have the
small model. A model that is known not to take an effort goes by its own. `max-output` is how many
tokens an answer has at most, with what the model thinks before it: 32000 unless you say
otherwise.

| `approvals` | A new session begins with |
| --- | --- |
| `rules` | **Ask First** |
| `edits` | **Edit Freely** |
| `never` | **Never Ask** |

The setting holds for sessions of the window, the terminal, the launcher, the bar and scripts, and
for the agents they start. Sessions that exist keep what they have. Hooks run with
`never` too and can refuse a call, and whether a project is [trusted](#trust-a-project)
stays a question of its own.

`notifications` is `always`, `questions` for sessions that wait for you alone, or `never`:
see [When you are elsewhere](/agents/window#when-you-are-elsewhere).

## Trust a project

A project can name programs of its own: the servers of MCP in its `.mcp.json`, or a
language server below its `node_modules`. It can also bring hooks, commands, skills and
agents. None of it is used until you have trusted the project.

A line over the text you write says what an untrusted project brings. **Review…** shows
each thing word for word, and **Trust This Project** takes it as you saw it. When any of
it changes the line is there again, and a hook or a server that changed does not start
until you allow it as it is now. **What the Project Brings…** in the menu of a session
shows it at any time, and has **Stop Trusting**. The **Agents** page of Settings lists
every project you trust or always allow something in, and takes either back.

A session that has begun keeps the servers it began with. Trust the project before you
begin one to have its servers in it. A language server asks before it starts the first
time, and again when a file that decides what it does has changed.

## Servers of MCP

The agents use the tools of the [MCP](https://modelcontextprotocol.io) servers in
`~/.config/lys-agents/mcp.json`, and of those in the `.mcp.json` of a trusted
project:

```json
{
  "mcpServers": {
    "tickets": { "command": "tickets-mcp", "args": ["--read-only"], "env": { "TOKEN": "${TICKETS_TOKEN}" } },
    "wiki": { "type": "http", "url": "https://wiki.example/mcp", "headers": { "Authorization": "Bearer ${WIKI_TOKEN}" } }
  }
}
```

`${NAME}` is a variable of the environment and `${NAME:-text}` has a default. A
command gets only the common variables and those in `env`. A server that still speaks
the older transport has the type `sse`. Each tool of a server is asked about by a rule
of its own, as `agent_mcp_tickets_search`.

A server may ask you something while one of its tools runs. The form names the
server, and what you answer goes to that server and not to the model. A server that
wants a password, a key or the number of a card is refused, and you are not asked.

The prompts of the servers are commands that you can run, as `mcp:tickets:triage`. The
model is told that the server wrote them.

A server on the web may want you to sign in. When an agent first needs it you are asked,
with the host whose page it is, and the page opens only if you want to. The sign-in is
kept in your keyring and is sent to the address of that server and to no other. Most
servers need no more than their `url`. If a server says that programs cannot register
themselves, register one where it signs in, with a redirect to `http://127.0.0.1:<port>/`,
and name it:

```json
"wiki": {
  "url": "https://wiki.example/mcp",
  "oauth": { "clientId": "lys", "clientSecret": "${WIKI_SECRET}", "callbackPort": 8123, "issuer": "https://login.example" }
}
```

`clientSecret`, `callbackPort` and `issuer`, who it is registered with, can be left
out. A server with an `Authorization` in its `headers` never asks you to sign in.

## Running it

lys-agents comes with [the whole desktop](/install/). systemd listens on the
socket of the service and starts it when a client connects.

::: code-group

```nix [NixOS]
{
  imports = [inputs.lys.nixosModules.lys-agents];
  services.lys-agents.enable = true;
}
```

```nix [home-manager]
{
  imports = [inputs.lys.homeModules.lys-agents];
  services.lys-agents.enable = true;
}
```

```sh [Debian, Fedora]
systemctl --user enable --now lys-agentd.socket
```

:::

The home-manager module writes your [hooks](/agents/how-it-works#hooks), servers of
[MCP](#servers-of-mcp) and [language servers](/agents/how-it-works#language-servers) too:

```nix
services.lys-agents = {
  hooks.PreToolUse = [
    { matcher = "edit|write"; command = ["${pkgs.my-check}/bin/check" "--strict"]; timeout = 10; }
  ];
  mcpServers.wiki = { url = "https://wiki.example/mcp"; headers.Authorization = "Bearer \${WIKI_TOKEN}"; };
  languageServers.typescript-language-server.command = ["${pkgs.typescript}/bin/tsc" "--lsp" "--stdio"];
};
```

What stands there is readable by everybody on the machine, so name a secret as
`\${NAME}` and not the secret itself.

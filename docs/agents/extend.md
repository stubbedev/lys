# Extend the agents

Your own servers and hooks are in `~/.config/lys-shell/config.yaml`, under
[`agents`](/shell/config/agents), and your texts in `~/.config/lys-agents`. A project's are
used once you [trust it](/agents/permissions#trust-a-project).

| To add | Yours | A project's |
| --- | --- | --- |
| [MCP servers](#mcp-servers) | `agents.mcp-servers` | `.mcp.json` |
| [Skills](#skills) | `skills/<name>/SKILL.md` | `.agents/skills/<name>/SKILL.md` |
| [Commands](#commands) | `commands/<name>.md` | `.agents/commands/<name>.md` |
| [Agents](#agents) | `agents/<name>.md` | `.agents/agents/<name>.md` |
| [Hooks](#hooks) | `agents.hooks` | `.agents/hooks.json` |
| [Language servers](#language-servers) | `agents.language-servers` | |

Your MCP servers, hooks and language servers are also under **Extensions** on the **Agents**
page of Settings:

<Shot name="settings-agents-extensions" alt="The extensions on the Agents page of Settings: an MCP server with its command, the variable its token comes from and the tools it may not use" themed />

| In Settings | What it does |
| --- | --- |
| **Choose Tools** | Starts the server and lists its tools, to pick those the agents have |
| **Add Variable**, **Add Header** | Takes the value from a variable of your session |
| **When** | Picks the moment of a hook, and the tools it is for |

Skills, commands and agents are also read from `~/.agents`, `~/.claude` and the project's
`.claude`. Of two skills with one name, yours counts. Commands are told apart as
`user:fix` and `project:fix`.

## Instructions

A session begins with `AGENTS.md` and `CLAUDE.md` of the project, with their `.local.md`
beside them, and with `~/.agents/AGENTS.md` and `~/.claude/CLAUDE.md`. Those in a folder
deeper down are read when the agent first works there. At most 32 KiB of a file is sent.

## MCP servers

```yaml
agents:
  mcp-servers:
    tickets:
      command: [tickets-mcp, --read-only]
      env: { TOKEN: "${TICKETS_TOKEN}" }
    wiki:
      url: https://wiki.example/mcp
      headers: { Authorization: "Bearer ${WIKI_TOKEN}" }
```

- `${NAME}` is a variable of the environment, `${NAME:-text}` one with a default. A command
  gets only the common variables and those in `env`.
- A server with the older transport has `transport: sse`.
- `enabled: false` leaves one out, also one that a project brings.
- Rules name a tool as `agent_mcp_tickets_search`.
- The prompts of a server are commands, such as `mcp:tickets:triage`.

A server on the web that wants a sign-in opens its page after you agree. The sign-in is kept
in your keyring and sent to that server alone. When programs cannot register themselves,
register one with a redirect to `http://127.0.0.1:<port>/` and name it:

```yaml
agents:
  mcp-servers:
    wiki:
      url: https://wiki.example/mcp
      oauth:
        client-id: lys
        client-secret: "${WIKI_SECRET}"   # these three only if yours has them
        callback-port: 8123
        issuer: https://login.example
```

A project's `.mcp.json` has the format that other programs read too:

```json
{
  "mcpServers": {
    "tickets": { "command": "tickets-mcp", "args": ["--read-only"], "env": { "TOKEN": "${TICKETS_TOKEN}" } },
    "wiki": { "type": "http", "url": "https://wiki.example/mcp" }
  }
}
```

## Web search

Off until you choose a provider under **Web Search** on the **Agents** page of Settings, or
in [`agents.search`](/shell/config/agents):

```yaml
agents:
  search:
    provider: searxng
    url: https://search.example.org
```

| `provider` | What it needs |
| --- | --- |
| `brave` | An API key of Brave Search |
| `tavily` | An API key of Tavily |
| `searxng` | The `url` of your instance, over https or on this machine, with JSON among its `search.formats` |

Settings stores the key. From a terminal:

```sh
lysctl secret set "Brave Search" - -a xdg:schema=dev.stubbe.lys.Agents.Search -a provider=brave
```

## Skills

A skill tells how a kind of task is done. The model opens it when it fits, and you can run it
as a command. It is a folder with a `SKILL.md` and any files it needs:

```markdown
---
description: Prepares a release of this project
---
1. Run the tests.
2. Write the changes since the last tag into CHANGELOG.md.
```

| Setting | What it does |
| --- | --- |
| `description` | Says what it is for. Required |
| `name` | Must be the name of the folder, if given |
| `argument-hint` | Shows which arguments it takes |
| `disable-model-invocation` | `true` keeps it for you |
| `user-invocable` | `false` keeps it for the model |

A skill allows nothing by itself: what it runs is approved as usual.

## Commands

A command is a Markdown file whose text is your prompt when you run it with `/`:

```markdown
---
description: Fixes an issue
argument-hint: issue
---
Fix issue $ISSUE. Also: $ARGUMENTS
```

`$ARGUMENTS` is all you typed after the name. Other names in capitals take a word each, in
order, and the last takes the rest. Shell commands in the text are not run.

## Agents

A session can start others to help it. There are two kinds: `general`, with the model and
tools of the session, and `explore`, which looks things up on the small model and changes
nothing. Add your own:

```markdown
---
description: Reviews a change
tools: read, search, shell
model: small
isolation: worktree
---
Look for what breaks, not for style.
```

| Setting | What it does |
| --- | --- |
| `tools`, `disallowedTools` | All that it has, or what it has not |
| `model` | `large` is the session's, `small` the small one, or `provider/model` |
| `skills` | Skills it begins with |
| `isolation` | `worktree` gives it a git worktree and a branch of its own, in a trusted project |

An agent may never do more than the session that started it. Eight work at a time, and a
session has at most 24.

## Hooks

A hook is a program that runs at a moment of a session and may refuse what is about to
happen:

```yaml
agents:
  hooks:
    - event: PreToolUse
      name: no-lockfile
      matcher: edit|write
      command: [/opt/hooks/check, --strict]
      timeout-seconds: 10
    - event: Stop
      command: [/opt/hooks/tests-pass]
```

`command` is a program and its arguments, not a shell line. `matcher` is a regular
expression for the whole name of the tool. `timeout-seconds` is 30 unless you say otherwise,
600 at most.

A project's are in `.agents/hooks.json`:

```json
{
  "hooks": {
    "Stop": [{ "command": ["./tests-pass"], "timeout": 60 }]
  }
}
```

| Event | When | Refusing it |
| --- | --- | --- |
| `SessionStart` | before the first prompt | does nothing |
| `UserPromptSubmit` | before the model is told a prompt | ends the turn |
| `PreToolUse` | before a call is approved | denies the call |
| `PostToolUse` | after a call | tells the model the reason |
| `Stop` | when the model is done | has it go on, five times in a turn |
| `SubagentStop` | when a started agent is done; `matcher` is for its kind | has it go on |
| `PreCompact` | before a summary | prevents one that you asked for |
| `PostCompact` | after a summary | does nothing |

The hook reads a JSON object on its input: `event`, `session_id`, `cwd` and, as they apply,
`tool_name`, `tool_input`, `tool_response`, `prompt`, `message`, `trigger` and `agent_type`.
It answers by its exit status:

| Status | Meaning |
| --- | --- |
| 0 | Goes on. It may print an object with `decision` (`deny`), `halt`, `reason` and `context` |
| 2 | Refuses, with its error output as the reason |
| 49 | Ends the turn |

::: warning
A hook that is missing, times out or fails in another way denies the call at `PreToolUse` and
ends the turn at `UserPromptSubmit`. The message names the hook and where it is set.
:::

## Language servers

With one of these on the path, the model can ask for problems, definitions and uses, and
rename a name everywhere: `gopls`, `rust-analyzer`, `clangd`, `typescript-language-server`,
`pyright`, `zls`, `lua-language-server`, `shell-lsp`. One starts only in a trusted project,
and you are asked first.

Add another, or change one of these:

```yaml
agents:
  language-servers:
    biome:
      command: [/opt/biome/bin/biome, lsp-proxy]
      languages: { .json: json, .css: css }
      roots: [biome.json, .git]
      settings: { biome: { requireConfiguration: true } }
    typescript-language-server:
      command: [tsc, --lsp, --stdio]
```

| Key | What it is |
| --- | --- |
| `command` | A program and its arguments |
| `languages` | The id of the language, by the ending or the whole name of a file |
| `roots` | Files at the top of a project of it |
| `options` | Its `initializationOptions` |
| `settings` | Its settings, by section |

## With home-manager

```nix
programs.lys-shell.settings.agents = {
  hooks = [
    { event = "PreToolUse"; matcher = "edit|write"; command = ["${pkgs.my-check}/bin/check" "--strict"]; }
  ];
  mcp-servers.wiki = { url = "https://wiki.example/mcp"; headers.Authorization = "Bearer \${WIKI_TOKEN}"; };
  language-servers.typescript-language-server.command = ["${pkgs.typescript}/bin/tsc" "--lsp" "--stdio"];
};
```

This file is readable by everybody on the machine: name a secret as `\${NAME}`, never
write it there.

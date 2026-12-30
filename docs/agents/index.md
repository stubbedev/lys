# Agents

Coding agents work on a project with a language model: they read and change its
files, run commands and keep every session.

<Shot name="agents" alt="A session that found why the wind is wrong, and asks whether it may run the tests and commit" themed />

- [Work with agents](/agents/window): the window
- [Agents in a terminal](/agents/terminal): the same sessions, also over ssh
- [What agents may do](/agents/permissions): what they ask about, what leaves your computer
- [Extend the agents](/agents/extend): MCP servers, web search, skills, commands, hooks

## Choose a model

The agents use the AI providers of the launcher. Add one on the **AI** page of
[Settings](/settings/) or [in the config](/shell/guide/launcher-ai#ai): Claude, OpenAI,
Gemini, Amazon Bedrock, any server that speaks OpenAI's API, or Ollama. Keys are kept in
the [Secret Service](/secrets/); a model in Ollama needs none.

A new session asks the model of the launcher, unless you choose another on the **Agents**
page of Settings.

## Set what a new session begins with

<Shot name="settings-agents" alt="The Agents page of Settings: the models of a new session and how much they think" themed />

```yaml
# ~/.config/lys-shell/config.yaml
agents:
  model: claude/claude-opus-5-6
  effort: medium
  small-model: claude/claude-haiku-5-5
  small-effort: low
  max-output: 64000
  approvals: edits
  notifications: questions
```

| Key | Default | What it sets |
| --- | --- | --- |
| `model` | the launcher's | The model of a session, as `provider/model` |
| `effort` | `default` | How much it thinks: `none`, `minimal`, `low`, `medium`, `high`, `xhigh` or `max` |
| `small-model` | the session's | The model for titles, summaries, goals and agents that look things up |
| `small-effort` | `default` | How much the small model thinks |
| `max-output` | 32000 | Most tokens of one answer, thinking included |
| `approvals` | `rules` | `rules` is **Ask First**, `edits` **Edit Freely**, `never` [**Never Ask**](/agents/permissions#choose-how-much-it-asks) |
| `notifications` | `always` | `questions` only when a session waits for you, or `never` |

Sessions that exist keep what they have. [`agents`](/shell/config/agents) is the
reference.

## Ask from a script

```sh
lysctl agent run "Why does the build fail?"
git diff | lysctl agent run -q "Write a commit message for this" -
lysctl agent run --project ~/work/shop - < prompt.txt
lysctl agent run -s 3kq "And the tests?"    # goes on with a session
```

| Option | What it does |
| --- | --- |
| `-m`, `--model` | Asks this model, as `provider/model` |
| `--effort` | How much the model thinks |
| `-q`, `--quiet` | Prints only the last answer |
| `--json` | Prints one JSON object a line: text, tool calls, results, usage and the outcome |
| `--approve-all` | Allows every tool call that `deny` does not name |

`-` reads standard input. The answer goes to standard output, what the tools do to standard
error. The [reference](/ctl/reference/agent#run) has every option, and
[Scripts](/ctl/guide/scripts#exit-statuses) the exit statuses; Ctrl+C is `4`.

A new session denies a call that needs an approval, as nobody is there to answer.

::: warning
With `--approve-all` the model can run any command as you.
:::

## Running it

lys-agents comes with [the whole desktop](/install/). On its own:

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

The service starts when a client connects. `journalctl --user -u lys-agentd` shows its
log.

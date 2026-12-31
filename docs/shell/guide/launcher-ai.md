---
title: AI chat
---

# AI chat

Type a question into the [launcher](/shell/guide/launcher) and press `Tab` to ask a model, on your own machine or from a provider you choose. Nothing is asked until you add one.

<Shot name="launcher-chat" alt="A chat with an answer, a block of code and a list" />

## Set it up {#ai}

Open **AI** in [Settings](/settings/), press **Add Provider**, choose one that is ready-made and enter its key. **Add Model** then asks the provider which models it has and lets you pick one; to have them all, turn on **Discover Models** and press **Test**.

<Shot name="settings-ai" alt="The AI page of Settings with one provider" />

The same in the config:

::: code-group

```yaml [Ollama]
launcher:
  search:
    ai:
      provider: local
      providers:
        local:
          type: ollama
          models:
            - id: llama3.2
```

```yaml [Claude]
launcher:
  search:
    ai:
      provider: claude
      providers:
        claude:
          type: anthropic
          default-model: claude-sonnet-5-6
          models:
            - id: claude-sonnet-5-6
              capabilities: [tools, vision]
```

```yaml [OpenAI]
launcher:
  search:
    ai:
      provider: gpt
      providers:
        gpt:
          type: openai
          models:
            - id: gpt-4o-mini
```

```yaml [Gemini]
launcher:
  search:
    ai:
      provider: gemini
      providers:
        gemini:
          type: gemini
          models:
            - id: gemini-3.5-flash
```

```yaml [Amazon Bedrock]
launcher:
  search:
    ai:
      provider: aws
      providers:
        aws:
          type: bedrock
          region: eu-north-1
          models:
            - id: eu.anthropic.claude-sonnet-5-5
```

```yaml [Azure OpenAI]
launcher:
  search:
    ai:
      provider: azure
      providers:
        azure:
          type: azure
          base-url: https://my-resource.openai.azure.com
          models:
            - id: my-deployment
```

```yaml [Vertex AI]
launcher:
  search:
    ai:
      provider: cloud
      providers:
        cloud:
          type: vertex
          project: my-project
          location: global
```

```yaml [GitHub Copilot]
launcher:
  search:
    ai:
      provider: copilot
      providers:
        copilot:
          type: openai-compat
          base-url: https://api.githubcopilot.com
```

```yaml [Another server]
launcher:
  search:
    ai:
      provider: work
      providers:
        work:
          type: openai-compat
          base-url: https://llm.example.org/v1
          models:
            - id: my-model
```

:::

A server on this machine needs no key. The key of another provider is kept in the Secret Service, never in the config. Without Settings, store it with:

```sh
secret-tool store --label='lys-shell AI: claude' \
  xdg:schema dev.stubbe.lys.Launcher.AI provider claude
```

`claude` at the end is the provider's name in your config.

For Amazon Bedrock the key is one of:

- an API key of Bedrock;
- an access key of AWS as `ID:secret`, or `ID:secret:token` for one that expires. Profiles of the AWS command line are not read.

Many models of Bedrock have an id that begins with a part of the world, as `eu.`; **Add Model** lists those of your region.

Vertex AI is asked as you are signed in to Google Cloud: run `gcloud auth application-default login`, or name the file of a service account in `GOOGLE_APPLICATION_CREDENTIALS`.

GitHub Copilot, and OpenCode where you have no key, are signed in to with a code: **Sign In** in the provider's dialog in Settings shows it. A sign-in to Copilot of an editor on this machine can be taken over there.

### Options of a provider

| Key | Meaning |
| --- | --- |
| `type` | `anthropic`, `openai`, `gemini`, `bedrock`, `azure`, `vertex`, `openai-compat`, or a server on this machine: `ollama`, `lmstudio`, `llamacpp`, `litellm` or `omlx` |
| `region` | The AWS region that Bedrock is asked in, which `bedrock` needs and no other type has |
| `project`, `location` | The project of Google Cloud and where it is asked, as `global` or `europe-west1`. `vertex` needs both, and no other type has them |
| `api-version` | The version of Azure's API, as `2025-04-01-preview`. Without it the one that has no versions is asked |
| `base-url` | The server. It has a default for every type but `azure` and `openai-compat`; that of `ollama` is `http://127.0.0.1:11434`. `http://` is taken only for a server on this machine |
| `models` | [The models](#options-of-a-model). Without any, the provider has those that lys knows, or those that it lists |
| `default-model` | The model asked first; else the first listed |
| `discover-models` | Ask the provider for its models, and have **Test** in Settings add them |
| `headers` | Extra headers. A value that is `$NAME` alone is read from that [environment variable](/shell/guide/editing-config#keep-secrets-out-of-the-config) |
| `timeout-seconds` | How long the provider may be silent before the request fails, 60 by default. An answer being written goes on as long as it takes |
| `http1-only` | Speak HTTP/1.1 and never HTTP/2, off by default. Set it when a gateway answers long requests with 413 |

An `openai` provider speaks the Responses API, and Chat Completions when `base-url` is a server of your own.

With several providers, `provider` names the one asked by default and `default-model` a model as `provider/model`. [`launcher.search.ai`](/shell/config/types#launcher-a-i-config) has every key.

### Options of a model

lys knows these for most models. Set them for another:

| Key | Meaning |
| --- | --- |
| `id` | The model's id at the provider. Required |
| `context-limit` | How many tokens a chat may take |
| `capabilities` | Any of `tools`, `vision` and `reasoning` |
| `price` | US dollars for a million tokens: `input`, `output`, `cache-read`, `cache-write` |

## Ask something

- Type a question and press `Tab`, or pick **Ask AI** at the end of the list.
- Pick **New Chat**, which is suggested before you type, to start with an empty field.

`Tab` completes a path or fills in a command where the selected row takes one, so there use **Ask AI**. The chat opens with the model's name on top, and `Enter` sends the next message. `Esc` leaves, and the chat is kept.

| Key | In the chat |
| --- | --- |
| `Enter` | Send the message. With something selected, do its first action, or show what a tool call was asked and answered |
| `Shift+Enter` | Add a line |
| `Ctrl+.` | Stop the answer and keep what there is |
| `Up`, `Down` | From the first line of the field, walk through the messages |
| `Tab`, `Shift+Tab` | Select the next or previous code block, picture or link |
| `Home`, `End` | With a message selected, go to the first or last |
| `Page Up`, `Page Down`, `Ctrl+Home`, `Ctrl+End` | Scroll |
| `Ctrl+C` | Copy the selected text, message, code or link |
| `Ctrl+V` | Paste text, or attach a copied picture |
| `Ctrl+O` | Pick a picture to attach |
| `Backspace` in an empty field | Remove the last picture attached |
| `Space` | Show the selected picture in Quick Look |
| `Ctrl+K`, `Menu` | The actions of what is selected, or of the whole chat |
| `Esc` | Let go of the selection, then of an edit, then leave |

## Use an answer

Click a message or go to it with `Up`, and press `Ctrl+K`:

- **Paste** puts the answer or the code into the window you came from, and **Replace Selection** puts it over the text selected there.
- **Copy** copies it. The button on a code block does too.
- **Edit** and **Ask Again** go back to that message and drop what came after it.
- **Try Again** repeats one that failed.

## Send a picture

Paste it, drop it on the chat, or press `Ctrl+O`. Pictures wait above the field and go with the next message, which needs no text.

::: details Details
- A picture is sent at most 1568 pixels long, without its metadata, such as where a photo was taken.
- A model whose `capabilities` are listed without `vision` takes none, and neither does an [external chat](#chat-through-another-program).
- A picture on the network in an answer is never fetched; it shows as a link.
:::

## Go back to a chat

Type two letters of its title or of anything said in it. `Enter` goes on with it, and `Ctrl+K` has:

| Action | Does |
| --- | --- |
| **Copy**, **Copy Transcript** | Copies the last answer, or all of it |
| **Export Markdown** | Writes a Markdown file |
| **Rename** | Gives it another title |
| **Pin**, **Unpin** | Keeps it first |
| **Delete Chat** (`Ctrl+Backspace`) | Removes it |

**Clear Unpinned**, on the **New Chat** row, removes all chats that are not pinned.

## Save prompts you use often

Add them under **Saved Commands** on the AI page of Settings, or here:

```yaml
launcher:
  search:
    ai:
      commands:
        - name: Fix Spelling
          keyword: fix
          prompt: "Fix the spelling and grammar of: {selection}"
        - name: Summarise Clipboard
          keyword: sum
          prompt: "Summarise this: {clipboard}"
        - name: Translate
          prompt: "Translate to {argument:language}: {selection}"
```

Select some text anywhere, open the launcher and type `fix`. `Enter` runs the prompt, the answer comes in the pane, and `Enter` again pastes it. **Copy** and **Replace Selection** are under `Ctrl+K`.

| Placeholder | Becomes |
| --- | --- |
| `{selection}` | The text selected in the window you came from |
| `{clipboard}` | The text copied last |
| `{argument}`, `{argument:name}` | What you type when asked |

The row says whether it sends the selection or the clipboard, and to whom. With nothing selected or copied it says so and sends nothing.

## Let it use the desktop

A chat can use the [tools of MCP](/mcp/tools): look up your calendar, find a file, change the volume. The shell runs them itself, so `lys-mcp` need not be installed.

Each call shows in the chat. A tool that cannot be undone, and any you list under `confirm`, asks first, with **Allow once**, **Always for this chat** and **Deny**. To keep the model away from something, deny it:

```yaml
mcp:
  deny:
    groups: [secret, vault]
  files:
    paths: {deny: [~/.ssh, ~/Documents/taxes]}
  confirm: [mail_send, file_trash, session_*]
```

The model cannot find what is denied. The rules are those of [MCP](/mcp/), and apply at once. While they name no tool at all, every tool asks. **Always for this chat** never goes over the deny list.

## Chat through another program

Any program that speaks a small JSON protocol can answer a chat:

```yaml
launcher:
  search:
    ai:
      backend: agent
      backends:
        agent:
          kind: command
          command: my-agent
          args: [serve, --stdio]
```

| `kind` | Reaches |
| --- | --- |
| `command` | A program started with `args`, over its input and output |
| `socket` | A Unix `socket` |

Nothing is started or connected until a chat sends a message, and the program keeps its own settings and keys.

### The protocol

Each message is one JSON object on a line. The launcher sends a turn, without `session` for a new conversation:

```json
{"type":"turn","id":1,"session":"<id>","prompt":"..."}
```

The program answers with events:

| Event | Means |
| --- | --- |
| `{"type":"text","text":"..."}` | More of the answer |
| `{"type":"tool_call","id":"c1","name":"...","arguments":{...}}` | May I call this tool? |
| `{"type":"tool_result","id":"c1","name":"...","content":"...","status":"ok"}` | What it gave |
| `{"type":"done","session":"<id>"}` | The turn is over |
| `{"type":"error","message":"..."}` | The turn failed |

Any event may name the session as `session` or `session_id`; the next turn sends it back. Each `tool_call` waits for a decision, `allow-once`, `allow-chat` or `deny`, by the same rules as the shell's own tools:

```json
{"type":"tool_decision","id":"c1","allow":true,"decision":"allow-once","reason":"..."}
```

Arguments and results of tools are masked in the chat, its file and the audit log. To show some, add `"public":{"arguments":["path"],"result":true}` to the `tool_call`.

## What is sent, and when

- Nothing while you type or look through the list. A request goes out when you send a message or run a saved prompt.
- A chat sends what you wrote in it, the pictures attached and the results of tools the model asked for. The selection and the clipboard go only with a saved prompt that uses them.
- Chats, keys and tool results otherwise stay on this machine. Each chat is a JSON file in `$XDG_DATA_HOME/lys-shell/launcher-ai-chats/`, and exports go to `exports/` in it.

## When it fails

The chat says what the provider found wrong, keeps what came of the answer, and lets you go on. **Try Again** repeats the request.

### When a chat grows long

The header of a chat shows how much of the model's memory it uses. When it is full, the oldest messages are sent as a summary, and the header says how many. The saved chat keeps them all.

A model whose size neither lys nor its provider knows counts as 8192 tokens. Give it a `context-limit`:

```yaml
models:
  - id: my-model
    context-limit: 128000
```

## The selection

Select text or files anywhere and open a menu of what to do with them. Bind it to a key:

```sh
lysctl launcher -show selection
```

<Shot name="launcher-selection" alt="The launcher with a selected sentence in its field and what can be done with it below" />

| Selected | Offers |
| --- | --- |
| Text | A web search, **Copy Transformed…** (the [text tools](/shell/guide/launcher-answers#developer-and-text-tools)), **Translate**, **Define** for a single word, **Save Note**, **Send by Mail**, your scripts that take a selection, **Copy** |
| A link | **Open Copied Link**, **Open With…**, **Copy as Markdown**, and what text has |
| An address | **Write to …**, and what text has |
| A path | **Open …**, **Reveal in Files**, and what text has |
| Files | **Open With…** for one, **Move To…**, **Copy To…**, **Move to Trash**, **Compress**, **Send by Mail**. `Shift+Space` shows the first |

**Compress** makes a zip beside the files. `Ctrl+L` shows a text across the whole screen.

To add a script of yours, give it an argument of the kind `selection` as its first:

```sh
# @lys.argument text selection
```

::: details Details
- What is read is the primary selection, the text or files selected last anywhere, once as the menu opens.
- Each action needs its [source](/shell/guide/launcher-sources): **Translate** needs `translate` and a server, **Define** needs `dictionary`. Without `selection` the menu reads nothing.
:::

## Collect files and act on them

1. On a file in the launcher, press `Alt+Up` to put it in the buffer. Search on and add more. A strip under the field lists them.
2. Press `Alt+Right` and pick **Move To…**, **Copy To…**, **Move to Trash**, **Compress** or **Send by Mail**. One file can also go with **Send File with Bitwarden**.

The buffer is empty again after the action, and when the launcher closes.

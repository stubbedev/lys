---
title: AI chat
---

# AI chat

Type a question into the [launcher](/shell/guide/launcher) and press `Tab` to ask a model, on your own machine or from a provider you choose. Nothing is asked until you add one.

<Shot name="launcher-chat" alt="A chat with an answer, a block of code and a list" />

## Set it up {#ai}

Open **AI** in [Settings](/settings/), press **Add Provider** and enter its key. **Add Model** then asks the provider which models it has and lets you pick one; to have them all, turn on **Discover Models** and press **Test**.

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

Ollama needs no key. The key of another provider is kept in the Secret Service, never in the config. Without Settings, store it with:

```sh
secret-tool store --label='lys-shell AI: claude' \
  xdg:schema dev.stubbe.lys.Launcher.AI provider claude
```

`claude` at the end is the provider's name in your config.

For Amazon Bedrock the key is an API key of Bedrock, or an access key of AWS written as `ID:secret`, or `ID:secret:token` for one that expires. Profiles of the AWS command line are not read. Many models of Bedrock are asked by an inference profile, whose id begins with a part of the world, as `eu.`; **Add Model** lists those of your region.

GitHub Copilot cannot be added: GitHub has no interface to its models for other programs than those it made an agreement with.

### Options of a provider

| Key | Meaning |
| --- | --- |
| `type` | `anthropic`, `openai`, `gemini`, `bedrock`, `openai-compat` or `ollama` |
| `region` | The AWS region that Bedrock is asked in, which `bedrock` needs and no other type has |
| `base-url` | The server. It has a default for every type but `openai-compat`; that of `bedrock` follows from its `region`. `http://` is taken only for a server on this machine |
| `models` | Each with an `id`, and if you like a `context-limit` in tokens and `capabilities` (`tools`, `vision`, `reasoning`). lys knows both for most models, and what they cost; a `price` says it for another, in US dollars for a million tokens: `input`, `output`, `cache-read`, `cache-write` |
| `default-model` | The model asked first; else the first listed |
| `discover-models` | Have **Test** in Settings add the models the provider has |
| `headers` | Extra headers. A value that is `$NAME` alone is read from that [environment variable](/shell/guide/editing-config#keep-secrets-out-of-the-config) |
| `timeout-seconds` | How long the provider may be silent before the request fails, 60 by default. An answer being written goes on as long as it takes |
| `http1-only` | Speak HTTP/1.1 and never HTTP/2, off by default. Set it when a gateway answers long requests with 413 |

With several providers, `provider` names the one asked by default and `default-model` a model as `provider/model`. [`launcher.search.ai`](/shell/config/types#launcher-a-i-config) has every key.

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
- A picture is sent as a new PNG or JPEG of at most 1568 pixels on its longest side, without what the file told besides, such as where a photo was taken.
- A model whose `capabilities` are listed without `vision` takes none, and neither does an [external chat](#chat-through-another-program). The chat says so. A model with no capabilities listed is sent them.
- A picture in an answer shows when it is a file of yours, by its whole path, or part of the message. One on the network is never fetched, because its address could carry what was said; it shows as a link. A link opens only to the web or a mail.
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

What is denied is absent: the model cannot find it, and a call to it fails as unknown. The rules are those of [MCP](/mcp/), and apply at once. While they name no tool at all, every tool asks.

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

Nothing is started or connected until a chat sends a message, and the program keeps its own settings and keys. [How it works](/shell/guide/launcher-internals#external-chat-backends) has the protocol.

## What is sent, and when

- Nothing while you type or look through the list. A request goes out when you send a message or run a saved prompt.
- A chat sends what you wrote in it, the pictures attached and the results of tools the model asked for. The selection and the clipboard go only with a saved prompt that uses them.
- Chats, keys and tool results otherwise stay on this machine. [Where chats are kept](/shell/guide/launcher-internals#ai-chats) says how.

## When it fails

The chat says what the provider found wrong, keeps what came of the answer, and lets you go on. A failed request is not sent along with the next one.

The header of a chat shows how much of the model's memory it uses. When a chat grows too long, its oldest messages are sent as a summary, and the header says how many. If one message alone is too long, nothing is sent and the chat says so. A `context-limit` on the model sets the size. Without one, Anthropic is asked for it, and elsewhere it is the one that lys knows for the model at this address, or 8192 tokens.

## The selection

Select text or files anywhere and open a menu of what to do with them. Bind it to a key:

```sh
lysctl launcher -show selection
```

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
- What is read is the primary selection, the text selected last anywhere, once as the menu opens. When its window offers files as a `text/uri-list`, as Files does, those are taken; a list without a local file falls back to the text.
- Each action needs its [source](/shell/guide/launcher-sources): no web search without `web`, no **Translate** without `translate` and a server, no **Define** without `dictionary`, no note without `notes`, no mail without `mail`. Without `selection` the menu says so and reads nothing.
- A file moved or deleted by the time an action runs says so.
:::

## Collect files and act on them

1. On a file in the launcher, press `Alt+Up` to put it in the buffer. Search on and add more. A strip under the field lists them.
2. Press `Alt+Right` and pick **Move To…**, **Copy To…**, **Move to Trash**, **Compress** or **Send by Mail**. One file can also go with **Send File with Bitwarden**.

The buffer is empty again after the action, and when the launcher closes.

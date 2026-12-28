---
title: AI chat
---

# AI chat

Ask a model from the search panel, and go on in a chat of its own. Nothing is asked until you add a provider. [Launcher](/shell/guide/launcher) has the panel itself.

<Shot name="launcher-chat" alt="A chat with an answer, a block of code and a list" />

## AI

AI is configured in [`launcher.search.ai`](/shell/config/types#launcher-a-i-config): nothing is compiled in, and while no provider is configured the `ai` and `ai-commands` sources list nothing, `Tab` does not ask AI and the `ai` fallback offers nothing. The AI page of [lys-settings](/settings/) edits the provider registry, tests a provider, discovers and picks its models, and stores its API key in the Secret Service.

```yaml
launcher:
  search:
    ai:
      provider: claude
      default-model: claude/claude-3-5-sonnet
      recent-models:
        - claude/claude-3-5-sonnet
        - gpt/gpt-4o-mini
      providers:
        claude:
          type: anthropic
          default-model: claude-3-5-sonnet
          models:
            - id: claude-3-5-sonnet
              context-limit: 200000
              capabilities: [tools, vision]
        gpt:
          type: openai
          base-url: https://api.openai.com/v1
          models:
            - id: gpt-4o-mini
        local:
          type: ollama
          base-url: http://127.0.0.1:11434
          discover-models: true
          models:
            - id: llama3.2
      timeout-seconds: 60
      commands:
        - name: Fix Spelling
          keyword: spell
          prompt: "Fix the spelling and grammar of: {selection}"
        - name: Summarise Clipboard
          keyword: sum
          prompt: "Summarise this: {clipboard}"
        - name: Translate
          keyword: tr
          prompt: "Translate to {argument}: {selection}"
```

With stubbedev/harness installed, chat needs no configuration at all: a `harness` backend is added on its own when none is configured, and with no provider or other backend configured it is the default. A chat then runs on harness's own providers, keys, MCP servers and tools, each turn as a headless `harness run --json` that continues the chat's harness session.

Providers are keyed by id under `providers`. Each has a `type` — `anthropic`, `openai`, an OpenAI-compatible endpoint (`openai-compat`) or `ollama` — an optional base `base-url`, extra `headers`, optional `discover-models`, its `models` (each with an `id`, an optional `context-limit` in tokens and `capabilities`), an optional `default-model` and `recent-models` of its own. `base-url` defaults to `https://api.anthropic.com` for `anthropic`, `https://api.openai.com/v1` for `openai` (the endpoint is `url/chat/completions`) and `http://127.0.0.1:11434` for `ollama` (the endpoint is `url/api/chat`); `openai-compat` needs one. An `http://` URL is accepted only for a server on this machine. A request fails once its provider has sent nothing for `timeout-seconds`, which a provider can set for itself; an answer that is still being written goes on for as long as it takes. One that fails, reaches the provider's length limit or is declined keeps what came of it, and the chat says why it ended. Anthropic speaks the Messages streaming API, OpenAI and OpenAI-compatible endpoints the Chat Completions streaming API, and Ollama `/api/chat`.

`provider` chooses the default provider's id, `default-model` the model asked by default (`provider/model`, or a model id of the default provider), and `recent-models` the models picked recently, newest first. The model id may contain slashes. The former list shape of `providers` (`name`, `kind`, `url`, `model`) is migrated when the config loads: `name` becomes the key, `kind` becomes `type`, `url` becomes `base-url` and `model` becomes a one-model `default-model` list.

API keys are never in the config file. A header whose whole value is `$NAME` is read from that environment variable when a request is made, and one that is not set fails the request naming the header and the variable. Any other config text is used as written, never shell-expanded. Keys are read from the Secret Service when a request is made, under the attributes `xdg:schema=dev.stubbe.lys.Launcher.AI` and `provider=<id>`:

```sh
secret-tool store --label='lys-shell AI: claude' xdg:schema dev.stubbe.lys.Launcher.AI provider claude
```

Ollama needs no key. A missing key or a failed request shows that the request failed and sends nothing more; no key is read and no network request is made while typing or listing rows.

**External chat backends:** besides an HTTP provider, [`launcher.search.ai.backends`](/shell/config/types#launcher-a-i-config) registers local chat backends keyed by id, and `backend` picks the default one (`provider` naming a backend selects it too when `backend` is empty):

```yaml
      backend: agent
      backends:
        agent:
          kind: command
          command: harness
          args: [serve, --stdio]
```

Each backend's `kind` reaches it: `command` starts `command` with its literal `args` and speaks over its stdin and stdout, `socket` connects to a Unix `socket`, `peer` reads a socket path from the `peer` file, or uses the file directly when it is a socket, and `harness` finds the live stubbedev/harness and Claude Code sessions through their published peer records. A `command` backend may name a `working-dir`, as may a new `harness` session, and `timeout-seconds` overrides the shared timeout for one turn. Nothing is started or dialled, and no secret is put in argv, until a chat sends a turn; the harness keeps its own configuration and credentials.

```yaml
      backend: harness
      backends:
        harness:
          kind: harness
          working-dir: /home/you/src/project
          timeout-seconds: 120
```

A `harness` backend is only present when `harness` is installed (`command` names another executable when needed). It reads the live session records under `$CLAUDE_CONFIG_DIR/sessions` (else `~/.claude/sessions`) and lists each session with its kind, status, working directory and last activity in chat mode; opening one attaches chat to that session's inbox socket. **New Chat** starts a headless `harness run --json` in the backend's `working-dir`, streams its reply, and continues the same harness session on every later turn, also after the shell restarts; a chat on a session no live peer serves continues it the same way. The launcher advertises its own temporary session record and inbox socket while a turn waits so the receiving agent can answer it. Sending writes one line of JSON to the session's inbox socket: `{"type":"user","from":"<launcher inbox socket>","session_id":"<target session id>","msg_id":"<id>","message":{"content":"<the prompt you typed>"}}`. Nothing else is sent, and the same message is never treated as user consent: a peer message cannot approve a permission prompt in the receiving session, and a command inside it does not run there. Replies arrive as peer messages on the launcher's inbox and are shown as the answer; a busy session queues the message, a departed session or closed socket fails the turn as disconnected, and `Stop` cancels the wait (a message already handed to the receiving session cannot be withdrawn). The adapter implements the documented peer protocol; it copies no harness source (harness is FSL-1.1-MIT, not compatible for copying into lys).

The protocol is one JSON object per line. A turn is `{"type":"turn","id":1,"session":"<id>","prompt":"..."}`, with `session` omitted for a new conversation and the chat's stored session id sent when it resumes one. The backend answers with events: `{"type":"text","text":"..."}` streams answer text, `{"type":"tool_call","id":"c1","name":"...","arguments":{...}}` asks to allow a tool call, `{"type":"tool_result","id":"c1","name":"...","content":"...","status":"ok"}` reports its result, `{"type":"done","session":"<id>"}` ends the turn, and `{"type":"error","message":"..."}` fails it. Each `tool_call` waits for `{"type":"tool_decision","id":"c1","allow":true,"decision":"allow-once","reason":"..."}` from the launcher, where `decision` is `allow-once`, `allow-chat` or `deny` and the reason is set when refused; the same deny and confirm settings decide, a call that names a tool of `lys-mcp` is held to the rules of that tool, and confirmation asks through the shell's dialog with Allow once, Always for this chat and Deny. Any event may report the session id as `session` or `session_id`; a backend that resumes sessions receives it as `session` on the next turn. A `tool_call` may tell with `"public":{"arguments":["path"],"result":true}` which of its arguments may be repeated, and whether its result may: `lys-mcp` lists the same for each of its tools as `_meta["lys.public"]`. What is not told is masked in the transcript, the saved chat and the audit log. A missing command, closed socket, malformed event or unknown kind fails the turn inline with its defined error, isolated to that chat.

**Chat:** with the `ai` source enabled and a provider configured, **New Chat** is suggested before anything is typed and listed first in the `ai` source, also reachable through its scope (`/ai ` or `Ctrl+N`). `Enter` opens the chat as a dialog: its title, provider and model on top, the messages under it, and the field the next message is written in at the bottom. What you write shows as you typed it, with code between ` ``` ` lines set as code; answers show as Markdown, with code blocks in color, tables and pictures, and grow as they arrive. `Esc` leaves to the conversation list with the chat kept.

| Key | In the chat |
| --- | --- |
| `Enter` | Send the message; with something selected, do its first action, or open a tool call to its arguments and result |
| `Shift+Enter` | Add a line |
| `Up`, `Down` | From the first line of the field, select the last message and walk through the others; a message taller than the view scrolls first, and `Down` past the last returns to the field |
| `Tab`, `Shift+Tab` | Select the next or previous code block, picture or link |
| `Home`, `End` | With a message selected, select the first or the last |
| `Page Up`, `Page Down`, `Ctrl+Home`, `Ctrl+End` | Scroll |
| `Ctrl+C` | Copy the text selected with the mouse, or the message, code or link selected, and stay in the chat |
| `Ctrl+V` | Paste text, or attach the picture or the picture files copied |
| `Ctrl+O` | Pick a picture file to attach |
| `Backspace` | In an empty field, let go of the picture attached last |
| `Space` | Show the selected picture in Quick Look |
| `Ctrl+K`, `Menu` | The actions of what is selected, or of the whole chat |
| `Ctrl+.` | Stop the answer and keep what there is of it |
| `Esc` | Let go of what is selected, then of a message being edited, then leave |

Typing always goes to the field. A click selects a message, a second one lets go of it, a right click opens its actions, and the button on a code block copies it. The actions panel has **Paste** (insert the answer or the code into the window the panel leaves), **Replace Selection** and **Copy**; **Edit** and **Ask Again** go back to a message and drop what came after it, except in a chat whose backend keeps the session itself; **Try Again** repeats a turn that failed. A picture shows when it is a file of yours, by a whole path, or part of the message itself; one on the network is never fetched, since its address could carry what was said to whoever serves it, and shows as a link. A link opens only to the web or a mail.

**Pictures:** a message can carry pictures: paste one, drop one on the dialog, or pick a file with `Ctrl+O` or the paperclip, by name or by typing its path. They wait above the field, each with a button that lets go of it, and go with the next message, which needs no text of its own; **Edit** brings those of a message back. A picture is sent as a new PNG or JPEG at most 1568 pixels on its longest side, without what its file told besides, such as where a photo was taken. A model whose `capabilities` are listed without `vision`, and any external backend, takes no pictures and says so when one is attached; a model with none listed is sent them. A model changed later to one without `vision` is told only that an earlier message had a picture.

Provider failures show an inline error in the transcript, with what the provider said was wrong, and leave the input usable; starting a chat without a configured provider says so without sending anything. Each chat has a stable ID and stores its messages' roles, tool calls and results, provider and model, so reopening a saved chat from the `ai` source resumes it.

Chat rows are listed from two typed letters, pinned chats first and then the most recently updated, found by their title and every message body and tool name (up to 64 KiB of searchable text per chat), and show their provider and model, whether they are pinned, and when they were last updated. A chat's actions are **Open**, which continues the chat, **Copy** for its last answer, **Copy Transcript** for the plain-text transcript, **Export Markdown** for a Markdown file with its title, provider, model, created and updated timestamps and messages, **Rename** (a level taking the new title), **Pin** or **Unpin**, and **Delete Chat** (`Ctrl+Backspace`); **Clear Unpinned** on the New Chat row is the bulk clear and keeps pinned chats. A chat deleted since it was listed says so rather than opening nothing.

**Chat storage:** chats are kept as one JSON file per chat in `$XDG_DATA_HOME/lys-shell/launcher-ai-chats/`, named by the URL-safe base64 of the chat id plus `.json`, replacing each file atomically. Each file is `{"version":2,"chat":{...}}`: the chat's `id`, `title`, `provider`, `model`, `session_id`, `pinned`, RFC 3339 `created` and `updated` timestamps, and `messages` (each with `role`, `content`, optional `tool_calls`, `tool_call_id`, `name`, `status`, `added`, `stopped` and `pictures`). The pictures sent in a chat are files in a folder beside its own, named as the chat's file with `.pictures` for `.json`; `pictures` holds their names. A picture goes when an edit drops its message, and all of them with the chat. The former single file `$XDG_DATA_HOME/lys-shell/launcher-ai-chats.json` (`{"version":1,"chats":[...]}`) is migrated on first read: every chat is written to its own file, sanitised, and the old file removed. Exports are written atomically under `$XDG_DATA_HOME/lys-shell/launcher-ai-chats/exports/<title>-<id>.md`. Of the arguments and the result of a tool call, a file and an export hold what the transcript shows of them; a chat of a version that did not say which those are is stored without any.

**Context budget:** a chat's header shows how many tokens it takes of its budget, using the selected model's configured `context-limit` in tokens (without one, what Anthropic tells of its model, asked once before a chat's first request, and 8192 tokens for any other provider), minus room reserved for the answer. A picture counts as 1600 tokens. When a request would exceed that input budget, the oldest messages are trimmed and replaced for that request by a bounded `[Earlier conversation summary]` of what was dropped, keeping the newest message and the two most recent tool-call/result groups so recent tool results survive; the header says how many older messages were summarized. The stored transcript keeps every message. If even the newest message alone exceeds the budget, nothing is sent: the transcript says the context budget is exhausted with the token counts, keeps that as an inline error, and leaves the input usable, so nothing is silently truncated. Historical turns sent to an external backend through its resumed session are managed by that backend; the launcher still passes the trimmed prompt and the header's count applies to the stored conversation.

**Quick AI:** with the `ai` source enabled and a provider configured, `Tab` on any query (unless the row completes a path or link or takes the query as an argument) opens a chat level on it, and the `ai` fallback offers **Ask AI**. It is the same dialog as **New Chat**.

**AI commands:** the `ai-commands` source lists the saved prompts of `launcher.search.ai.commands`, found by name and `keyword`. A prompt's placeholders are filled only when the command runs: `{selection}` is the primary selection's text (read through the same source as [the selection](#the-selection)), `{clipboard}` is the newest clipboard text, and `{argument}` (or `{argument:name}`) asks for a value in a form, one argument at a time before running. The row says whether it will send the selection or the clipboard to the named provider, and only when run: listing and searching commands reads neither and sends nothing. A command needing a missing selection or clipboard text says so and sends nothing; a malformed placeholder is logged and the row says it cannot be used. The answer streams into the preview pane, and its actions panel offers **Paste**, **Copy** and **Replace Selection** (with **Paste** on `Enter`).

**Tools:** a chat offers the [tools of `lys-mcp`](/mcp/tools) to the model while answering. The shell runs those that the model asks for itself, so `lys-mcp` need not be installed. Nothing is called until an answer is asked for, and each round of an answer goes by what the settings allow then.

A request does not carry all of the tools, as each costs tokens on every turn. It starts with two: `tool_find` lists the groups of tools and searches the tools by words, and `tool_add` adds what was found to the chat, where it stays for the rest of the chat, also after reopening it. A tool that the settings deny is not found. A provider of the type `openai` or `openai-compat` gets at most 128 tools with a request; when more were added, the latest are kept and the model is told which were removed.

Every tool call is a visible step in the transcript: its name, whether it is running, succeeded or failed, and, up to a limit, those of its arguments and that output which its tool lets a transcript repeat. The others read `[redacted]`, and a result that may not be repeated is replaced by a marker. A denied or timed-out confirmation, an unknown or denied tool, and a tool call that times out fail that step with the reason inline, and the reason is returned to the model as the tool result. `Stop` ends the wait for a running tool call too, and each call has its own timeout.

The same deny and confirm settings apply live as for any MCP client (`$XDG_CONFIG_HOME/lys-mcp/config.yaml`, or the `mcp:` section of the shell's config): denied groups and tools are not listed, and calling one fails as unknown; denied mail accounts and folders, file paths and applications are hidden; and tools under `confirm`, destructive ones and, while the settings have a rule for no tool, all of them ask for permission through the shell's `DialogQueue1` dialog. A confirmation offers Allow once, Always for this chat and Deny: Allow once applies to that call only, Allow for this chat remembers the tool for that chat across its calls and turns, and the global deny list stays a hard floor that neither can override. Every decision is recorded in the audit log with the tool, chat, decision and outcome, and its arguments as the transcript has them.

The selection and clipboard are sent only for an AI command run that uses them; Quick AI and chats send only what is typed in the conversation, the pictures attached and any tool results the model asks for. Chats, command previews, keys and tool results stay on this machine except for the provider request the user asked for. A failed request is kept as an error message in the chat's transcript, never sent back to the provider, and the next message can be sent at once.

## The selection

`lysctl launcher -show selection`, bound to a key, opens the panel on the primary selection (the text last selected anywhere), read once as it opens, or on the files it names when the window that owns it offers them as a `text/uri-list`; a `text/uri-list` naming no local file falls back to the selection's text when it offers one. Selecting files in lys-files offers their absolute local paths as the primary selection's `text/uri-list`. It lists what can be done with it, each row's actions in its actions panel:

| Selected | Actions |
| --- | --- |
| Text | The web search of `web-engine`, **Copy Transformed…** (the [text transforms](/shell/guide/launcher-answers#developer-and-text-tools) of the text), **Translate** into the session's language, **Define** (a single word), **Save Note**, **Send by Mail**, each script command taking the selection, **Copy**; `Ctrl+L` shows it in Large Type |
| A link | **Open Copied Link**, **Open With…**, **Copy as Markdown**, then the text's row |
| An address | **Write to …**, then the text's row |
| A path | **Open …**, **Reveal in Files**, then the text's row |
| Files | **Open With…** (one file), **Move To…**, **Copy To…** (into a folder typed, `~` for home), **Move to Trash**, **Compress** (a zip beside them, under a free name), **Send by Mail**; `Shift+Space` Quick Looks the first |

Each action draws on its source: no web search without `web`, no **Translate** without `translate` and a server, no **Define** without `dictionary`, no note without `notes`, no mail without `mail`. A file moved or deleted by the time an action runs says so. With the `selection` source left out of `launcher.search.providers` the panel says so and reads nothing.

A script command takes the selection with an argument of kind `selection` as its first: `@lys.argument text selection`. It is offered among the text's actions and run with the selected text.

**File buffer:** on any file row of the search panel, `Alt+Up` puts the file in the buffer and `Alt+Right` opens the actions for every file in it: the same **Move To…**, **Copy To…**, **Move to Trash**, **Compress** and **Send by Mail** (and **Send File with Bitwarden** for one file when that source is on). A strip under the field lists the buffered files and the footer says how many it holds; the buffer is cleared after an action that keeps the panel open, and is gone once the panel closes.

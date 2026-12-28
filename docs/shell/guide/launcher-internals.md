---
title: How the launcher works
outline: [2, 3]
---

# How the launcher works

What the [launcher](/shell/guide/launcher) reads, keeps and sends, for the curious and for those who write a program for it.

## What it remembers

| What | Where |
| --- | --- |
| Picks, overall and per query | `$XDG_STATE_HOME/lys-shell/launcher-frecency.json` |
| The newest hundred calculator answers, once each | `$XDG_STATE_HOME/lys-shell/launcher-calculator-history.json` |
| The saved window layout | `$XDG_STATE_HOME/lys-shell/layout.json` |
| A Focus session | `$XDG_STATE_HOME/lys-shell/focus-session.json` |
| Notes | `$XDG_DATA_HOME/lys-shell/notes/` |
| Pinned clipboard entries | `$XDG_DATA_HOME/lys-shell/clipboard-pinned/` |
| AI chats | `$XDG_DATA_HOME/lys-shell/launcher-ai-chats/` |
| Exchange rates | `$XDG_CACHE_HOME/lys-shell/fx.xml` |
| The text of files and screenshots | `$XDG_CACHE_HOME/lys-shell/content-index.db` |

A pick counts half as much after two weeks. The short word a row shows is the shortest start of a query that picked that row and no other.

## When sources read

A source that asks a service (sound, displays, Wi-Fi, Bluetooth, drives, power, notifications, the tray) reads it once as the launcher opens, never as you type. The tray's menus are read again when an app says its menu changed. Brightness is read once `bright` is typed, and the machine's load once its row is selected, the CPU over a quarter of a second.

A service that is not running gives no rows and no error. Whatever has gone since it was listed (a window, a device, a file, a tab, a message) says so instead of acting.

The app in front, its desktop entry and its tray menu are read once as the launcher opens, and so is the newest clipboard entry.

Mail, contacts of lys-mail and the weather are asked once the query has rested for a moment. The place `weather berlin` means is the first that Open-Meteo's geocoder ranks for the name.

## Running rows by name

A row's name is `<source>/<row>`, the same for favourites, aliases, hotkeys, `lysctl launcher run` and links.

- Settings binds a hotkey in lys-wm as `global dev.stubbe.lys.shell:<source>/<row>`, with the row's ID escaped as a link path: `files//home/sam/a b.txt` is `files/%2Fhome%2Fsam%2Fa%20b.txt`. The shell registers that shortcut for every hotkey in `launcher.search.hotkeys`.
- `lys-launcher://run/<source>/<row>` links are handled by `dev.stubbe.lys.launcher-link.desktop`. A link with a query, a fragment or another host is refused.
- A row whose source is off, or that its source no longer lists, runs nothing and says why on the command line.

## File index

One index of file names serves the launcher's files and projects and `-show combi`. It is opened the first time one of them asks for files and kept as long as the shell runs.

- It is walked once, breadth first from each root, to at most 50,000 entries and 8 levels, on one filesystem.
- It leaves out hidden names, the names a folder's `.hidden` file lists, `launcher.search.file-exclude`, and `node_modules`, `vendor`, `target`, `build`, `dist`, `venv`, `__pycache__` and `result`.
- After that it follows every indexed folder through inotify, so a change shows in the next search without another walk.
- Recent files come from `recently-used.xbel` and rank higher.
- Projects are the folders in it with a `.git`: a folder, or the file of a worktree or submodule.

::: details Ranking in combi
With an empty query `-show combi` lists recently used files. Then recent files come first and the best name matches after them: the whole name, its start, the start of a word in it, anywhere inside it; then the shorter name, then the shallower file. A query of one character looks only at recent files, and file rows follow the other modes' rows until the query is four characters long.
:::

## Content index

The text of files and screenshots is read in the background, on a thread at the lowest CPU and I/O priority, into an SQLite FTS5 index.

- At most 1 MiB of text of a file and 256 MiB in all is kept. A file over 64 MiB, encrypted or damaged is skipped until it changes.
- A file created, rewritten or deleted is read again or forgotten, through the file index's watches. That is why each of `content-roots` must be in `file-roots`.
- Hidden folders, the names a `.hidden` file lists and `file-exclude` are never read.
- PDFs, office documents and e-books are read by the same confined `lys-docthumb` process that Quick Look uses, never by the shell itself.
- Every word typed matches the start of a word. The pane shows up to twelve lines that match.

## Previews

- **Code.** The language comes from the file name, the `#!` line, the first line, or a vim or Emacs modeline. Known: C, C++, C#, CSS, diff, Dockerfile, Go, HTML, INI and systemd units, Java, JavaScript, JSON, Lua, make, Markdown, Nix, Python, Ruby, Rust, shell, SQL, TOML, TypeScript, XML, YAML. Only the visible lines are read.
- **Markdown.** CommonMark with GitHub's tables, strikethrough, task lists and bare links. Front matter shows as YAML, code is highlighted and scrolls sideways, and raw HTML shows as written. Links do not open.
- **Pictures in Markdown.** One on a line of its own shows, read from the file's folder. One within a line, missing, or on the network shows its description; nothing is fetched.
- **Tables.** CSV and TSV show their rows under the first one.
- **Messages.** The text, or the HTML sanitised by lys-mail-body and drawn by lys-docthumb, with remote pictures blocked.

Only what is near the visible part is laid out, so a long file opens as fast as a short one.

Fonts show their family's sample line at several sizes with letters, digits and punctuation, in these formats:

| Format | Files |
| --- | --- |
| TrueType and OpenType | `.ttf`, `.otf` |
| WOFF and WOFF2 | `.woff`, `.woff2` |
| Collections, a page for each face | `.ttc`, `.otc`, and Mac suitcases (`.dfont`) |
| PostScript Type 1 | `.pfa`, `.pfb` (not CID-keyed fonts) |

## Window layouts

**Save Layout** records each workspace as lys-wm reports it: its output, its tree of tiles and the places of its floating windows, each window by its app ID. A window that names no app is left out, and the footer says how many.

**Restore Layout** moves running windows of the recorded apps into place and opens a missing one from its desktop entry, waiting up to 30 seconds per app. Workspaces of an output that is gone go to the primary one. Restoring twice gives the same arrangement. The footer says what was placed, opened, moved and left out.

## Files handed to Mail

**Send by Mail** opens each file and hands lys-mail-client the descriptor, never the path. `Enter` on a message raises lys-mail-client with the launcher's activation token.

## Browser tabs

Firefox, LibreWolf, Zen, Floorp and Waterfox are read from their profiles' `sessionstore-backups/recovery.jsonlz4`, which Firefox writes at most every fifteen seconds (`browser.sessionstore.interval`). Chrome, Chromium, Brave, Edge and Vivaldi are read from their profiles' newest `Sessions/Session_*` file. A file is read again only once it changed.

## AI requests

| Type | Speaks | Default `base-url` |
| --- | --- | --- |
| `anthropic` | The Messages streaming API | `https://api.anthropic.com` |
| `openai` | Responses, streaming, at `<base-url>/responses`; Chat Completions at `<base-url>/chat/completions` when `base-url` is not the default | `https://api.openai.com/v1` |
| `openai-compat` | Chat Completions, streaming, at `<base-url>/chat/completions` | none |
| `ollama` | `<base-url>/api/chat` | `http://127.0.0.1:11434` |

A key is read from the Secret Service when a request is made, under the attributes `xdg:schema=dev.stubbe.lys.Launcher.AI` and `provider=<id>`. No config text is expanded but a header value that is `$NAME` alone; when that variable is not set, the request fails and names both.

An older config with `providers` as a list (`name`, `kind`, `url`, `model`) is migrated as it loads: `name` becomes the key, `kind` `type`, `url` `base-url`, and `model` the `default-model` and the one entry of `models`.

### Context budget

A chat may take the model's context limit less room for the answer; a picture counts as 1600 tokens. Without a `context-limit`, Anthropic is asked for its model's limit once before a chat's first request, and any other provider is taken to have 8192 tokens.

When a request would be larger, the oldest messages are replaced, for that request, by a short `[Earlier conversation summary]`. The newest message and the two most recent tool calls with their results are kept. The saved chat keeps every message. A session that an external backend resumes is managed by that backend.

### Tools in a chat

A request starts with two tools, as each costs tokens on every turn: `tool_find` lists the groups and searches the tools by words, and `tool_add` adds what was found to the chat, where it stays, also after reopening it. A tool the settings deny is not found. An `openai` or `openai-compat` provider gets at most 128 tools with a request; with more, the latest are kept and the model is told which were removed.

A tool call shows its name, whether it runs, succeeded or failed, and those of its arguments and results that the tool lets a transcript repeat. The others read `[redacted]`. A call that is denied, unknown or timed out fails with the reason, which the model is told too. Every decision is in the audit log with the tool, chat, decision and outcome.

**Always for this chat** holds for that tool in that chat, but never over the deny list.

## AI chats

Each chat is a JSON file in `$XDG_DATA_HOME/lys-shell/launcher-ai-chats/`, named by the URL-safe base64 of its id plus `.json` and replaced atomically: `{"version":2,"chat":{...}}`.

| Field of `chat` | Holds |
| --- | --- |
| `id`, `title`, `provider`, `model`, `session_id`, `pinned` | What they say |
| `created`, `updated` | RFC 3339 timestamps |
| `messages` | Each with `role`, `content`, and optional `tool_calls`, `tool_call_id`, `name`, `status`, `added`, `stopped` and `pictures` |

- Pictures sent are files in a folder beside the chat's, named as it with `.pictures` for `.json`. One goes when an edit drops its message, and all with the chat.
- Exports go to `exports/<title>-<id>.md` in the same folder, with the title, provider, model, timestamps and messages.
- Of a tool call, the file and an export hold what the transcript shows. A chat from a version that did not say what may be shown is kept without any.
- The former single file `launcher-ai-chats.json` is split into one file per chat on first read, and removed.
- A chat is found by its title, its messages and the names of its tools, up to 64 KiB of text.

## External chat backends

A `command`, `socket` or `peer` [backend](/shell/guide/launcher-ai#chat-through-another-program) speaks one JSON object per line. No secret is put on a command line.

The launcher sends a turn. `session` is left out for a new conversation:

```json
{"type":"turn","id":1,"session":"<id>","prompt":"..."}
```

The backend answers with events:

| Event | Means |
| --- | --- |
| `{"type":"text","text":"..."}` | More of the answer |
| `{"type":"tool_call","id":"c1","name":"...","arguments":{...}}` | May I call this tool? |
| `{"type":"tool_result","id":"c1","name":"...","content":"...","status":"ok"}` | What it gave |
| `{"type":"done","session":"<id>"}` | The turn is over |
| `{"type":"error","message":"..."}` | The turn failed |

Any event may name the session as `session` or `session_id`; the next turn sends it back. Each `tool_call` waits for a decision, `allow-once`, `allow-chat` or `deny`, with a reason when it is refused:

```json
{"type":"tool_decision","id":"c1","allow":true,"decision":"allow-once","reason":"..."}
```

The same deny and confirm settings decide as for the shell's own tools, and a call that names a tool of `lys-mcp` is held to that tool's rules.

A `tool_call` may say with `"public":{"arguments":["path"],"result":true}` which arguments may be repeated, and whether the result may. `lys-mcp` lists the same for its tools as `_meta["lys.public"]`. What is not told is masked in the transcript, the saved chat and the audit log.

A missing command, closed socket, malformed event or unknown kind fails the turn in that chat alone.

### harness and Claude Code sessions

A `harness` backend is there only when `harness` is installed. It lists the live sessions under `$CLAUDE_CONFIG_DIR/sessions` (else `~/.claude/sessions`), each with its kind, status, working directory and last activity.

- **New Chat** starts a headless `harness run --json` in `working-dir`, and later turns continue that session, also after the shell restarts. So does a chat on a session that no live program serves any more.
- Opening a live session attaches the chat to its inbox socket. While a turn waits, the launcher advertises a session record and inbox socket of its own, where the answer arrives.
- A busy session queues the message. A session that has gone fails the turn as disconnected. `Ctrl+.` ends the wait, but a message already handed over cannot be taken back.

One line of JSON is sent and nothing else:

```json
{"type":"user","from":"<launcher inbox socket>","session_id":"<target session id>","msg_id":"<id>","message":{"content":"<the prompt you typed>"}}
```

It never counts as consent: it cannot approve a permission prompt in the session that receives it, and a command in it does not run there.

The adapter implements the documented peer protocol and copies no source of harness, whose license (FSL-1.1-MIT) does not allow copying into lys.

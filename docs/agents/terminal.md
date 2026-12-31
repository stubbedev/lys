# Agents in a terminal

Run `lys-agent` in the folder of a project. It shows the same sessions as the
[window](/agents/window), also over ssh and without a desktop. Work goes on when you close
it with **Ctrl+C**.

<Shot name="agents-terminal" alt="The same session in a terminal, with the question under it" />

```sh
lys-agent                 # begin, or pick one of the last sessions
lys-agent --continue      # go on with the last session of the project
lys-agent --session 3kq   # the beginning of an id is enough
lys-agent --approve-all   # never ask in the session it begins with
```

## Keys

The last line names the keys that work where you are, and **Ctrl+G** lists them all.

| Key | What it does |
| --- | --- |
| **Enter**, **Shift+Enter** | Sends, begins a line |
| **Esc** twice | Stops the work |
| **Ctrl+P**, or `/` in an empty field | Finds every action, command and skill |
| **Ctrl+S**, **Ctrl+N** | Finds another session, begins one |
| **Ctrl+L** | Chooses the model, or sets up a provider |
| **Tab** | Goes to the conversation and back |
| `@` | Names a file of the project |
| `!` in an empty field | Runs a command of yours, which the agent sees |
| **Ctrl+C** | Closes the client |

[Every key](/agents/terminal-keys) can be changed.

## Pictures

Paste a picture or its path to send it along. It shows over the field, and in the conversation
once sent. A picture that you or the agent names by its path shows under the message.

Click a picture to see it large, and click again to close it. kitty and Ghostty draw pictures;
other terminals show their names. In tmux:

```sh
set -g allow-passthrough on
```

## Providers

**Ctrl+L**, then **Ctrl+G** lists the providers. Pick one, give its key or sign in with the code
that it shows, and press **Ctrl+S**. The key is kept in your keyring, and the launcher can use
the provider too.

Ollama, LM Studio, llama.cpp, LiteLLM and oMLX list their own models: give the address if it is
not the usual one.

## Settings

**Ctrl+P** changes the theme, how much is shown and the notifications. They are kept in
`~/.config/lys-agent/terminal.json`:

```json
{
  "options": {
    "notifications": "native",
    "tui": { "theme": "catppuccin-mocha", "exit_banner": "none", "inline_images": true }
  }
}
```

Without `notifications` the desktop tells you of
[sessions you are not looking at](/agents/window#when-you-are-elsewhere). For that the terminal
has to report its focus, which also makes the caret a hollow box while you are elsewhere. In tmux:

```sh
set -g focus-events on
```

## Sessions and models from a command line

```sh
lysctl agent list --project . -n 5   # the last changed first
lysctl agent watch                   # the list again whenever it changes
lysctl agent show 3kq                # the beginning of an id is enough
lysctl agent rename 3kq "Green build"
lysctl agent stop 3kq                # what it is doing, and what waits
lysctl agent delete 3kq              # restore brings it back for 30 days
lysctl agent restore 3kq
lysctl agent models                  # with their context and what they cost
```

`--json` prints [each of these](/ctl/reference/agent) for programs.
[`lysctl agent run`](/agents/#ask-from-a-script) asks from a script.

## Limits

Trusting a project and taking back what you allowed need the window.

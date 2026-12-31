# What's new

What to do when you update.

## From 0.6.0

The rules for assistants are flat now, and only in `~/.config/lys-shell/config.yaml`. Until you have moved them, every call of an assistant asks:

```yaml
mcp:
  deny-tools: [secret_*, mail_delete]   # was deny.groups: [secret] and deny.tools
  deny-apps: [org.gnome.Terminal]       # was apps.deny
  deny-paths: [~/.ssh]                  # was files.paths.deny
  deny-mail-accounts: [private]         # was mail.accounts.deny
  deny-mail-folders: [Spam]             # was mail.folders.deny
```

- **Groups:** `power` also denied `session_*`, and `network` also `wifi_*` and `vpn_*`. Name them if you want that.
- **`~/.config/lys-mcp/config.yaml`** and `LYS_MCP_CONFIG` are not read any more. Delete the file once its rules are moved.
- **home-manager:** `programs.lys-mcp.settings` is `programs.lys-shell.settings.mcp`.

Your own hooks and servers of the agents are in the same file. Agents refuse to work past hooks they cannot read, so move yours first:

```yaml
agents:
  mcp-servers:            # was lys-agents/mcp.json
    tickets:
      command: [tickets-mcp, --read-only]   # was command and args
      timeout-seconds: 60                   # was timeout
      enabled: false                        # was disabled: true
      only-tools: [search]                  # was enabledTools
      without-tools: [delete]               # was disabledTools
    wiki:
      url: https://wiki.example/mcp
      transport: sse                        # was type
      oauth: { client-id: lys, callback-port: 8123 }   # was clientId, callbackPort
  hooks:                  # was lys-agents/hooks.json, by event
    - { event: Stop, command: [tests-pass], timeout-seconds: 10 }
  language-servers:       # was servers of lys-agents/lsp.json
    gopls: { command: [my-gopls] }
```

- Delete the three files in `~/.config/lys-agents` once they are moved. Skills, commands and agents stay there, and so do a project's own files.
- **home-manager:** `services.lys-agents.hooks`, `mcpServers` and `languageServers` are `hooks`, `mcp-servers` and `language-servers` of `programs.lys-shell.settings.agents`.

Two keys of an account have new names in `~/.config/lys/accounts.yaml`. The file is rewritten by itself; change them yourself where it is a link, as home-manager makes it:

```yaml
accounts:
  - id: home
    poll-minutes: 5     # was poll: 5m
    provider: google    # was oauth: google
```

Some commands have the names that their neighbours have. Those in the configs of the shell and the compositor are rewritten by themselves; change your scripts, and the names in `mcp.deny-tools` and `mcp.confirm`:

| Before | Now |
| --- | --- |
| `lysctl calendar new`, `lysctl contact new` | `lysctl calendar create`, `lysctl contact create` |
| `lysctl todo add`, `lysctl note add` | `lysctl todo create`, `lysctl note create` |
| `lysctl note new` | `lysctl note compose` |
| `lys-agent sessions`, `lys-agent models` | `lysctl agent list`, `lysctl agent models` |
| `lys-agent run` | `lysctl agent run` |

`lysctl agent run` reads standard input where a `-` stands, and has other options:

```sh
git diff | lys-agent run -C shop -reasoning-effort low "Review this"      # before
git diff | lysctl agent run --project shop --effort low "Review this" -   # now
```

- Every option but `-m`, `-s` and `-q` has two dashes: `--approve-all`, `--json`, `--small-model`.
- `--json` prints [other fields](/ctl/reference/agent#run), and an error goes to standard error.
- A cancelled run exits with status 4, not 130.

New commands change what is there, and follow an agent:

```sh
lysctl todo edit "buy milk" tuesday --list Home
lysctl calendar edit --help
lysctl contact edit --help
lysctl agent watch
```

`lys-agentd` and the apps that use it must be of one version, so log in again after the update.

Settings that are a length of time say their unit. The former names still work and are named in the log:

| Before | Now |
| --- | --- |
| `duration`, `enter-duration`, `exit-duration`, `ui-duration`, `interaction-duration` of `animations` | The same with `-ms` |
| `osd.duration` | `osd.duration-ms` |
| `modules.notifications.popup-duration` | `popup-duration-ms` |
| `modules.bitwarden.clipboard-clear` | `clipboard-clear-seconds` |
| `modules.idle-inhibit.startup-duration` | `startup-minutes` |
| `modules.nightlight.transition-duration` | `transition-minutes` |
| `wallpaper.cycling-interval-mins` | `cycling-interval-minutes` |

A secret from the environment or a `.env` file is `${NAME}` everywhere, as it is for the agents. It may stand within a value:

```yaml
modules:
  weather:
    weatherapi-key: ${WEATHER_KEY}      # was $WEATHER_KEY, which still works
launcher:
  search:
    ai:
      providers:
        gateway:
          headers: { Authorization: "Bearer ${GATEWAY_KEY}" }
```

An assistant asks before it reads those `.env` files, as it does for the rest of the shell's config.

## From 0.5.6

**NixOS and home-manager:** update as always.

**Debian and Fedora:** the shell and Mail need packages that 0.5.6 did not have. Name them all in one command, in an empty folder:

::: code-group

```sh [Debian and Ubuntu]
gh release download --repo stubbedev/lys --pattern '*_amd64.deb'
sudo apt install ./lys-{shell,ctl,calendar,contacts,notes,accounts}_*.deb
```

```sh [Fedora]
gh release download --repo stubbedev/lys --pattern '*.x86_64.rpm'
sudo dnf install ./lys-{shell,ctl,calendar,contacts,notes,accounts}-[0-9]*.rpm
```

:::

Add `mail` and every other app of lys that you have. Mail without the shell needs `mail`, `accounts` and `contacts`.

**Log out and in again after the update.** Until then a reminder may notify twice.

## What moves by itself

- **Calendars** in `modules.clock.calendars` are added to Calendar.
- **Reminders** from the launcher become todos with an alarm.
- **Contacts** in the folder of `launcher.search.contacts` are added to Contacts.
- **Notes** stay in the folder they were in.
- **Mail accounts** move to `~/.config/lys/accounts.yaml`, and passwords keep working. In home-manager, the option is `services.lys-accounts.accounts`; `services.lys-mail.accounts` still works.

## What you do yourself

- **Delete two settings**, after the shell has started once and taken them over: `modules.clock.calendars` and `launcher.search.contacts`.
- **Add a CardDAV address book again**, on the **Accounts** page of Settings.
- **Change an AI backend** of `kind: harness` or `kind: peer` to `command` or [`socket`](/shell/guide/launcher-ai#chat-through-another-program).
- **In scripts**, write `lysctl account sign-in` for `lysctl mail sign-in`.

## The new apps

| App | Has |
| --- | --- |
| [Calendar](/calendar/) | Your events and todos |
| [Contacts](/contacts/) | Your people |
| [Notes](/notes/) | Markdown files that link to people, days, todos and mails |
| [Agents](/agents/) | Coding agents, in a window or a terminal |

Add an account once, on the **Accounts** page of Settings, and choose what it is for. Google and Microsoft 365 need [a client that you register](/accounts/).

Agents come with the whole desktop, not with the shell alone, and need a model: a provider from the **AI** page of Settings, or Ollama. On Debian and Fedora, install `lys-agents` and turn them on:

```sh
systemctl --user enable --now lys-agentd.socket
```

## Off until you turn it on

In `~/.config/lys-shell/config.yaml`:

```yaml
bar:
  layout:
    - monitor: "*"
      center: [clock]
      right: [todos, network, audio]    # your todos in the bar
login:
  lock:
    next-event: time-and-title         # on the lock screen
wallpaper:
  widgets:
    show: [agenda, todos]               # your day on the wallpaper
modules:
  focus:
    during-meetings: true
```

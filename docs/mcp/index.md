# MCP

`lys-mcp` lets an AI assistant use your desktop: find a mail, turn the volume down, start an
app, read a file. Any client of the Model Context Protocol (MCP) can start it, and you decide
what it may touch.

The [AI chat of the launcher](/shell/guide/launcher-ai) and the [agents](/agents/) follow the
same rules without it.

## Connect your assistant

Install the `lys-mcp` package, then name the command in the client's list of MCP
servers. Most clients take this:

```json
{
  "mcpServers": {
    "lys": { "command": "lys-mcp" }
  }
}
```

With home-manager, one option installs it, and adds it to `programs.mcp.servers`
where that option exists:

```nix
programs.lys-mcp.enable = true;
```

Then ask for something: "What did Birch Hut write?" or "Pause the music".

The tools are the operations of [`lysctl`](/ctl/): `lysctl tray list` and the tool
`tray_list` do the same. [Tools](/mcp/tools) lists them all.

## Decide what it may do

Edit the rules on the **MCP** page of [Settings](/settings/), or in the `mcp:` section of
`~/.config/lys-shell/config.yaml`, also where Shell is not installed. A change applies at once.

<Shot name="settings-mcp" alt="The MCP page of Settings with two groups and two tools that are denied" themed />

Keep it away from passwords, a mail account and some folders:

```yaml
mcp:
  deny-tools: [secret_*, vault_*]
  deny-paths: [~/.ssh, ~/.gnupg, ~/Documents/taxes]
  deny-mail-accounts: [private]
  deny-mail-folders: ["[Gmail]/Spam"]
```

Keep it out of an app, its windows and what it plays:

```yaml
mcp:
  deny-apps: [org.gnome.Terminal]
```

Allow it to read, but not to change your network or run commands:

```yaml
mcp:
  deny-tools: [app_run, wifi_connect, vpn_connect]
```

What is denied is not listed, and calling it fails as unknown. [`mcp`](/shell/config/mcp) has
every key.

| Pattern | Covers |
| --- | --- |
| `mail_send` | One tool |
| `tray_*` | The tools of a noun |
| `org.gnome.*`, under `deny-apps` | The apps whose id begins so |
| `~/Documents/taxes`, under `deny-paths` | The folder and all in it, also through a link. No wildcards |

## Have it ask first

A tool under `confirm` runs only after you press **Allow** in a dialog that shows
the action:

```yaml
mcp:
  confirm: [mail_send, mail_delete, file_trash, session_*, wifi_*]
```

The list replaces [the default one](/shell/config/mcp#default-configuration), so keep the
entries of it that you want.

The same with home-manager:

```nix
programs.lys-shell.settings.mcp = {
  deny-tools = ["secret_*" "vault_*"];
  confirm = ["mail_send" "mail_delete" "file_trash" "session_*" "wifi_*"];
};
```

In a chat you can also allow a tool for the rest of the chat; for files, that holds for the
folder the dialog names. No answer within two minutes is a no.

These ask too, whatever the list says:

- every [destructive tool](/mcp/tools), which loses or sends something
- changes of these rules, and of settings that hold a command to run
- reading or changing lys's own config files, which can hold API keys
- changes of start-up files, hidden files and the config, data and runtime folders of your home
- connecting a Bluetooth device that is not paired and trusted

## What it can see

- Passwords come only through `secret_get` and `vault_get`, which ask by default. API keys in
  the settings read as `(hidden)`.
- What a tool answers goes to your assistant, and so to the provider of its model.
- A screenshot is refused while a window of a denied app shows on that screen.
- Pictures from the internet in a mail are fetched only when `mail_display` is told to.
- Every call is logged with its tool and outcome, without secrets.

::: warning
Rules for an app match the app itself. They do not cover the name it gives itself in a
notification or a sound stream.
:::

## When something is wrong

| You see | Do this |
| --- | --- |
| Every call asks | A rule names no tool there is, a key is wrong, or a config file cannot be read. The dialog and the log say which |
| A call fails with "unknown" | It is denied by a rule |
| A call that asks is denied at once | [Shell](/shell/) is not running, so nobody can be asked |
| A result is cut | Text ends at 256 KiB. Ask for a part with `offset` and `length`, or save the file |

# MCP

`lys-mcp` lets an AI assistant use your desktop: find a mail, turn the volume
down, start an app, read a file. It speaks the Model Context Protocol (MCP), so
any client that starts MCP servers can use it, and you decide what it may touch.

The [AI chat of the launcher](/shell/guide/launcher-ai) has the same tools and
follows the same rules without it.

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

Then ask for something: "What did Birch Hut write?" or "Pause the music". The
tools are the operations of [`lysctl`](/ctl/): `lysctl tray list` and the tool
`tray_list` do the same. [Tools](/mcp/tools) lists them all.

## Decide what it may do

The **MCP** page of [Settings](/settings/) edits these rules. In a file, they are
the `mcp:` section of `~/.config/lys-shell/config.yaml`, or
`~/.config/lys-mcp/config.yaml` by themselves. A change applies at once.

Keep it away from passwords, a mail account and some folders:

```yaml
mcp:
  deny:
    groups: [secret, vault]
  mail:
    accounts: {deny: [private]}
    folders: {deny: ["[Gmail]/Spam"]}
  files:
    paths: {deny: [~/.ssh, ~/.gnupg, ~/Documents/taxes]}
```

Keep it out of an app, its windows and what it plays:

```yaml
mcp:
  apps: {deny: [org.gnome.Terminal]}
```

What is denied is not there for the assistant: it is not listed, and calling it
fails as unknown.

## Have it ask first

A tool under `confirm` runs only after you press **Allow** in a dialog that shows
the action:

```yaml
mcp:
  confirm: [mail_send, mail_delete, file_trash, session_*, wifi_*]
```

The list replaces the default one, which holds sending and deleting mail, reading
passwords, closing windows and a few more. A tool that loses or sends something for
good asks in any case. [The rules in full](/mcp/how-it-works#the-rules-in-full) say
what else does.

The same with home-manager:

```nix
programs.lys-mcp.settings = {
  deny.groups = ["secret" "vault"];
  confirm = ["mail_send" "mail_delete" "file_trash" "session_*" "wifi_*"];
};
```

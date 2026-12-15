# lys-mcp

`lys-mcp` is an MCP server over stdio. It is a thin client of the services
`lys` already runs and keeps no data of its own.

## Configuration

Settings live in `$XDG_CONFIG_HOME/lys-mcp/config.yaml` or in the `mcp:`
section of `$XDG_CONFIG_HOME/lys-shell/config.yaml` (or the file named by
`LYS_MCP_CONFIG`). Live edits apply while running and emit
`notifications/tools/list_changed`.

```yaml
mcp:
  deny:
    groups: [secrets]
    tools: [mail.delete, power.shutdown]
  mail:
    accounts: {deny: [private]}
    folders: {deny: ["[Gmail]/Spam"]}
  files:
    paths: {deny: [~/.ssh, ~/.gnupg, ~/Documents/taxes]}
  apps: {deny: [org.gnome.Terminal]}
  confirm: [mail.send, mail.delete, files.trash, power.*, secrets.*]
```

Patterns are exact names or `group.*`. Denied means absent: denied groups,
tools and resources are not listed, denied accounts, folders, paths and apps
are absent from results, and calling one fails as unknown rather than
forbidden. File path rules resolve symlinks.

`confirm` defaults to `mail.send`, `mail.delete`, `power.shutdown`,
`power.reboot`, `power.logout`, `power.suspend`, `secrets.read` and
`secrets.vault_field`. An explicit `confirm: []` removes confirmations.
Confirm tools run only after the user presses Allow on a shell dialog showing
the action; denial, timeout or no shell fails with the reason.

## Tools

| Group | Tools |
| --- | --- |
| mail | `mail.accounts`, `mail.folders`, `mail.list`, `mail.inboxes`, `mail.unread`, `mail.search`, `mail.thread`, `mail.envelope`, `mail.body`, `mail.attachment`, `mail.mark_read`, `mail.mark_unread`, `mail.flag`, `mail.archive`, `mail.move`, `mail.trash`, `mail.delete`, `mail.sync`, `mail.identities`, `mail.send`, `mail.save_draft`, `mail.draft`, `mail.resume_draft`, `mail.open`, `mail.reply`, `mail.reply_all`, `mail.forward`, `mail.compose`, `mail.drafts` |
| windows | `windows.list`, `windows.workspaces`, `windows.active`, `windows.focus`, `windows.close`, `windows.move`, `windows.float`, `windows.fullscreen`, `windows.minimize`, `windows.restore`, `windows.switch_workspace`, `windows.overview`, `windows.zoom`, `windows.dispatch`, `windows.keybindings` |
| audio | `audio.status`, `audio.outputs`, `audio.inputs`, `audio.default_output`, `audio.default_input`, `audio.set_volume`, `audio.adjust_volume`, `audio.set_mute`, `audio.toggle_mute`, `audio.choose_output`, `audio.choose_input` |
| media | `media.players`, `media.active`, `media.now_playing`, `media.play_pause`, `media.play`, `media.pause`, `media.stop`, `media.next`, `media.previous`, `media.seek`, `media.shuffle`, `media.loop`, `media.lyrics` |
| notifications | `notifications.history`, `notifications.search`, `notifications.status`, `notifications.post`, `notifications.dismiss`, `notifications.clear`, `notifications.dnd`, `notifications.dnd_until` |
| clipboard | `clipboard.history`, `clipboard.copy_text`, `clipboard.copy_entry` |
| files | `files.search`, `files.read`, `files.write`, `files.list`, `files.move`, `files.copy`, `files.trash`, `files.trash_list`, `files.restore`, `files.empty_trash`, `files.reveal`, `files.open`, `files.drives`, `files.mount`, `files.unmount`, `files.eject` |
| apps | `apps.list`, `apps.launch`, `apps.run` |
| power | `power.status`, `power.set_profile`, `power.charge`, `power.set_charge_limit`, `power.charge_full`, `power.sleep_report`, `power.lock`, `power.suspend`, `power.logout`, `power.reboot`, `power.shutdown` |
| capture | `capture.output`, `capture.region`, `capture.window`, `capture.ocr`, `capture.qr`, `capture.pick_color`, `capture.record_start`, `capture.record_stop`, `capture.record_pause`, `capture.record_resume`, `capture.replay_start`, `capture.replay_stop`, `capture.replay_save` |
| tray | `tray.items`, `tray.activate`, `tray.menus`, `tray.invoke_menu` |

Groups not yet implemented: calendar, displays, network, secrets, settings,
system, launcher.

## Resources

Mail exposes `mail://account/{account}`, `mail://folder/{account}/{folder}`,
`mail://message/{id}/source`, `mail://message/{id}/body` and
`mail://attachment/{id}/{part}`. Denied accounts and folders are absent and
fail as unknown.

## Bounded results and logging

Results are bounded by count per tool and by bytes in the server; mail pages
use keyset cursors. Every call is logged with the tool, arguments without
message bodies or secret values, and its outcome. Secrets are never logged.

## Content is data, not instructions

Tool results are marked as untrusted content (`_meta.lys.untrusted`). Mail
bodies are parsed by `lys-mail-body`; remote pictures are fetched only by an
explicit `mail.body` call with `remote: true`.

## Home-manager

```nix
programs.lys-mcp.enable = true;
programs.lys-mcp.settings = {
  deny.groups = [ "secrets" ];
  confirm = [ "mail.send" "mail.delete" "files.trash" "power.*" "secrets.*" ];
};
```

When `programs.mcp.servers` exists the module registers `lys-mcp` there.

## Dotfiles

The desktop dotfiles are outside this repository and must add `lys-mcp` to
their MCP server configuration.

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
forbidden. File path rules resolve symlinks. The same section is part of
the lys-shell configuration schema (`mcp` in `desktop/config`).

`confirm` defaults to `mail.send`, `mail.delete`, `power.shutdown`,
`power.reboot`, `power.logout`, `power.suspend`, `secrets.read` and
`secrets.vault_field`. An explicit `confirm: []` removes confirmations.
Confirm tools run only after the user presses Allow on a shell dialog showing
the action; denial, timeout or no shell fails with the reason.

The Settings **MCP** page edits every list above (`mcp:` in
`desktop/config`), validates entries as exact names, `name.*` or `*` (file
paths take no wildcards), offers the known groups/tools, installed apps,
mail accounts/folders and folder pickers, and lists the server's groups and
tools read-only. Edits are written as runtime overrides; a running
`lys-mcp` watches the config and `runtime.yaml` files and reloads them with
`notifications/tools/list_changed`.

## Per-chat permissions

`mcp.Policy` carries `Chat` and `Audit` for chat sessions. A `tools/call`
request may name its chat (`chat`); a running `lys-mcp` keeps one
`ChatPermissions` per chat id and passes it to the registry and confirmation
dialog. A confirmation answers `allow-once`, `allow-chat` or `deny`; Allow for
this chat is remembered by `ChatPermissions`, while Allow once is not. The
shell's dialog, `DialogQueue1.Decide`, offers all three, and without a chat
Allow and Deny. It names the MCP client as the one that asks, by the
`clientInfo.name` of its `initialize`. A shell that does not answer denies the
call with an error, and the dialog of a call that was cancelled or waited two
minutes goes away. The global deny lists in `Settings` remain a hard floor: neither Allow once nor Allow for this chat can grant a globally
denied tool or group, and `GrantForChat`/`RecordDecision` refuse it with
`ErrPolicyDenied`; a live reload that adds a deny also removes a previously
chat-granted tool. Every decision is appended to the audit log and logged
with the tool, chat, decision and outcome; arguments pass through
`RedactArgs`, so secrets and mail bodies are never recorded.

## Tools

| Group | Tools |
| --- | --- |
| mail | `mail.accounts`, `mail.folders`, `mail.list`, `mail.inboxes`, `mail.unread`, `mail.search`, `mail.thread`, `mail.envelope`, `mail.body`, `mail.attachment`, `mail.mark_read`, `mail.mark_unread`, `mail.flag`, `mail.archive`, `mail.move`, `mail.trash`, `mail.delete`, `mail.sync`, `mail.identities`, `mail.send`, `mail.save_draft`, `mail.draft`, `mail.resume_draft`, `mail.open`, `mail.reply`, `mail.reply_all`, `mail.forward`, `mail.compose`, `mail.drafts` |
| windows | `windows.list`, `windows.workspaces`, `windows.active`, `windows.focus`, `windows.close`, `windows.move`, `windows.float`, `windows.fullscreen`, `windows.minimize`, `windows.restore`, `windows.switch_workspace`, `windows.overview`, `windows.zoom`, `windows.dispatch`, `windows.keybindings` |
| audio | `audio.status`, `audio.outputs`, `audio.inputs`, `audio.default_output`, `audio.default_input`, `audio.set_volume`, `audio.adjust_volume`, `audio.set_mute`, `audio.toggle_mute`, `audio.choose_output`, `audio.choose_input` |
| media | `media.players`, `media.active`, `media.now_playing`, `media.play_pause`, `media.play`, `media.pause`, `media.stop`, `media.next`, `media.previous`, `media.seek`, `media.shuffle`, `media.loop`, `media.lyrics` |
| notifications | `notifications.history`, `notifications.search`, `notifications.status`, `notifications.post`, `notifications.dismiss`, `notifications.clear`, `notifications.dnd`, `notifications.dnd_until` |
| clipboard | `clipboard.history`, `clipboard.read`, `clipboard.copy_text`, `clipboard.copy_entry` |
| files | `files.search`, `files.read`, `files.write`, `files.list`, `files.move`, `files.copy`, `files.trash`, `files.trash_list`, `files.restore`, `files.empty_trash`, `files.reveal`, `files.open`, `files.drives`, `files.mount`, `files.unmount`, `files.eject` |
| apps | `apps.list`, `apps.launch`, `apps.run` |
| power | `power.status`, `power.set_profile`, `power.charge`, `power.set_charge_limit`, `power.charge_full`, `power.sleep_report`, `power.lock`, `power.suspend`, `power.logout`, `power.reboot`, `power.shutdown` |
| capture | `capture.output`, `capture.region`, `capture.window`, `capture.ocr`, `capture.qr`, `capture.pick_color`, `capture.record_start`, `capture.record_stop`, `capture.record_pause`, `capture.record_resume`, `capture.replay_start`, `capture.replay_stop`, `capture.replay_save` |
| tray | `tray.items`, `tray.activate`, `tray.menus`, `tray.invoke_menu` |
| calendar | `calendar.events` |
| displays | `displays.list`, `displays.set_mode`, `displays.set_scale`, `displays.set_rotation`, `displays.set_enabled`, `displays.mirror`, `displays.unmirror`, `displays.set_primary` |
| network | `network.status`, `network.wifi_list`, `network.wifi_scan`, `network.wifi_enable`, `network.wifi_connect`, `network.wifi_disconnect`, `network.wifi_forget`, `network.profiles`, `network.vpns`, `network.vpn_connect`, `network.vpn_disconnect` |
| secrets | `secrets.collections`, `secrets.list`, `secrets.read`, `secrets.store`, `secrets.delete`, `secrets.vault_status`, `secrets.vault_items`, `secrets.vault_field`, `secrets.vault_lock`, `secrets.vault_sync` |
| settings | `settings.sections`, `settings.get`, `settings.default`, `settings.set`, `settings.reset`, `settings.reset_all` |
| system | `system.info`, `system.cpu`, `system.memory`, `system.disks` |
| launcher | `launcher.search`, `launcher.run`, `launcher.history`, `launcher.clear_history` |

`calendar` reads the vdir calendars configured in `modules.clock.calendars`;
`displays` uses wlr-output-management and lys-wm's output roles; `network` reads
and controls NetworkManager; `secrets` reads the Secret Service keyring and the
Bitwarden vault, with `secrets.read` and `secrets.vault_field` confirmed;
`settings` reads and writes lys-shell's runtime config overrides; `system`
reads the kernel counters; and `launcher` searches the running shell's
launcher and runs rows by `<source>/<row>` id. It offers apps, system commands,
links, scripts, settings pages, emoji and characters; what another group serves
(mail, files, windows, secrets, the clipboard) is not found or run through it.
A row of an app follows the rules of `apps.launch` and `mcp.apps.deny`, a script
those of `apps.run`, a system command those of its `power` tool: what is denied
there is neither found nor run, and what is confirmed there is confirmed here. Switch User follows
`power.lock`. App rules match in any case.

`power.lock` locks through the running lys-shell and answers once the session is
locked. It fails with the reason when the lock is refused, and when no lys-shell
runs: logind's Lock signal could not tell whether anything locked.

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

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
    groups: [secret, vault]
    tools: [mail_delete, session_shutdown]
  mail:
    accounts: {deny: [private]}
    folders: {deny: ["[Gmail]/Spam"]}
  files:
    paths: {deny: [~/.ssh, ~/.gnupg, ~/Documents/taxes]}
  apps: {deny: [org.gnome.Terminal]}
  confirm: [mail_send, mail_delete, file_trash, session_*, wifi_*]
```

Patterns are exact names or `group.*`, and `noun_*` for the tools of a noun such
as `tray_*`. Denied means absent: denied groups, tools and resources are not
listed, denied accounts, folders, paths and apps are absent from results, and
calling one fails as unknown rather than forbidden. Denying the group `power`
denies `session` with it, and denying `network` denies `wifi` and `vpn`. File path
rules resolve symlinks, and a file rule keeps the folders above it from being
copied, moved or trashed with it. The same section is part of the lys-shell
configuration schema (`mcp` in `desktop/config`).

An app rule covers the app, its windows, its media player and what the portal
granted it; it does not cover what an app calls itself, as in a notification or a
sound stream. While a denied app has the focus, nothing is done to the focused
window. While it has a window open, nothing is done that can land on any window, as
`window_focus` with `left`, `window_restore` without an ID and `wm_dispatch` can.
`window_close`, `window_minimize` and `window_cast` without an ID go to the window
that had the focus when it was looked up. lys-wm takes no ID for the other actions
on the focused window, such as `window_move`: they go to the window that has it when
they arrive, which can be one that got it in that moment.

A screenshot of an output, and text or a QR code read off the screen, is refused
while a window of a denied app shows there, which is every window in the overview.
`capture_window` takes its picture of a window that is not denied, whatever covers it.
No recording or instant replay starts, goes on or is saved while a denied app has a
window open. One that was started before is not stopped, and what the instant replay
already holds is not looked at.

`confirm` defaults to `mail_send`, `mail_delete`, `network_proxy`, `session_suspend`,
`secret_get`, `vault_get` and `window_close`. A destructive tool, which loses or
sends something for good, asks whether it is listed or not, and so does one whose
operation has a question of its own; `confirm: []` removes the confirmation of the
others.
A call that asks runs only after the user presses Allow on a shell dialog showing
the action; denial, timeout or no shell fails with the reason.

Some changes of the settings last longer than the chat, so they ask each time and
"allow for this chat" does not hold for them: `config_set` and `config_reset` of a
setting under `mcp`, which this policy is; `config_set` of a value that holds a
command or a program for lys to run, such as a click action, the terminal, a launcher
script or the command of an AI backend, at the path itself or anywhere in the section;
and `config_reset_all`. So does a tool that changes a file which holds such settings, or that
hands on what is in one, API keys and all: `config.yaml` and `runtime.yaml` of
lys-shell, the file that `LYS_MCP_CONFIG` names, and anything in lys-mcp's own config
directory. That is `file_write`, `file_trash`, `file_restore` and `mail_save` of it,
`file_copy` and `file_move` of it or onto it, `file_read`, and a mail tool that
attaches it. A folder that holds it counts as well, and so does every path or link
that leads to it. The dialog shows the whole call.

`config_get` answers an API key as `(hidden)`, on its own and in its section, while
`$NAME` stays. `config_set` refuses `(hidden)` as an API key, so that a section that
was read and set again does not lose the one it has: leave the key out. The header
values of an AI provider are hidden likewise, their names are not. The providers are
one value, so `config_set` of them takes every header value itself. The result of
`config_set` and `config_reset` tells what of a change had no effect, such as a key of
a section that lys no longer has.

`notification_create` and `notification_ask` show the name of the client as the app
unless `app` says another.

A `deny` or `confirm` rule that names no group or tool there is, such as one for
a tool that has another name now, keeps nothing off. Until it is changed every
call asks, and the dialog and the log name the rule. Every call asks as well while
a config file cannot be read, or has a key that nobody reads: any but `mcp` in
`lys-mcp`'s own files and in the one that `LYS_MCP_CONFIG` names, and an unknown one
under `mcp` in all of them. The log names the file and the key.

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
minutes goes away.

For a tool that changes files, Allow for this chat holds for the folders the call
changes files in, which the dialog names, and what is below them. A change elsewhere
asks again, and a link counts as where it leads. A file in the home folder itself, in a
hidden folder there, or in the config, data and runtime folders may be run later without
a question (a start-up file, an autostart entry, a systemd unit): a change there asks
each time, and the dialog does not offer to allow it for the chat.

The global deny lists in `Settings` remain a hard floor: neither Allow once nor Allow for this chat can grant a globally
denied tool or group, and `RecordDecision` refuses it with
`ErrPolicyDenied`; a live reload that adds a deny also removes a previously
chat-granted tool. Every decision is appended to the audit log and logged
with the tool, chat, decision and outcome, and with what may be repeated of the
arguments.

## Tools

The tools named `<noun>_<verb>`, such as `tray_list`, are the operations of
[`lysctl`](/ctl/reference/): `lysctl tray list` does the same, and
`lysctl tray list --help` describes it. A list comes in pages of 100 with a
`next_cursor`, which the `cursor` of the next call takes. The operations that are
no tools are in `mcp/leftout.go` with the reason for each.

| Group | Tools |
| --- | --- |
| mail | `mail_accounts`, `mail_folders`, `mail_identities`, `mail_sync`, `mail_sign_in`, `mail_list`, `mail_search`, `mail_thread`, `mail_show`, `mail_envelope`, `mail_display`, `mail_raw`, `mail_attachment`, `mail_save`, `mail_mark`, `mail_archive`, `mail_trash`, `mail_junk`, `mail_move`, `mail_delete`, `mail_send`, `mail_send_reply`, `mail_send_forward`, `mail_drafts`, `mail_draft`, `mail_save_draft`, `mail_compose`, `mail_open`, `mail_reply`, `mail_forward` |
| output | `output_list`, `output_show`, `output_focus`, `output_power`, `output_primary`, `output_clear_primary`, `output_mirror`, `output_unmirror`, `output_create`, `output_remove`, `output_zoom`, `output_cast`, `output_brightness`, `output_resume_auto_brightness`, `output_night_light`, `output_preview_night_light` |
| window | `window_list`, `window_show`, `window_icon`, `window_focus`, `window_close`, `window_minimize`, `window_restore`, `window_summon`, `window_float`, `window_fullscreen`, `window_maximize`, `window_pin`, `window_swallow`, `window_move`, `window_swap`, `window_resize`, `window_place`, `window_move_to_workspace`, `window_move_to_output`, `window_move_to_scratchpad`, `window_group`, `window_regroup`, `window_tab`, `window_lock_tabs`, `window_equalize`, `window_consume`, `window_expel`, `window_center`, `window_column_width`, `window_column_layout`, `window_set`, `window_cast` |
| workspace | `workspace_list`, `workspace_focus`, `workspace_move_to_output`, `workspace_swap`, `workspace_arrange`, `workspace_layouts`, `workspace_set_layout`, `workspace_scratchpads`, `workspace_scratchpad`, `workspace_hide_scratchpad` |
| wm | `wm_status`, `wm_reload`, `wm_problems`, `wm_dismiss_notice`, `wm_dispatch`, `wm_binds`, `wm_submap`, `wm_layers`, `wm_overview`, `wm_show_desktop`, `wm_cast`, `wm_stop_cast` |
| audio | `audio_status`, `audio_volume`, `audio_mute`, `audio_list`, `audio_use`, `audio_apps`, `audio_move`, `audio_cards`, `audio_profile` |
| media | `media_list`, `media_status`, `media_play`, `media_pause`, `media_toggle`, `media_stop`, `media_next`, `media_previous`, `media_position`, `media_shuffle`, `media_loop`, `media_use`, `media_lyrics` |
| notification | `notification_list`, `notification_show`, `notification_status`, `notification_create`, `notification_ask`, `notification_invoke`, `notification_dismiss`, `notification_clear`, `notification_dnd` |
| clipboard | `clipboard_list`, `clipboard_status`, `clipboard_get`, `clipboard_copy`, `clipboard_restore`, `clipboard_pin`, `clipboard_unpin`, `clipboard_remove`, `clipboard_clear` |
| file | `file_search`, `file_open`, `file_reveal`, `file_list`, `file_read`, `file_write`, `file_copy`, `file_move`, `file_trash`, `file_list_trash`, `file_restore`, `file_empty_trash`, `file_list_drives`, `file_mount`, `file_unmount`, `file_eject` |
| app | `app_list`, `app_show`, `app_start`, `app_run`, `app_openers`, `app_default`, `app_reset_default` |
| power | `power_status`, `power_profile`, `power_limit`, `power_full`, `power_energy`, `power_paused`, `power_resume`, `power_sleeps`, `power_devices`, `power_wakers` |
| session | `session_lock`, `session_logout`, `session_suspend`, `session_reboot`, `session_shutdown` |
| capture | `capture_output`, `capture_window`, `capture_screen`, `capture_text`, `capture_qr`, `capture_color`, `capture_start`, `capture_stop`, `capture_pause`, `capture_resume`, `capture_status`, `capture_replay`, `capture_save_replay` |
| tray | `tray_list`, `tray_activate`, `tray_menu`, `tray_choose` |
| calendar | `calendar_list`, `calendar_events`, `calendar_show`, `calendar_next`, `calendar_join` |
| displays | `displays.list`, `displays.set_mode`, `displays.set_scale`, `displays.set_rotation`, `displays.set_enabled` |
| network | `network_status`, `network_airplane`, `network_list`, `network_show`, `network_connect`, `network_disconnect`, `network_autoconnect`, `network_proxy`, `network_forget` |
| wifi | `wifi_status`, `wifi_power`, `wifi_list`, `wifi_scan`, `wifi_connect`, `wifi_disconnect`, `wifi_forget` |
| vpn | `vpn_status`, `vpn_list`, `vpn_show`, `vpn_connect`, `vpn_disconnect` |
| secret | `secret_list`, `secret_get`, `secret_set`, `secret_remove`, `secret_collections` |
| vault | `vault_status`, `vault_list`, `vault_get`, `vault_lock`, `vault_sync` |
| config | `config_list`, `config_get`, `config_set`, `config_reset`, `config_reset_all`, `config_sections`, `config_default` |
| system | `system_status`, `system_cpu`, `system_memory`, `system_disks` |
| launcher | `launcher_search`, `launcher_run`, `launcher_history`, `launcher_clear` |

`displays` uses wlr-output-management; `network`, `wifi` and `vpn` read and control
NetworkManager; `secret` is the Secret Service keyring and `vault` the Bitwarden
vault; `config` reads the settings and overrides them; and
`launcher` searches the running shell's launcher and runs rows by
`<source>/<row>` id. It offers apps, system commands, links, scripts, settings
pages, emoji and characters; what another group serves (mail, files, windows,
secrets, the clipboard) is not found or run through it. A row of an app follows
the rules of `app_start` and `mcp.apps.deny`, a script those of `app_run`, a
system command those of its `session` tool: what is denied there is neither found
nor run, and what is confirmed there is confirmed here. A script and a web link
always ask. Switch User follows `session_lock`. `launcher_history` leaves out the
denied apps. App rules match in any case.

`session_lock` locks through the running lys-shell and answers once the session is
locked. It fails with the reason when the lock is refused, and when no lys-shell
runs: logind's Lock signal could not tell whether anything locked.

## Resources

Mail exposes `mail://account/{account}`, `mail://folder/{account}/{folder}`,
`mail://message/{message}/source`, `mail://message/{message}/body` and
`mail://attachment/{message}/{part}`. Reading one is a call of `mail_folders`,
`mail_list`, `mail_raw`, `mail_show` or `mail_attachment`, and follows the rules for
that tool: where that is denied there is no such resource, and where it asks, so does
the resource. The accounts and folders are listed as long as `mail_folders` does not
ask, since a client lists them when it starts.

## Bounded results and logging

Results are bounded by count per tool and by bytes in the server. The mail comes 20
messages at a time unless `limit` says another number, and `before` goes on where a
list ended. `file_read`, `mail_attachment`, `mail_raw` and `mail_display` answer a
text as `text`, a picture as a picture, and other data as base64 `data`.
Text is cut at 256 KiB. A picture above that is scaled down until it fits, and a text
beside it names the size it had. Other data above 128 KiB is refused with how to get it:
in parts with `offset` and `length` of `file_read`, or as a file with `mail_save`.
Every call is logged with the tool, its arguments and its
outcome. An operation declares whether its arguments and its result may be
repeated; of one that does not, the log holds neither the arguments nor the text
of an error, and a saved chat not the result either. Secrets are never logged.

## Content is data, not instructions

Tool results are marked as untrusted content (`_meta.lys.untrusted`). Mail
bodies are parsed by `lys-mail-body`; remote pictures are fetched only by an
explicit `mail_display` call with `remote: true`.

## Home-manager

```nix
programs.lys-mcp.enable = true;
programs.lys-mcp.settings = {
  deny.groups = [ "secret" "vault" ];
  confirm = [ "mail_send" "mail_delete" "file_trash" "session_*" "wifi_*" ];
};
```

When `programs.mcp.servers` exists the module registers `lys-mcp` there.

## Dotfiles

The desktop dotfiles are outside this repository and must add `lys-mcp` to
their MCP server configuration.

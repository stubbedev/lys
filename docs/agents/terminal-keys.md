# Keys of the terminal client

Every key of [`lys-agent`](/agents/terminal) can be changed, by the name of what it does, in
`~/.config/lys-agent/terminal.json`:

```json
{
  "options": {
    "tui": {
      "keybinds": {
        "editor.newline": ["shift+enter", "ctrl+j"],
        "sessions": "ctrl+o"
      }
    }
  }
}
```

What you leave out keeps its keys. Restart the client for a change to count.

| Action | Keys |
| --- | --- |
| `chat.background_tasks` | `ctrl+b` |
| `chat.cancel` | `esc` |
| `chat.clear_highlight` | `esc` |
| `chat.copy` | `c`, `y`, `C`, `Y` |
| `chat.details` | `ctrl+d` |
| `chat.dig_in` | `enter` |
| `chat.dismiss_finished` | `x` |
| `chat.down` | `down`, `ctrl+j`, `j` |
| `chat.down_one_item` | `shift+down`, `J` |
| `chat.end` | `G`, `end` |
| `chat.end_follow` | `ctrl+end` |
| `chat.expand` | `space` |
| `chat.half_page_down` | `d` |
| `chat.half_page_up` | `u` |
| `chat.home` | `g`, `home` |
| `chat.new_session` | `ctrl+n` |
| `chat.page_down` | `pgdown`, `f` |
| `chat.page_up` | `pgup`, `b` |
| `chat.resume_agent` | `r` |
| `chat.scroll_left` | `shift+left`, `H` |
| `chat.scroll_right` | `shift+right`, `L` |
| `chat.search` | `/` |
| `chat.search_next` | `n` |
| `chat.search_prev` | `N` |
| `chat.up` | `up`, `ctrl+k`, `k` |
| `chat.up_down` | `up`, `down` |
| `chat.up_down_one_item` | `shift+up`, `shift+down` |
| `chat.up_one_item` | `shift+up`, `K` |
| `commands` | `ctrl+p` |
| `completions.cancel` | `esc` |
| `completions.down` | `down` |
| `completions.insert_next` | `ctrl+n` |
| `completions.insert_previous` | `ctrl+p` |
| `completions.select` | `enter`, `tab`, `ctrl+y` |
| `completions.up` | `up` |
| `dialog.arguments.confirm` | `enter` |
| `dialog.arguments.next` | `down`, `tab` |
| `dialog.arguments.previous` | `up`, `shift+tab` |
| `dialog.close` | `esc` |
| `dialog.commands.shift_tab` | `shift+tab` |
| `dialog.commands.tab` | `tab` |
| `dialog.lightbox.next` | `right`, `l` |
| `dialog.lightbox.open` | `enter`, `o` |
| `dialog.lightbox.previous` | `left`, `h` |
| `dialog.lsp_servers.back` | `esc`, `backspace` |
| `dialog.lsp_servers.select` | `enter`, `tab`, `ctrl+y` |
| `dialog.mcp_servers.back` | `esc`, `backspace` |
| `dialog.mcp_servers.select` | `enter`, `tab`, `ctrl+y` |
| `dialog.models.connect` | `ctrl+g` |
| `dialog.models.edit` | `ctrl+e` |
| `dialog.models.toggle_type` | `tab`, `shift+tab` |
| `dialog.next` | `down`, `ctrl+n` |
| `dialog.oauth.copy` | `c` |
| `dialog.oauth.copy_url` | `u` |
| `dialog.previous` | `up`, `ctrl+p` |
| `dialog.providers.cancel_remove` | `n`, `esc` |
| `dialog.providers.confirm_remove` | `y`, `enter` |
| `dialog.providers.remove` | `ctrl+x` |
| `dialog.providers.save` | `ctrl+s` |
| `dialog.providers.test` | `ctrl+t` |
| `dialog.question.confirm` | `enter` |
| `dialog.question.down` | `down` |
| `dialog.question.left` | `left` |
| `dialog.question.newline` | `shift+enter`, `ctrl+j` |
| `dialog.question.next_tab` | `]`, `ctrl+right` |
| `dialog.question.no` | `n`, `N` |
| `dialog.question.note` | `ctrl+n` |
| `dialog.question.prev_tab` | `[`, `ctrl+left` |
| `dialog.question.right` | `right` |
| `dialog.question.toggle` | ` `, `space` |
| `dialog.question.up` | `up` |
| `dialog.question.yes` | `y`, `Y` |
| `dialog.rewind.back` | `esc`, `backspace` |
| `dialog.rewind.select` | `enter`, `tab`, `ctrl+y` |
| `dialog.select` | `enter`, `ctrl+y` |
| `dialog.sessions.cancel_delete` | `n`, `esc` |
| `dialog.sessions.cancel_rename` | `esc` |
| `dialog.sessions.confirm_delete` | `y`, `enter` |
| `dialog.sessions.confirm_rename` | `enter` |
| `dialog.sessions.delete` | `ctrl+x` |
| `dialog.sessions.keep_title` | `ctrl+k` |
| `dialog.sessions.rename` | `ctrl+r` |
| `dialog.sessions.select` | `enter`, `tab`, `ctrl+y` |
| `dismiss_error` | `ctrl+x` |
| `editor.commands` | `/`, `:` |
| `editor.complete_command` | `tab` |
| `editor.copy_selection` | `ctrl+shift+c` |
| `editor.cut_selection` | `ctrl+shift+x` |
| `editor.delete_word_backward` | `ctrl+backspace`, `ctrl+w` |
| `editor.escape` | `esc` |
| `editor.history_next` | `down` |
| `editor.history_prev` | `up` |
| `editor.history_search` | `ctrl+r` |
| `editor.images` | `ctrl+shift+i` |
| `editor.line_start` | `home`, `ctrl+a` |
| `editor.mention_file` | `@` |
| `editor.newline` | `shift+enter`, `ctrl+j` |
| `editor.open_editor` | `ctrl+o` |
| `editor.paste` | `ctrl+v`, `ctrl+shift+v` |
| `editor.select_all` | `ctrl+shift+a` |
| `editor.select_line_down` | `shift+down` |
| `editor.select_line_up` | `shift+up` |
| `editor.send_message` | `enter` |
| `editor.shell_mode` | `!` |
| `export_conversation` | `ctrl+shift+e` |
| `help` | `ctrl+g` |
| `models` | `ctrl+m`, `ctrl+l` |
| `parent_session` | `ctrl+up` |
| `quit` | `ctrl+c` |
| `sessions` | `ctrl+s` |
| `shift_tab` | `shift+tab` |
| `suspend` | `ctrl+z` |
| `tab` | `tab` |
| `themes` | `ctrl+shift+t` |

# Read and write mail

Open **Mail** from the launcher, or run `lys-mail-client`. It opens on **All
Inboxes**, every account's inbox in one list. **?** lists the keys.

<Shot name="mail" alt="The inbox beside a message with a picture, a table and a button" />

## Read

Pick a message and it shows beside the list, or under it in a narrow window. It is then
marked read. **F5** asks for new mail right away.

| To | Do this |
| --- | --- |
| See your folders | **F9** |
| See why an account does not work | Click the reason under its name |
| Open or fold a conversation | **Right**, **Left** |
| List messages one by one | **Ctrl+T** |
| Read what is quoted | Click the three dots under the answer |
| Page down and up | **Space**, **Shift+Space** |

When a message looks wrong, right-click it: **Original Colors** draws it on white, as it was
written, and **Fixed Width** sets a plain text message in the monospace font.

## Open and save attachments

Attachments are listed over the message. Click one to open it in its default app, or the eye
beside it to look at it here. From a terminal:

```sh
lysctl mail save 4711
```

## Search

**Ctrl+F** searches the sender, the subject and the text of every account's mail, newest
first.

| You type | It finds |
| --- | --- |
| `birch hut` | Messages with both words; the last may be half typed |
| `"birch hut"` | The words together |
| `birch -hut` | Messages without the second word |
| a mistyped word | The closest one, which a line then says |

```sh
lysctl mail search birch hut
```

`lysctl` finds words only as they are typed.

**Filter**, beside the search field, narrows the list to unread, read or flagged messages,
those with attachments, or a time. It holds for every folder and for a search.

## File

| To | Press |
| --- | --- |
| Archive | **Ctrl+E** |
| Move to the trash | **Delete** |
| Move to another folder | **Ctrl+M** |
| Mark read or unread | **Ctrl+U** |
| Flag, or remove the flag | **Ctrl+K** |
| Undo the last of these | **Ctrl+Z** |
| Delete for good, once asked | **Shift+Delete**, or **Delete** in the trash |

They act on the message or conversation picked. Pick several with **Ctrl** or **Shift** and a
click, or all with **Ctrl+A**. You can also drag messages to a folder of the same account.

::: warning
Deleting for good cannot be undone.
:::

## Link to a message

**Ctrl+Shift+L** copies a link that opens the message, also after you moved it. Or drag the
message out of the list:

| Onto | It becomes |
| --- | --- |
| A note | A link named for the subject |
| Files, or a message you write | An `.eml` file |
| Calendar | An event or a todo that opens the message |

## Write

<Shot name="mail-compose" alt="A message being written under the message shown" />

1. Press **Ctrl+N**. **Ctrl+R** replies, **Ctrl+Shift+R** replies to everyone, **Ctrl+L**
   forwards.
2. Type a few letters of a name in **To** and pick the person or the group. They come from
   [Contacts](/contacts/) and from whom you wrote to before.
3. Write, and press **Ctrl+Enter** to send.

- **From** lists every address of every account, each with its
  [signature](/accounts/file#signatures-and-other-addresses).
- **Drafts** save themselves. **Escape** closes one; pick it in the drafts folder and press
  **Enter** to go on. A draft with a broken address cannot be saved.
- **Files:** drop them, or press **Ctrl+Shift+A**. About 35 MiB in all.
- **Pictures:** drop one on the text to put it there.
- **Formatting** is in the toolbar. A message without any is sent as plain text alone.
- **A forward** carries the message as it is, with its attachments. The paperclip over it
  attaches it as an `.eml` file instead.

## Look at a message without opening Mail

**Quick Look** on a new-mail notification, or the eye beside a message in the bar's mail
menu, shows the message on its own. You can reply, forward, archive or delete it there. It
stays unread, unless you set this:

```yaml
# ~/.config/lys-shell/config.yaml
modules:
  mail:
    quick-look-marks-read: true
```

## Send a file by mail

Quick Look over a file offers **Send by Mail**, and so do the file rows of
[the launcher](/shell/guide/launcher-files#mail). From a terminal:

```sh
lysctl mail compose noor@example.org --attach report.pdf   # opens the message
lysctl mail send noor@example.org --subject "The report" \
  --text "Here it is." --attach report.pdf                 # sends it
```

## Open mail links in Mail

The Nix modules make Mail the app for `mailto:` links. Elsewhere pick it for
**Email** on the Default Apps page of Settings, or run:

```sh
xdg-mime default dev.stubbe.lys.mail.desktop x-scheme-handler/mailto
```

## Keys

### Everywhere

| Key | What it does |
| --- | --- |
| Up, Down, Page Up, Page Down, Home, End | move through the list |
| Enter | show the message picked at once; go on writing a draft |
| Right, Left | open and fold the conversation picked |
| Space, Shift+Space | page the message down and up |
| Ctrl+N | write a new message |
| Ctrl+R | reply to the sender |
| Ctrl+Shift+R | reply to everyone |
| Ctrl+L | forward |
| Ctrl+E | archive |
| Delete | move to the trash; in the trash, delete for good, once asked |
| Shift+Delete | delete for good, once asked |
| Ctrl+U | mark read, or unread when it is read |
| Ctrl+K | flag, or unflag |
| Ctrl+M | move to another folder of the account |
| Ctrl+Shift+L | copy a link to the message |
| Ctrl+Z | undo the last action |
| Ctrl+F | search |
| Ctrl+Shift+F | open the filters |
| Ctrl+T | conversations, or messages one by one |
| F5 | check for new mail |
| Ctrl+, | open your accounts in Settings |
| F6 | move between the folders and the messages |
| F9 | show or hide the sidebar |
| Ctrl+A | pick every message |
| Ctrl+Space | pick the message, or not, beside those picked |
| Escape | go back to one message picked; close the sidebar opened over the list |
| Menu, Shift+F10 | the menu of the message picked |
| ? | list the keys |

### While writing

| Key | What it does |
| --- | --- |
| Ctrl+Enter | send |
| Ctrl+S | save the draft now |
| Ctrl+Shift+A | attach files |
| Ctrl+Shift+C, Ctrl+Shift+B | add Cc, add Bcc |
| Ctrl+B, Ctrl+I, Ctrl+U | bold, italic, underline |
| Ctrl+K | link the text |
| Escape, Ctrl+W | save the draft and close |

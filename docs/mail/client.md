# Read and write mail

Open **Mail** from the launcher, or run `lys-mail-client`. It opens on **All
Inboxes**, every account's inbox in one list.

<Shot name="mail" alt="The inbox beside a message with a picture, a table and a button" />

Press **?** in the window for its list of keys.

## Read

Pick a message and it shows beside the list, or under it in a narrow window. It
is marked read. New mail appears at the top as it arrives, and **F5** asks for it
now.

- **See your folders:** **F9**, or the button before the title of the list, shows
  the sidebar: each account, its folders and how many messages are unread. Click
  the name of an account to fold its folders away.
- **Mend an account:** what is wrong with an account stands under its name. Click
  it for the reason. A folder with no messages of an account that waits for a
  sign-in has a button that opens Settings at your accounts.
- **See messages one by one:** the messages of a conversation share a row.
  **Right** opens it, **Left** folds it, and **Ctrl+T** switches between
  conversations and single messages.
- **Read what is quoted:** earlier messages are folded behind three dots under
  the answer. Click them to open.
- **Move on with the keyboard:** **Space** pages down, **Shift+Space** up, and
  the arrows pick the next message.

The window reopens as you left it.

::: details When a message looks wrong
Right-click the message:

- **Original Colors** draws it on white in every color it is written in, and
  back.
- **Fixed Width** sets a plain text message in the monospace font.

A message wider than the pane is drawn smaller, down to 70%. What still does not
fit scrolls sideways: two fingers, **Shift** and the wheel, or **Left** and
**Right** once the message has the keyboard.
[How a message is shown](/mail/service#how-a-message-is-shown) says what is
taken out of a message and how its colors are picked.
:::

## Open and save attachments

Attachments are listed over the message with their sizes. Click one to open it in
its default app, or click the eye beside it to look at it without opening an app.
Its menu copies it, so you can paste it into a folder.

From a terminal:

```sh
lysctl mail save 4711
```

## Search

**Ctrl+F** searches the sender, the subject and the text of every account's mail,
newest first. Clear the field to go back to the folder.

A message has to have every word, the last of which may be half typed.
`"words in quotes"` stand together, and `-word` leaves out the messages with it.

From four letters on, messages with the word inside a longer one come last, and a word
that no message has is taken for a mistyped one. A line under the field then says what
the search was for instead. `lysctl mail search` finds the words as they are typed.

```sh
lysctl mail search birch hut
```

## Filter the list

**Filter**, beside the search field, narrows the list: unread or read, flagged,
with attachments, and today, the last 7 days or older. They combine, and hold for
every folder and for a search. A line under the search field says what is on, with
a button that clears it. The same menu switches between conversations and single
messages.

A message you read while the list shows only unread ones stays until the list
loads again.

## File

The message under the pointer has buttons to archive it and to move it to the
trash. The button with three dots beside them, or a right click, has everything
else. Or use these keys:

| To | Press |
| --- | --- |
| Archive | **Ctrl+E** |
| Move to the trash | **Delete** |
| Move to another folder | **Ctrl+M** |
| Mark read or unread | **Ctrl+U** |
| Flag, or remove the flag | **Ctrl+K** |
| Undo the last of these | **Ctrl+Z** |
| Delete for good, once asked | **Shift+Delete**, or **Delete** in the trash |

They act on the message picked, or on every message of the conversation picked.
Deleting for good cannot be undone.

To file several at once, pick them with **Ctrl** or **Shift** and a click, with
**Shift** and the arrows, or all of them with **Ctrl+A**. A bar over the list says
how many are picked and what can be done with them. **Escape** goes back to one.

You can also drag messages to a folder of the same account in the sidebar.

## Link to a message

**Ctrl+Shift+L**, or **Copy Link** in the menu of a message, copies a link to it.
Pasted into a note it is the subject, which opens the message. The link still
leads to the message once you moved it to another folder. When the message is
deleted, Mail says that it no longer exists.

**Add to Calendar…** and **Make a Todo…** in the same menu open Calendar with an event
or a todo named for the subject, which opens the message.

Or drag the message out of the list: into a note it is that link, into Files or a
message you write it is the message as an `.eml` file, and in Calendar it begins an
event on a day, or a todo on a list, which opens the message.

## Write

<Shot name="mail-compose" alt="A message being written under the message shown" />

1. Press **Ctrl+N**, or the pencil over the list. **Ctrl+R** replies,
   **Ctrl+Shift+R** replies to everyone, **Ctrl+L** forwards.
2. Type a few letters of a name in **To** and pick the person or the group. They come from
   [Contacts](/contacts/) and from whom you wrote to before. **Cc** and **Bcc**
   at the end of the row add those fields.
3. Write, and press **Send** or **Ctrl+Enter**.

The message is written under the one you are reading. Starting another saves and
closes the one before it.

### Come back to it later

The message saves itself as a draft two seconds after your last edit, and
closing it (**Escape** or **Ctrl+W**) keeps the draft. Pick it in the drafts
folder and press **Enter** to go on. The bin in the corner deletes the message
and its draft, once asked.

::: warning
A message with an address that does not read cannot be saved. Closing one asks
whether to discard it.
:::

### Choose who it is from

**From** lists every address of every account, and its
[signature](/accounts/file#signatures-and-other-addresses) goes under the text. A
reply starts from the address the message was sent to, a new message from your
first one.

### Attach files

Press the paperclip or **Ctrl+Shift+A**, or drop files on the message. The x
beside a file takes it off. Attachments may come to about 35 MiB; what goes past
that is not added, and the window says so.

### Put a picture in the text

Press the picture button of the toolbar, or drop a picture on the text. Click it
and press **Delete** to take it out. With it selected, the toolbar's paperclip
attaches it as a file instead; an attached picture has a button that puts it in
the text.

### Format the text

The toolbar has bold, italic, underline, link, heading, lists and quote.
**Ctrl+K** links the text selected. Press **Enter** twice to end a list or to
answer in the middle of a quote. **Ctrl+Z** undoes, **Ctrl+Shift+Z** or
**Ctrl+Y** redoes.

A message with formatting is sent with a plain text version beside it; one
without is plain text alone.

::: details What a reply and a forward carry
A reply goes to the message's Reply-To, else its sender, or to the people it went
to when you sent it yourself. Reply All adds everyone in its To and Cc but you.
It quotes the message with its headings, lists, links and formatting, and the
pictures it carries, not those it would fetch from the internet.

A forward carries the message as its sender laid it out, with its attachments,
but without scripts and tracking pictures. It shows below your text and cannot be
edited there. The paperclip over it attaches it as a file (`.eml`) instead, and
the x takes it out, which **Undo** takes back.
:::

## Look at a message without opening Mail

**Quick Look** on a new-mail notification, or the eye beside a message in the
bar's mail menu, shows the message on its own. **Space** on the notification does
the same. The arrows step to the next message.

From there you can reply, forward, archive, move to the trash, mark it read or
open it in Mail. Attachments are listed: pick one to look at it, press the arrow
to open it, or the download button to save it.

The message stays unread, unless you set this:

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

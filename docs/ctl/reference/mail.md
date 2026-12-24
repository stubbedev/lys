---
title: mail
outline: 2
---

<div v-pre>

# lysctl mail

The mail of the accounts: reading, filing and sending it.

## accounts

List the accounts and how they are connected. It changes nothing.

```sh
lysctl mail accounts [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].name` | string |
| `[].address` | string |
| `[].state` | string |
| `[].error` | string |

## folders

List the folders and how many unread messages each holds. It changes nothing.

```sh
lysctl mail folders [ACCOUNT] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ACCOUNT` | The name, the address or the id of an account, every account unless given |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].account` | string |
| `[].name` | string |
| `[].role` | string |
| `[].delim` | string |
| `[].unread` | integer |

## identities

List the addresses that mail is sent from. It changes nothing.

```sh
lysctl mail identities [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].account` | string |
| `[].name` | string |
| `[].address` | string |
| `[].signature` | string |

## sync

Look for new mail now. It changes what can be changed back.

```sh
lysctl mail sync [ACCOUNT] [OPTION]...
```

It returns once the accounts have begun to look, not once the mail is there.

| Argument | Meaning |
| --- | --- |
| `ACCOUNT` | The name, the address or the id of an account, every account unless given |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `accounts` | array of strings |

## sign-in

Begin to sign in to an account in a browser. It changes what can be changed back.

```sh
lysctl mail sign-in ACCOUNT [OPTION]...
```

It prints the address of the page to sign in on. The account connects once that is done there; accounts shows its state.

| Argument | Meaning |
| --- | --- |
| `ACCOUNT` | The name, the address or the id of an account |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `account` | string |
| `address` | string |

## watch

Print each message that arrives. It changes nothing.

```sh
lysctl mail watch [OPTION]...
```

```sh
# print one JSON object on a line for each
lysctl mail watch --json
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `id` | integer |
| `thread` | integer |
| `account` | string |
| `date` | string |
| `from` | object |
| `from.name` | string |
| `from.addr` | string |
| `subject` | string |
| `snippet` | string |
| `unread` | boolean |
| `flagged` | boolean |
| `attachments` | boolean |
| `folder` | string |

## watch-unread

Print how many unread messages a folder holds, whenever that changes. It changes nothing.

```sh
lysctl mail watch-unread [OPTION]...
```

folders prints how many each holds now.

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `account` | string |
| `folder` | string |
| `unread` | integer |

## list

List the newest messages of the inboxes, or of a folder. It changes nothing.

```sh
lysctl mail list [FOLDER] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `FOLDER` | The name of a folder, or its role such as archive or sent |

| Option | Meaning |
| --- | --- |
| `-a, --account STRING` | The name, the address or the id of an account |
| `--attachments` | Only messages with attachments |
| `--before INTEGER` | Only messages older than this one, to go on where a list ended |
| `-f, --flagged` | Only flagged messages |
| `-n, --limit INTEGER` | How many messages to list, at most 500 (20 when left out) |
| `-u, --unread` | Only unread messages |

```sh
# list the unread messages of every inbox
lysctl mail list --unread
# list the newest 50 messages of one account's archive
lysctl mail list archive --account work -n 50
# list the messages after the one that a list ended with
lysctl mail list --before 4711
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | integer |
| `[].thread` | integer |
| `[].account` | string |
| `[].date` | string |
| `[].from` | object |
| `[].from.name` | string |
| `[].from.addr` | string |
| `[].subject` | string |
| `[].snippet` | string |
| `[].unread` | boolean |
| `[].flagged` | boolean |
| `[].attachments` | boolean |

## search

List the messages that hold some words, newest first. It changes nothing.

```sh
lysctl mail search WORDS... [OPTION]...
```

Every word must be in the message, in whole.

| Argument | Meaning |
| --- | --- |
| `WORDS` | What to look for |

| Option | Meaning |
| --- | --- |
| `--attachments` | Only messages with attachments |
| `--before INTEGER` | Only messages older than this one, to go on where a list ended |
| `-f, --flagged` | Only flagged messages |
| `-n, --limit INTEGER` | How many messages to list, at most 500 (20 when left out) |
| `-u, --unread` | Only unread messages |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | integer |
| `[].thread` | integer |
| `[].account` | string |
| `[].date` | string |
| `[].from` | object |
| `[].from.name` | string |
| `[].from.addr` | string |
| `[].subject` | string |
| `[].snippet` | string |
| `[].unread` | boolean |
| `[].flagged` | boolean |
| `[].attachments` | boolean |

## thread

List the messages of the conversation a message is in. It changes nothing.

```sh
lysctl mail thread MESSAGE [OPTION]...
```

The first 100 are listed.

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | integer |
| `[].thread` | integer |
| `[].account` | string |
| `[].date` | string |
| `[].from` | object |
| `[].from.name` | string |
| `[].from.addr` | string |
| `[].subject` | string |
| `[].snippet` | string |
| `[].unread` | boolean |
| `[].flagged` | boolean |
| `[].attachments` | boolean |

## show

Print a message. It changes nothing.

```sh
lysctl mail show MESSAGE [OPTION]...
```

It is printed as text, also when it was sent as a web page. An unread message stays unread.

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | integer |
| `thread` | integer |
| `account` | string |
| `folder` | string |
| `date` | string |
| `from` | object |
| `from.name` | string |
| `from.addr` | string |
| `to` | array of objects |
| `to[].name` | string |
| `to[].addr` | string |
| `cc` | array of objects |
| `cc[].name` | string |
| `cc[].addr` | string |
| `reply_to` | array of objects |
| `reply_to[].name` | string |
| `reply_to[].addr` | string |
| `subject` | string |
| `message_id` | string |
| `in_reply_to` | string |
| `size` | integer |
| `unread` | boolean |
| `flagged` | boolean |
| `text` | string |
| `html` | string, left out when empty |
| `attachments` | array of objects |
| `attachments[].part` | string |
| `attachments[].type` | string |
| `attachments[].name` | string |
| `attachments[].size` | integer |
| `attachments[].content_id` | string |

## envelope

Print who sent a message, to whom, when and about what. It changes nothing.

```sh
lysctl mail envelope MESSAGE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | integer |
| `thread` | integer |
| `account` | string |
| `folder` | string |
| `date` | string |
| `from` | object |
| `from.name` | string |
| `from.addr` | string |
| `to` | array of objects |
| `to[].name` | string |
| `to[].addr` | string |
| `cc` | array of objects |
| `cc[].name` | string |
| `cc[].addr` | string |
| `reply_to` | array of objects |
| `reply_to[].name` | string |
| `reply_to[].addr` | string |
| `subject` | string |
| `message_id` | string |
| `in_reply_to` | string |
| `size` | integer |
| `unread` | boolean |
| `flagged` | boolean |

## display

Print a message as the mail client shows it, headers and all. It changes nothing.

```sh
lysctl mail display MESSAGE [OPTION]...
```

Scripts are taken out of it. The pictures it shows from the web are left out unless they are asked for, which tells the sender that the message was read.

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |

| Option | Meaning |
| --- | --- |
| `--remote` | Fetch the pictures it shows from the web |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `text` | string, left out when empty |
| `data` | string, left out when empty |
| `remote` | array of strings |

## raw

Print a message as it was sent, headers and all. It changes nothing.

```sh
lysctl mail raw MESSAGE [OPTION]...
```

It is printed byte for byte. In JSON it is text, or base64 data when it is no UTF-8 text.

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |

```sh
# keep a message as a file
lysctl mail raw 4711 > message.eml
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `text` | string, left out when empty |
| `data` | string, left out when empty |

## attachment

Print what an attachment holds. It changes nothing.

```sh
lysctl mail attachment MESSAGE PART [OPTION]...
```

It is printed byte for byte. In JSON it is text, or base64 data when it is no UTF-8 text.

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |
| `PART` | The part of an attachment, as show prints it |

```sh
# keep an attachment as a file
lysctl mail attachment 4711 2 > report.pdf
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `text` | string, left out when empty |
| `data` | string, left out when empty |

## save

Save the attachments of a message as files. It changes what can be changed back.

```sh
lysctl mail save MESSAGE [PART...] [OPTION]...
```

A file that is there already is kept, and the attachment gets a number after its name.

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |
| `PART` | The part of an attachment, as show prints it; every attachment unless given |

| Option | Meaning |
| --- | --- |
| `--into STRING` | The folder to save to, the current one unless given |

```sh
# save every attachment there
lysctl mail save 4711 --into ~/Documents
# save one attachment here
lysctl mail save 4711 2
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].path` | string |
| `[].part` | string |
| `[].type` | string |
| `[].size` | integer |

## mark

Mark messages read, unread, flagged or unflagged. It changes what can be changed back.

```sh
lysctl mail mark MARK MESSAGE... [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `MARK` | What to mark them (read, unread, flagged, unflagged) |
| `MESSAGE` | The numbers of the messages, as list and search show them |

```sh
# mark two messages read
lysctl mail mark read 4711 4712
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `messages` | array of integers |
| `mark` | string (read, unread, flagged, unflagged) |

## archive

Move messages to the archive. It changes what can be changed back.

```sh
lysctl mail archive MESSAGE... [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The numbers of the messages, as list and search show them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `folder` | string |
| `messages` | array of objects |
| `messages[].id` | integer |
| `messages[].from` | string |

## trash

Move messages to the trash. It changes what can be changed back.

```sh
lysctl mail trash MESSAGE... [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The numbers of the messages, as list and search show them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `folder` | string |
| `messages` | array of objects |
| `messages[].id` | integer |
| `messages[].from` | string |

## junk

Move messages to the junk folder. It changes what can be changed back.

```sh
lysctl mail junk MESSAGE... [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The numbers of the messages, as list and search show them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `folder` | string |
| `messages` | array of objects |
| `messages[].id` | integer |
| `messages[].from` | string |

## move

Move messages to a folder of their account. It changes what can be changed back.

```sh
lysctl mail move FOLDER MESSAGE... [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `FOLDER` | The name of the folder, as folders shows it |
| `MESSAGE` | The numbers of the messages, as list and search show them |

```sh
# take a message back to the inbox
lysctl mail move INBOX 4711
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `folder` | string |
| `messages` | array of objects |
| `messages[].id` | integer |
| `messages[].from` | string |

## delete

Delete messages for good, past the trash. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl mail delete MESSAGE... [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The numbers of the messages, as list and search show them |

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `messages` | array of integers |

## send

Send a message. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl mail send TO... [OPTION]...
```

It is sent as it is, without a window to look it over in; compose opens one.

| Argument | Meaning |
| --- | --- |
| `TO` | An address, bare or as in "Ann \<ann@example.org>" |

| Option | Meaning |
| --- | --- |
| `--attach STRING` | A file to attach, as often as needed |
| `--bcc STRING` | An address to send a copy to that the others do not see, as often as needed |
| `--cc STRING` | An address to send a copy to, as often as needed |
| `--from STRING` | The address to send from, the first of identities unless given |
| `--html STRING` | The same as a web page, for those who read mail as one; it needs the plain text too (- reads standard input) |
| `--replaces INTEGER` | The draft this one takes the place of, which is deleted with its attachments |
| `--reply INTEGER` | The message this one answers, whose conversation it joins |
| `-s, --subject STRING` | The subject |
| `-t, --text STRING` | What to write (- reads standard input) |
| `-y, --yes` | Do it without asking |

```sh
# send a file
lysctl mail send ann@example.org --subject "The report" --text "Here it is." --attach report.pdf
# send what a file holds
lysctl mail send ann@example.org --subject "The log" --text - < log.txt
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `from` | string |
| `to` | array of objects |
| `to[].name` | string |
| `to[].addr` | string |
| `subject` | string |
| `problems` | array of strings |

## send-reply

Send a reply to a message. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl mail send-reply MESSAGE [OPTION]...
```

The message is quoted below the text. The reply is sent as it is, without a window to look it over in; reply opens one.

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |

| Option | Meaning |
| --- | --- |
| `-a, --all` | Reply to everybody the message went to |
| `--attach STRING` | A file to attach, as often as needed |
| `--from STRING` | The address to send from, the one the message came to unless given |
| `--html STRING` | The same as a web page, for those who read mail as one; it needs the plain text too (- reads standard input) |
| `-t, --text STRING` | What to write (- reads standard input) |
| `-y, --yes` | Do it without asking |

```sh
# answer everybody the message went to
lysctl mail send-reply 4711 --all --text "I will be there."
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `from` | string |
| `to` | array of objects |
| `to[].name` | string |
| `to[].addr` | string |
| `subject` | string |
| `problems` | array of strings |

## send-forward

Forward a message with its attachments. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl mail send-forward MESSAGE TO... [OPTION]...
```

The message stands below the text. It is sent as it is, without a window to look it over in; forward opens one.

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |
| `TO` | An address, bare or as in "Ann \<ann@example.org>" |

| Option | Meaning |
| --- | --- |
| `--attach STRING` | A file to attach, as often as needed |
| `--from STRING` | The address to send from, the one the message came to unless given |
| `--html STRING` | The same as a web page, for those who read mail as one; it needs the plain text too (- reads standard input) |
| `-t, --text STRING` | What to write (- reads standard input) |
| `-y, --yes` | Do it without asking |

```sh
# pass a message on
lysctl mail send-forward 4711 ann@example.org --text "For you."
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `from` | string |
| `to` | array of objects |
| `to[].name` | string |
| `to[].addr` | string |
| `subject` | string |
| `problems` | array of strings |

## drafts

List the drafts, newest first. It changes nothing.

```sh
lysctl mail drafts [ACCOUNT] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ACCOUNT` | The name, the address or the id of an account, every account unless given |

| Option | Meaning |
| --- | --- |
| `--before INTEGER` | Only messages older than this one, to go on where a list ended |
| `-n, --limit INTEGER` | How many messages to list, at most 500 (20 when left out) |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | integer |
| `[].thread` | integer |
| `[].account` | string |
| `[].date` | string |
| `[].from` | object |
| `[].from.name` | string |
| `[].from.addr` | string |
| `[].subject` | string |
| `[].snippet` | string |
| `[].unread` | boolean |
| `[].flagged` | boolean |
| `[].attachments` | boolean |

## draft

Print a draft. It changes nothing.

```sh
lysctl mail draft MESSAGE [OPTION]...
```

open opens it in the mail client, to go on with it.

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a draft, as drafts shows it |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | integer |
| `account` | string |
| `from` | string |
| `to` | array of objects |
| `to[].name` | string |
| `to[].addr` | string |
| `cc` | array of objects |
| `cc[].name` | string |
| `cc[].addr` | string |
| `bcc` | array of objects |
| `bcc[].name` | string |
| `bcc[].addr` | string |
| `subject` | string |
| `text` | string |
| `html` | string, left out when empty |
| `attachments` | array of objects |
| `attachments[].part` | string |
| `attachments[].type` | string |
| `attachments[].name` | string |
| `attachments[].size` | integer |
| `attachments[].content_id` | string |

## save-draft

Keep a message as a draft, without sending it. It changes what can be changed back.

```sh
lysctl mail save-draft [TO...] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `TO` | An address, bare or as in "Ann \<ann@example.org>" |

| Option | Meaning |
| --- | --- |
| `--attach STRING` | A file to attach, as often as needed |
| `--bcc STRING` | An address to send a copy to that the others do not see, as often as needed |
| `--cc STRING` | An address to send a copy to, as often as needed |
| `--from STRING` | The address to send from, the first of identities unless given |
| `--html STRING` | The same as a web page, for those who read mail as one; it needs the plain text too (- reads standard input) |
| `--replaces INTEGER` | The draft this one takes the place of, which is deleted with its attachments |
| `--reply INTEGER` | The message this one answers, whose conversation it joins |
| `-s, --subject STRING` | The subject |
| `-t, --text STRING` | What to write (- reads standard input) |

```sh
# begin a message to go on with later
lysctl mail save-draft ann@example.org --subject "The report" --text "Nearly done."
# write a draft anew
lysctl mail save-draft ann@example.org --text "Done." --replaces 4711
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | integer |
| `problems` | array of strings |

## compose

Open a new message in the mail client. It changes what can be changed back.

```sh
lysctl mail compose [TO...] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `TO` | An address, bare or as in "Ann \<ann@example.org>" |

| Option | Meaning |
| --- | --- |
| `--attach STRING` | A file to attach, as often as needed |
| `-t, --text STRING` | What to begin the message with (- reads standard input) |

```sh
# begin a message with a file
lysctl mail compose ann@example.org --attach report.pdf
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `to` | array of objects |
| `to[].name` | string |
| `to[].addr` | string |

## open

Open a message in the mail client. It changes what can be changed back.

```sh
lysctl mail open MESSAGE [OPTION]...
```

A draft opens to be written on.

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `message` | integer |

## reply

Begin a reply in the mail client. It changes what can be changed back.

```sh
lysctl mail reply MESSAGE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |

| Option | Meaning |
| --- | --- |
| `-a, --all` | Reply to everybody the message went to |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `message` | integer |

## forward

Begin to forward a message in the mail client. It changes what can be changed back.

```sh
lysctl mail forward MESSAGE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `MESSAGE` | The number of a message, as list and search show it |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `message` | integer |

</div>

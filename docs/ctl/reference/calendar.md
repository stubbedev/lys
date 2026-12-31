---
title: calendar
outline: 2
---

<div v-pre>

# lysctl calendar

The events of the calendars, and their calls.

## list

List the calendars. It changes nothing.

```sh
lysctl calendar list [OPTION]...
```

A calendar is kept by lys-calendar alone, in a folder of .ics files, at an address on the web or on the server of an account.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].name` | string |
| `[].color` | string |
| `[].kind` | string |
| `[].account` | string, left out when empty |
| `[].folder` | string, left out when empty |
| `[].url` | string, left out when empty |
| `[].events` | boolean |
| `[].todos` | boolean |
| `[].read_only` | boolean |
| `[].state` | string |
| `[].error` | string, left out when empty |
| `[].waiting` | integer |

## add

Add a calendar. It changes what can be changed back.

```sh
lysctl calendar add NAME [OPTION]...
```

Without a folder, an address or an account, the calendar is kept on this computer alone.

| Argument | Meaning |
| --- | --- |
| `NAME` | What to call the calendar |

| Option | Meaning |
| --- | --- |
| `--account STRING` | The account to make the calendar on, by its id |
| `--folder STRING` | The folder of .ics files to show |
| `--url STRING` | The address on the web to read the calendar from |

```sh
# show a folder of .ics files, and write to it
lysctl calendar add Work --folder ~/calendars/work
# show a calendar on the web
lysctl calendar add Holidays --url https://example.org/holidays.ics
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `name` | string |
| `color` | string |
| `kind` | string |
| `account` | string, left out when empty |
| `folder` | string, left out when empty |
| `url` | string, left out when empty |
| `events` | boolean |
| `todos` | boolean |
| `read_only` | boolean |
| `state` | string |
| `error` | string, left out when empty |
| `waiting` | integer |
| `undo` | string |

## remove

Remove a calendar. The command it prints takes it back. It may ask first, and `--yes` answers yes.

```sh
lysctl calendar remove CALENDAR [OPTION]...
```

A calendar kept on this computer is deleted with its events, and one of an account is deleted on its server too. A folder and an address stay as they are.

| Argument | Meaning |
| --- | --- |
| `CALENDAR` | The name or the id of a calendar |

| Option | Meaning |
| --- | --- |
| `--originals` | Delete the originals too of todos that were assigned to you in a document or a chat, which no undo brings back |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `undo` | string |

## sync

Sync the calendars now. It changes what can be changed back.

```sh
lysctl calendar sync [OPTION]...
```

With `--json` it prints an empty object.

## events

List the events of the next week, or of other days. It changes nothing.

```sh
lysctl calendar events [OPTION]...
```

A time is a day such as 2026-03-04, today, tomorrow or yesterday, or a minute such as 2026-03-04T15:30. Each occurrence of an event that repeats is listed.

| Option | Meaning |
| --- | --- |
| `--calendar STRING` | The name of the only calendar to list |
| `--from STRING` | When to start, now unless given |
| `--until STRING` | When to stop, after the whole day if it is one; a week from the start unless given |

```sh
# list the events of today
lysctl calendar events --from today --until today
# list a month of one calendar
lysctl calendar events --from 2026-03-01 --until 2026-03-31 --calendar work
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].uid` | string |
| `[].summary` | string |
| `[].start` | string |
| `[].end` | string |
| `[].all_day` | boolean |
| `[].location` | string, left out when empty |
| `[].description` | string, left out when empty |
| `[].url` | string, left out when empty |
| `[].call` | string, left out when empty |
| `[].attendees` | array of objects, left out when empty |
| `[].attendees[].name` | string, left out when empty |
| `[].attendees[].address` | string |
| `[].calendar` | string |
| `[].color` | string, left out when empty |
| `[].answer` | string, left out when empty |

## search

Find events by the words in them. It changes nothing.

```sh
lysctl calendar search WORDS... [OPTION]...
```

Words are found by how they begin. Of an event that repeats, its next time is shown.

| Argument | Meaning |
| --- | --- |
| `WORDS` | The words to look for |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].uid` | string |
| `[].summary` | string |
| `[].start` | string |
| `[].end` | string |
| `[].all_day` | boolean |
| `[].location` | string, left out when empty |
| `[].description` | string, left out when empty |
| `[].url` | string, left out when empty |
| `[].call` | string, left out when empty |
| `[].attendees` | array of objects, left out when empty |
| `[].attendees[].name` | string, left out when empty |
| `[].attendees[].address` | string |
| `[].calendar` | string |
| `[].color` | string, left out when empty |
| `[].answer` | string, left out when empty |

## show

Show an event of the next 31 days in full. It changes nothing.

```sh
lysctl calendar show EVENT [OPTION]...
```

Of an event that repeats it shows the first that is not over.

| Argument | Meaning |
| --- | --- |
| `EVENT` | The name or the uid of an event |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `uid` | string |
| `summary` | string |
| `start` | string |
| `end` | string |
| `all_day` | boolean |
| `location` | string, left out when empty |
| `description` | string, left out when empty |
| `url` | string, left out when empty |
| `call` | string, left out when empty |
| `attendees` | array of objects, left out when empty |
| `attendees[].name` | string, left out when empty |
| `attendees[].address` | string |
| `calendar` | string |
| `color` | string, left out when empty |
| `answer` | string, left out when empty |

## next

Print the event that starts next. It changes nothing.

```sh
lysctl calendar next [OPTION]...
```

Events that last whole days are left out.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `event` | object or null |
| `event.uid` | string |
| `event.summary` | string |
| `event.start` | string |
| `event.end` | string |
| `event.all_day` | boolean |
| `event.location` | string, left out when empty |
| `event.description` | string, left out when empty |
| `event.url` | string, left out when empty |
| `event.call` | string, left out when empty |
| `event.attendees` | array of objects, left out when empty |
| `event.attendees[].name` | string, left out when empty |
| `event.attendees[].address` | string |
| `event.calendar` | string |
| `event.color` | string, left out when empty |
| `event.answer` | string, left out when empty |

## join

Open the call of the event that is on or comes next. It changes what can be changed back.

```sh
lysctl calendar join [EVENT] [OPTION]...
```

It finds the links of Google Meet, Microsoft Teams, Zoom and Jitsi Meet in an event.

| Argument | Meaning |
| --- | --- |
| `EVENT` | The name or the uid of an event with a call |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `uid` | string |
| `summary` | string |
| `start` | string |
| `end` | string |
| `all_day` | boolean |
| `location` | string, left out when empty |
| `description` | string, left out when empty |
| `url` | string, left out when empty |
| `call` | string, left out when empty |
| `attendees` | array of objects, left out when empty |
| `attendees[].name` | string, left out when empty |
| `attendees[].address` | string |
| `calendar` | string |
| `color` | string, left out when empty |
| `answer` | string, left out when empty |

## watch

Print the event that starts next, now and when it is another. It changes nothing.

```sh
lysctl calendar watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `event` | object or null |
| `event.uid` | string |
| `event.summary` | string |
| `event.start` | string |
| `event.end` | string |
| `event.all_day` | boolean |
| `event.location` | string, left out when empty |
| `event.description` | string, left out when empty |
| `event.url` | string, left out when empty |
| `event.call` | string, left out when empty |
| `event.attendees` | array of objects, left out when empty |
| `event.attendees[].name` | string, left out when empty |
| `event.attendees[].address` | string |
| `event.calendar` | string |
| `event.color` | string, left out when empty |
| `event.answer` | string, left out when empty |

## create

Add an event from words. It changes what can be changed back.

```sh
lysctl calendar create WORDS... [OPTION]...
```

A day, a time, a place after “at” and how it repeats are understood. Nobody is invited.

| Argument | Meaning |
| --- | --- |
| `WORDS` | What, when and where |

| Option | Meaning |
| --- | --- |
| `--calendar STRING` | The calendar to add it to, the usual one unless given |

```sh
# add a lunch on Friday
lysctl calendar create lunch with Ana friday 12:30 at Noma
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `uid` | string |
| `summary` | string |
| `start` | string |
| `end` | string |
| `all_day` | boolean |
| `location` | string, left out when empty |
| `description` | string, left out when empty |
| `url` | string, left out when empty |
| `call` | string, left out when empty |
| `attendees` | array of objects, left out when empty |
| `attendees[].name` | string, left out when empty |
| `attendees[].address` | string |
| `calendar` | string |
| `color` | string, left out when empty |
| `answer` | string, left out when empty |
| `undo` | string |

## edit

Change an event of the next 31 days. What it does cannot be undone, unless it prints the command that takes it back.

```sh
lysctl calendar edit EVENT [WORDS...] [OPTION]...
```

Only what is given changes. The words are read as those of a new event: a day, a time, a place after “at” and how it repeats change those, and what is left is its new name. On another day it keeps its time, and it stays as long as it was. Of an event that repeats, its next time alone changes unless other times are given.

| Argument | Meaning |
| --- | --- |
| `EVENT` | The name or the uid of an event |
| `WORDS` | What is to be another: a new name, a day, a time, a place |

| Option | Meaning |
| --- | --- |
| `--calendar STRING` | The calendar to move it to, with all its times |
| `--clear STRING` | A part to have nothing in; can be given again (repeat, location, categories) |
| `--tell STRING` | Whom to tell of the change; not nobody where the calendar’s server tells the guests by itself (guests, nobody) (guests when left out) |
| `--times STRING` | Which times of an event that repeats: this one, this and later ones, or all (this, later, all) (this when left out) |

```sh
# move a lunch and the later ones to Friday at one
lysctl calendar edit lunch friday 13:00 --times later
# have an event be nowhere, in another calendar
lysctl calendar edit standup --clear location --calendar Work
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `uid` | string |
| `summary` | string |
| `start` | string |
| `end` | string |
| `all_day` | boolean |
| `location` | string, left out when empty |
| `description` | string, left out when empty |
| `url` | string, left out when empty |
| `call` | string, left out when empty |
| `attendees` | array of objects, left out when empty |
| `attendees[].name` | string, left out when empty |
| `attendees[].address` | string |
| `calendar` | string |
| `color` | string, left out when empty |
| `answer` | string, left out when empty |
| `undo` | string |
| `undo_then` | array of strings, left out when empty |

## answer

Answer an invitation. The command it prints takes it back.

```sh
lysctl calendar answer EVENT REPLY [OPTION]...
```

The organizer is told by mail.

| Argument | Meaning |
| --- | --- |
| `EVENT` | The name or the uid of an event |
| `REPLY` | What to answer (accept, maybe, decline) |

| Option | Meaning |
| --- | --- |
| `--comment STRING` | What to tell the organizer |
| `--times STRING` | Which times of an event that repeats: this one, this and later ones, or all (this, later, all) (all when left out) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `uid` | string |
| `summary` | string |
| `start` | string |
| `end` | string |
| `all_day` | boolean |
| `location` | string, left out when empty |
| `description` | string, left out when empty |
| `url` | string, left out when empty |
| `call` | string, left out when empty |
| `attendees` | array of objects, left out when empty |
| `attendees[].name` | string, left out when empty |
| `attendees[].address` | string |
| `calendar` | string |
| `color` | string, left out when empty |
| `answer` | string, left out when empty |
| `undo` | string |

## delete

Delete an event of the next 31 days. The command it prints takes it back. It may ask first, and `--yes` answers yes.

```sh
lysctl calendar delete EVENT [OPTION]...
```

Of an event that repeats, its next time alone is deleted unless other times are given.

| Argument | Meaning |
| --- | --- |
| `EVENT` | The name or the uid of an event |

| Option | Meaning |
| --- | --- |
| `--tell STRING` | Whom to tell that the event is called off; not nobody where the calendar’s server tells the guests by itself (guests, nobody) (guests when left out) |
| `--times STRING` | Which times of an event that repeats: this one, this and later ones, or all (this, later, all) (this when left out) |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `undo` | string |

## problems

List the changes that did not go through. It changes nothing.

```sh
lysctl calendar problems [OPTION]...
```

A server can refuse a change, and a message to guests can fail. Events and todos are both listed.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | integer |
| `[].name` | string |
| `[].kind` | string |
| `[].calendar` | string, left out when empty |
| `[].reason` | string, left out when empty |
| `[].at` | string |

## settle

Settle a change that did not go through. What it does cannot be undone, unless it prints the command that takes it back.

```sh
lysctl calendar settle PROBLEM HOW [OPTION]...
```

The event or todo is as the server has it once its change is given up, and a message is not sent.

| Argument | Meaning |
| --- | --- |
| `PROBLEM` | The name of the event or todo, or the id of the problem |
| `HOW` | What to do: send it again, or give it up (retry, give-up) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `undo` | string, left out when empty |

## undo

Take a change back. It changes what can be changed back.

```sh
lysctl calendar undo CHANGE [OPTION]...
```

A change can be taken back once, and for as long as lys-calendar runs.

| Argument | Meaning |
| --- | --- |
| `CHANGE` | What the change printed |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `undo` | string |

</div>

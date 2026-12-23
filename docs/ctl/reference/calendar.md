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

Calendars are folders of .ics files, which vdirsyncer and others fill. The clock's settings say which the desktop shows.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].color` | string, left out when empty |
| `[].folder` | string |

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
| `[].path` | string |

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
| `path` | string |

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
| `event.path` | string |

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
| `path` | string |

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
| `event.path` | string |

</div>

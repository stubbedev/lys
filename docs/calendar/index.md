# Calendar

Your events, todos and reminders in one place: a calendar on this computer,
folders of `.ics` files, calendars on the web and those of your accounts. They
work without the network, and sync once there is one.

<Shot name="calendar" alt="A week of events and todos, with the calendars and lists in the sidebar" themed />

- [See and plan your days](/calendar/window): the window, and what its keys do
- [`lysctl calendar`](/ctl/reference/calendar) and [`lysctl todo`](/ctl/reference/todo): every command

The clock's dropdown shows the days, the [launcher](/shell/guide/launcher-files#calendar)
finds the coming week, and reminders come as notifications.

## Add a calendar

One calendar, on this computer alone, is always there. Add others with a name and
where they are:

```sh
lysctl calendar add Work --folder ~/calendars/work
lysctl calendar add Holidays --url https://example.org/holidays.ics
lysctl calendar list
```

| Kind | What happens |
| --- | --- |
| Folder | The `.ics` files in it are shown and written. Edits by other programs, such as vdirsyncer or khal, show at once |
| Address on the web | It is read every hour, and cannot be changed |
| Account | Its calendars and todo lists appear by themselves, and sync every 15 minutes |

For an [account](/accounts/), turn on its calendars and todos in Settings, or:

```sh
lysctl account use home calendar on
lysctl calendar sync              # look for changes now
lysctl calendar remove Holidays   # take a calendar away
```

::: warning
Removing a calendar on this computer or of an account deletes its events. The files of a
folder stay.
:::

## What a provider keeps

What a provider has no place for stays on this computer.

| | Google Tasks | Microsoft To Do |
| --- | --- | --- |
| Title, notes, day, check | kept | kept |
| Priority | only here | high, normal or low |
| Reminder | only here | one |
| Day it is planned for, categories | only here | kept |
| Time of day, repeat, place, link | only here | only here |

- An event that repeats in a way Outlook has no pattern for stays here alone.
- A todo that a Google document or chat assigned to you is tied to its original: deleting or
  moving it deletes the original, and undo does not bring that back. The window asks first;
  `lysctl` does not move one, and deletes one only with `--originals`.

## Add an event from words

```sh
lysctl calendar create lunch with Ana friday 12:30 at Noma
lysctl calendar create standup every weekday 9:00 --calendar Work
```

A day, a time, a place and how it repeats are understood in English, German,
Spanish, French, Italian, Dutch and Portuguese, in the language of your desktop.

```sh
lysctl calendar events --from today --until today
lysctl calendar search dentist
lysctl calendar delete standup --times all
```

## Change an event

```sh
lysctl calendar edit lunch friday 13:00
lysctl calendar edit standup 9:30 --times later
lysctl calendar edit dentist at Main Street --calendar Home
lysctl calendar edit standup --clear repeat --times all
```

Only what you give changes: an event that goes to another day keeps its hour and its length.

| Option | What it is |
| --- | --- |
| `--times` | `this` one, this and `later` ones, or `all` of an event that repeats |
| `--tell` | `guests` or `nobody` |
| `--clear` | `repeat`, `location` or `categories`; of a todo also `due` and `priority` |

## Take a change back

`lysctl calendar` and `lysctl todo` print the command that takes a change back:

```sh
lysctl calendar delete dentist
Dentist  Removed  to undo:  lysctl calendar undo 8217
```

It works once, until lys-calendar stops or the event or todo is changed again.

## Todos

```sh
lysctl todo create buy milk monday
lysctl todo list
lysctl todo edit "buy milk" tuesday !!
lysctl todo edit "buy milk" --clear due --list Shopping
lysctl todo done "buy milk"
```

`!low`, `!medium` and `!high`, or `!`, `!!` and `!!!`, say how urgent one is. A todo
that repeats goes on to its next time when it is done. `remind 17:00 call` in the
launcher adds a todo with an alarm.

## Reminders

| Button | Does |
| --- | --- |
| **Join** | Opens the call of an event |
| **Snooze** | Asks again when the event starts, after five minutes to an hour, or tomorrow morning for a todo |
| **Done** | Checks a todo off |
| **Dismiss** | Puts the reminder of an event away |

A reminder that came due while the machine slept or was off is shown when it is back.

New events and todos have no reminder until you choose one:

```yaml
# ~/.config/lys-shell/config.yaml
calendar:
  event-reminder: 10-minutes
  todo-reminder: at-start
```

The [Calendar page of Settings](/settings/guide/pages) sets the same, and a sound for them.
[`calendar`](/shell/config/calendar) has the other keys, such as work hours.

## Changes that did not go through

When a server refuses a change, the event or todo is marked and a line below the calendar
says so. **Show** lists them.

```sh
lysctl calendar problems
lysctl calendar settle "Weekly review" retry     # or give-up, to take what the server has
```

When an entry was changed both here and elsewhere, the changes are merged. Where both changed
the same thing, both are kept, as two entries.

## Invitations

A new invitation comes as a notification with **Accept**, **Maybe** and **Decline**.

```sh
lysctl calendar answer planning accept
lysctl calendar answer planning maybe --comment "I may be ten minutes late"
```

The answer goes to the organizer through [Mail](/mail/). When you change or delete an event
with guests, they are told too, unless you say otherwise:

```sh
lysctl calendar delete planning --tell nobody
```

Google, Microsoft and many CalDAV servers write to the guests themselves, and refuse
`--tell nobody`.

## What is stored

Everything is in `~/.local/share/lys-calendar/calendar.db`, so it works without the network.
Passwords of accounts are in your [keyring](/accounts/#passwords).

## Running it

lys-calendar comes with the shell and with [the whole desktop](/install/), and starts by
itself. On its own:

::: code-group

```nix [NixOS]
{
  imports = [inputs.lys.nixosModules.lys-calendar];
  services.lys-calendar.enable = true;
}
```

```nix [home-manager]
{
  imports = [inputs.lys.homeModules.lys-calendar];
  services.lys-calendar.enable = true;
}
```

:::

`journalctl --user -u lys-calendar` shows its log.

# Calendar

Your events, todos and reminders in one place: a calendar on this computer,
folders of `.ics` files, calendars on the web and those of your accounts. They
work without the network, and sync once there is one.

<Shot name="calendar" alt="A week of events and todos, with the calendars and lists in the sidebar" themed />

- [See and plan your days](/calendar/window): the window, and what its keys do
- [How it works](/calendar/how-it-works): the store, the sync and the D-Bus API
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
| Address on the web | It is read now and then, and cannot be changed |
| Account | Its calendars and todo lists appear by themselves once the [account](/accounts/) is used for them |

```sh
lysctl account add sam@example.org --service calendar --service todos --password -
lysctl account use home calendar on
```

Google keeps only the title, the notes, the day and the check of a todo. The time
of day, reminders, the priority, how it repeats and the rest stay on this
computer, also when you change the todo in Google's own apps, and a notification
says so the first time a list is given one of them.

Microsoft To Do keeps more: also the day a todo is planned for, one reminder, the
categories, and a priority that is high, normal or low. The time of day, how it
repeats, the place and the link stay on this computer. A task that you had repeat
in To Do is one todo here at a time.

A Microsoft 365 calendar keeps the color it was given there for as long as you
choose none here. An event that
repeats in a way Outlook has no pattern for, such as on two days of the month,
stays here alone.

`lysctl calendar remove Holidays` takes one away. The files of a folder stay; a
calendar on this computer or of an account is deleted with its events.

A todo that a Google document or chat assigned to you is tied to the original
there: deleting it, moving it to another list or removing its list deletes the
original too, and undo does not bring that back. The Calendar window asks first,
and `lysctl todo delete` and `lysctl calendar remove` refuse without
`--originals`.

## Add an event from words

```sh
lysctl calendar new lunch with Ana friday 12:30 at Noma
lysctl calendar new standup every weekday 9:00 --calendar Work
```

A day, a time, a place and how it repeats are understood in English, German,
Spanish, French, Italian, Dutch and Portuguese, in the language of your desktop.

```sh
lysctl calendar events --from today --until today
lysctl calendar search dentist
lysctl calendar delete standup --times all
```

## Take a change back

What `lysctl calendar` and `lysctl todo` change, they say how to take back:

```sh
lysctl calendar delete dentist
Dentist  Removed  to undo:  lysctl calendar undo 8217
```

It works once, until lys-calendar stops or the event or todo is changed again.

## Todos

```sh
lysctl todo add buy milk monday
lysctl todo list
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

A reminder that came due while the machine slept or was off is shown when it is
back, together with the others in one notification. Click a reminder to open what it is
about.

New events and todos have no reminder until you choose one for them, on the
[Calendar page of Settings](/settings/guide/pages) or in the
[`calendar` section](/shell/config/calendar) of the config. It holds for what you
add in the window, from the bar, out of a note and with `lysctl`; each can have its
own. A reminder that you ask for at a time, in the launcher or in a note, comes at
that time.

Reminders sound as other notifications do, which by default is not at all. Choose a
sound of their own on the [Calendar page of Settings](/settings/guide/pages): it
plays unless Do Not Disturb is on or the sounds of notifications are off.

## Changes that did not go through

A server can refuse a change. The event or todo is then marked, and a line below the
calendar says how many need a look. **Show** lists them with what the server said:
try one again, or undo your change to have what the server has. The same line says
when a message to guests could not be sent, and when something was changed both here
and elsewhere.

```sh
lysctl calendar problems
lysctl calendar settle "Weekly review" retry
```

## Invitations

A new invitation comes as a notification with **Accept**, **Maybe** and
**Decline**, and once more when its organizer moves the event. It goes away when you
answer somewhere else. More than three at once come as one, which opens Calendar.

```sh
lysctl calendar answer planning accept
lysctl calendar answer planning maybe --comment "I may be ten minutes late"
```

The answer goes to the organizer through [Mail](/mail/), and waits until it can be
sent. When you change or delete an event with guests, they are told too;
`--tell nobody` deletes one without a word.

Google, Microsoft and many CalDAV servers write to the guests of an event
themselves, whatever they are asked. There the window says so where it otherwise
asks whether to tell them, and `--tell nobody` is refused. Some CalDAV servers can
be kept from it, until the guests were told of the event once.

## Coming from the shell's calendars

Folders under `modules.clock.calendars` and the reminders of the launcher are
taken over the first time Calendar starts. Then delete that key: the shell says so
until you do.

## Running it

lys-calendar comes with the shell and with [the whole desktop](/install/). The
session bus starts it when something first asks for an event, which the shell does
as it starts; there is nothing to enable. On its own:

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

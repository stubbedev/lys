# How it works

`lys-calendar` owns the events, todos and reminders of a session. The shell,
`lysctl`, the MCP server and Mail ask it over D-Bus, through the
`calendar/calendarapi` package, and read no calendar file themselves.

The package installs:

| File | What it does |
| --- | --- |
| `lys-calendar` | The service |
| `lys-calendar.service` | The systemd user unit D-Bus activation starts it in |
| `dev.stubbe.lys.Calendar1.service` | D-Bus activation file that starts it on first use |

## The store

Everything is in `$XDG_DATA_HOME/lys-calendar/calendar.db`, an SQLite database;
`--store` names another. Each entry is kept as the iCalendar text its calendar
has, so what lys does not understand stays in it. Beside it is an index of the
times each event spans, so that a month is read without going through the series
of years.

## Sync

A change is stored and shown at once, and sent when its calendar can be reached.
When the other side changed the same entry meanwhile, the two are merged property
by property. Where both changed the same one, both are kept, as two entries.

| Kind | When it is looked at |
| --- | --- |
| Folder | when a file in it changes |
| Address on the web | every hour |
| Birthdays of the [contacts](/contacts/) | when a contact changes |
| Calendars of an account | every 15 minutes; its list of calendars every 6 hours |

The calendars of an account are read over CalDAV. That of Google has no todos,
which come from the Google Tasks API instead. The two are looked at apart, so
that one that fails leaves the other alone. Google Tasks tells what changed by its
time; the whole list is read once a day. A todo that repeats is one task there,
its next time.

The calendars and To Do lists of a Microsoft 365 account come from Microsoft Graph.
Of the default calendar it tells what changed from 30 days back to 180 days ahead;
the rest of it is read once a day, and other calendars are read whole each time.

A calendar that cannot be reached is tried again after 10 seconds, then less and
less often, at most an hour apart. `lysctl calendar sync` looks at all of them
now. The passwords and tokens of an account come from
[lys-accounts](/accounts/how-it-works#who-may-ask).

## Reminders

One timer is set, for the next reminder, on the clock of the machine: it goes off
on time after a suspend, and is set anew when the clock or the time zone changes.
Between two reminders and two syncs the service does not wake up.

A reminder more than two minutes late is told as late, together with the others.
One that nobody put away is told again when the service starts.

## Invitations

An invitation is answered, and guests are told of a change, by mail that
`lys-mail` sends (iTIP, RFC 5546). It goes out ten seconds after the change, so
that an undo takes it back, and waits while there is no network.

A calendar says in `Teller` who tells its guests. `asked` is the service, as above.
`by-server` is a server that tells them of every change, Google's and Microsoft's
among them. `by-server-unless-kept` is a CalDAV server that schedules by RFC 6638
and says `calendar-auto-schedule` in its `DAV` header: an event nobody is to be told
of has `SCHEDULE-AGENT=CLIENT`. Taking the guests from the server later would call
the event off to them, so once they were told, nobody is refused with
`dev.stubbe.lys.Calendar1.Error.Told`. `Details` says in `Told` whether that is so.
An event that is imported or moved to such a server is kept from its guests.

## D-Bus API

`dev.stubbe.lys.Calendar1` at `/dev/stubbe/lys/Calendar`, interface
`dev.stubbe.lys.Calendar1`. `calendar/calendarapi` holds its types and a client.

| Methods | |
| --- | --- |
| `Calendars`, `AddCalendar`, `SetLook`, `RemoveCalendar`, `SetDefault`, `Sync` | the calendars |
| `Occurrences`, `Next`, `Details`, `ByUID`, `Search`, `Find`, `Busy` | reading events, at most 366 days at once |
| `AddEvent`, `QuickEvent`, `ChangeEvent`, `MoveEntry`, `DeleteEvent` | changing them: one time of a series, that and later ones, or all |
| `Invitation`, `Receive`, `AnswerMessage`, `Answer`, `Unanswered` | invitations |
| `OpenTodos`, `DoneTodos`, `TodosWithin`, `Todos`, `SearchTodos`, `AssignedTodos` | reading todos |
| `AddTodo`, `QuickTodo`, `ChangeTodo`, `SetDone`, `PlaceTodo`, `DeleteTodos` | changing them |
| `Due`, `Snooze`, `Dismiss` | the reminders that came due |
| `Import`, `Export`, `ExportEntries` | `.ics` files, up to 16 MiB |
| `Problems`, `Retry`, `Settle` | changes that did not go through: `Retry` sends one again, `Settle` takes what the server has and gives a token to undo that |
| `Undo` | takes a change back by the token it answered with |

`EntriesChanged`, `CalendarsChanged`, `RemindersDue` and `RemindersSettled` are its
signals. Its errors are under `dev.stubbe.lys.Calendar1.Error`.

`AddTodo` takes where the reminders of the todo are from: `usually` for those the user
chose for new todos, as `QuickTodo` does, and `as-given` for those it brings, or none.

`DeleteTodos`, `PlaceTodo` and `RemoveCalendar` take a reach, `own` or
`originals`. With `own` they answer `Assigned` and change nothing when a todo that
was assigned in a document or a chat would lose its original.

`dev.stubbe.lys.CalendarClient1` at `/dev/stubbe/lys/CalendarClient`, started by
D-Bus activation, is the window's:

| Methods | |
| --- | --- |
| `OpenDay` | shows the day of a moment, today for none |
| `OpenEvent`, `OpenTodo` | show an event or a todo, open; `NoSuchEntry` where there is none |
| `NewEvent` | begins an event from words or a title, a link, a time and people, for the user to add |
| `NewTodo` | begins a todo from a title and a link, for the user to add |

Each takes an activation token last, or an empty string.

### lysctl calendar

calendar-summary = The events of the calendars, and their calls
calendar-service = the calendar service
calendar-param-event = The name or the uid of an event
calendar-label-calendar = Calendar
calendar-label-when = When
calendar-label-event = Event
calendar-label-location = Location
calendar-label-call = Call
calendar-label-link = Link
calendar-label-attendees = Attendees
calendar-nothing = nothing in the next { $days } days
calendar-error-no-calendar = no calendar is called { $name }
calendar-error-several-calendars =
    { $count ->
       *[other] { $count } calendars are called { $name }; name one of them by its id
    }
calendar-error-no-event = no event of the next { $days } days is called { $name }
calendar-error-no-call = no event of the next { $days } days has a call
calendar-error-no-call-called = no event of the next { $days } days that has a call is called { $name }
calendar-error-not-time = { $value } is not a time such as 2026-03-04, today or 2026-03-04T15:30
calendar-param-calendar = The name or the id of a calendar
calendar-label-from = Kept in
calendar-error-no-usual = there is no calendar for something new; name one
calendar-error-one-place = a calendar is in one place: give a folder, an address or an account
calendar-param-times = Which times of an event that repeats: this one, this and later ones, or all

## list
calendar-list = List the calendars
calendar-list-help = A calendar is kept by lys-calendar alone, in a folder of .ics files, at an address on the web or on the server of an account.
calendar-list-empty = No calendar is set up.

## events
calendar-events = List the events of the next week, or of other days
calendar-events-help = A time is a day such as 2026-03-04, today, tomorrow or yesterday, or a minute such as 2026-03-04T15:30. Each occurrence of an event that repeats is listed.
calendar-events-example-1 = list the events of today
calendar-events-example-2 = list a month of one calendar
calendar-events-from = When to start, now unless given
calendar-events-until = When to stop, after the whole day if it is one; a week from the start unless given
calendar-events-calendar = The name of the only calendar to list
calendar-events-empty = There are no events.

## show
calendar-show = Show an event of the next { $days } days in full
calendar-show-help = Of an event that repeats it shows the first that is not over.

## next
calendar-next = Print the event that starts next
calendar-next-help = Events that last whole days are left out.

## join
calendar-join = Open the call of the event that is on or comes next
calendar-join-help = It finds the links of Google Meet, Microsoft Teams, Zoom and Jitsi Meet in an event.
calendar-join-event = The name or the uid of an event with a call

## watch
calendar-watch = Print the event that starts next, now and when it is another

## search
calendar-search = Find events by the words in them
calendar-search-help = Words are found by how they begin. Of an event that repeats, its next time is shown.
calendar-search-words = The words to look for
calendar-search-empty = No event has these words.

## add
calendar-add = Add a calendar
calendar-add-help = Without a folder, an address or an account, the calendar is kept on this computer alone.
calendar-add-example-1 = show a folder of .ics files, and write to it
calendar-add-example-2 = show a calendar on the web
calendar-add-name = What to call the calendar
calendar-add-folder = The folder of .ics files to show
calendar-add-url = The address on the web to read the calendar from
calendar-add-account = The account to make the calendar on, by its id

## remove
calendar-remove = Remove a calendar
calendar-remove-help = A calendar kept on this computer is deleted with its events, and one of an account is deleted on its server too. A folder and an address stay as they are.
calendar-remove-confirm = Remove the calendar { $name }?
calendar-remove-originals = Delete the originals too of todos that were assigned to you in a document or a chat, which no undo brings back
calendar-remove-originals-confirm = Remove the calendar { $name }, and delete the originals in documents and chats of todos that were assigned to you? No undo brings those back.
calendar-removed = Removed

## sync
calendar-sync = Sync the calendars now

## new
calendar-create = Add an event from words
calendar-create-help = A day, a time, a place after “at” and how it repeats are understood. Nobody is invited.
calendar-create-example = add a lunch on Friday
calendar-create-words = What, when and where
calendar-create-calendar = The calendar to add it to, the usual one unless given

## edit
calendar-edit = Change an event of the next { $days } days
calendar-edit-help = Only what is given changes. The words are read as those of a new event: a day, a time, a place after “at” and how it repeats change those, and what is left is its new name. On another day it keeps its time, and it stays as long as it was. Of an event that repeats, its next time alone changes unless other times are given.
calendar-edit-example-1 = move a lunch and the later ones to Friday at one
calendar-edit-example-2 = have an event be nowhere, in another calendar
calendar-edit-words = What is to be another: a new name, a day, a time, a place
calendar-edit-calendar = The calendar to move it to, with all its times
calendar-edit-tell = Whom to tell of the change; not nobody where the calendar’s server tells the guests by itself
calendar-error-one-time = how it repeats is not for one time to change: give { $flag } later or all

## answer
calendar-answer = Answer an invitation
calendar-answer-help = The organizer is told by mail.
calendar-answer-reply = What to answer
calendar-answer-comment = What to tell the organizer

## delete
calendar-delete = Delete an event of the next { $days } days
calendar-delete-help = Of an event that repeats, its next time alone is deleted unless other times are given.
calendar-delete-tell = Whom to tell that the event is called off; not nobody where the calendar’s server tells the guests by itself
calendar-delete-confirm = Delete { $name }?

## problems
calendar-label-problem = Problem
calendar-label-reason = Reason
calendar-problems = List the changes that did not go through
calendar-problems-help = A server can refuse a change, and a message to guests can fail. Events and todos are both listed.
calendar-problems-empty = Every change went through.
calendar-problem-refused = The server did not accept this change.
calendar-problem-unsent = The message about this could not be sent.
calendar-problem-copied = This was changed in two places, and both are kept.
calendar-problem-revived = This was deleted elsewhere after it was changed here, and is back.
calendar-problem-restored = This was changed elsewhere after it was deleted here, and is back.

## settle
calendar-settle = Settle a change that did not go through
calendar-settle-help = The event or todo is as the server has it once its change is given up, and a message is not sent.
calendar-settle-problem = The name of the event or todo, or the id of the problem
calendar-settle-how = What to do: send it again, or give it up
calendar-error-no-problem = no change to { $name } waits to be settled
calendar-error-several-problems =
    { $count ->
       *[other] { $count } changes to { $name } did not go through; name one by its id
    }
calendar-error-no-retry = there is nothing to send again of { $name }; give it up

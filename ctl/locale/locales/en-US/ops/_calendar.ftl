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
       *[other] { $count } calendars are called { $name }; name one of them by its folder
    }
calendar-error-no-event = no event of the next { $days } days is called { $name }
calendar-error-no-call = no event of the next { $days } days has a call
calendar-error-no-call-called = no event of the next { $days } days that has a call is called { $name }
calendar-error-not-time = { $value } is not a time such as 2026-03-04, today or 2026-03-04T15:30

## list
calendar-list = List the calendars
calendar-list-help = Calendars are folders of .ics files, which vdirsyncer and others fill. The clock's settings say which the desktop shows.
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

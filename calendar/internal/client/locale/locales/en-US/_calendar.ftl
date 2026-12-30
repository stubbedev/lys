calendar-date = { $month } { $day }, { $year }
calendar-long-date = { $weekday }, { $month } { $day }, { $year }
calendar-month = { $month } { $year }
calendar-months = { $from } – { $to } { $year }
calendar-months-years = { $from } { $from-year } – { $to } { $year }
calendar-week-number = Week { $number }

calendar-view-choose = View
calendar-view-day = Day
calendar-view-work-week = Work Week
calendar-view-week = Week
calendar-view-month = Month
calendar-view-year = Year
calendar-view-agenda = Agenda
calendar-view-todos = Todos

calendar-view-show-all = Show all all-day events
calendar-view-show-fewer = Show fewer all-day events
calendar-all-day = All day
calendar-today = Today
calendar-tomorrow = Tomorrow
calendar-yesterday = Yesterday
calendar-busy = Busy
calendar-untitled = Untitled
calendar-view-tentative = tentative
calendar-view-declined = declined
calendar-view-busy = busy
calendar-view-no-events = No events
calendar-view-more = { $shown } more
calendar-view-events =
    { $count ->
        [one] { $shown } event
       *[other] { $shown } events
    }
calendar-new-event = New Event
calendar-previous-month = Previous month
calendar-next-month = Next month

calendar-previous = Back
calendar-previous-days = Previous 3 Days
calendar-next = Forward
calendar-next-days = Next 3 Days
calendar-go-to-date = Go to Date
calendar-next-pane = Next Pane
calendar-sidebar-toggle = Show or Hide the Sidebar
calendar-sidebar-show = Show Sidebar
calendar-sidebar-hide = Hide Sidebar
calendar-sidebar-close = Close the Sidebar
calendar-sync = Sync Now
calendar-undo = Undo
calendar-redo = Redo
calendar-declined-toggle = Show or Hide Declined Events
calendar-accounts = Accounts…
calendar-settings = Settings…
calendar-settings-failed = Settings could not be opened
calendar-shortcuts = Keyboard Shortcuts
calendar-keys-views = Views
calendar-keys-days = Days
calendar-keys-changes = Changes
calendar-keys-window = Window

calendar-calendars = Calendars
calendar-kind-local = On This Computer
calendar-kind-folder = Folders
calendar-kind-subscription = Subscriptions
calendar-kind-online = Online
calendar-kind-contacts = Contacts
calendar-state-offline = Offline
calendar-state-syncing = Syncing
calendar-state-sign-in = Sign in needed

calendar-unavailable = No Calendars to Show
calendar-unavailable-why = The calendar service did not answer.
calendar-try-again = Try Again
calendar-cancel = Cancel
calendar-close = Close
calendar-read-failed = Some days could not be read.
calendar-offline = Offline. Changes are sent once you are connected.
calendar-offline-waiting =
    { $count ->
        [one] Offline. { $count } change is sent once you are connected.
       *[other] Offline. { $count } changes are sent once you are connected.
    }
calendar-problems =
    { $count ->
        [one] 1 change needs a look
       *[other] { $count } changes need a look
    }
calendar-problems-show = Show
calendar-problem-refused = The server did not accept this change.
calendar-problem-not-deleted = The server did not delete this.
calendar-problem-unsent = The message about this could not be sent.
calendar-problem-copied = This was changed in two places. You now have both.
calendar-problem-revived = This was deleted elsewhere after you changed it. It is back.
calendar-problem-restored = This was changed elsewhere after you deleted it. It is back.
calendar-problem-drop = Undo My Change
calendar-problem-do-not-send = Do Not Send
calendar-problem-seen = OK
calendar-problem-dropped = Your change was undone
calendar-sync-failed = Could not sync the calendars
calendar-change-failed = Could not save the change
calendar-undo-changed = It has been changed since and cannot be undone
calendar-undo-failed = Could not undo the change
calendar-todo-done = Todo checked off
calendar-todo-reopened = Todo reopened

calendar-short-date = { $weekday }, { $month } { $day }
calendar-short-date-year = { $weekday }, { $month } { $day }, { $year }

calendar-event = Event
calendar-event-title = Title
calendar-event-when = When
calendar-event-where = Where
calendar-event-calendar = Calendar
calendar-event-people = People
calendar-event-call = Call
calendar-event-note = Note
calendar-event-reminder = Reminder
calendar-event-repeat = Repeats
calendar-event-link = Link
calendar-event-busy = Show as Busy
calendar-event-private = Private
calendar-event-more = More…
calendar-starts-on = Starts on
calendar-starts-at = Starts at
calendar-ends-on = Ends on
calendar-ends-at = Ends at
calendar-join = Join
calendar-add = Add
calendar-save = Save
calendar-delete = Delete
calendar-organizer = Organizer
calendar-answer-accepted = Going
calendar-answer-declined = Not going
calendar-answer-tentative = Maybe
calendar-answer-none = No answer yet

calendar-repeat-none = Does not repeat
calendar-repeat-workdays = Every workday
calendar-repeat-custom = Repeats its own way
calendar-repeat-days =
    { $count ->
        [one] Every day
       *[other] Every { $count } days
    }
calendar-repeat-weeks =
    { $count ->
        [one] Every week
       *[other] Every { $count } weeks
    }
calendar-repeat-months =
    { $count ->
        [one] Every month
       *[other] Every { $count } months
    }
calendar-repeat-years =
    { $count ->
        [one] Every year
       *[other] Every { $count } years
    }
calendar-repeat-on = { $every } on { $days }
calendar-repeat-until = { $every } until { $date }
calendar-repeat-times =
    { $count ->
        [one] { $every }, { $count } time
       *[other] { $every }, { $count } times
    }

calendar-remind-none = No reminder
calendar-remind-start = When it starts
calendar-remind-custom = At a time of its own
calendar-remind-minutes =
    { $count ->
        [one] { $count } minute before
       *[other] { $count } minutes before
    }
calendar-remind-hours =
    { $count ->
        [one] { $count } hour before
       *[other] { $count } hours before
    }
calendar-remind-days =
    { $count ->
        [one] { $count } day before
       *[other] { $count } days before
    }
calendar-remind-day =
    { $count ->
        [0] On the day at { $time }
        [one] The day before at { $time }
       *[other] { $count } days before at { $time }
    }

calendar-ask-save = Save the changes?
calendar-ask-change = Change which of them?
calendar-ask-remove = Delete the event?
calendar-ask-delete = Delete which of them?
calendar-ask-delete-originals = Delete the original too?
calendar-delete-originals-note = { $count ->
    [one] This todo was assigned to you in a document or a chat. Deleting it deletes the original there, which undo does not bring back.
   *[other] { $count } of these todos were assigned to you in a document or a chat. Deleting them deletes the originals there, which undo does not bring back.
}
calendar-delete-originals = Delete there too
calendar-ask-move-originals = Move and delete the original?
calendar-move-originals-note = { $count ->
    [one] This todo was assigned to you in a document or a chat. Moving it to another list deletes the original there, which undo does not bring back.
   *[other] { $count } of these todos were assigned to you in a document or a chat. Moving them to another list deletes the originals there, which undo does not bring back.
}
calendar-move-originals = Move and delete there
calendar-scope-this = Only This One
calendar-scope-later = This and Later Ones
calendar-scope-all = All of Them
calendar-tell-guests = Tell the guests
calendar-server-tells-guests = The calendar’s server tells the guests by itself.
calendar-server-tells-organizer = The calendar’s server tells the organizer that you are not coming.

calendar-no-calendar = There is no calendar to add to
calendar-read-only = This calendar cannot be changed
calendar-read-event-failed = Could not read the event
calendar-read-todo-failed = Could not read the todo
calendar-event-gone = The event is no longer there
calendar-todo-gone = The todo is no longer there
calendar-event-added = Event added
calendar-event-changed = Event changed
calendar-event-moved = Event moved
calendar-event-deleted = Event deleted
calendar-event-kept = Event not changed
calendar-event-edit = Edit

calendar-todo = Todo
calendar-open-message = Open the message
calendar-open-note = Open the note
calendar-open-contact = Open the contact
calendar-open-event = Open the event
calendar-open-todo = Open the todo
calendar-open-day = Open the day
calendar-open-link = Open
calendar-todo-new = New Todo
calendar-todo-add = Add a todo
calendar-todo-day = Day
calendar-todo-no-day = No day
calendar-todo-time = Time
calendar-todo-priority = Priority
calendar-todo-list = List
calendar-todo-added = Todo added
calendar-todo-changed = Todo changed
calendar-todo-kept = Todo not changed
calendar-todo-moved = Todo moved
calendar-todo-deleted = Todo deleted
calendar-todos-upcoming = Upcoming
calendar-todos-all = All
calendar-todos-late = Overdue
calendar-todos-done = Done
calendar-todos-none = Nothing to Do
calendar-todos-none-why = Write above what there is, with a day if it has one.
calendar-todos-none-today = All Done for Today
calendar-todos-none-today-why = Nothing is left. Enjoy the rest of the day.
calendar-todos-none-sifted = Nothing Matches
calendar-todos-none-sifted-why = Drop a filter above to see more.
calendar-todos-all-title = All Todos
calendar-todos-show = Show on the calendar
calendar-no-list = There is no list to add to
calendar-priority-none = No priority
calendar-priority-high = High priority
calendar-priority-medium = Medium priority
calendar-priority-low = Low priority
calendar-keys-chosen = Chosen Event or Todo
calendar-open = Open
calendar-todo-check = Check Off
calendar-todo-up = Move Todo Up
calendar-todo-down = Move Todo Down
calendar-todo-nest = Make Part of the Todo Above
calendar-todo-unnest = Take Out of Its Todo
calendar-arrange = Group, Sort and Filter
calendar-group = Group
calendar-sort = Sort
calendar-sort-placed = As in the List
calendar-sort-day = By Day
calendar-sort-priority = By Priority
calendar-sort-name = By Name
calendar-todo-tag = Tag
calendar-sift-none = Show All
calendar-sift-drop = Stop filtering by { $filter }
calendar-group-nothing = Not Grouped
calendar-group-list = By List
calendar-group-day = By Day
calendar-group-priority = By Priority
calendar-group-add = Add a todo to { $group }
calendar-group-said = { $group }, { $count ->
    [one] { $count } todo
   *[other] { $count } todos
}
calendar-todos-week = This Week
calendar-todos-later = Later
calendar-todo-parts = { $done } of { $all } parts done
calendar-todo-set-day = Set Day
calendar-todo-set-priority = Set Priority
calendar-todo-set-list = Move to List
calendar-todo-choose-day = Choose Day…
calendar-next-week = Next Week
calendar-todo-reopen = Reopen
calendar-todo-fold = Fold or Unfold
calendar-todo-layout = Switch Between List and Board
calendar-todos-as-list = List
calendar-todos-as-board = Board
calendar-todo-carry = Move Todo to the Next Column
calendar-todo-literal = Keep as Text
calendar-todo-parts-title = Parts
calendar-todo-part-add = Add a part

calendar-answer-accept = Accept
calendar-answer-decline = Decline
calendar-answered-accepted = Invitation accepted
calendar-answered-tentative = Answered with maybe
calendar-answered-declined = Invitation declined
calendar-invited-by = { $who } invites you
calendar-people-suggestions = People found
calendar-people-remove = Remove { $who }
calendar-people-free = Everyone is free then
calendar-people-unknown = It is not known when { $who } can come.
calendar-people-unread = “{ $text }” is not an address, so it was not invited
calendar-find-time = Find a Time
calendar-find-time-none = No time in the next two weeks suits everyone
calendar-find-time-failed = Could not find a time
calendar-repeat-choose = Custom…
calendar-repeat-every = Every
calendar-repeat-unit = Unit
calendar-repeat-weekdays = Weekdays
calendar-repeat-month-day = Day of the Month
calendar-repeat-ends = Ends
calendar-repeat-never = Never ends
calendar-repeat-end-on = Until
calendar-repeat-end-after = Number of times
calendar-repeat-count = Number of Times
calendar-repeat-last-day = Last Day
calendar-repeat-day-number = on day { $day }
calendar-people-busy =
    { $count ->
        [one] { $who } is busy then.
       *[other] { $who } are busy then.
    }
calendar-unit-days =
    { $count ->
        [one] day
       *[other] days
    }
calendar-unit-weeks =
    { $count ->
        [one] week
       *[other] weeks
    }
calendar-unit-months =
    { $count ->
        [one] month
       *[other] months
    }
calendar-unit-years =
    { $count ->
        [one] year
       *[other] years
    }
calendar-repeat-nth-weekday =
    { $nth ->
        [first] on the first { $weekday }
        [second] on the second { $weekday }
        [third] on the third { $weekday }
        [fourth] on the fourth { $weekday }
        [fifth] on the fifth { $weekday }
       *[last] on the last { $weekday }
    }
calendar-repeat-nth-saturday =
    { $nth ->
        [first] on the first { $weekday }
        [second] on the second { $weekday }
        [third] on the third { $weekday }
        [fourth] on the fourth { $weekday }
        [fifth] on the fifth { $weekday }
       *[last] on the last { $weekday }
    }
calendar-repeat-nth-sunday =
    { $nth ->
        [first] on the first { $weekday }
        [second] on the second { $weekday }
        [third] on the third { $weekday }
        [fourth] on the fourth { $weekday }
        [fifth] on the fifth { $weekday }
       *[last] on the last { $weekday }
    }
calendar-days = { $from } – { $to }
calendar-more-actions = More
calendar-keys-files = Files and Printing
calendar-print = Print…
calendar-print-failed = Could not print
calendar-import = Import…
calendar-import-to = Add “{ $name }” to Which Calendar?
calendar-file-failed = Could not open “{ $name }”
calendar-file-unknown = “{ $name }” is no calendar, person or mail
calendar-dropped = What you dropped
calendar-received = The event is up to date with what its organizer sent
calendar-received-unknown = It is about an event that is not in your calendars
calendar-export = Export…
calendar-export-which = Export Which Calendar?
calendar-export-failed = Could not save “{ $name }”
calendar-exported = Saved “{ $name }”
calendar-subscribe-to = Subscribe to { $address }?
calendar-subscribe = Subscribe
calendar-subscribed = Subscribed
calendar-find = Find
calendar-find-what = Events and todos
calendar-find-found = Found
calendar-find-none = Nothing found
calendar-find-failed = Could not search
calendar-imported =
    { $count ->
        [one] { $count } event added
       *[other] { $count } events added
    }
calendar-sidebar-width = Width of the Sidebar
calendar-pick-day = Day
calendar-mail-failed = Mail does not answer

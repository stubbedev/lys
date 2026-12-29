calendar-title = Calendar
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
calendar-next = Forward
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

calendar-ask-change = Change which of them?
calendar-ask-delete = Delete which of them?
calendar-scope-this = Only This One
calendar-scope-later = This and Later Ones
calendar-scope-all = All of Them
calendar-tell-guests = Tell the guests

calendar-no-calendar = There is no calendar to add to
calendar-read-only = This calendar cannot be changed
calendar-read-event-failed = Could not read the event
calendar-event-added = Event added
calendar-event-changed = Event changed
calendar-event-moved = Event moved
calendar-event-deleted = Event deleted
calendar-event-kept = Event not changed
calendar-event-edit = Edit

calendar-todo = Todo
calendar-todo-new = New Todo
calendar-todo-add = Add a todo
calendar-todo-day = Day
calendar-todo-no-day = No day
calendar-todo-time = Time
calendar-todo-priority = Priority
calendar-todo-list = List
calendar-todo-added = Todo added
calendar-todo-changed = Todo changed
calendar-todo-moved = Todo moved
calendar-todo-deleted = Todo deleted
calendar-todos-upcoming = Upcoming
calendar-todos-all = All
calendar-todos-late = Overdue
calendar-todos-done = Done
calendar-todos-none = Nothing to Do
calendar-todos-none-why = Write above what there is, with a day if it has one.
calendar-todos-show = Show { $list } on the calendar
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

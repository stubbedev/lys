notes-title = Notes
notes-text = Text of the note
notes-untitled = Untitled Note
notes-no-more-text = No more text

notes-places = Folders and tags
notes-list = Notes
notes-all = All Notes
notes-today = Today
notes-pinned-list = Pinned
notes-folders = Folders
notes-tags = Tags
notes-top-folder = No Folder
notes-found = Found
notes-count =
    { $count ->
        [one] { $count } note
       *[other] { $count } notes
    }
notes-where = { $folder } · { $when }
notes-is-pinned = pinned

notes-new = New Note
notes-new-from-template = New Note from Template
notes-make-template = Save as Template
notes-template-made = “{ $title }” is a template now
notes-small-window = Open in a Small Window
notes-pin = Pin or Unpin
notes-pinned = Note pinned
notes-unpinned = Note unpinned
notes-move = Move to Folder…
notes-moved = Moved to “{ $folder }”
notes-copy-link = Copy Link
notes-link-copied = Link copied
notes-link-not-copied = The link could not be copied
notes-delete = Delete Note
notes-deleted = Note moved to the trash
notes-undo = Undo
notes-redo = Redo
notes-undo-gone = There is nothing left to undo
notes-undo-failed = The change could not be undone
notes-more-actions = More

notes-copy = Copy
notes-copied = Note copied
notes-not-copied = The note could not be copied
notes-copy-formatted = Copy as Formatted Text
notes-copy-markdown = Copy as Markdown
notes-export = Export
notes-exported = Exported to “{ $name }”
notes-exported-without = Exported to “{ $name }” without { $pictures }
notes-export-taken = “{ $folder }” already has other pictures of these names
notes-export-failed = The note could not be exported
notes-export-pdf = PDF
notes-export-page = Web Page
notes-export-markdown = Markdown

notes-versions = History
notes-versions-close = Close the History
notes-versions-failed = The history could not be read
notes-no-versions = Nothing was kept of this note yet
notes-version-now = Now
notes-version-first = First version
notes-version-changed =
    { $count ->
        [0] Only punctuation changed
        [one] { $count } word changed
       *[other] { $count } words changed
    }
notes-version-shown = Shown: { $version }
notes-show-changes = Show Changes
notes-restore = Restore
notes-restored = Restored as it was at { $when }
notes-version-gone = This version is no longer kept

notes-add-todo = Add to Calendar
notes-show-person = Show Who This Is
notes-offer-todo = Add to Calendar: { $when }
notes-todo-added = Added to your todos
notes-mention-days = Days
notes-mention-people = People
notes-mention-events = Events
notes-mention-todos = To-Dos
notes-mention-notes = Notes
notes-remind-me = Remind Me: { $when }
notes-reminder-added = You will be reminded: { $when }
notes-todo-not-added = The todo could not be added to the calendar

notes-use-page-title = Use the Page’s Title
notes-show-page-card = Show as Card with the Page’s Title
notes-linked-from = Linked from
notes-open-note = Open “{ $title }”

notes-search = Search All Notes
notes-find-here = Find in This Note
notes-find-next = Next match
notes-find-previous = Previous match
notes-find-close = Close the search
notes-find-match = { $match } of { $matches }
notes-find-none = Not found
notes-replace-with = Replace with
notes-replace = Replace
notes-replace-all = Replace All
notes-replaced = { $count ->
    [one] { $count } replaced
   *[other] { $count } replaced
}

notes-new-folder = New Folder
notes-new-folder-in = New Folder in “{ $folder }”
notes-rename-folder = Rename Folder
notes-delete-folder = Delete Folder
notes-create = Create
notes-rename = Rename
notes-folder-made = Folder “{ $folder }” created
notes-folder-renamed = Folder renamed to “{ $folder }”
notes-folder-deleted = Folder “{ $folder }” moved to the trash
notes-refused-name = A folder cannot have this name
notes-refused-hidden = A name that starts with a dot would hide the folder
notes-refused-long = The name is too long
notes-refused-exists = There is one of this name already
notes-refused-itself = A folder cannot go into itself
notes-refused-gone = The folder is no longer there
notes-refused-picture = Another picture of the same name is already in that folder

notes-none = No notes yet
notes-none-detail = What you write is kept here as plain Markdown files.
notes-none-today = Nothing written today
notes-none-today-detail = Notes you change today show here.
notes-none-pinned = No pinned notes
notes-none-pinned-detail = Pin a note with { $key } to find it here.
notes-none-tagged = No notes with this tag
notes-none-tagged-detail = Write #tag anywhere in a note to give it one.
notes-none-in-folder = This folder is empty
notes-none-in-folder-detail = Drop notes on the folder to move them here.
notes-nothing-found = Nothing found
notes-nothing-found-detail = No note has all of these words.
notes-none-open = No note is open
notes-none-open-detail = Choose one, or press { $key } to begin one.

notes-not-saved = Not saved yet; it is tried again
notes-gone = The note is gone; an edit brings it back
notes-gone-elsewhere = The note is no longer there
notes-both-kept = Changed elsewhere too: both are kept, and this is now a note of its own
notes-picture-not-kept = The picture could not be kept with the note
notes-no-page-title = The title of the page could not be read
notes-link-refused = Links of this kind are not opened from a note
notes-file-program = The file is a program, so it was not opened
notes-file-outside = The file is outside of the notes folder, so it was not opened
notes-file-gone = The file is no longer there
notes-file-failed = The file could not be opened
notes-show-in-files = Show in Files
notes-read-failed = The notes could not be read
notes-read-failed-detail = They are safe in their folder. Read them again in a moment.
notes-change-failed = The change was not made
notes-try-again = Try Again
notes-cancel = Cancel
notes-close = Close

notes-icon = Icon…
notes-icon-add = Add Icon
notes-icon-change = Change the Icon
notes-icon-search = Search icons
notes-icon-emoji = Emoji
notes-icon-symbols = Icons
notes-icon-remove = Remove
notes-icon-given = The note has an icon
notes-icon-removed = The icon is gone
notes-write-here = Write, or press / for more

notes-meeting-note = Meeting Note
notes-meeting = Meeting
notes-meeting-people = With:
notes-meeting-agenda = Agenda
notes-meeting-notes = Notes
notes-meeting-todos = To Do

notes-settings = Settings…
notes-settings-failed = Settings could not be opened
notes-shortcuts = Keyboard Shortcuts
notes-keys-notes = Notes
notes-keys-find = Find
notes-keys-folders = Folders
notes-keys-window = Window
notes-sidebar-toggle = Show or Hide the Sidebar
notes-sidebar-show = Show Sidebar
notes-sidebar-hide = Hide Sidebar
notes-sidebar-close = Close the Sidebar
notes-sidebar-width = Width of the sidebar
notes-alone-toggle = Only the Note, or the List Too
notes-list-show = Show the List
notes-list-hide = Show Only the Note
notes-list-width = Width of the list
notes-back = Back to the List
notes-next-pane = Next Pane
notes-read-again = Read the Notes Again

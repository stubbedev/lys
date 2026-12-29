### lysctl note

note-service = the notes service
note-summary = The notes and their folders
note-client-service = the Notes window
note-param-note = The path of a note in the folder of the notes, or its title
note-param-folder = The path of a folder in the folder of the notes
note-param-text = The text in Markdown
note-param-small = In a small window that floats over the others
note-label-title = Title
note-label-note = Note
note-label-folder = Folder
note-label-notes = Notes
note-label-tags = Tags
note-label-modified = Changed
note-label-version = Version
note-label-until = Until
note-label-size = Size
note-opened = opened in the Notes window
note-empty = There are no notes.
note-error-none-called = no note is called { $name }
note-error-several-called =
    { $count ->
       *[other] { $count } notes are called { $name }; name one of them by its path
    }
note-error-one-view = ask for one of a folder, a tag and the pinned notes

## list
note-list = List the notes, the last changed first
note-list-folder = The only folder to list
note-list-tag = The tag that the listed notes have
note-list-pinned = List only the pinned notes

## search
note-search = Find notes by the words in them
note-search-words = The words to look for
note-search-empty = No note has these words.

## read
note-read = Print the text of a note
note-read-version = The version to print, as versions lists it, instead of what the note holds now

## add
note-add = Write a new note
note-add-example = start a note in the folder home
note-add-folder = The folder to put it in, that of all notes unless given

## write
note-write = Replace the text of a note
note-write-help = What it held before is kept as a version.

## delete
note-delete = Put a note in the trash

## pin
note-pin = Pin a note

## unpin
note-unpin = Let go of a pinned note

## move
note-move = Move a note to another folder
note-move-folder = The folder to move it to, that of all notes unless given

## versions
note-versions = List what a note once held
note-versions-empty = Nothing was kept of the note yet.

## restore
note-restore = Give a note the text it once had
note-restore-help = What it holds now is kept as a version.
note-restore-version = The version, as versions lists it

## folders
note-folders = List the folders of the notes
note-folders-empty = There are no folders.

## create-folder
note-create-folder = Make a folder for notes
note-create-folder-help = The folder it goes into has to be there.

## rename-folder
note-rename-folder = Rename a folder of notes, or move it into another
note-rename-folder-help = The notes in it go with it.
note-rename-folder-to = The path it is to have

## delete-folder
note-delete-folder = Put a folder of notes in the trash with all that is in it

## open
note-open = Open a note in the Notes window

## new
note-new = Begin a note in the Notes window
note-new-example = begin a quick note, over the other windows

## watch
note-watch = Print the notes, now and when they change

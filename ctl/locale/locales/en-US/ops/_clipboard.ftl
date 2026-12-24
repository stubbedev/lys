### lysctl clipboard

clipboard-summary = The clipboard, and what it remembers
clipboard-service = the clipboard service
clipboard-param-id = The ID of an entry, as list shows it
clipboard-label-pinned = Pinned
clipboard-label-preview = Preview

## list
clipboard-list = List what the clipboard remembers, newest first
clipboard-list-help = The preview is the start of a text on one line, or the paths of files; get prints all that an entry holds. An ID is good until the shell restarts. What a password manager marks as secret is not remembered.
clipboard-list-example-1 = show the last image that was copied
clipboard-list-kind = Only entries of this kind
clipboard-list-limit = How many entries to list
clipboard-list-empty = The clipboard remembers nothing.

## status
clipboard-status = Print how many entries the clipboard remembers

## get
clipboard-get = Print what an entry holds
clipboard-get-example-1 = save an image that was copied

## copy
clipboard-copy = Put a text on the clipboard
clipboard-copy-help = It stays there after the command is done. Standard input is copied as it is, with the end of its last line.
clipboard-copy-text = The text
clipboard-copy-example-1 = copy a text
clipboard-copy-example-2 = copy what a file holds

## restore
clipboard-restore = Put an entry back on the clipboard
clipboard-restore-help = An entry comes back in the type that list shows, and a text in every type of text. It is on the clipboard once the command is done.

## pin
clipboard-pin = Keep an entry until it is unpinned or removed

## unpin
clipboard-unpin = Let an entry make way for newer ones again

## remove
clipboard-remove = Forget an entry, pinned or not
clipboard-remove-confirm = Forget the clipboard entry { $id } for good?

## clear
clipboard-clear = Forget every entry that is not pinned
clipboard-clear-confirm = Forget every clipboard entry that is not pinned for good?

## watch
clipboard-watch = Print how many entries the clipboard remembers, and whenever that changes

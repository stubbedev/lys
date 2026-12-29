### lys-mail-client

mail-title = Mail
mail-folders = Folders
mail-messages = Messages
mail-unified-inbox = All Inboxes
mail-folder-inbox = Inbox
mail-folder-drafts = Drafts
mail-folder-sent = Sent
mail-folder-archive = Archive
mail-folder-junk = Junk
mail-folder-trash = Trash
mail-account-offline = Offline
mail-account-syncing = Syncing
mail-account-failed = Failed
mail-account-sign-in = Sign-in needed
mail-unread-count = { $count ->
    [one] One unread
   *[other] { $count } unread
}
mail-thread-count = { $count ->
    [one] One message
   *[other] { $count } messages
}
mail-unread = Unread
mail-has-attachments = Has attachments
mail-flagged = Flagged
mail-unknown-sender = Unknown sender
mail-no-subject = (no subject)
mail-view-threaded = Group Messages by Conversation
mail-sync = Check for New Mail
mail-sync-failed = Mail could not be checked
mail-loading = Loading…
mail-folder-syncing = Syncing…
mail-folder-syncing-detail = The messages appear here once the account’s first sync reaches this folder.
mail-load-failed = The messages could not be loaded
mail-load-failed-detail = Check that the account is online, then try again.
mail-unavailable = Mail is not running
mail-unavailable-detail = The lys-mail service could not be reached.
mail-no-accounts = No mail accounts
mail-no-accounts-detail = Add an account under Accounts in Settings.
mail-empty-folder = No messages
mail-empty-folder-detail = Mail that arrives here or is moved here shows in this list.
mail-empty-offline = { $account } is offline, so there may be newer mail. Check the network connection, then try again.
mail-empty-failed = { $account } cannot get its mail, so there may be newer mail. The sidebar says why.
mail-empty-sign-in = { $account } needs you to sign in before it gets new mail. Sign in under Accounts in Settings.
mail-search-empty = No messages match “{ $terms }”
mail-search-empty-detail = Try fewer words, or other ones.
mail-no-message = No message selected
mail-message-failed = The message could not be shown
mail-message-too-large = The message is too large to show
mail-message-gone = This message no longer exists
mail-envelope-from = From: { $who }
mail-envelope-to = To: { $who }
mail-envelope-date = Date: { $when }
mail-envelope-subject = Subject: { $subject }
mail-try-again = Try Again
mail-open-settings = Open Settings
mail-settings-failed = Settings could not be opened
mail-open-raw = Open Raw Message
mail-attachments = Attachments
mail-attachment-open = Open { $name } ({ $size })
mail-attachment-look = Quick Look at { $name }
mail-attachment-failed = { $name } could not be opened

mail-action-failed = The action failed
mail-undo-failed = The action could not be undone
mail-marked-read = { $count ->
    [one] Marked one message read
   *[other] Marked { $count } messages read
}
mail-marked-unread = { $count ->
    [one] Marked one message unread
   *[other] Marked { $count } messages unread
}
mail-flagged-done = { $count ->
    [one] Flagged one message
   *[other] Flagged { $count } messages
}
mail-unflagged-done = { $count ->
    [one] Unflagged one message
   *[other] Unflagged { $count } messages
}
mail-archived = { $count ->
    [one] Archived one message
   *[other] Archived { $count } messages
}
mail-trashed = { $count ->
    [one] Moved one message to the trash
   *[other] Moved { $count } messages to the trash
}
mail-moved = { $count ->
    [one] Moved one message
   *[other] Moved { $count } messages
}
mail-deleted = { $count ->
    [one] Deleted one message
   *[other] Deleted { $count } messages
}
mail-delete-title = { $count ->
    [one] Delete this message for good?
   *[other] Delete { $count } messages for good?
}
mail-delete-body = They are removed from the server and cannot be brought back.
mail-delete = Delete
mail-move-title = Move to Folder
mail-cancel = Cancel
mail-undo = Undo
mail-search = Search mail
mail-search-title = Search: { $terms }
mail-filters-focus = Filter Messages
mail-filters-clear = Clear Filters
mail-filter = Filter
mail-filter-all = Read and unread
mail-filter-any-time = Any time
mail-view-flat-on = Messages one by one
mail-show-message = Open Message
mail-copy-address = Copy Address
mail-write-to = New Message to { $who }
mail-attachment-copy = Copy { $name }
mail-copy-failed = Could not copy to the clipboard
mail-filter-unread = Unread
mail-filter-read = Read
mail-filter-flagged = Flagged
mail-filter-attachments = With attachments
mail-filter-today = Today
mail-filter-week = Last 7 days
mail-filter-older = Older
mail-filter-empty = No messages match the filters
mail-filter-empty-detail = Turn a filter off to see more.
mail-archive = Archive
mail-trash = Move to Trash
mail-toggle-read = Mark Read or Unread
mail-toggle-flag = Flag or Unflag
mail-move = Move to Folder…
mail-copy-link = Copy Link
mail-link-copied = Link copied
mail-no-link = This message was sent without an ID, so nothing can link to it
mail-add-to-calendar = Add to Calendar…
mail-make-todo = Make a Todo…
mail-calendar-failed = Calendar could not be opened
mail-more = More Actions
mail-picked = { $count ->
    [one] One selected
   *[other] { $count } selected
}
mail-mark-read = Mark as Read
mail-mark-unread = Mark as Unread
mail-flag = Flag
mail-unflag = Remove Flag
mail-select-all = Select All Messages
mail-select-also = Add or Remove the Message at the Cursor
mail-select-none = Select One Message Only
mail-move-nowhere = The accounts of these messages have no other folder in common

mail-compose-new = New Message
mail-compose-title = New Message
mail-compose-text = Message text
mail-compose-send = Send
mail-compose-send-tooltip = Send the message
mail-compose-attach = Attach
mail-compose-attach-tooltip = Attach files
mail-compose-remove = Remove { $name }
mail-compose-show-inline = Show { $name } in the text
mail-compose-cc-tooltip = Add Cc recipients
mail-compose-bcc-tooltip = Add Bcc recipients
mail-compose-suggestions = Addresses for { $field }
mail-compose-failed = The message could not be opened
mail-compose-no-account = Add a mail account in Settings to write a message
mail-compose-attach-failed = The file could not be attached
mail-compose-bad-address = Check the addresses in { $field }
mail-compose-no-recipient = Add a recipient
mail-compose-send-failed = The message could not be sent
mail-compose-sent = Message sent
mail-compose-sent-incomplete = Message sent, but not everything after it went through
mail-compose-save-failed = The draft could not be saved
mail-compose-saved = Draft saved
mail-compose-saving = Saving…
mail-compose-discard-title = Discard this message?
mail-compose-discard-body = The message and its saved draft are deleted.
mail-compose-discard = Discard
mail-compose-discard-tooltip = Delete the message and its draft
mail-compose-close-tooltip = Save the draft and close it
mail-compose-too-large = Attachments can come to { $size } in all
mail-compose-forwarded = Forwarded message
mail-compose-forward-attach = Attach it as a file instead
mail-compose-forward-remove = Remove the forwarded message
mail-compose-forward-removed = Forwarded message removed
mail-format = Formatting
mail-format-bold = Bold
mail-format-italic = Italic
mail-format-underline = Underline
mail-format-link = Link
mail-format-heading = Heading
mail-format-bullets = Bulleted list
mail-format-numbered = Numbered list
mail-format-quote = Quote
mail-format-picture = Insert pictures
mail-format-picture-attach = Attach the picture as a file instead
mail-field-from = From
mail-field-to = To
mail-field-cc = Cc
mail-field-bcc = Bcc
mail-field-subject = Subject
mail-field-date = Date
mail-forward-header = -------- Forwarded Message --------
mail-reply-attribution = On { $date }, { $name } wrote:
mail-reply = Reply
mail-reply-all = Reply All
mail-forward = Forward

mail-delete-forever = Delete for Good
mail-view-toggle = Switch Between Conversations and Messages
mail-sidebar-toggle = Show or Hide the Sidebar
mail-sidebar-show = Show the Sidebar
mail-sidebar-hide = Hide the Sidebar
mail-escape = Back to One Message, or Close the Sidebar
mail-next-pane = Move to the Next Pane
mail-open-row = Open a Conversation or Account
mail-close-row = Close a Conversation or Account
mail-page-down = Scroll the Message Down
mail-page-up = Scroll the Message Up
mail-accounts = Accounts…
mail-shortcuts = Keyboard Shortcuts
mail-keys-messages = Messages
mail-keys-writing = Writing
mail-keys-navigation = Moving Around
mail-account-fold = Hide Folders
mail-account-unfold = Show Folders
mail-header-from = { $name } <{ $addr }>
mail-header-when = { $when } · { $account }
mail-header-cc = Cc: { $who }
mail-header-reading = From { $who }, { $subject }, { $when }
mail-close = Close


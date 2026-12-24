### lysctl mail

mail-summary = The mail of the accounts: reading, filing and sending it
mail-service = the mail service
mail-client-service = the mail client
mail-param-account = The name, the address or the id of an account
mail-param-any-account = { mail-param-account }, every account unless given
mail-param-message = The number of a message, as list and search show it
mail-param-messages = The numbers of the messages, as list and search show them
mail-param-unread = Only unread messages
mail-param-flagged = Only flagged messages
mail-param-attachments = Only messages with attachments
mail-param-before = Only messages older than this one, to go on where a list ended
mail-param-limit = How many messages to list, at most 500
mail-param-part = The part of an attachment, as show prints it
mail-param-any-part = { mail-param-part }; every attachment unless given
mail-param-address = An address, bare or as in "Ann <ann@example.org>"
mail-param-attach = A file to attach, as often as needed
mail-param-text = What to write
mail-param-html = The same as a web page, for those who read mail as one; it needs the plain text too
mail-param-subject = The subject
mail-param-cc = An address to send a copy to, as often as needed
mail-param-bcc = An address to send a copy to that the others do not see, as often as needed
mail-param-from-identities = The address to send from, the first of identities unless given
mail-param-from-original = The address to send from, the one the message came to unless given
mail-param-reply = The message this one answers, whose conversation it joins
mail-param-replaces = The draft this one takes the place of, which is deleted with its attachments
mail-param-all = Reply to everybody the message went to
mail-label-id = Id
mail-label-error = Error
mail-label-unread = Unread
mail-label-role = Role
mail-label-message = Message
mail-label-from = From
mail-label-to = To
mail-label-cc = Cc
mail-label-bcc = Bcc
mail-label-subject = Subject
mail-label-part = Part
mail-label-attachment = Attachment
mail-no-account = No mail account is set up.
mail-looking = looking for new mail
mail-unread = unread
mail-flagged = flagged
mail-attachments = attachments
mail-saved = saved
mail-sent = sent
mail-opened = opened in the mail client
mail-error-no-account = no account is called { $name }
mail-error-several-accounts = { $count ->
   *[other] { $count } accounts are called { $name }; name one of them by its id
}
mail-error-no-account-set-up = no mail account is set up
mail-error-which-account = { $count ->
   *[other] there are { $count } accounts; name the one that is meant
}
mail-error-no-folder = account { $account } has no folder called { $name }
mail-error-find-message = find message { $message }
mail-error-follow = follow { $name }
mail-error-no-attachment = message { $message } has no attachment { $part }
mail-error-no-attachments = message { $message } has no attachments
mail-error-find-folder = find the folder to save to
mail-error-save = save an attachment
mail-error-save-file = save the attachment { $file }
mail-error-not-one-address = { $value } is not one address
mail-error-html-without-text = a message as a web page needs the plain text too, for those who read mail as that
mail-error-no-identity = no account sends from { $address }

## accounts
mail-accounts = List the accounts and how they are connected

## folders
mail-folders = List the folders and how many unread messages each holds
mail-folders-empty = There are no folders.

## identities
mail-identities = List the addresses that mail is sent from
mail-identities-empty = No account sends mail.

## sync
mail-sync = Look for new mail now
mail-sync-help = It returns once the accounts have begun to look, not once the mail is there.

## sign-in
mail-sign-in = Begin to sign in to an account in a browser
mail-sign-in-help = It prints the address of the page to sign in on. The account connects once that is done there; accounts shows its state.

## watch
mail-watch = Print each message that arrives
mail-watch-example-1 = print one JSON object on a line for each

## watch-unread
mail-watch-unread = Print how many unread messages a folder holds, whenever that changes
mail-watch-unread-help = folders prints how many each holds now.

## list
mail-list = List the newest messages of the inboxes, or of a folder
mail-list-folder = The name of a folder, or its role such as archive or sent
mail-list-empty = There are no messages.
mail-list-example-1 = list the unread messages of every inbox
mail-list-example-2 = list the newest 50 messages of one account's archive
mail-list-example-3 = list the messages after the one that a list ended with

## search
mail-search = List the messages that hold some words, newest first
mail-search-help = Every word must be in the message, in whole.
mail-search-words = What to look for
mail-search-empty = No message holds that.

## thread
mail-thread = List the messages of the conversation a message is in
mail-thread-help = The first { $limit } are listed.

## show
mail-show = Print a message
mail-show-help = It is printed as text, also when it was sent as a web page. An unread message stays unread.

## envelope
mail-envelope = Print who sent a message, to whom, when and about what

## display
mail-display = Print a message as the mail client shows it, headers and all
mail-display-help = Scripts are taken out of it. The pictures it shows from the web are left out unless they are asked for, which tells the sender that the message was read.
mail-display-remote = Fetch the pictures it shows from the web

## raw
mail-raw = Print a message as it was sent, headers and all
mail-raw-help = { ctl-content-help }
mail-raw-example-1 = keep a message as a file

## attachment
mail-attachment = Print what an attachment holds
mail-attachment-help = { ctl-content-help }
mail-attachment-example-1 = keep an attachment as a file

## save
mail-save = Save the attachments of a message as files
mail-save-help = A file that is there already is kept, and the attachment gets a number after its name.
mail-save-into = The folder to save to, the current one unless given
mail-save-empty = Nothing was saved.
mail-save-example-1 = save every attachment there
mail-save-example-2 = save one attachment here

## mark
mail-mark = Mark messages read, unread, flagged or unflagged
mail-mark-mark = What to mark them
mail-mark-example-1 = mark two messages read
mail-marked-read = { $count ->
    [one] 1 message marked read
   *[other] { $count } messages marked read
}
mail-marked-unread = { $count ->
    [one] 1 message marked unread
   *[other] { $count } messages marked unread
}
mail-marked-flagged = { $count ->
    [one] 1 message marked flagged
   *[other] { $count } messages marked flagged
}
mail-marked-unflagged = { $count ->
    [one] 1 message marked unflagged
   *[other] { $count } messages marked unflagged
}

## archive, trash, junk, move
mail-archive = Move messages to the archive
mail-trash = Move messages to the trash
mail-junk = Move messages to the junk folder
mail-move = Move messages to a folder of their account
mail-move-folder = The name of the folder, as folders shows it
mail-move-example-1 = take a message back to the inbox
mail-moved = { $count ->
    [one] 1 message moved to { $folder }
   *[other] { $count } messages moved to { $folder }
}

## delete
mail-delete = Delete messages for good, past the trash
mail-delete-confirm = { $count ->
    [one] Delete 1 message for good?
   *[other] Delete { $count } messages for good?
}
mail-deleted = { $count ->
    [one] 1 message deleted
   *[other] { $count } messages deleted
}

## send
mail-send = Send a message
mail-send-help = It is sent as it is, without a window to look it over in; compose opens one.
mail-send-example-1 = send a file
mail-send-example-2 = send what a file holds
mail-send-confirm = Send { $subject } to { $to }?

## send-reply
mail-send-reply = Send a reply to a message
mail-send-reply-help = The message is quoted below the text. The reply is sent as it is, without a window to look it over in; reply opens one.
mail-send-reply-example-1 = answer everybody the message went to
mail-send-reply-confirm = Send a reply to message { $message }?
mail-send-reply-confirm-all = Send a reply to everybody message { $message } went to?

## send-forward
mail-send-forward = Forward a message with its attachments
mail-send-forward-help = The message stands below the text. It is sent as it is, without a window to look it over in; forward opens one.
mail-send-forward-example-1 = pass a message on
mail-send-forward-confirm = Forward message { $message } to { $to }?

## drafts
mail-drafts = List the drafts, newest first
mail-drafts-empty = There are no drafts.

## draft
mail-draft = Print a draft
mail-draft-help = open opens it in the mail client, to go on with it.
mail-draft-message = The number of a draft, as drafts shows it

## save-draft
mail-save-draft = Keep a message as a draft, without sending it
mail-save-draft-example-1 = begin a message to go on with later
mail-save-draft-example-2 = write a draft anew

## compose
mail-compose = Open a new message in the mail client
mail-compose-text = What to begin the message with
mail-compose-example-1 = begin a message with a file

## open
mail-open = Open a message in the mail client
mail-open-help = A draft opens to be written on.

## reply
mail-reply = Begin a reply in the mail client

## forward
mail-forward = Begin to forward a message in the mail client

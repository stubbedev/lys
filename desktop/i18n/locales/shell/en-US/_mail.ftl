## Mail: the actions on a message and the new-mail notification
mail-mark-read = Mark as read
mail-archive = Archive
mail-open = Open in Mail
mail-notification-arrived = { $new ->
    [one] { $new } new message
   *[other] { $new } new messages
} ({ $count ->
    [one] { $count } unread
   *[other] { $count } unread
})
mail-notification-open = Open
mail-notification-look = Quick Look

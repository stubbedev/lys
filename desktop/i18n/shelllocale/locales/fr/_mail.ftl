## Mail: the actions on a message and the new-mail notification
mail-mark-read = Marquer comme lu
mail-archive = Archiver
mail-open = Ouvrir dans Mail
mail-notification-arrived = { $new ->
    [one] { $new } nouveau message
    [many] { $new } de nouveaux messages
   *[other] { $new } nouveaux messages
} ({ $count ->
    [one] { $count } non lu
    [many] { $count } non lus
   *[other] { $count } non lus
})
mail-notification-open = Ouvrir
mail-notification-look = Coup d'œil

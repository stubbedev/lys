## Mail: the actions on a message and the new-mail notification
mail-mark-read = Segna come letto
mail-archive = Archivia
mail-open = Apri in Posta
mail-notification-arrived = { $new ->
    [one] { $new } nuovo messaggio
    [many] { $new } di nuovi messaggi
   *[other] { $new } nuovi messaggi
} ({ $count ->
    [one] { $count } non letto
    [many] { $count } non letti
   *[other] { $count } non letti
})
mail-notification-open = Apri
mail-notification-look = Anteprima

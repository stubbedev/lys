## Mail: the actions on a message and the new-mail notification
mail-mark-read = Marcar como leído
mail-archive = Archivar
mail-open = Abrir en Correo
mail-notification-arrived = { $new ->
    [one] { $new } mensaje nuevo
    [many] { $new } de mensajes nuevos
   *[other] { $new } mensajes nuevos
} ({ $count ->
    [one] { $count } sin leer
    [many] { $count } sin leer
   *[other] { $count } sin leer
})
mail-notification-open = Abrir
mail-notification-look = Vista rápida

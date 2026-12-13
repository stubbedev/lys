### Mail Dropdown

dropdown-mail-title = Correo
dropdown-mail-empty-title = No hay cuentas de correo
dropdown-mail-empty-description = Añade una en Configuración, en Correo
dropdown-mail-error-title = No se ha podido contar el correo sin leer
dropdown-mail-account-error = No se ha podido contar
dropdown-mail-sign-in = Es necesario iniciar sesión
dropdown-mail-no-unread = No hay correo sin leer
dropdown-mail-peek-error = No se pudo leer el correo nuevo
dropdown-mail-mark-read = Marcar como leído
dropdown-mail-archive = Archivar
dropdown-mail-mark-read-failed = No se pudo marcar el mensaje como leído
dropdown-mail-archive-failed = No se pudo archivar el mensaje
dropdown-mail-no-subject = (Sin asunto)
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

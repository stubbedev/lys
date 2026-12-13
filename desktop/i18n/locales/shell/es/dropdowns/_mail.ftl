### Mail Dropdown

dropdown-mail-title = Correo
dropdown-mail-empty-title = No hay cuentas de correo
dropdown-mail-empty-description = Añade una en Configuración, en Correo
dropdown-mail-error-title = No se ha podido contar el correo sin leer
dropdown-mail-account-error = No se ha podido contar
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

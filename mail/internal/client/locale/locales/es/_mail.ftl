### lys-mail-client

mail-title = Correo
mail-folders = Carpetas
mail-messages = Mensajes
mail-unified-inbox = Todas las bandejas de entrada
mail-folder-inbox = Bandeja de entrada
mail-folder-drafts = Borradores
mail-folder-sent = Enviados
mail-folder-archive = Archivo
mail-folder-junk = Correo no deseado
mail-folder-trash = Papelera
mail-account-offline = Sin conexión
mail-account-syncing = Sincronizando
mail-account-failed = Error
mail-account-sign-in = Hay que iniciar sesión
mail-unread-count = { $count ->
    [one] Uno sin leer
   *[other] { $count } sin leer
}
mail-thread-count = { $count ->
    [one] Un mensaje
   *[other] { $count } mensajes
}
mail-unread = Sin leer
mail-has-attachments = Con adjuntos
mail-flagged = Marcado
mail-unknown-sender = Remitente desconocido
mail-no-subject = (sin asunto)
mail-view-threaded = Agrupar los mensajes por conversación
mail-sync = Buscar correo nuevo
mail-sync-failed = No se pudo comprobar el correo
mail-loading = Cargando…
mail-folder-syncing = Sincronizando…
mail-folder-syncing-detail = Los mensajes aparecerán aquí cuando la primera sincronización de la cuenta llegue a esta carpeta.
mail-load-failed = No se pudieron cargar los mensajes
mail-load-failed-detail = Comprueba que la cuenta está conectada y vuelve a intentarlo.
mail-unavailable = El correo no está en marcha
mail-unavailable-detail = No se pudo contactar con el servicio lys-mail.
mail-no-accounts = No hay cuentas de correo
mail-no-accounts-detail = Añade una cuenta en Cuentas, en Ajustes.
mail-empty-folder = No hay mensajes
mail-empty-folder-detail = El correo que llega aquí o que se mueve aquí aparece en esta lista.
mail-empty-offline = { $account } está sin conexión, así que puede haber correo más reciente. Comprueba la conexión de red y vuelve a intentarlo.
mail-empty-failed = { $account } no puede recibir su correo, así que puede haber mensajes más recientes. La barra lateral dice por qué.
mail-empty-sign-in = { $account } no recibirá correo nuevo hasta que inicies sesión. Hazlo en Cuentas, en Ajustes.
mail-search-empty = Ningún mensaje coincide con «{ $terms }»
mail-search-empty-detail = Prueba con menos palabras o con otras.
mail-no-message = Ningún mensaje seleccionado
mail-message-failed = No se pudo mostrar el mensaje
mail-message-too-large = El mensaje es demasiado grande para mostrarlo
mail-message-gone = Este mensaje ya no existe
mail-envelope-from = De: { $who }
mail-envelope-to = Para: { $who }
mail-envelope-date = Fecha: { $when }
mail-envelope-subject = Asunto: { $subject }
mail-try-again = Reintentar
mail-open-settings = Abrir Ajustes
mail-settings-failed = No se pudieron abrir los Ajustes
mail-open-raw = Abrir mensaje sin procesar
mail-attachments = Adjuntos
mail-attachment-open = Abrir { $name } ({ $size })
mail-attachment-look = Vista rápida de { $name }
mail-attachment-failed = No se pudo abrir { $name }

mail-action-failed = La acción ha fallado
mail-undo-failed = No se pudo deshacer la acción
mail-marked-read = { $count ->
    [one] Un mensaje marcado como leído
   *[other] { $count } mensajes marcados como leídos
}
mail-marked-unread = { $count ->
    [one] Un mensaje marcado como no leído
   *[other] { $count } mensajes marcados como no leídos
}
mail-flagged-done = { $count ->
    [one] Un mensaje marcado
   *[other] { $count } mensajes marcados
}
mail-unflagged-done = { $count ->
    [one] Un mensaje desmarcado
   *[other] { $count } mensajes desmarcados
}
mail-archived = { $count ->
    [one] Un mensaje archivado
   *[other] { $count } mensajes archivados
}
mail-trashed = { $count ->
    [one] Un mensaje movido a la papelera
   *[other] { $count } mensajes movidos a la papelera
}
mail-moved = { $count ->
    [one] Un mensaje movido
   *[other] { $count } mensajes movidos
}
mail-deleted = { $count ->
    [one] Un mensaje eliminado
   *[other] { $count } mensajes eliminados
}
mail-delete-title = { $count ->
    [one] ¿Eliminar este mensaje para siempre?
   *[other] ¿Eliminar { $count } mensajes para siempre?
}
mail-delete-body = Se quitan del servidor y no se pueden recuperar.
mail-delete = Eliminar
mail-move-title = Mover a una carpeta
mail-cancel = Cancelar
mail-undo = Deshacer
mail-search = Buscar en el correo
mail-search-title = Búsqueda: { $terms }
mail-filters-focus = Filtrar mensajes
mail-filters-clear = Quitar los filtros
mail-filter = Filtrar
mail-filter-all = Leídos y no leídos
mail-filter-any-time = Cualquier fecha
mail-view-flat-on = Mensajes uno a uno
mail-show-message = Abrir mensaje
mail-copy-address = Copiar dirección
mail-write-to = Nuevo mensaje para { $who }
mail-attachment-copy = Copiar { $name }
mail-copy-failed = No se pudo copiar al portapapeles
mail-filter-unread = No leídos
mail-filter-read = Leídos
mail-filter-flagged = Destacados
mail-filter-attachments = Con adjuntos
mail-filter-today = Hoy
mail-filter-week = Últimos 7 días
mail-filter-older = Anteriores
mail-filter-empty = Ningún mensaje coincide con los filtros
mail-filter-empty-detail = Desactiva un filtro para ver más.
mail-archive = Archivar
mail-trash = Mover a la papelera
mail-toggle-read = Marcar como leído o no leído
mail-toggle-flag = Marcar o desmarcar
mail-move = Mover a una carpeta…
mail-copy-link = Copiar enlace
mail-link-copied = Enlace copiado
mail-no-link = Este mensaje se envió sin identificador, así que nada puede enlazar a él
mail-add-to-calendar = Añadir al calendario…
mail-make-todo = Crear una tarea…
mail-calendar-failed = No se pudo abrir el Calendario
mail-more = Más acciones
mail-picked = { $count ->
    [one] Uno seleccionado
   *[other] { $count } seleccionados
}
mail-mark-read = Marcar como leído
mail-mark-unread = Marcar como no leído
mail-flag = Destacar
mail-unflag = Dejar de destacar
mail-select-all = Seleccionar todos los mensajes
mail-select-also = Añadir o quitar el mensaje del cursor
mail-select-none = Seleccionar un solo mensaje
mail-move-nowhere = Las cuentas de estos mensajes no tienen otra carpeta en común

mail-compose-new = Mensaje nuevo
mail-compose-title = Mensaje nuevo
mail-compose-text = Texto del mensaje
mail-compose-send = Enviar
mail-compose-send-tooltip = Enviar el mensaje
mail-compose-attach = Adjuntar
mail-compose-attach-tooltip = Adjuntar archivos
mail-compose-remove = Quitar { $name }
mail-compose-show-inline = Mostrar { $name } en el texto
mail-compose-cc-tooltip = Añadir destinatarios en CC
mail-compose-bcc-tooltip = Añadir destinatarios en CCO
mail-compose-suggestions = Direcciones para { $field }
mail-compose-failed = No se pudo abrir el mensaje
mail-compose-no-account = Añada una cuenta de correo en Configuración para escribir un mensaje
mail-compose-attach-failed = No se pudo adjuntar el archivo
mail-compose-bad-address = Revise las direcciones de { $field }
mail-compose-no-recipient = Añada un destinatario
mail-compose-send-failed = No se pudo enviar el mensaje
mail-compose-sent = Mensaje enviado
mail-compose-sent-incomplete = Mensaje enviado, pero no todo lo posterior salió bien
mail-compose-save-failed = No se pudo guardar el borrador
mail-compose-saved = Borrador guardado
mail-compose-saving = Guardando…
mail-compose-discard-title = ¿Descartar este mensaje?
mail-compose-discard-body = Se eliminan el mensaje y su borrador guardado.
mail-compose-discard = Descartar
mail-compose-discard-tooltip = Eliminar el mensaje y su borrador
mail-compose-close-tooltip = Guardar el borrador y cerrarlo
mail-compose-too-large = Los adjuntos pueden sumar como máximo { $size }
mail-compose-forwarded = Mensaje reenviado
mail-compose-forward-attach = Adjuntarlo como archivo
mail-compose-forward-remove = Quitar el mensaje reenviado
mail-compose-forward-removed = Mensaje reenviado quitado
mail-format = Formato
mail-format-bold = Negrita
mail-format-italic = Cursiva
mail-format-underline = Subrayado
mail-format-link = Enlace
mail-format-heading = Título
mail-format-bullets = Lista con viñetas
mail-format-numbered = Lista numerada
mail-format-quote = Cita
mail-format-picture = Insertar imágenes
mail-format-picture-attach = Adjuntar la imagen como archivo
mail-field-from = De
mail-field-to = Para
mail-field-cc = Cc
mail-field-bcc = Cco
mail-field-subject = Asunto
mail-field-date = Fecha
mail-forward-header = -------- Mensaje reenviado --------
mail-reply-attribution = El { $date }, { $name } escribió:
mail-reply = Responder
mail-reply-all = Responder a todos
mail-forward = Reenviar

mail-delete-forever = Eliminar para siempre
mail-view-toggle = Alternar entre conversaciones y mensajes
mail-sidebar-toggle = Mostrar u ocultar la barra lateral
mail-sidebar-show = Mostrar la barra lateral
mail-sidebar-hide = Ocultar la barra lateral
mail-escape = Volver a un solo mensaje o cerrar la barra lateral
mail-next-pane = Ir al panel siguiente
mail-open-row = Abrir una conversación o cuenta
mail-close-row = Cerrar una conversación o cuenta
mail-page-down = Desplazar el mensaje hacia abajo
mail-page-up = Desplazar el mensaje hacia arriba
mail-accounts = Cuentas…
mail-shortcuts = Atajos de teclado
mail-keys-messages = Mensajes
mail-keys-writing = Escritura
mail-keys-navigation = Navegación
mail-account-fold = Ocultar carpetas
mail-account-unfold = Mostrar carpetas
mail-header-from = { $name } <{ $addr }>
mail-header-when = { $when } · { $account }
mail-header-cc = Cc: { $who }
mail-header-reading = De { $who }, { $subject }, { $when }
mail-close = Cerrar


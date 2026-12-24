### lysctl mail

mail-summary = El correo de las cuentas: leerlo, archivarlo y enviarlo
mail-service = el servicio de correo
mail-client-service = el cliente de correo
mail-param-account = El nombre, la dirección o el id de una cuenta
mail-param-any-account = { mail-param-account }; todas las cuentas si no se indica
mail-param-message = El número de un mensaje, tal como lo muestran list y search
mail-param-messages = Los números de los mensajes, tal como los muestran list y search
mail-param-unread = Solo mensajes no leídos
mail-param-flagged = Solo mensajes destacados
mail-param-attachments = Solo mensajes con adjuntos
mail-param-before = Solo mensajes anteriores a este, para seguir donde terminó una lista
mail-param-limit = Cuántos mensajes listar como máximo, hasta 500
mail-param-part = La parte de un adjunto, tal como la muestra show
mail-param-any-part = { mail-param-part }; todos los adjuntos si no se indica
mail-param-address = Una dirección, sola o como en «Ann <ann@example.org>»
mail-param-attach = Un archivo que adjuntar, tantas veces como haga falta
mail-param-text = Qué escribir
mail-param-html = Lo mismo como página web, para quien lee el correo así; también necesita el texto sin formato
mail-param-subject = El asunto
mail-param-cc = Una dirección a la que enviar una copia, tantas veces como haga falta
mail-param-bcc = Una dirección a la que enviar una copia sin que los demás lo vean, tantas veces como haga falta
mail-param-from-identities = La dirección desde la que enviar; la primera de identities si no se indica
mail-param-from-original = La dirección desde la que enviar; aquella a la que llegó el mensaje si no se indica
mail-param-reply = El mensaje al que responde este, cuya conversación se une
mail-param-replaces = El borrador al que sustituye este, que se elimina junto con sus adjuntos
mail-param-all = Responder a todos los destinatarios del mensaje
mail-label-id = Id
mail-label-error = Error
mail-label-unread = No leídos
mail-label-role = Función
mail-label-message = Mensaje
mail-label-from = De
mail-label-to = Para
mail-label-cc = Cc
mail-label-bcc = Cco
mail-label-subject = Asunto
mail-label-part = Parte
mail-label-attachment = Adjunto
mail-no-account = No hay ninguna cuenta de correo configurada.
mail-looking = buscando correo nuevo
mail-unread = no leído
mail-flagged = destacado
mail-attachments = adjuntos
mail-saved = guardado
mail-sent = enviado
mail-opened = abierto en el cliente de correo
mail-error-no-account = ninguna cuenta se llama { $name }
mail-error-several-accounts = { $count ->
   *[other] { $count } cuentas se llaman { $name }; indique una por su id
}
mail-error-no-account-set-up = no hay ninguna cuenta de correo configurada
mail-error-which-account = { $count ->
   *[other] hay { $count } cuentas; indique a cuál se refiere
}
mail-error-no-folder = la cuenta { $account } no tiene ninguna carpeta llamada { $name }
mail-error-find-message = buscar el mensaje { $message }
mail-error-follow = seguir { $name }
mail-error-no-attachment = el mensaje { $message } no tiene el adjunto { $part }
mail-error-no-attachments = el mensaje { $message } no tiene adjuntos
mail-error-find-folder = encontrar la carpeta de destino
mail-error-save = guardar un adjunto
mail-error-save-file = guardar el adjunto { $file }
mail-error-not-one-address = { $value } no es una sola dirección
mail-error-html-without-text = un mensaje como página web también necesita el texto sin formato, para quien lee el correo así
mail-error-no-identity = ninguna cuenta envía desde { $address }

## accounts
mail-accounts = Listar las cuentas y cómo están conectadas

## folders
mail-folders = Listar las carpetas y cuántos mensajes no leídos tiene cada una
mail-folders-empty = No hay carpetas.

## identities
mail-identities = Listar las direcciones desde las que se envía correo
mail-identities-empty = Ninguna cuenta envía correo.

## sync
mail-sync = Buscar correo nuevo ahora
mail-sync-help = Vuelve en cuanto las cuentas han empezado a buscar, no cuando el correo ya ha llegado.

## sign-in
mail-sign-in = Empezar a iniciar sesión en una cuenta en un navegador
mail-sign-in-help = Muestra la dirección de la página en la que iniciar sesión. La cuenta se conecta cuando se ha hecho allí; accounts muestra su estado.

## watch
mail-watch = Mostrar cada mensaje que llega
mail-watch-example-1 = mostrar un objeto JSON por línea para cada uno

## watch-unread
mail-watch-unread = Mostrar cuántos mensajes no leídos tiene una carpeta, cada vez que cambia
mail-watch-unread-help = folders muestra cuántos tiene cada una ahora.

## list
mail-list = Listar los mensajes más recientes de las bandejas de entrada, o de una carpeta
mail-list-folder = El nombre de una carpeta, o su función, como archive o sent
mail-list-empty = No hay mensajes.
mail-list-example-1 = listar los mensajes no leídos de todas las bandejas de entrada
mail-list-example-2 = listar los 50 mensajes más recientes del archivo de una cuenta
mail-list-example-3 = listar los mensajes que siguen al último de una lista

## search
mail-search = Listar los mensajes que contienen ciertas palabras, los más recientes primero
mail-search-help = Cada palabra debe aparecer completa en el mensaje.
mail-search-words = Qué buscar
mail-search-empty = Ningún mensaje contiene eso.

## thread
mail-thread = Listar los mensajes de la conversación a la que pertenece un mensaje
mail-thread-help = Se listan los { $limit } primeros.

## show
mail-show = Mostrar un mensaje
mail-show-help = Se muestra como texto, también si se envió como página web. Un mensaje no leído sigue sin leer.

## envelope
mail-envelope = Mostrar quién envió un mensaje, a quién, cuándo y sobre qué

## display
mail-display = Mostrar un mensaje como lo muestra el cliente de correo, con sus cabeceras
mail-display-help = Se le quitan los scripts. Las imágenes de la web se omiten salvo que se pidan, lo que indica al remitente que el mensaje se ha leído.
mail-display-remote = Descargar las imágenes de la web

## raw
mail-raw = Mostrar un mensaje tal como se envió, con sus cabeceras
mail-raw-help = { ctl-content-help }
mail-raw-example-1 = guardar un mensaje como archivo

## attachment
mail-attachment = Mostrar el contenido de un adjunto
mail-attachment-help = { ctl-content-help }
mail-attachment-example-1 = guardar un adjunto como archivo

## save
mail-save = Guardar los adjuntos de un mensaje como archivos
mail-save-help = Un archivo que ya existe se conserva, y el adjunto recibe un número tras su nombre.
mail-save-into = La carpeta de destino; la actual si no se indica
mail-save-empty = No se ha guardado nada.
mail-save-example-1 = guardar todos los adjuntos allí
mail-save-example-2 = guardar un adjunto aquí

## mark
mail-mark = Marcar mensajes como leídos, no leídos, destacados o no destacados
mail-mark-mark = Cómo marcarlos
mail-mark-example-1 = marcar dos mensajes como leídos
mail-marked-read = { $count ->
    [one] { $count } mensaje marcado como leído
   *[other] { $count } mensajes marcados como leídos
}
mail-marked-unread = { $count ->
    [one] { $count } mensaje marcado como no leído
   *[other] { $count } mensajes marcados como no leídos
}
mail-marked-flagged = { $count ->
    [one] { $count } mensaje destacado
   *[other] { $count } mensajes destacados
}
mail-marked-unflagged = { $count ->
    [one] { $count } mensaje ya no está destacado
   *[other] { $count } mensajes ya no están destacados
}

## archive, trash, junk, move
mail-archive = Mover mensajes al archivo
mail-trash = Mover mensajes a la papelera
mail-junk = Mover mensajes a la carpeta de correo no deseado
mail-move = Mover mensajes a una carpeta de su cuenta
mail-move-folder = El nombre de la carpeta, tal como lo muestra folders
mail-move-example-1 = devolver un mensaje a la bandeja de entrada
mail-moved = { $count ->
    [one] { $count } mensaje movido { $folder ->
        [archive] al archivo
        [trash] a la papelera
        [junk] a correo no deseado
       *[other] a { $folder }
    }
   *[other] { $count } mensajes movidos { $folder ->
        [archive] al archivo
        [trash] a la papelera
        [junk] a correo no deseado
       *[other] a { $folder }
    }
}

## delete
mail-delete = Eliminar mensajes definitivamente, sin pasar por la papelera
mail-delete-confirm = { $count ->
    [one] ¿Eliminar { $count } mensaje definitivamente?
   *[other] ¿Eliminar { $count } mensajes definitivamente?
}
mail-deleted = { $count ->
    [one] { $count } mensaje eliminado
   *[other] { $count } mensajes eliminados
}

## send
mail-send = Enviar un mensaje
mail-send-help = Se envía tal cual, sin una ventana para revisarlo; compose abre una.
mail-send-example-1 = enviar un archivo
mail-send-example-2 = enviar el contenido de un archivo
mail-send-confirm = ¿Enviar { $subject } a { $to }?

## send-reply
mail-send-reply = Enviar una respuesta a un mensaje
mail-send-reply-help = El mensaje se cita bajo el texto. La respuesta se envía tal cual, sin una ventana para revisarla; reply abre una.
mail-send-reply-example-1 = responder a todos los destinatarios del mensaje
mail-send-reply-confirm = ¿Enviar una respuesta al mensaje { $message }?
mail-send-reply-confirm-all = ¿Enviar una respuesta a todos los destinatarios del mensaje { $message }?

## send-forward
mail-send-forward = Reenviar un mensaje con sus adjuntos
mail-send-forward-help = El mensaje va bajo el texto. Se envía tal cual, sin una ventana para revisarlo; forward abre una.
mail-send-forward-example-1 = pasar un mensaje a otra persona
mail-send-forward-confirm = ¿Reenviar el mensaje { $message } a { $to }?

## drafts
mail-drafts = Listar los borradores, los más recientes primero
mail-drafts-empty = No hay borradores.

## draft
mail-draft = Mostrar un borrador
mail-draft-help = open lo abre en el cliente de correo para seguir con él.
mail-draft-message = El número de un borrador, tal como lo muestra drafts

## save-draft
mail-save-draft = Guardar un mensaje como borrador, sin enviarlo
mail-save-draft-example-1 = empezar un mensaje para seguir más tarde
mail-save-draft-example-2 = reescribir un borrador

## compose
mail-compose = Abrir un mensaje nuevo en el cliente de correo
mail-compose-text = Con qué empezar el mensaje
mail-compose-example-1 = empezar un mensaje con un archivo

## open
mail-open = Abrir un mensaje en el cliente de correo
mail-open-help = Un borrador se abre para seguir escribiéndolo.

## reply
mail-reply = Empezar una respuesta en el cliente de correo

## forward
mail-forward = Empezar a reenviar un mensaje en el cliente de correo
